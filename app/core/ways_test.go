package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel"
)

func rulesOf(t *testing.T, settings string) (rules []string, config map[string]any) {
	t.Helper()
	text, err := Build(twoServers, settings)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal([]byte(text), &config)
	for _, rule := range config["rules"].([]any) {
		rules = append(rules, rule.(string))
	}
	return rules, config
}

func TestWhereOwnWaysStand(t *testing.T) {
	own := ownOf(t, openCluster(t, "").file, "own-abcd")
	whole := own
	whole.ID, whole.Networks = "own-whole", []string{everything}
	off := whole
	off.ID, off.On = "own-offf", false
	settings := map[string]any{
		"own": []Own{own, whole, off}, "sites": []string{"wiki.example"}, "lists": []string{"banks"}, "noAds": true, "apps": []string{"other.exe"},
		"ways": []Way{
			{Sites: []string{"https://wiki.example/page", "203.0.113.0/24"}, Server: "own-whole"}, {Sites: []string{"part.wiki.example"}, Server: "s1"},
			{Set: "telegram", Server: "s1", Proto: "xray"}, {App: "browser.exe", Server: "s2"}, {Sites: []string{"gone.example"}, Server: "s9"},
			{Sites: []string{"shut.example"}, Server: "own-offf"}, {Sites: []string{"lost.example"}, Server: "own-gone"}, {Sites: []string{"nowhere.example"}},
		},
	}
	rules, config := rulesOf(t, asText(settings))
	last := -1
	for _, rule := range []string{
		"IP-CIDR,10.66.0.0/24,own-abcd,no-resolve", "RULE-SET,fraud,REJECT", "DOMAIN-SUFFIX,part.wiki.example,way:0", "DOMAIN-SUFFIX,part.wiki.example,REJECT",
		"IP-CIDR,203.0.113.0/24,own-whole,no-resolve", "DOMAIN-SUFFIX,wiki.example,own-whole",
		"AND,((RULE-SET,set-telegram),(RULE-SET,ads)),REJECT", "RULE-SET,set-telegram,way:1,no-resolve", "PROCESS-NAME,browser.exe,way:2",
		"PROCESS-NAME,browser.exe,REJECT", "PROCESS-NAME,other.exe,DIRECT", "DOMAIN-SUFFIX,wiki.example,DIRECT", "RULE-SET,ads,REJECT", "RULE-SET,banks,DIRECT",
	} {
		at := slices.Index(rules, rule)
		if at <= last {
			t.Errorf("%s stands at %d after %d", rule, at, last)
		}
		last = at
	}
	if strings.Contains(strings.Join(rules, " "), "nowhere") {
		t.Error("a way to nowhere")
	}
	if got := config["ways"]; !reflect.DeepEqual(got, []any{"s1", "s1/xray", "s2"}) {
		t.Error(got)
	}
	special := config["sub-rules"].(map[string]any)
	if door := asText(special[doorRules]); !strings.Contains(door, "DOMAIN-SUFFIX,wiki.example,own-whole") || strings.Contains(door, "PROCESS") {
		t.Error("the proxy of a computer:", door)
	}
	for _, rule := range []string{"IP-CIDR,203.0.113.0/24,REJECT,no-resolve", "DOMAIN-SUFFIX,wiki.example,REJECT", "DOMAIN-SUFFIX,part.wiki.example,way:0", "RULE-SET,banks,DIRECT"} {
		if !slices.Contains(special[guestRules].([]any), any(rule)) {
			t.Error("devices at home without the app lack", rule)
		}
	}
	if guests := asText(special[guestRules]); strings.Contains(guests, "own-") || strings.Contains(guests, "PROCESS") {
		t.Error("devices at home without the app:", guests)
	}
	if way := wayOf(t, asText(settings)); way("wiki.example")+" "+way("t.me")+" "+way("149.154.167.51")+" "+way("example.com")+" "+way("10.66.0.5") != "own-whole way:1 way:1 VPN own-abcd" {
		t.Error("the core leads elsewhere:", way("wiki.example"), way("t.me"), way("149.154.167.51"), way("example.com"), way("10.66.0.5"))
	}
	if way := wayOf(t, asText(settings)); way("gone.example")+" "+way("shut.example")+" "+way("lost.example") != "VPN REJECT REJECT" {
		t.Error("where there is no server:", way("gone.example"), way("shut.example"), way("lost.example"))
	}
	var set Settings
	_ = json.Unmarshal([]byte(asText(settings)), &set)
	for site, want := range map[string]string{
		"wiki.example": "own-whole", "a.part.wiki.example": "s1", "203.0.113.9/32": "own-whole", "web.t.me": "s1/xray", "149.154.167.51/32": "s1/xray",
		"149.0.0.0/8": "", "example.com": "", "gone.example": "s9",
	} {
		if got := ledTo(site, set.Ways); got != want {
			t.Errorf("%s: %q", site, got)
		}
	}
}

