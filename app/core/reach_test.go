package core

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
)

const reachText = `{"revision": "r1", "servers": [{"id": "s1"}, {"id": "s2"}, {"id": "s3", "blockedOn": ["mobile"]}]}`

func newReach(profile string) *reach {
	r := &reach{told: map[string][]string{}}
	r.runs(profile)
	return r
}

// at replaces the clock and gives what moves it.
func at(t *testing.T) func(time.Duration) {
	old, now := clock, time.Now().Round(0)
	clock = func() time.Time { return now }
	t.Cleanup(func() { clock = old })
	return func(d time.Duration) { now = now.Add(d) }
}

type reachWords struct {
	V    int
	Net  string
	Rev  string
	Seen map[string]map[string][3]int64
}

func said(t *testing.T, r *reach) (out reachWords) {
	t.Helper()
	text := r.words(reachText, nil)
	if text == "" {
		return out
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheHubHearsWhichServersAreSilent(t *testing.T) {
	later := at(t)
	r, here := newReach(reachText), networks.Load()
	if r.words(reachText, nil) != "" || r.news() {
		t.Error("there is something to say about nothing")
	}
	r.heard("s2/awg", here, 80*time.Millisecond, false)
	r.heard("own0/file", here, 80*time.Millisecond, false) // a file of the person
	r.quiet("s1/xray", here, false)
	if words := said(t, r); len(words.Seen) != 1 || words.Seen["s2"]["awg"] != [3]int64{80, 0, 0} {
		t.Error("one failure may be an accident:", words)
	}
	later(2 * time.Minute)
	r.quiet("s1/xray", here, false)
	if words := said(t, r); words.Seen["s1"]["xray"] != [3]int64{0, 120, 0} || words.Net != "other" || words.Rev != "r1" || words.V != 1 {
		t.Error("two are none:", words)
	}
	if r.news() {
		t.Error("it may be a restart of the server")
	}
	later(9 * time.Minute)
	r.quiet("s1/xray", here, false)
	later(time.Minute)
	if !r.news() || r.news() {
		t.Error("not once")
	}
	if words := said(t, r); words.Seen["s1"]["xray"] != [3]int64{0, 720, 60} {
		t.Error("since when and how long ago:", words)
	}
	r.wereTold()
	later(time.Hour)
	r.quiet("s1/xray", here, false)
	if r.news() {
		t.Error("the same is no news")
	}
	r.heard("s1/xray", here, 50*time.Millisecond, false)
	if r.news() {
		t.Error("too early")
	}
	later(time.Minute)
	if !r.news() {
		t.Error("the server is back")
	}
	said(t, r)
	r.wereTold()
	later(time.Hour)
	if r.news() {
		t.Error("said already")
	}
}

func TestWhatIsKnownBelongsToOneNetworkAndOneProfile(t *testing.T) {
	later := at(t)
	defer OnMobile(false)
	r, here := newReach(reachText), networks.Load()
	r.quiet("s1/xray", here, true)
	r.heard("s2/xray", here, time.Millisecond, false)
	OnMobile(true) // the core hears about the network a moment later
	if said(t, r).Net != "other" {
		t.Error("it was seen in another kind of network")
	}
	networks.Add(1)
	r.quiet("s2/xray", here, true) // an answer that was on its way
	if words := said(t, r); words.Seen != nil {
		t.Error("the network before:", words)
	}
	r.heard("s1/xray", here+1, 0, false)
	if words := said(t, r); words.Net != "mobile" || words.Seen["s1"]["xray"][0] != 1 {
		t.Error(words)
	}
	if other := r.words(`{"revision": "r2", "servers": [{"id": "s1"}]}`, nil); other != "" {
		t.Error("another hub hears about this one:", other)
	}
	listedIn.Store(networks.Load() + 1)
	defer listedIn.Store(0)
	if r.words(reachText, nil) != "" {
		t.Error("only permitted sites open, that is no sign against a server")
	}
	listedIn.Store(0)
	r.runs(strings.Replace(reachText, "r1", "r2", 1))
	if r.seen != nil {
		t.Error("the servers may have moved")
	}
	r.froze("s1/xray", here+1)
	r.heard("s1/xray", here+1, time.Millisecond, false)
	if !r.seen["s1/xray"].silent {
		t.Error("a short check of a frozen connection means nothing")
	}
	r.heard("s1/xray", here+1, 0, true)
	if r.seen["s1/xray"].silent {
		t.Error("it loads again")
	}
	r.quiet("s2/xray", here+1, false)
	later(time.Hour)
	r.quiet("s2/xray", here+1, false)
	if r.seen["s2/xray"].silent {
		t.Error("two failures in an hour prove nothing")
	}
}

func TestTheHeaderStaysSmall(t *testing.T) {
	list, r := []string{}, &reach{told: map[string][]string{}}
	for i := range 90 {
		list = append(list, fmt.Sprintf(`{"id": "server%02d"}`, i))
	}
	profile := `{"revision": "r1", "servers": [` + strings.Join(list, ",") + `]}`
	r.runs(profile)
	for i := range 90 {
		r.heard(fmt.Sprintf("server%02d/hysteria2", i), networks.Load(), time.Second, false)
	}
	r.quiet("server89/hysteria2", networks.Load(), true)
	words := r.words(profile, nil)
	if len(words) > reachHeader || !strings.Contains(words, "server89") {
		t.Error(len(words), words)
	}
}

func TestTheAutomaticChoiceTakesABlockedServerLast(t *testing.T) {
	defer func(old map[string][]string) { sights.blocked = old }(sights.blocked)
	defer OnMobile(false)
	sights.forget()
	defer sights.forget()
	choose := func(settings string) (string, []string) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		servers := []any{}
		for i := range 3 {
			servers = append(servers, server(i, ways(&wire{port: 1})))
		}
		profile, _ := json.Marshal(map[string]any{"servers": servers})
		cfg, err := prepare(t.TempDir(), string(profile), settings)
		if err != nil {
			t.Fatal(err)
		}
		defer closeProxies(cfg.Proxies)
		leaveBlocked(cfg.Proxies)
		return inUse(cfg.Proxies), ranking(cfg.Proxies, inUse(cfg.Proxies))
	}
	sights.blocked = map[string][]string{"s1": {"mobile"}}
	if now, _ := choose(`{}`); now != "s1/p" {
		t.Error("it is blocked on mobile internet only:", now)
	}
	OnMobile(true)
	if now, order := choose(`{}`); now != "s2/p" || !slices.Equal(order, []string{"s2/p", "s3/p", "s1/p"}) {
		t.Error(now, order)
	}
	if now, _ := choose(`{"server": "s1"}`); now != "s1/p" {
		t.Error("the choice of the person:", now)
	}
	sights.heard("s1/p", networks.Load(), time.Millisecond, false)
	if now, _ := choose(`{}`); now != "s1/p" {
		t.Error("it answers this very phone:", now)
	}
	sights.blocked = map[string][]string{"s1": {"mobile"}, "s2": {"mobile"}, "s3": {"mobile"}}
	sights.forget()
	if now, order := choose(`{}`); now != "s1/p" || len(order) != 3 {
		t.Error("none is lost:", now, order)
	}
}

func TestSilenceCountsOnlyWhileTheNetworkWorks(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, probeSize)) }))
	defer site.Close()
	oldURL, oldURLs := checkURL, probeURLs
	checkURL, probeURLs = site.URL, []string{site.URL}
	defer func() { checkURL, probeURLs = oldURL, oldURLs }()
	useSites(t, "http://")
	here := site.Listener.Addr().String()
	profile := `{"revision": "r1", "servers": [{"id": "s1"}, {"id": "s2"}, {"id": "s3"}]}`
	silentOnes := func(p *person) (names []string) {
		p.sees.mu.Lock()
		defer p.sees.mu.Unlock()
		for name, s := range p.sees.seen {
			if s.silent {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		return names
	}
	start := func(t *testing.T, servers int, net *country) *person {
		t.Helper()
		p, list := &person{home: []*country{net}, sees: newReach(profile)}, []any{}
		for i := range servers {
			w := &wire{to: fmt.Sprintf("127.0.0.1:%d", shadowsocks(t, 0))}
			w.open(t)
			t.Cleanup(func() { w.set(t, refuses) })
			p.wires, list = append(p.wires, w), append(list, server(i, ways(w)))
		}
		p.start(t, list, checkEvery)
		if err := p.visit(); err != nil {
			t.Fatal(err)
		}
		return p
	}

	t.Run("one is silent, another answers", func(t *testing.T) {
		p := start(t, 2, &country{})
		p.wires[0].set(t, silent)
		p.visits(10 * time.Second)
		if got := silentOnes(p); !slices.Equal(got, []string{"s1/p"}) {
			t.Error(got, Journal())
		}
	})
	t.Run("no internet", func(t *testing.T) {
		p := start(t, 2, &country{})
		for _, w := range p.wires {
			w.set(t, refuses)
		}
		p.visits(10 * time.Second)
		if got := silentOnes(p); len(got) > 0 {
			t.Error(got)
		}
	})
	t.Run("the only server is silent, a site answers", func(t *testing.T) {
		p := start(t, 1, &country{open: map[string]string{"far1.test": here}})
		p.wires[0].set(t, refuses)
		p.visits(2 * time.Second)
		doubt := func() bool {
			p.sees.mu.Lock()
			defer p.sees.mu.Unlock()
			return !p.sees.seen["s1/p"].doubt.IsZero()
		}
		for started := time.Now(); !doubt() && time.Since(started) < 15*time.Second; time.Sleep(50 * time.Millisecond) {
		}
		if !doubt() || len(silentOnes(p)) > 0 { // the second question is a minute later
			t.Error("the first failure is not remembered, or is enough")
		}
	})
}

func TestTheHubIsAskedThroughAnotherServer(t *testing.T) {
	was := atHome
	atHome = func(string) bool { return false }
	t.Cleanup(func() { atHome = was })
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.Header.Get("Authorization")) }))
	defer site.Close()
	dead := &wire{to: "127.0.0.1:1"}
	dead.open(t)
	dead.set(t, refuses)
	alive := &wire{to: fmt.Sprintf("127.0.0.1:%d", shadowsocks(t, 0))}
	alive.open(t)
	defer alive.set(t, refuses)
	servers := []any{server(0, ways(dead)), server(1, ways(alive))}
	profile, _ := json.Marshal(map[string]any{"revision": "r1", "servers": servers})

	ask := func(settings string) string {
		t.Helper()
		home := t.TempDir()
		mu.Lock()
		cfg, err := prepare(home, string(profile), settings)
		if err != nil {
			mu.Unlock()
			t.Fatal(err)
		}
		runs(home, string(profile), settings)
		old := tunnel.Proxies()
		tunnel.UpdateProxies(cfg.Proxies, nil)
		running = true
		mu.Unlock()
		defer func() {
			mu.Lock()
			running = false
			tunnel.UpdateProxies(old, nil)
			mu.Unlock()
			closeProxies(cfg.Proxies)
		}()
		answer, err := Fetch(site.URL, `{"Authorization": "Bearer secret"}`)
		if err != nil {
			return err.Error()
		}
		return answer.Body
	}
	if got := ask(`{"server": "s1"}`); got != "Bearer secret" {
		t.Error("the chosen server is dead, and the hub is lost:", got)
	}
	alive.set(t, refuses)
	if got := ask(`{"server": "s1"}`); got == "Bearer secret" {
		t.Error("nobody could answer")
	}
	sights.forget()
}
