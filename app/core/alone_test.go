package core

import (
	"encoding/json"
	"maps"
	"net"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
)

func ownKey(t *testing.T, id, host string) Own {
	t.Helper()
	own, _, err := ReadOwn("vless://" + someone + "@" + host + ":443?security=reality&pbk=" + realityKey + "&sid=10f8&sni=www.example.com#" + id)
	if err != nil {
		t.Fatal(err)
	}
	own.ID, own.On = id, true
	return own
}

// profileIn takes the profile out of what is kept for the place without a hub.
func profileIn(t *testing.T, state string) string {
	t.Helper()
	var saved struct{ Profile json.RawMessage }
	if err := json.Unmarshal([]byte(OwnProfile(state)), &saved); err != nil {
		t.Fatal(err)
	}
	return string(saved.Profile)
}

func revisionIn(t *testing.T, saved string) string {
	t.Helper()
	var out struct{ Profile struct{ Revision string } }
	if err := json.Unmarshal([]byte(saved), &out); err != nil || out.Profile.Revision == "" {
		t.Fatal(saved, err)
	}
	return out.Profile.Revision
}

func groupsIn(t *testing.T, config string) map[string][]string {
	t.Helper()
	var out struct {
		Groups []struct {
			Name    string
			Proxies []string
		} `json:"proxy-groups"`
	}
	if err := json.Unmarshal([]byte(config), &out); err != nil {
		t.Fatal(err)
	}
	groups := map[string][]string{}
	for _, g := range out.Groups {
		groups[g.Name] = g.Proxies
	}
	return groups
}

// builtAlone makes the config of a device without a hub out of the same choices that the device keeps.
func builtAlone(t *testing.T, choices map[string]any) (groups map[string][]string, text string) {
	t.Helper()
	settings := asText(choices)
	text, err := Build(profileIn(t, settings), settings)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := parse(t.TempDir(), text)
	if err != nil {
		t.Fatalf("the core refuses the config: %v", err)
	}
	closeProxies(cfg.Proxies)
	return groupsIn(t, text), text
}

func TestOwnServersWithoutAHub(t *testing.T) {
	first, second := ownKey(t, "own-aaaa", "a.example.com"), ownKey(t, "own-bbbb", "203.0.113.7")
	wire := ownOf(t, strings.Replace(openCluster(t, "").file, "10.66.0.0/24", "0.0.0.0/0, ::/0", 1), "own-cccc")
	work := ownOf(t, openCluster(t, "").file, "own-dddd")
	off, broken := ownKey(t, "own-eeee", "e.example.com"), ownKey(t, "own-ffff", "f.example.com")
	off.On, broken.Core = false, map[string]any{"type": "vless"}
	all := []Own{first, second, wire, work, off, broken}

	groups, _ := builtAlone(t, map[string]any{"own": all, "order": []string{"own-cccc", "own-gone"}, "skipped": []string{"own-aaaa"}})
	if !reflect.DeepEqual(groups["auto"], []string{"own-cccc", "own-bbbb"}) || !reflect.DeepEqual(groups["own-cccc"], []string{"own-cccc/wireguard"}) {
		t.Error("the automatic choice:", groups)
	}
	for _, id := range []string{"own-bbbb", "own-cccc"} {
		groups, text := builtAlone(t, map[string]any{"own": all, "server": id})
		if !reflect.DeepEqual(groups["VPN"], []string{id}) || strings.Count(text, `"name":"`+id+`/`) != 1 {
			t.Error("the chosen one:", id, groups)
		}
	}
	two := asText(map[string]any{"own": all, "server": "own-cccc", "through": "own-bbbb"})
	cfg, err := prepare(t.TempDir(), profileIn(t, two), two)
	if err != nil {
		t.Fatal(err)
	}
	if first := serversOf(entryOf(cfg.Proxies).way); !reflect.DeepEqual(first, []string{"own-bbbb"}) || serverOf(inUse(cfg.Proxies)) != "own-cccc" {
		t.Error("one through another:", first, inUse(cfg.Proxies))
	}
	closeProxies(cfg.Proxies)
	groups, text := builtAlone(t, map[string]any{"own": all, "ways": []Way{{Server: "own-bbbb", Sites: []string{"site.example"}}}})
	if strings.Count(text, `"server":"203.0.113.7"`) != 1 || !strings.Contains(text, "site.example") || !reflect.DeepEqual(groups["auto"], []string{"own-aaaa", "own-bbbb", "own-cccc"}) {
		t.Error("a site with a server of its own:", groups)
	}
}

func TestTheProfileWithoutAHub(t *testing.T) {
	one, two := ownKey(t, "own-aaaa", "a.example.com"), ownKey(t, "own-bbbb", "b.example.com")
	of := func(own ...Own) string { return OwnProfile(asText(map[string]any{"own": own})) }
	before := of(one, two)
	named := one
	named.Name = "Another name"
	if revisionIn(t, of(named, two)) != revisionIn(t, before) {
		t.Error("a new name connects again")
	}
	other := ownKey(t, "own-aaaa", "c.example.com")
	if revisionIn(t, of(other, two)) == revisionIn(t, before) || revisionIn(t, of(one)) == revisionIn(t, before) {
		t.Error("nobody notices another key")
	}
	if strings.Count(of(one, one), `"id":"own-aaaa"`) != 1 {
		t.Error("the same server twice")
	}
	work := ownOf(t, openCluster(t, "").file, "own-dddd")
	one.On = false
	if got := of(one, work); got != "" {
		t.Error("nothing here carries the whole internet:", got)
	}
	for _, text := range []string{"", "{}", "x", `{"own": [{"id": "s1", "on": true, "networks": ["0.0.0.0/0"], "core": {}}]}`} {
		if got := OwnProfile(text); got != "" {
			t.Error(text, got)
		}
	}
}

