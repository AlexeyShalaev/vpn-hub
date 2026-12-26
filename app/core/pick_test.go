package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/tunnelserver"
)

// quickly makes the pauses of the search short and forgets what other tests have found. The filter that counts greetings
// becomes as much faster.
func quickly(t *testing.T, n *operator) {
	t.Helper()
	if testing.Short() {
		t.Skip("takes its time, and is the same on every system")
	}
	pause, freeze, out, rests, timeout, check := tryPause, freezePause, outage, variantRests, probeTimeout, checkTimeout
	tryPause, freezePause, outage, probeTimeout, checkTimeout = time.Second, 4*time.Second, 5*time.Second, 2*time.Second, 1500*time.Millisecond
	n.filters, n.holds = true, 3700*time.Millisecond
	forgetPicks()
	NetworkIs(t.Name())
	t.Cleanup(func() {
		tryPause, freezePause, outage, variantRests, probeTimeout, checkTimeout = pause, freeze, out, rests, timeout, check
		forgetPicks()
		NetworkIs("")
	})
}

func forgetPicks() {
	picks.mu.Lock()
	defer picks.mu.Unlock()
	picks.file = ""
	clear(picks.places)
	clear(picks.tried)
	clear(picks.turns)
	picks.answered.Store(0)
	picks.looking.Store(false)
	picks.stopped.Store(false)
	networks.Add(1)
}

// openCountry is a network where ordinary sites answer.
func openCountry(t *testing.T) *country {
	t.Helper()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(site.Close)
	useSites(t, "http://")
	open := map[string]string{}
	for _, name := range []string{"home1.test", "home2.test", "home3.test", "far1.test", "far2.test", "far3.test", "plain.test"} {
		open[name] = site.Listener.Addr().String()
	}
	return &country{open: open}
}

func anyOf(looks string) func(string) bool { return func(look string) bool { return in(looks, look) } }

func (n *operator) change(change func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	change()
}

// programs of a person want something all the time.
func (h *home) programs(t *testing.T, site string, many int) {
	for range many {
		go func() {
			for t.Context().Err() == nil {
				_, _ = h.get(site, 15*time.Second)
				time.Sleep(200 * time.Millisecond)
			}
		}()
	}
}

func eventually(t *testing.T, what string, limit time.Duration, done func() bool) time.Duration {
	t.Helper()
	started := time.Now()
	for !done() {
		if time.Since(started) > limit {
			t.Fatalf("%s, not in %v\n%s", what, limit, Journal())
		}
		time.Sleep(20 * time.Millisecond)
	}
	return time.Since(started)
}

func (h *home) wears() string { first := firstOf(h.proxies); return wears(first[inUse(first)]) }

// tries fails when the search itself was in a hurry. It counts the greetings of other looks than the usual one, until the
// first one of the look that is found.
func (n *operator) tries(t *testing.T, usual, found string, from time.Time, pause time.Duration) (many int) {
	t.Helper()
	n.mu.Lock()
	defer n.mu.Unlock()
	last := map[string]time.Time{}
	for _, one := range n.hellos {
		if one.look == usual || one.at.Before(from) {
			continue
		}
		many++
		if before := last[one.server]; !before.IsZero() && one.at.Sub(before) < pause {
			t.Errorf("%s: two tries within %v", one.server, one.at.Sub(before))
		}
		last[one.server] = one.at
		if one.look == found {
			break
		}
	}
	return many
}

// calm fails when the filter has counted too much.
func (n *operator) calm(t *testing.T, from time.Time) count {
	t.Helper()
	c := n.since(from)
	if t.Log(c); c.frozen > 0 || c.inBurst > burstSize {
		t.Error("the filter has noticed")
	}
	return c
}