func TestReadySets(t *testing.T) {
	for id, sites := range map[string][]string{
		"youtube": {"youtube.com", "googlevideo.com", "ytimg.com"}, "telegram": {"t.me", "telegram.org", "149.154.160.0/20"}, "ai": {"chatgpt.com", "claude.ai", "gemini.google.com"},
	} {
		rules := readySet(id)
		for _, site := range sites {
			if !slices.ContainsFunc(rules, func(rule string) bool { return strings.Contains(rule, ","+site) }) {
				t.Error(id, "is without", site)
			}
		}
		if len(rules) > 40 {
			t.Error(id, "is long:", len(rules))
		}
		for _, rule := range rules {
			site := strings.Split(rule, ",")[1]
			if clean, err := NormalizeSite(site); err != nil || clean != site {
				t.Error(id, site, err)
			}
			for _, wide := range []string{"google.com", "googleapis.com", "microsoft.com", "x.com"} {
				if site == wide {
					t.Error(id, "takes too much:", site)
				}
			}
		}
	}
	if readySet("") != nil || readySet("other") != nil {
		t.Error("a set that is not there")
	}
}

// world is the core at work with real servers, without the VPN interface.
type world struct {
	ran
	op     *operator
	cities map[string]*city
	port   string // of every site
	keeper *keeper
	lanes  map[string]*lane

	home, profile, settings string // what it runs
}

const worldDNS = "192.0.2.53" // answered by the servers, see newCity

func newWorld(t *testing.T, rests time.Duration, settings map[string]any, cities ...any) *world {
	t.Helper()
	abroadSite(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.Host)
		_, _ = fmt.Fprint(w, "page of "+host)
	}))
	t.Cleanup(site.Close)
	w := &world{ran: ran{t: t}, op: &operator{}, cities: map[string]*city{}, lanes: map[string]*lane{}}
	_, w.port, _ = net.SplitHostPort(site.Listener.Addr().String())
	list := []any{}
	for i := 0; i < len(cities); i += 2 {
		id := cities[i].(string)
		w.cities[id] = newCity(t, w.op, id)
		if protos := cities[i+1].([]string); id != "own" {
			list = append(list, w.cities[id].with(protos...))
		}
	}
	if own := w.cities["own"]; own != nil {
		settings["own"] = append([]Own{{ID: "own-whole", On: true, Networks: []string{everything}, Core: own.ways["awg"]}}, asOwn(settings["own"])...)
	}
	settings["dns"] = worldDNS
	mu.Lock()
	defer mu.Unlock()
	w.home, w.profile, w.settings = t.TempDir(), asText(map[string]any{"servers": list}), asText(settings)
	cfg, err := prepare(w.home, w.profile, w.settings)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Proxies[groupTop] = newEntrance(cfg.Proxies[groupTop])
	if entry := entryOf(cfg.Proxies); entry != nil {
		entry.Proxy = far{entry.Proxy, func() bool { return false }}
	}
	w.others = &strangers{ProxyAdapter: cfg.Proxies["REJECT"].Adapter()}
	cfg.Proxies["DIRECT"] = adapter.NewProxy(w.others)
	countWays(cfg.Proxies)
	executor.ApplyConfig(cfg, true)
	ctx, stop := context.WithCancel(context.Background())
	w.keeper = newKeeper(cfg.Proxies)
	go func() {
		for wait := time.Duration(0); w.keeper.sleep(ctx, wait); {
			wait = w.keeper.look(ctx)
		}
	}()
	for _, l := range lanesOf(cfg.Proxies) {
		w.lanes[l.target] = l
		k := newKeeper(l.ways)
		k.lane, k.every = l, laneEvery
		go l.keep(ctx, k, rests)
	}
	t.Cleanup(func() { stop(); closeConnections(); executor.Shutdown(); closeProxies(forgetProxies()) })
	return w
}