func TestAnOwnServerWithoutAHubAtWork(t *testing.T) {
	place := openCluster(t, "")
	own := ownOf(t, strings.Replace(place.file, "10.66.0.0/24", "0.0.0.0/0, ::/0", 1), "own-abcd")
	settings := asText(map[string]any{"own": []Own{own}})
	r := runOwnIn(t, profileIn(t, settings), map[string]any{"own": []Own{own}})
	if got := r.open("10.66.0.5"); got != "inside 10.66.0.5" {
		t.Error(got)
	}
	if got := inUse(tunnel.Proxies()); got != "own-abcd/wireguard" {
		t.Error("the way out is", got)
	}
}

// networkNames is the DNS server of the network here: it knows one server, and remembers what it was asked.
func networkNames(t *testing.T, known string) (asked func() []string) {
	t.Helper()
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	heard := []string{}
	server := &D.Server{PacketConn: socket, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		answer, name := new(D.Msg).SetReply(q), strings.TrimSuffix(q.Question[0].Name, ".")
		mu.Lock()
		heard = append(heard, name)
		mu.Unlock()
		if name == known && q.Question[0].Qtype == D.TypeA {
			answer.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.IPv4(127, 0, 0, 1)}}
		}
		_ = w.WriteMsg(answer)
	})}
	go func() { _ = server.ActivateAndServe() }()
	usual := directDNS
	directDNS = []string{socket.LocalAddr().String()}
	t.Cleanup(func() { directDNS = usual; _ = server.Shutdown() })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(heard)
	}
}

func TestAnOwnServerWithAName(t *testing.T) {
	for _, choice := range []string{"", "own-abcd"} {
		t.Run("city "+choice, func(t *testing.T) {
			file := strings.NewReplacer("10.66.0.0/24", "0.0.0.0/0, ::/0", "127.0.0.1", "vpn.example.com").Replace(openCluster(t, "").file)
			own := ownOf(t, file, "own-abcd")
			asked := networkNames(t, "vpn.example.com")
			choices := map[string]any{"own": []Own{own}}
			if choice != "" {
				choices["server"] = choice
			}
			r := runOwnIn(t, profileIn(t, asText(choices)), choices)
			if got := r.open("10.66.0.5"); got != "inside 10.66.0.5" {
				t.Error(got)
			}
			if names := asked(); !slices.Contains(names, "vpn.example.com") || slices.ContainsFunc(names, func(name string) bool { return name != "vpn.example.com" }) {
				t.Error("the network was asked for", names)
			}
		})
	}
}

func TestWhoIsAskedForTheNamesOfServers(t *testing.T) {
	all := []Own{ownKey(t, "own-aaaa", "A.example.com"), ownKey(t, "own-bbbb", "b.example.com"), ownKey(t, "own-cccc", "203.0.113.7")}
	for _, c := range []struct {
		name, server, through string
		direct                bool
		far                   []string
	}{
		{"any of them", "", "", true, nil},
		{"one through another", "own-aaaa", "own-bbbb", true, []string{"a.example.com"}},
		{"one through any", "own-bbbb", "auto", true, []string{"b.example.com"}},
		{"any through any", "", "auto", true, nil},
		{"any through an address", "", "own-cccc", true, []string{"a.example.com", "b.example.com"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, text := builtAlone(t, map[string]any{"own": all, "server": c.server, "through": c.through})
			var config struct {
				DNS struct {
					Direct []string            `json:"proxy-server-nameserver"`
					Policy map[string][]string `json:"proxy-server-nameserver-policy"`
				}
			}
			if err := json.Unmarshal([]byte(text), &config); err != nil {
				t.Fatal(err)
			}
			far := slices.Sorted(maps.Keys(config.DNS.Policy))
			if (len(config.DNS.Direct) > 0) != c.direct || !slices.Equal(far, c.far) {
				t.Error(config.DNS)
			}
		})
	}
	if _, text := builtAlone(t, map[string]any{"own": all[2:]}); strings.Contains(text, "proxy-server-nameserver") {
		t.Error("nobody has a name here")
	}
}

func TestAKeyThatIsGone(t *testing.T) {
	place := openCluster(t, "")
	own := ownOf(t, strings.Replace(place.file, "10.66.0.0/24", "0.0.0.0/0, ::/0", 1), "own-abcd")
	choices := map[string]any{"own": []Own{own}}
	if Gone(`{}`) {
		t.Error("the VPN does not run")
	}
	runOwnIn(t, profileIn(t, asText(choices)), choices)
	running = true
	t.Cleanup(func() { running = false })
	if Gone(asText(choices)) {
		t.Error("it is still there")
	}
	own.On = false
	if !Gone(asText(map[string]any{"own": []Own{own}})) || !Gone(`{}`) {
		t.Error("nobody has noticed")
	}
}