func TestAnotherLookIsFound(t *testing.T) {
	for _, protos := range [][]string{{"xray"}, {"xray", "xray_xhttp"}} {
		t.Run(strings.Join(protos, " "), func(t *testing.T) {
			site := benchSite(t)
			n := &operator{delay: 10 * time.Millisecond, drops: anyOf("firefox safari")}
			h := newHome(t, n, 2, protos...)
			h.person.home = []*country{openCountry(t)}
			quickly(t, n)
			if slices.Contains(protos, "xray") {
				n.filters = false // 10 programs of Vision are loud by themselves, see below
			}
			dir := t.TempDir()
			picks.runs(dir, `{}`)
			started := time.Now()
			h.start(t, h.list, checkEvery)
			h.programs(t, site, 10)
			eventually(t, "the search does not begin", 20*time.Second, Picking)
			begin := time.Now()
			took := eventually(t, "nothing is found", 40*time.Second, func() bool { return h.wears() == "chrome" })
			t.Logf("begins after %.1f s, finds after %.1f s more", begin.Sub(started).Seconds(), took.Seconds())
			if c := n.since(begin); len(protos) > 1 && c.inBurst > burstSize { // programs over Vision are loud by themselves
				t.Error("too loud: ", c)
			}
			t.Log(n.since(begin), ", tries: ", n.tries(t, "firefox", "chrome", begin, tryPause))
			eventually(t, "it is still looking", 3*time.Second, func() bool { return !Picking() })
			if size, err := h.get(site, 10*time.Second); err != nil || size != probeSize {
				t.Error(size, err)
			}
			text, _ := os.ReadFile(filepath.Join(dir, pickedFile))
			if !strings.Contains(string(text), `"variant":"chrome"`) || strings.Contains(string(text), t.Name()) {
				t.Errorf("the memory: %s", text)
			}
		})
	}
}

// The hub has heard from another device of the family what works in such a network.
func TestWhatHasHelpedOthersIsTriedFirst(t *testing.T) {
	site := benchSite(t)
	n := &operator{delay: 5 * time.Millisecond, drops: anyOf("firefox safari")}
	h := newHome(t, n, 1, "xray", "xray_xhttp")
	h.person.home = []*country{openCountry(t)}
	quickly(t, n)
	defer sights.runs(`{}`)
	const profile = `{"revision": "r1", "servers": [
		{"id": "s1"},
		{"id": "s2", "helped": {"other": [{"proto": "xray_xhttp", "variant": "chrome", "devices": 1}], "mobile": [{"proto": "xray", "variant": "safari", "devices": 5}]}}
	]}`
	sights.runs(profile)
	h.start(t, h.list, checkEvery)
	h.programs(t, site, 1)
	eventually(t, "the search does not begin", 20*time.Second, Picking)
	begin := time.Now()
	eventually(t, "nothing is found", 20*time.Second, func() bool { return h.wears() == "chrome" })
	if many := n.tries(t, "firefox", "chrome", begin, tryPause); many != 1 {
		t.Errorf("%d tries\n%s", many, Journal())
	}
	if words := sights.words(profile, firstOf(h.proxies)); !strings.Contains(words, `"with":{"s1/xray_xhttp":"chrome"}`) {
		t.Error("the hub does not hear about it: ", words)
	}
	n.change(func() { n.drops = nil })
	variedOf(firstOf(h.proxies)["s1/xray_xhttp"]).usual()
	if words := sights.words(profile, firstOf(h.proxies)); strings.Contains(words, "with") || !strings.Contains(words, "s1") {
		t.Error("the usual settings: ", words)
	}
}

