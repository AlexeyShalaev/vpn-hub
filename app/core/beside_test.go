package core

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	D "github.com/miekg/dns"
)

func network(text string) netip.Prefix { return netip.MustParsePrefix(text) }

func answerOf(question *D.Msg, ips ...string) *D.Msg {
	answer := new(D.Msg).SetReply(question)
	if len(ips) == 0 {
		answer.Rcode = D.RcodeNameError
	}
	for _, ip := range ips {
		record, _ := D.NewRR(question.Question[0].Name + " 3600 IN A " + ip)
		answer.Answer = append(answer.Answer, record)
	}
	return answer
}

type usualDNS struct{}

func (usualDNS) ServeMsg(_ context.Context, question *D.Msg) (*D.Msg, error) {
	return answerOf(question, "198.18.0.9"), nil
}

func TestNamesBesideAnotherVPN(t *testing.T) {
	keptAround, keptInternet, keptThrough := around.Load(), askInternet, askThrough
	defer func() { askInternet, askThrough = keptInternet, keptThrough; around.Store(keptAround); whose.forget() }()

	internet := map[string][]string{
		"example.com": {"93.184.215.14"}, "files.corp.example": {"203.0.113.80"}, "portal.example.org": {"10.77.3.3"},
	}
	company := map[string][]string{
		"files.corp.example": {"10.77.1.10"}, "wiki.corp.example": {"10.77.1.11"}, "build.other.example": {"10.77.1.12"}, "example.com": {"10.77.9.9"},
	}
	asked := []string{}
	down := false
	askInternet = func(_ context.Context, question *D.Msg) (*D.Msg, error) {
		if down {
			return nil, errors.New("no answer")
		}
		return answerOf(question, internet[strings.ToLower(strings.TrimSuffix(question.Question[0].Name, "."))]...), nil
	}
	askThrough = func(_ context.Context, card string, server netip.Addr, question *D.Msg) (*D.Msg, error) {
		name := strings.ToLower(strings.TrimSuffix(question.Question[0].Name, "."))
		asked = append(asked, name)
		if card != "wg0" || server.String() != "10.77.0.53" {
			t.Error("asked", card, server)
		}
		return answerOf(question, company[name]...), nil
	}
	ask := func(name string) string {
		t.Helper()
		asked = nil
		answer, err := besideDNS{usualDNS{}}.ServeMsg(t.Context(), new(D.Msg).SetQuestion(name+".", D.TypeA))
		if err != nil {
			t.Fatal(err)
		}
		if len(answer.Answer) == 0 {
			return D.RcodeToString[answer.Rcode]
		}
		if ttl := answer.Answer[0].Header().Ttl; ttl > 20 && answer.Answer[0].(*D.A).A.String() != "198.18.0.9" {
			t.Error("programs remember it for too long:", ttl)
		}
		return answer.Answer[0].(*D.A).A.String()
	}

	around.Store(&surroundings{})
	if got := ask("wiki.corp.example"); got != "198.18.0.9" || len(asked) > 0 {
		t.Error("nothing changes without another VPN:", got, asked)
	}

	card := neighbour{Card: "wg0", Networks: []netip.Prefix{network("10.77.0.0/16")}, DNS: []netip.Addr{netip.MustParseAddr("10.77.0.53")}}
	around.Store(&surroundings{cards: []neighbour{card}})
	for name, want := range map[string]string{
		"wiki.corp.example": "10.77.1.11", "WIKI.corp.example": "10.77.1.11", "build.other.example": "10.77.1.12",
		"portal.example.org": "10.77.3.3", // everybody knows the name, but it leads into the other VPN
		"files.corp.example": "198.18.0.9", "nowhere.example.com": "198.18.0.9",
	} {
		if got := ask(name); got != want {
			t.Error(name, got, "instead of", want)
		}
	}
	if got := ask("example.com"); got != "198.18.0.9" || len(asked) > 0 {
		t.Error("the other VPN must not learn what people open:", got, asked)
	}
	down = true
	if got := ask("wiki.corp.example"); got != "10.77.1.11" {
		t.Error("a known name works without our server:", got)
	}
	if got := ask("secret.example.net"); got != "198.18.0.9" || len(asked) > 0 {
		t.Error("not checked, so not asked:", got, asked)
	}
	down = false

	card.Zones = []string{"corp.example"}
	around.Store(&surroundings{cards: []neighbour{card}})
	whose.forget()
	if got := ask("files.corp.example"); got != "10.77.1.10" {
		t.Error("a name of the zone:", got)
	}
	if got := ask("missing.corp.example"); got != "NXDOMAIN" {
		t.Error("the zone is theirs:", got)
	}
	if got := ask("mycorp.example"); got != "198.18.0.9" {
		t.Error("another zone:", got)
	}
}

