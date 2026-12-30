package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	D "github.com/miekg/dns"

	"github.com/metacubex/mihomo/adapter"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
)

func TestProgramsThatRefuseOurAddresses(t *testing.T) {
	r := refusals{waiting: map[string]time.Time{}, refusing: map[string]bool{}}
	start := time.Now()
	at := func(name string, after time.Duration) bool { return r.asked(name, start.Add(after)) }
	connect := func(name string) { r.connected(&C.Metadata{Host: name}) }

	if at("models.example", 0) || at("models.example", 100*time.Millisecond) {
		t.Error("two questions at once say nothing")
	}
	if !at("models.example", 600*time.Millisecond) || !at("models.example", time.Hour) {
		t.Error("it asks again and does not connect")
	}
	at("shop.example", 0)
	connect("Shop.example")
	if at("shop.example", time.Second) {
		t.Error("it has connected")
	}
	at("once.example", 0)
	if at("once.example", time.Minute) {
		t.Error("too long ago")
	}
	kept := around.Load()
	defer around.Store(kept)
	around.Store(&surroundings{cards: []neighbour{{Card: "corp0", Networks: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}}}})
	if at("taken.example", 0) || at("taken.example", time.Second) || !at("models.example", time.Second) {
		t.Error("the program has connected through another VPN, that is no refusal")
	}
	around.Store(kept)
	at("taken.example", 0)
	r.forget() // the other VPN has just gone
	if at("taken.example", time.Second) || at("models.example", time.Second) {
		t.Error("what was seen beside another VPN counts")
	}
	if !at("abc.r2.cloudflarestorage.com", 0) || at("cloudflarestorage.com.example", 0) {
		t.Error("the known ones get it at once, and nobody else")
	}
	for i := range 3 * refusalNames {
		name := time.Duration(i).String() + ".example"
		at(name, 0)
		at(name, time.Second)
		at("other."+name, 0)
	}
	if len(r.waiting) > refusalNames || len(r.refusing) > refusalNames {
		t.Error("it grows:", len(r.waiting), len(r.refusing))
	}
}

func TestRealAddressGoesTheSameWay(t *testing.T) {
	kept := askInternet
	defer func() { askInternet = kept; refused.forget() }()
	known := map[string][]string{
		"abc.r2.cloudflarestorage.com": {"203.0.113.50"}, "past.r2.cloudflarestorage.com": {"203.0.113.51"},
		"home.r2.cloudflarestorage.com": {"192.168.1.5"}, "local.r2.cloudflarestorage.com": {"127.0.0.1"},
		"learned.example": {"203.0.113.52"},
	}
	askInternet = func(_ context.Context, question *D.Msg) (*D.Msg, error) {
		name := strings.TrimSuffix(question.Question[0].Name, ".")
		if name == "silent.r2.cloudflarestorage.com" {
			return nil, errors.New("no answer")
		}
		return answerOf(question, known[name]...), nil
	}
	settings, _ := json.Marshal(map[string]any{"sites": []string{"past.r2.cloudflarestorage.com"}, "apps": []string{}})
	cfg, err := prepare(t.TempDir(), twoServers, string(settings))
	if err != nil {
		t.Fatal(err)
	}
	inside, past := &strangers{ProxyAdapter: cfg.Proxies["REJECT"].Adapter()}, &strangers{ProxyAdapter: cfg.Proxies["REJECT"].Adapter()}
	cfg.Proxies[groupTop], cfg.Proxies["DIRECT"] = adapter.NewProxy(inside), adapter.NewProxy(past)
	cfg.Rules = append([]C.Rule{besideRule{}}, cfg.Rules...)
	executor.ApplyConfig(cfg, true)
	t.Cleanup(func() { executor.Shutdown(); closeProxies(forgetProxies()) })
	besideDNS{}.stand()
	r := ran{t, inside}

	for name, want := range map[string]string{
		"abc.r2.cloudflarestorage.com": "203.0.113.50", "past.r2.cloudflarestorage.com": "203.0.113.51",
		"home.r2.cloudflarestorage.com": "198.18.", "local.r2.cloudflarestorage.com": "198.18.", "silent.r2.cloudflarestorage.com": "198.18.",
		"unknown.r2.cloudflarestorage.com": "198.18.", "www.example.org": "198.18.",
	} {
		if got := r.ask(name, D.TypeA); !strings.HasPrefix(got, want) {
			t.Error(name, got, "instead of", want)
		}
	}
	if got := r.ask("abc.r2.cloudflarestorage.com", D.TypeAAAA); got != "NOERROR" {
		t.Error("IPv6 would pass by the VPN:", got)
	}
	r.open("203.0.113.50")
	r.open("203.0.113.51")
	if !inside.heard("abc.r2.") || past.heard("abc.r2.") {
		t.Error("the usual site must stay in the VPN:", inside.asked, past.asked)
	}
	if !past.heard("past.r2.") || inside.heard("past.r2.") {
		t.Error("the chosen site must go direct by its name:", inside.asked, past.asked)
	}

	fake := r.ask("learned.example", D.TypeA)
	r.open(fake) // a program that connects
	time.Sleep(refusalAfter + 50*time.Millisecond)
	if got := r.ask("learned.example", D.TypeA); got != fake {
		t.Error("nobody has refused:", got)
	}
	time.Sleep(refusalAfter + 50*time.Millisecond)
	if got := r.ask("learned.example", D.TypeA); got != "203.0.113.52" {
		t.Error("asked again without a connection:", got)
	}
}