func TestWhatWorkedIsKeptForItsNetwork(t *testing.T) {
	site := benchSite(t)
	n := &operator{delay: 5 * time.Millisecond, drops: anyOf("firefox")}
	h := newHome(t, n, 1, "xray", "xray_xhttp")
	h.person.home = []*country{openCountry(t)}
	quickly(t, n)
	h.start(t, h.list, checkEvery)
	h.programs(t, site, 1)
	eventually(t, "nothing is found", 40*time.Second, func() bool { return h.wears() == "safari" })

	move := func(place string, drops string) {
		n.change(func() { n.drops = anyOf(drops) })
		NetworkIs(place)
		networks.Add(1)
		h.call()
	}
	move("a place without a filter", "")
	eventually(t, "the usual settings are not back", 10*time.Second, func() bool { _, _, health := state(h.proxies); return h.wears() == "" && health == "ok" })
	if picks.places[placeNow()].Name != "" {
		t.Error("something is written down for a network where everything works")
	}

	from := time.Now()
	move(t.Name(), "firefox")
	eventually(t, "it is not put on again", 3*time.Second, func() bool { return h.wears() == "safari" })
	if _, err := h.get(site, 5*time.Second); err != nil {
		t.Error(err)
	}
	if Picking() {
		t.Error("it looks once more")
	}
	t.Log(n.since(from))

	h.stopAndStart(t) // the same after a new start
	if h.wears() != "safari" {
		eventually(t, "a new start has forgotten it", 3*time.Second, func() bool { return h.wears() == "safari" })
	}

	old := clock
	defer func() { clock = old }()
	clock = func() time.Time { return old().Add(8 * 24 * time.Hour) }
	if last, fresh := picks.find(placeNow()); fresh || last.Variant != "safari" {
		t.Errorf("after a week: %+v, %v", last, fresh)
	}
	clock = old
	picks.fails(h.hunt.place, "s1/"+"xray_xhttp", "safari")
	if last, _ := picks.find(placeNow()); last.Failures != 1 {
		t.Errorf("one failure: %+v", last)
	}
	picks.fails(h.hunt.place, "s1/"+"xray_xhttp", "safari")
	if last, _ := picks.find(placeNow()); last.Name != "" {
		t.Errorf("two failures: %+v", last)
	}
}

func (h *home) stopAndStart(t *testing.T) {
	next := &home{op: h.op, list: h.list}
	next.person.home = h.person.home
	next.start(t, h.list, checkEvery)
	h.keeper = next.keeper
}

func TestTheUsualSettingsComeFirst(t *testing.T) {
	site := benchSite(t)
	n := &operator{delay: 5 * time.Millisecond, drops: anyOf("firefox safari chrome")}
	h := newHome(t, n, 2, "xray_xhttp")
	h.person.home = []*country{openCountry(t)}
	quickly(t, n)
	h.start(t, h.list, 2*time.Second)
	h.programs(t, site, 1)
	eventually(t, "the search does not begin", 20*time.Second, Picking)
	n.change(func() { n.drops = anyOf("firefox") })
	eventually(t, "nothing is found", 40*time.Second, func() bool { return h.wears() != "" })
	n.change(func() { n.drops = nil }) // the filter has gone, and the other server works as it is
	eventually(t, "it stays with other settings", 30*time.Second, func() bool { return h.wears() == "" })
	eventually(t, "it is still written down", 5*time.Second, func() bool { last, _ := picks.find(h.hunt.place); return last.Name == "" })
}

func TestAServerThatIsBackNeedsNothing(t *testing.T) {
	site := benchSite(t)
	n := &operator{delay: 5 * time.Millisecond}
	h := newHome(t, n, 1, "xray_xhttp")
	h.person.home = []*country{openCountry(t)}
	quickly(t, n)
	h.start(t, h.list, checkEvery)
	h.programs(t, site, 1)
	eventually(t, "nothing works", 10*time.Second, func() bool { _, _, health := state(h.proxies); return health == "ok" })

	n.change(func() { n.drops = anyOf("firefox safari chrome") }) // a restart of the server
	h.cut[0].Store("all", true)
	started := time.Now()
	eventually(t, "the search does not begin", 40*time.Second, Picking)
	if took := time.Since(started); took < outage {
		t.Error("it did not wait for the server: ", took)
	}
	h.cut[0].Delete("all")
	n.change(func() { n.drops = nil })
	eventually(t, "it is not back", 30*time.Second, func() bool { _, _, health := state(h.proxies); return health == "ok" })
	time.Sleep(200 * time.Millisecond)
	if last, _ := picks.find(h.hunt.place); h.wears() != "" || last.Name != "" {
		t.Errorf("wears %q, remembers %+v\n%s", h.wears(), last, Journal())
	}
}