func TestConnectionsOfAnotherVPN(t *testing.T) {
	kept := around.Load()
	defer around.Store(kept)
	around.Store(&surroundings{peers: []netip.AddrPort{netip.MustParseAddrPort("203.0.113.7:51820")}})
	match := func(m C.Metadata, program string) bool {
		m.Type = C.TUN
		found, way := besideRule{}.Match(&m, C.RuleMatchHelper{FindProcess: func() { m.Process = program }})
		return found && way == "DIRECT"
	}
	peer := netip.MustParseAddr("203.0.113.7")
	for name, one := range map[string]struct {
		m       C.Metadata
		program string
		want    bool
	}{
		"the server of WireGuard":     {C.Metadata{NetWork: C.UDP, DstIP: peer, DstPort: 51820}, "", true},
		"another port":                {C.Metadata{NetWork: C.UDP, DstIP: peer, DstPort: 443}, "", false},
		"a site on the same computer": {C.Metadata{NetWork: C.TCP, DstIP: peer, DstPort: 51820}, "chrome.exe", false},
	} {
		if got := match(one.m, one.program); got != one.want {
			t.Error(name, got)
		}
	}
	for program, want := range map[string]bool{"TracSrvWrapper.exe": true, "openvpn": true, "WireGuardNetworkExtension": true, "firefox": false, "": false} {
		if got := isVPN(program, &C.Metadata{NetWork: C.TCP, DstPort: 443}); got != want {
			t.Error(program, got)
		}
	}
	if (besideRule{}).RuleType() == C.MATCH {
		t.Error("it is not for everything")
	}
}

func TestWholeInternet(t *testing.T) {
	for want, lists := range map[bool][][]string{
		true:  {{"0.0.0.0/0"}, {"0.0.0.0/1", "128.0.0.0/1"}, {"10.0.0.0/8", "0.0.0.0/2", "64.0.0.0/2", "128.0.0.0/2", "192.0.0.0/2"}},
		false: {{"10.77.0.0/16"}, {"10.0.0.0/8", "128.0.0.0/1"}, {}},
	} {
		for _, list := range lists {
			card := neighbour{}
			for _, one := range list {
				card.Networks = append(card.Networks, network(one))
			}
			if card.whole() != want {
				t.Error(list, card.whole())
			}
		}
	}
}

func TestDNSServersOfTheOtherVPN(t *testing.T) {
	cards := []neighbour{{Card: "utun9", Networks: []netip.Prefix{network("10.77.0.0/16")}}, {Card: "utun10", Networks: []netip.Prefix{network("0.0.0.0/0")}}}
	giveDNS(cards, "", addressesOf([]string{"10.77.0.53", "192.168.1.1", "fd00::1"}), []string{"~corp.example.", "~.", "local"})
	giveDNS(cards, "utun10", addressesOf([]string{"9.9.9.9"}), nil)
	if got := cards[0]; len(got.DNS) != 1 || !slices.Equal(got.Zones, []string{"corp.example"}) {
		t.Error(got)
	}
	if got := cards[1]; len(got.DNS) != 1 || got.DNS[0].String() != "9.9.9.9" || len(got.Zones) > 0 {
		t.Error(got)
	}
	kept := around.Load()
	defer around.Store(kept)
	around.Store(&surroundings{cards: cards})
	if got := notTheirs([]string{"192.168.1.1", "10.77.0.53", "9.9.9.9", "8.8.8.8", "system"}); !slices.Equal(got, []string{"192.168.1.1", "8.8.8.8", "system"}) {
		t.Error("for the sites past the VPN:", got)
	}
}