func asOwn(value any) []Own {
	list, _ := value.([]Own)
	return list
}

// moved tells the core about another network.
func moved() {
	mu.Lock()
	running = true
	mu.Unlock()
	NetworkChanged("")
	mu.Lock()
	running = false
	mu.Unlock()
}

// goes opens a site and tells which servers have seen it.
func (w *world) goes(host string) string {
	w.t.Helper()
	before := map[string]int{}
	seen := func(c *city) int {
		c.seen.mu.Lock()
		defer c.seen.mu.Unlock()
		n := 0
		for _, what := range c.seen.asked {
			if strings.Contains(what, host) || strings.HasSuffix(what, ":"+w.port) {
				n++
			}
		}
		return n
	}
	for id, c := range w.cities {
		before[id] = seen(c)
	}
	page := w.open(host + ":" + w.port)
	by := []string{}
	for id, c := range w.cities {
		if seen(c) > before[id] {
			by = append(by, id)
		}
	}
	slices.Sort(by)
	if page != "page of "+host {
		by = append(by, page)
	}
	return strings.Join(by, " ")
}

// comes waits until a site goes by a server.
func (w *world) comes(host, by string, limit time.Duration) {
	w.t.Helper()
	started, got := time.Now(), ""
	for time.Since(started) < limit {
		if got = w.goes(host); got == by {
			w.t.Logf("%s by %s after %.1f s", host, by, time.Since(started).Seconds())
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	w.t.Errorf("%s goes by %q, not by %s\n%s", host, got, by, Journal())
}

func (w *world) nothingPast() {
	w.t.Helper()
	w.others.mu.Lock()
	defer w.others.mu.Unlock()
	for _, what := range w.others.asked { // the core itself asks why nothing works, see listed.go
		if strings.Contains(what, "example") || strings.HasSuffix(what, ":"+w.port) {
			w.t.Error("past the VPN: ", what)
		}
	}
}

func TestSeveralWaysAtTheSameTime(t *testing.T) {
	place := openCluster(t, "")
	for _, through := range []string{"", "s4"} {
		t.Run("through "+through, func(t *testing.T) {
			w := newWorld(t, laneRests, map[string]any{
				"server": "s1", "through": through, "own": []Own{ownOf(t, place.file, "own-abcd")}, "sites": []string{"wiki.example"},
				"ways": []Way{
					{Set: "youtube", Server: "s2", Proto: "awg"}, {Sites: []string{"wiki.example"}, Server: "own-whole"},
					{Set: "telegram", Server: "s3"}, {App: "player", Server: "s2"},
				},
			}, "s1", []string{"xray"}, "s2", []string{"xray", "awg"}, "s3", []string{"hysteria2"}, "s4", []string{"xray_xhttp"}, "own", []string{"awg"})
			for host, by := range map[string]string{
				"www.youtube.com": "s2", "a.googlevideo.com": "s2", "wiki.example": "own", "web.telegram.org": "s3", "other.example": "s1",
			} {
				if got := w.goes(host); got != by {
					t.Errorf("%s goes by %q\n%s", host, got, Journal())
				}
			}
			if got := w.open("10.66.0.5"); got != "inside 10.66.0.5" {
				t.Error("the networks of a file: ", got)
			}
			got := ""
			for end := time.Now().Add(time.Minute); got != "page of other.example" || !w.cities["s2"].seen.heard("other.example"); time.Sleep(100 * time.Millisecond) {
				if got = w.open("other.example:"+w.port, func(m *C.Metadata) { m.Process = "player" }); time.Now().After(end) { // a busy computer takes s2 for a silent one now and then, and asks it again in half a minute
					t.Fatal("a program with a way of its own: ", got, "\n", Journal())
				}
			}
			for id, c := range w.cities {
				for _, host := range []string{"youtube", "googlevideo", "wiki", "telegram"} {
					own := map[string]string{"youtube": "s2", "googlevideo": "s2", "wiki": "own", "telegram": "s3"}[host]
					if id != own && c.seen.heard(host) {
						t.Errorf("%s has heard of %s: %v", id, host, c.seen.asked)
					}
				}
			}
			if s4 := w.cities["s4"]; through != "" && len(s4.seen.asked) > 0 && slices.ContainsFunc(s4.seen.asked, func(one string) bool {
				return !strings.HasPrefix(one, abroad) && !strings.HasPrefix(one, "127.0.0.1") // the second is the site behind Reality
			}) {
				t.Error("the first server sees more than the way to the city:", s4.seen.asked)
			}
			w.nothingPast()
			w.op.network.Add(1)
			time.Sleep(300 * time.Millisecond) // a server hears one greeting in twenty milliseconds
			moved()
			for host, by := range map[string]string{"www.youtube.com": "s2", "web.telegram.org": "s3", "other.example": "s1"} {
				w.comes(host, by, 9*time.Second)
			}
			got = ""
			for end := time.Now().Add(time.Minute); got != `{"s2":"ok","s2/awg":"ok","s3":"ok"}`; time.Sleep(100 * time.Millisecond) {
				if got = asText(waysHealth(tunnel.Proxies())); time.Now().After(end) {
					t.Fatal(got, "\n", Journal())
				}
			}
		})
	}
}

func TestASilentWay(t *testing.T) {
	w := newWorld(t, laneRests, map[string]any{"server": "s1", "ways": []Way{
		{Sites: []string{"video.example"}, Server: "s2"}, {Sites: []string{"wiki.example"}, Server: "own-whole"},
	}}, "s1", []string{"xray"}, "s2", []string{"xray", "hysteria2"}, "own", []string{"awg"})
	w.comes("video.example", "s2", 5*time.Second)
	w.comes("wiki.example", "own", 5*time.Second)
	w.cities["s2"].lost.Store(true)
	w.cities["own"].lost.Store(true)
	w.comes("video.example", "s1", 20*time.Second)
	if got := waysHealth(tunnel.Proxies())["s2"]; got != "away" {
		t.Error("the state is ", got)
	}
	for range 3 {
		if got := w.goes("wiki.example"); got != "error" {
			t.Error("a file of the person lets its site go elsewhere: ", got)
		}
	}
	if w.cities["s1"].seen.heard("wiki") {
		t.Error("a server of the hub has heard of it")
	}
	if got := ownHealth(tunnel.Proxies())["own-whole"]; got != "down" {
		t.Errorf("the file is %q", got)
	}
	w.nothingPast()
	w.cities["s2"].lost.Store(false)
	w.cities["own"].lost.Store(false)
	w.comes("wiki.example", "own", 20*time.Second)
	w.comes("video.example", "s2", 45*time.Second)
	if got := waysHealth(tunnel.Proxies())["s2"]; got != "ok" {
		t.Error("the state is ", got)
	}
}

// Nothing works at all: nothing may go past the VPN.
func TestAllWaysAreSilent(t *testing.T) {
	w := newWorld(t, laneRests, map[string]any{"server": "s1", "ways": []Way{{Sites: []string{"video.example"}, Server: "s2"}}},
		"s1", []string{"xray"}, "s2", []string{"awg"})
	w.comes("video.example", "s2", 5*time.Second)
	for _, c := range w.cities {
		c.lost.Store(true)
	}
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); {
		if got := w.goes("video.example"); got != "error" {
			t.Error("it goes by ", got)
		}
	}
	w.nothingPast()
	for _, c := range w.cities {
		c.lost.Store(false)
	}
	networks.Add(1) // everything is tried anew
	w.comes("video.example", "s2", 20*time.Second)
}

// The way wants the very tunnel that the usual way holds through another server: the server answers one of them.
func TestAWayToTheCityOfTheUsualOne(t *testing.T) {
	w := newWorld(t, laneRests, map[string]any{"server": "s2", "protocols": map[string]string{"s2": "awg"}, "through": "s1", "ways": []Way{
		{Sites: []string{"video.example"}, Server: "s2", Proto: "awg"}, {Sites: []string{"music.example"}, Server: "s2"},
	}}, "s1", []string{"xray"}, "s2", []string{"awg", "xray"})
	started := time.Now()
	for range 5 {
		for _, host := range []string{"other.example", "video.example", "music.example"} {
			if got := w.goes(host); got != "s1 s2" && got != "s2" {
				t.Error(host, got)
			}
		}
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Error("they disturb each other: ", took)
	}
	if got := inUse(w.lanes["s2"].ways); got != "s2/xray" {
		t.Error("the automatic one takes ", got)
	}
	w.nothingPast()
}

func TestUnusedWaysAreQuiet(t *testing.T) {
	w := newWorld(t, time.Second, map[string]any{"server": "s1", "ways": []Way{
		{Set: "youtube", Server: "s2"}, {Set: "telegram", Server: "s3"}, {Set: "ai", Server: "s4"}, {Sites: []string{"wiki.example"}, Server: "own-whole"},
	}}, "s1", []string{"xray"}, "s2", []string{"awg"}, "s3", []string{"hysteria2"}, "s4", []string{"xray", "awg"}, "own", []string{"awg"})
	w.comes("other.example", "s1", 5*time.Second)
	time.Sleep(3 * time.Second)
	count := func(about string) (hellos, packets, flows int) {
		for id, c := range w.cities {
			if id != "s1" {
				packets += int(c.up.packets.Load())
				flows += int(c.flows.Load())
			}
		}
		w.op.mu.Lock()
		defer w.op.mu.Unlock()
		for _, h := range w.op.hellos {
			if h.server != "s1" {
				hellos++
			}
		}
		t.Logf("%s: %d TLS connections, %d flows and %d packets over UDP", about, hellos, flows, packets)
		return
	}
	if hellos, packets, _ := count("unused"); hellos+packets > 0 {
		t.Error("unused ways talk to their servers")
	}
	for host, by := range map[string]string{"youtube.com": "s2", "telegram.org": "s3", "claude.ai": "s4", "wiki.example": "own"} {
		w.comes(host, by, 5*time.Second)
	}
	count("used once")
	time.Sleep(12 * time.Second) // WireGuard says goodbye ten seconds after the last program
	hellos, packets, _ := count("after them")
	if packets > 75 { // the test by loading is for connections that have an alternative or a search
		t.Error("the app itself loads through the ways")
	}
	time.Sleep(27 * time.Second) // a tunnel of a hub speaks every 25
	if h, p, _ := count("later"); h > hellos || p > packets {
		t.Error("a way that nobody uses any more still talks to its server")
	}
	w.comes("youtube.com", "s2", 5*time.Second)
	w.comes("telegram.org", "s3", 5*time.Second)
}