// The server may die in the first seconds, before the keeper looks again.
func TestTheFirstAnswerCounts(t *testing.T) {
	benchSite(t)
	n := &operator{delay: 5 * time.Millisecond}
	h := newHome(t, n, 1, "xray_xhttp")
	h.person.home = []*country{openCountry(t)}
	quickly(t, n)
	h.start(t, h.list, checkEvery)
	eventually(t, "nothing works", 10*time.Second, func() bool { _, _, health := state(h.proxies); return health == "ok" })
	eventually(t, "the answer is not noticed", time.Second, func() bool { return picks.answered.Load() == networks.Load()+1 })
}

func TestDataThatStopsIsNoSuccess(t *testing.T) {
	site := benchSite(t)
	n := &operator{delay: 5 * time.Millisecond, stops: anyOf("firefox safari")}
	h := newHome(t, n, 2, "xray", "xray_xhttp")
	h.person.home = []*country{openCountry(t)}
	quickly(t, n)
	n.filters = false // programs over Vision
	h.start(t, h.list, checkEvery)
	h.programs(t, checkURL, 2)                     // small things go on
	time.AfterFunc(2500*time.Millisecond, func() { // between the two loads that tell it, a filter holds the servers for another reason
		n.change(func() { n.frozen["s1"], n.frozen["s2"] = time.Now().Add(3*time.Second), time.Now().Add(3*time.Second) })
	})
	eventually(t, "the search does not begin", 60*time.Second, Picking)
	begin := time.Now()
	if _, err := h.get(checkURL, 3*time.Second); err != nil {
		t.Error("what still works is closed: ", err)
	}
	took := eventually(t, "nothing is found", 90*time.Second, func() bool { return h.wears() == "chrome" })
	t.Logf("found after %.1f s, tries: %d", took.Seconds(), n.tries(t, "firefox", "chrome", begin, freezePause))
	if size, err := h.get(site, 10*time.Second); err != nil || size != probeSize {
		t.Error(size, err)
	}
}

func TestTheSearchEndsAndRests(t *testing.T) {
	site := benchSite(t)
	n := &operator{delay: 5 * time.Millisecond, drops: anyOf("firefox safari chrome")} // the address is closed
	h := newHome(t, n, 1, "xray", "xray_xhttp")
	h.person.home = []*country{openCountry(t)}
	quickly(t, n)
	h.start(t, h.list, checkEvery)
	h.programs(t, site, 1)
	eventually(t, "the search does not begin", 20*time.Second, Picking)
	begin := time.Now()
	took := eventually(t, "it never ends", 60*time.Second, func() bool { return !Picking() })
	c := n.calm(t, begin)
	tried := len(picks.tried[h.hunt.place])
	t.Logf("%d variants in %.1f s, %d greetings", tried, took.Seconds(), c.all)
	if tried != 4 { // safari and chrome, for both protocols
		t.Error("tried: ", picks.tried[h.hunt.place])
	}
	time.Sleep(3 * time.Second)
	if Picking() {
		t.Error("it does not rest")
	}
	for _, one := range picks.tried[h.hunt.place] {
		if left := time.Until(one.until); left < 50*time.Minute {
			t.Error("the rest is too short: ", left)
		}
	}
}

func TestNoSearchWithoutTheInternetOrOnAListOfSites(t *testing.T) {
	site := benchSite(t)
	for name, open := range map[string][]string{"no internet": {}, "only permitted sites": {"home1.test", "home2.test", "home3.test"}} {
		t.Run(name, func(t *testing.T) {
			defer listedIn.Store(0)
			n := &operator{drops: anyOf("firefox safari chrome")}
			h := newHome(t, n, 1, "xray_xhttp")
			c := openCountry(t)
			some := map[string]string{}
			for _, one := range open {
				some[one] = c.open[one]
			}
			c.let(some)
			h.person.home = []*country{c}
			quickly(t, n)
			h.start(t, h.list, checkEvery)
			h.programs(t, site, 1)
			for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				if Picking() {
					t.Fatal("it looks\n", Journal())
				}
			}
			n.mu.Lock()
			defer n.mu.Unlock()
			for _, hello := range n.hellos {
				if hello.look != "firefox" {
					t.Error("tried as ", hello.look)
				}
			}
		})
	}
}

func TestExtraPacketsOfAmneziaAreFound(t *testing.T) {
	site := abroadSite(t)
	for name, one := range map[string]struct {
		drops func([]byte) bool
		want  string
	}{
		"a greeting comes first": {func(first []byte) bool { return len(first) == 148+86 }, "quic"},
		"only noise passes":      {func(first []byte) bool { return first[0] == 0xc3 && len(first) == 1200 || len(first) == 148+86 }, "noise"},
	} {
		t.Run(name, func(t *testing.T) {
			n := &operator{delay: 5 * time.Millisecond, dropsFlow: one.drops}
			c := newCity(t, n, "s1")
			options := c.ways["awg"]["amnezia-wg-option"].(map[string]any)
			options["jc"] = 0
			h := &home{op: n}
			h.person.home = []*country{openCountry(t)}
			quickly(t, n)
			probeTimeout = 6 * time.Second // a greeting is repeated after five seconds
			h.start(t, []any{c.with("awg")}, checkEvery)
			h.programs(t, site, 2)
			eventually(t, "the search does not begin", 40*time.Second, Picking)
			took := eventually(t, "nothing is found", 60*time.Second, func() bool { return !Picking() && h.wears() == one.want })
			t.Logf("found after %.1f s", took.Seconds())
			if size, err := h.get(site, 10*time.Second); err != nil || size != probeSize {
				t.Error(size, err)
			}
		})
	}
}

// An AmneziaWG server throws away what it does not know: it has no word of the extra packets in its own settings here.
func TestAmneziaServersDoNotCompareTheExtraPackets(t *testing.T) {
	abroadSite(t)
	talk := func(conn net.Conn, target string) { exit{}.HandleTCPConn(conn, metadata(target)) }
	for name, open := range map[string]func(*testing.T, func(net.Conn, string), func(string, string, []byte, func([]byte, net.Addr))) map[string]any{
		"new": tunnelserver.Open, "old": tunnelserver.OpenOld,
	} {
		core := open(t, talk, func(string, string, []byte, func([]byte, net.Addr)) {})
		core["amnezia-wg-option"].(map[string]any)["i1"] = "<r 60>"
		profile, _ := json.Marshal(map[string]any{"servers": []any{map[string]any{"id": "s1", "connections": []any{map[string]any{"proto": "awg", "state": "ready", "core": core}}}}})
		cfg, err := prepare(t.TempDir(), string(profile), `{}`)
		if err != nil {
			t.Fatal(err)
		}
		defer closeProxies(cfg.Proxies)
		way := variedOf(cfg.Proxies["s1/awg"])
		for _, one := range way.variants {
			next, err := way.build(one.Set)
			if err != nil {
				t.Fatal(name, one.ID, err)
			}
			way.wear(next, one.ID)
			ctx, cancel := context.WithTimeout(context.Background(), probeTimeout) // a lost greeting is repeated after 5 s
			if ms, err := load(ctx, way.DialContext); err != nil {
				t.Errorf("%s server, %s: %v", name, one.ID, err)
			} else {
				t.Logf("%s server, %s: %d ms", name, one.ID, ms)
			}
			cancel()
		}
	}
}

func TestTheFirstServerOfTwoIsPicked(t *testing.T) {
	site := abroadSite(t)
	n := &operator{delay: 5 * time.Millisecond, drops: anyOf("firefox"), unseen: "s2"}
	first, last := newCity(t, n, "s1"), newCity(t, n, "s2")
	h := &home{op: n}
	h.choices = `{"server": "s2", "through": "s1"}`
	h.person.home = []*country{openCountry(t)}
	quickly(t, n)
	h.start(t, []any{first.with("xray_xhttp"), last.with("outline")}, checkEvery)
	h.programs(t, site, 2)
	eventually(t, "nothing is found", 60*time.Second, func() bool { return h.wears() == "safari" })
	if size, err := h.get(site, 10*time.Second); err != nil || size != probeSize {
		t.Error(size, err, "\n", Journal())
	}
}

func TestANetworkIsKnownAgain(t *testing.T) {
	defer NetworkIs("")
	NetworkIs("one")
	one := placeNow()
	if len(one) != 16 || one != placeNow() {
		t.Error("a network is not the same: ", one, placeNow())
	}
	if NetworkIs("two"); placeNow() == one {
		t.Error("two networks are the same")
	}
	defer OnMobile(false)
	NetworkIs("one")
	if OnMobile(true); placeNow() == one {
		t.Error("mobile internet is the same as Wi-Fi")
	}
}

// What the person has said is stronger.
func TestVariantsOfAConnection(t *testing.T) {
	const xray = `{"type": "vless", "server": "192.0.2.1", "port": 2, "tls": true, "client-fingerprint": %q, "uuid": "b831381d-6324-4d53-ad4f-8cda48b30811",
		"reality-opts": {"public-key": "6O5PJyCRzxH2AW2YJfVUDdJfTYYVcGbYQRIKNkjW00c", "short-id": "10f897e2", "support-x25519mlkem768": true}}`
	const awg = `{"type": "wireguard", "server": "192.0.2.1", "port": 1, "ip": "10.8.0.2", "mtu": 1280, "private-key": "6O5PJyCRzxH2AW2YJfVUDdJfTYYVcGbYQRIKNkjW00c=",
		"public-key": "6O5PJyCRzxH2AW2YJfVUDdJfTYYVcGbYQRIKNkjW00c=", "amnezia-wg-option": {"jc": 4, "jmin": 10, "jmax": 50, "s1": 20, "i1": "<r 60>"}}`
	for name, one := range map[string]struct{ core, settings, want string }{
		"the usual look":       {fmt.Sprintf(xray, "firefox"), `{}`, "safari chrome"},
		"an older hub":         {fmt.Sprintf(xray, "chrome"), `{}`, "firefox safari"},
		"the person's look":    {fmt.Sprintf(xray, "firefox"), `{"browser": "chrome"}`, ""},
		"a look of the past":   {fmt.Sprintf(xray, "firefox"), `{"browser": "edge"}`, "safari chrome"},
		"the switch is off":    {fmt.Sprintf(xray, "firefox"), `{"pick": false}`, ""},
		"the switch is on":     {fmt.Sprintf(xray, "firefox"), `{"pick": true, "mtu": 1200}`, "safari chrome"},
		"AmneziaWG":            {awg, `{}`, "small quic noise plain"},
		"the person's packets": {awg, `{"mtu": 1200}`, "quic noise plain"},
		"Outline":              {`{"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "aes-256-gcm", "password": "x"}`, `{}`, ""},
	} {
		profile := `{"servers": [{"id": "s1", "connections": [{"proto": "p", "state": "ready", "core": ` + one.core + `}]}]}`
		cfg, err := prepare(t.TempDir(), profile, one.settings)
		if err != nil {
			t.Fatal(name, err)
		}
		ids := []string{}
		if way := variedOf(cfg.Proxies["s1/p"]); way != nil {
			for _, v := range way.variants {
				ids = append(ids, v.ID)
				if next, err := way.build(v.Set); err != nil {
					t.Error(name, v.ID, err)
				} else {
					way.wear(next, v.ID)
				}
			}
		}
		if got := strings.Join(ids, " "); got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
		closeProxies(cfg.Proxies)
	}
	// a protocol that is off is not even in the list of what may be tried
	connection := func(proto string) map[string]any {
		var core map[string]any
		_ = json.Unmarshal(fmt.Appendf(nil, xray, "firefox"), &core)
		return map[string]any{"proto": proto, "state": "ready", "core": core}
	}
	profile, _ := json.Marshal(map[string]any{"servers": []any{map[string]any{"id": "s1", "connections": []any{connection("xray"), connection("xray_xhttp")}}}})
	cfg, err := prepare(t.TempDir(), string(profile), `{"protocolSkipped": {"s1": ["xray"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	defer closeProxies(cfg.Proxies)
	h := &hunt{k: newKeeper(cfg.Proxies)}
	forgetPicks()
	for range 2 {
		one, _, left := h.next(false)
		if !left || one.name != "s1/xray_xhttp" {
			t.Fatalf("%v %+v", left, one)
		}
		picks.failed(h.place, one.name, one.ID)
	}
	if one, _, left := h.next(false); left {
		t.Error("also tried: ", one.name, one.ID)
	}
	forgetPicks()
}

func TestTheOrderOfTheTries(t *testing.T) {
	connection := func(proto, address string) map[string]any {
		return map[string]any{"proto": proto, "state": "ready", "core": map[string]any{
			"type": "vless", "server": address, "port": 2, "tls": true, "client-fingerprint": "firefox", "uuid": "b831381d-6324-4d53-ad4f-8cda48b30811",
			"reality-opts": map[string]any{"public-key": "6O5PJyCRzxH2AW2YJfVUDdJfTYYVcGbYQRIKNkjW00c", "short-id": "10f897e2", "support-x25519mlkem768": true},
		}}
	}
	helped := map[string]any{"mobile": []any{
		map[string]any{"proto": "xray", "variant": "nobody knows it", "devices": 9},
		map[string]any{"proto": "xray", "variant": "chrome", "devices": 2},
	}}
	profile, _ := json.Marshal(map[string]any{"revision": "r1", "servers": []any{
		map[string]any{"id": "s1", "connections": []any{connection("xray", "192.0.2.1")}},
		map[string]any{"id": "s2", "connections": []any{connection("xray", "192.0.2.2")}, "helped": helped},
		map[string]any{"id": "s3", "connections": []any{connection("xray", "192.0.2.3")}},
	}})
	cfg, err := prepare(t.TempDir(), string(profile), `{}`)
	if err != nil {
		t.Fatal(err)
	}
	defer closeProxies(cfg.Proxies)
	defer forgetPicks()
	defer OnMobile(false)
	defer sights.runs(`{}`)
	sights.runs(string(profile))
	for _, one := range []struct {
		mobile bool
		want   string
	}{
		{false, "s1/xray safari, s1/xray chrome, s2/xray safari, s2/xray chrome, s3/xray safari, s3/xray chrome"},
		{true, "s2/xray chrome, s1/xray safari, s2/xray safari, s1/xray chrome, s3/xray safari, s3/xray chrome"},
	} {
		forgetPicks()
		OnMobile(one.mobile)
		h, tried := &hunt{k: newKeeper(cfg.Proxies)}, []string{}
		for next, _, left := h.next(false); left; next, _, left = h.next(false) {
			tried = append(tried, next.name+" "+next.ID)
			picks.failed(h.place, next.name, next.ID)
		}
		if got := strings.Join(tried, ", "); got != one.want {
			t.Errorf("mobile %v:\n%s, want\n%s", one.mobile, got, one.want)
		}
	}
}
