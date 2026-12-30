package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/cli"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// The real command line talks to the real service over its socket. Only the core of the VPN is a fake.

const twoCities = `{"revision": "r1", "device": {"name": "PC"}, "directSites": ["shop.example"], "servers": [
 {"id": "s1", "name": "Амстердам", "location": "Нидерланды", "state": "ready", "connections": [
  {"proto": "outline", "state": "ready", "core": {"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "key-of-the-server"}}]},
 {"id": "s2", "name": "Варшава", "location": "Польша", "state": "ready", "connections": [
  {"proto": "outline", "state": "ready", "core": {"type": "ss", "server": "192.0.2.2", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "key-of-the-server"}}]},
 {"id": "s3", "name": "Вена", "location": "Австрия", "state": "preparing", "connections": []}]}`

type fakeCore struct {
	mu       sync.Mutex
	starts   int
	settings core.Settings
	silent   bool
	deaf     string // the city that does not answer
	ownDown  string
	ways     map[string]string
	first    string // the server before the city
	listed   bool
	others   []map[string]any
	picking  bool
	picked   string
	proxy    string
	guests   any
	visits   []map[string]string
	opens    map[string]string // the connection, and what a site does there
}

func (f *fakeCore) start(_, _, settings string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	f.settings = core.Settings{}
	f.proxy = ""
	var door struct{ Proxy struct{ Port int } }
	_ = json.Unmarshal([]byte(settings), &door)
	if door.Proxy.Port != 0 {
		f.proxy = "open"
	}
	return json.Unmarshal([]byte(settings), &f.settings)
}

func (f *fakeCore) city() string {
	if f.settings.Server != "" {
		return f.settings.Server
	}
	return "s1"
}

func (f *fakeCore) status() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	health, delay := "ok", 45
	if f.silent || f.deaf != "" && f.city() == f.deaf {
		health, delay = "down", 0
	}
	name := f.city() + "/outline"
	text, _ := json.Marshal(map[string]any{
		"health": health, "chain": []string{"VPN", f.city(), name}, "delays": map[string]int{name: delay}, "proxy": f.proxy, "guests": f.guests, "beside": "", "own": map[string]string{f.ownDown: "down"}, "listed": f.listed, "picking": f.picking, "picked": f.picked, "ways": f.ways,
		"others": f.others, "entry": f.first, "entryDown": f.first != "" && f.silent,
		"upTotal": 10, "downTotal": 20,
	})
	return string(text)
}

type computer struct {
	t     *testing.T
	v     *VPN
	core  *fakeCore
	io    cli.IO
	letIn int // how often the firewall was opened
}

func newComputer(t *testing.T) *computer {
	t.Helper()
	client.Path = fmt.Sprintf(`\\.\pipe\vpnhub-test-%d`, time.Now().UnixNano()) // Windows does not release a name at once
	if runtime.GOOS != "windows" {
		dir, err := os.MkdirTemp("", "") // the name of a socket has to be short
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		client.Path = filepath.Join(dir, "s")
	}
	listener, err := Listen()
	if err != nil {
		t.Fatal(err)
	}
	v := opened(t, "https://hub.example.com")
	pc := &computer{t: t, v: v, core: &fakeCore{}, io: cli.IO{Env: func(string) string { return "" }, Environ: func() []string { return nil }}}
	usual := []any{startDesktop, coreStatus, coreConnections, coreProbe, coreOpens, corePast}
	startDesktop, coreStatus = pc.core.start, pc.core.status
	coreConnections = func() string {
		text, _ := json.Marshal(pc.core.visits)
		return string(text)
	}
	coreProbe = func(_, _, _, name string) string {
		if name == "s2/outline" {
			return `{"error": "frozen"}`
		}
		return `{"ms": 120}`
	}
	corePast = func(_, what string) string { return `{"id": "` + what + `", ` + pc.core.opens["-"] + `}` }
	coreOpens = func(_, _, _, name, what string) string { return `{"id": "` + what + `", ` + pc.core.opens[name] + `}` }
	t.Cleanup(func() {
		listener.Close()
		v.wait(func() {})
		coreOpens, corePast = usual[4].(func(_, _, _, _, _ string) string), usual[5].(func(_, _ string) string)
		startDesktop, coreStatus = usual[0].(func(_, _, _ string) error), usual[1].(func() string)
		coreConnections, coreProbe = usual[2].(func() string), usual[3].(func(_, _, _, _ string) string)
	})
	usualDoor := letIn
	letIn = func() error { pc.letIn++; return nil } // never the real firewall
	t.Cleanup(func() { letIn = usualDoor })
	go func() { _ = v.Serve(listener) }()
	pc.save(`{"hubs": [{"id": "h1", "url": "https://hub.example.com", "name": "Дом", "token": "secret-token", "server": "", "protocols": {}, "hubSites": true}],
		"active": "h1", "sites": ["old.example"], "lists": ["banks"], "future": {"kept": 1.50}, "proxy": {"on": false, "port": 11080, "password": "secret-password"}}`)
	if err := v.store.Write("profile-h1", `{"profile": `+twoCities+`}`); err != nil {
		t.Fatal(err)
	}
	return pc
}

func (pc *computer) save(state string) {
	pc.t.Helper()
	if err := pc.v.store.Write("state", state); err != nil {
		pc.t.Fatal(err)
	}
}

func (pc *computer) state() string {
	text, _ := pc.v.store.Read("state")
	return text
}

// run gives what the command printed, both streams together, and checks that no secret is there.
func (pc *computer) run(want int, args ...string) string {
	pc.t.Helper()
	var out strings.Builder
	pc.io.Out, pc.io.Err = &out, &out
	code := cli.Run(args, "1.2.3", pc.io)
	pc.t.Logf("vpnhub %s → %d\n%s", strings.Join(args, " "), code, out.String())
	if code != want {
		pc.t.Errorf("vpnhub %s: the exit code is %d, not %d:\n%s", strings.Join(args, " "), code, want, out.String())
	}
	for _, secret := range []string{"secret-token", "secret-password", "key-of-the-server"} {
		if strings.Contains(out.String(), secret) {
			pc.t.Errorf("vpnhub %s tells %s", strings.Join(args, " "), secret)
		}
	}
	return out.String()
}

func (pc *computer) json(want int, args ...string) (out map[string]any) {
	pc.t.Helper()
	if err := json.Unmarshal([]byte(pc.run(want, append(args, "--json")...)), &out); err != nil {
		pc.t.Error(err)
	}
	return out
}

func (pc *computer) expect(text string, parts ...string) {
	pc.t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			pc.t.Errorf("no %q in: %s", part, text)
		}
	}
}

func TestTheSwitchFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.expect(pc.run(3), "The VPN is off")
	if got := pc.json(3, "status"); got["state"] != "off" || got["working"] != false || got["city"] != nil || got["since"] != nil {
		t.Error(got)
	}
	pc.expect(pc.run(0, "on"), "Амстердам", "45 ms")
	got := pc.json(0)
	if got["state"] != "on" || got["working"] != true || got["city"].(map[string]any)["id"] != "s1" || got["delayMs"] != 45.0 || got["chosen"] != nil || got["problem"] != nil {
		t.Error(got)
	}
	before := pc.core.starts
	pc.run(0, "on")
	if pc.core.starts != before {
		t.Error("a VPN that works was started again")
	}
	pc.run(0, "toggle")
	pc.expect(pc.run(3, "status"), "off")
	pc.run(0, "toggle")
	pc.core.silent = true
	pc.expect(pc.run(3), "does not work")
	if got := pc.json(3); got["problem"] != "no_answer" || got["working"] != false || got["state"] != "on" {
		t.Error(got)
	}
	pc.run(0, "off")
	pc.expect(pc.run(1, "on", "--timeout", "1"), "No answer from the servers", "stays on")
	pc.run(0, "off")

	pc.io.Language = "ru"
	pc.expect(pc.run(3), "VPN выключен")
	pc.save(`{"hubs": [], "active": ""}`)
	pc.expect(pc.run(1, "on"), "vpnhub connect")
	if got := pc.json(1, "on"); got["error"].(map[string]any)["code"] != "no_hub" {
		t.Error(got)
	}
	for _, args := range [][]string{{"start"}, {"on", "now"}, {"on", "--force"}, {"off", "--timeout", "5"}, {"on", "--timeout"}, {"on", "--timeout", "soon"}, {"direct", "list"}, {"direct", "add"}, {"connect"}, {"run"}, {"completion"}} {
		pc.run(2, args...)
	}
}

func TestTheTerminalOpensAClosedInternet(t *testing.T) {
	closed := watchLock(t)
	pc := newComputer(t)
	pc.save(lockedState)
	pc.run(0, "on")
	pc.run(0, "direct", "add", "shop.example")
	if !*closed || !strings.Contains(pc.state(), `"lock":true`) {
		t.Error("a change from the terminal loses the lock", *closed, pc.state())
	}
	pc.v.wait(func() { pc.v.shutDown("no_server") })
	pc.expect(pc.run(3), "The internet is closed", "vpnhub off")
	if text := pc.run(0, "off"); *closed || strings.Contains(text, "closed") {
		t.Error("the internet is still closed", *closed, text)
	}
}

func TestCitiesFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.expect(pc.run(0, "cities"), "Амстердам", "Варшава", "the hub is creating keys")
	pc.expect(pc.run(0, "city", "warsaw"), "Варшава", "vpnhub on")
	if pc.core.starts != 0 {
		t.Error("choosing a city turned the VPN on")
	}
	pc.expect(pc.run(0, "on"), "Варшава")
	if pc.core.settings.Server != "s2" {
		t.Error(pc.core.settings.Server)
	}
	for _, name := range []string{"амс", "AMST", "Amsterdam", "нидер", "netherlands", "s1"} {
		pc.run(0, "city", "варш")
		pc.expect(pc.run(0, "city", name), "Амстердам")
		if pc.core.settings.Server != "s1" {
			t.Error(name, pc.core.settings.Server)
		}
	}
	pc.expect(pc.run(0, "city"), "Амстердам")
	pc.expect(pc.run(2, "city", "в"), "several fit: Варшава, Вена")
	pc.expect(pc.run(1, "city", "вена"), "the hub is creating keys")
	pc.expect(pc.run(2, "city", "paris"), "no such city", "Амстердам, Варшава, Вена")
	if got := pc.json(0, "city", "auto"); got["chosen"] != nil || pc.core.settings.Server != "" {
		t.Error(got)
	}
	got := pc.json(0, "cities")
	first := got["cities"].([]any)[0].(map[string]any)
	if got["auto"] != true || first["delayMs"] != 45.0 || first["inUse"] != true || first["hub"].(map[string]any)["name"] != "Дом" {
		t.Error(got)
	}
	pc.expect(pc.state(), `"future":{"kept":1.50}`, `"token":"secret-token"`, `"sites":["old.example"]`)

	pc.expect(pc.run(0, "__complete", "city", "ams"), "amsterdam\n")
	pc.expect(pc.run(0, "__complete", "city", ""), "auto\nАмстердам\nВаршава\n")
	pc.expect(pc.run(0, "__complete", "ci"), "cities\ncity\n")
	pc.expect(pc.run(0, "__complete", "on", "--"), "--timeout")
}

func TestProtocolsFromATerminal(t *testing.T) {
	pc := newComputer(t)
	three := strings.Replace(twoCities, `{"id": "s1", "name": "Амстердам", "location": "Нидерланды", "state": "ready", "connections": [`,
		`{"id": "s1", "name": "Амстердам", "location": "Нидерланды", "state": "ready", "connections": [
		{"proto": "xray", "state": "ready"}, {"proto": "xray_xhttp", "state": "preparing", "reason": "retrying"},`, 1)
	if err := pc.v.store.Write("profile-h1", `{"profile": `+three+`}`); err != nil {
		t.Fatal(err)
	}
	order := func(args ...string) string {
		t.Helper()
		names := ""
		for _, one := range pc.json(0, append([]string{"protocols"}, args...)...)["protocols"].([]any) {
			one := one.(map[string]any)
			if names += one["protocol"].(string); one["on"] != true {
				names += "-"
			}
			names += " "
		}
		return names
	}
	same := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
	pc.expect(pc.run(2, "protocols"), "which city?")
	same(order("амс"), "xray xray_xhttp outline ")
	same(order("амс", "order", "Outline"), "outline xray xray_xhttp ")
	same(order("амс", "order", "xhttp", "outline"), "xray_xhttp outline xray ")
	same(order("амс", "off", "xray"), "xray_xhttp outline xray- ")
	if pc.core.starts != 0 {
		t.Error("the order of protocols turned the VPN on")
	}
	pc.expect(pc.state(), `"protocolOrder":{"s1":["xray_xhttp","outline","xray"]}`, `"protocolSkipped":{"s1":["xray"]}`, `"future":{"kept":1.50}`, `"token":"secret-token"`)
	pc.expect(pc.run(1, "protocols", "амс", "off", "outline", "xhttp"), "at least one protocol")
	same(order("амс", "only", "xray"), "xray_xhttp- outline- xray ")
	pc.expect(pc.state(), `"protocols":{"s1":"xray"}`)
	same(order("амс", "on", "xray"), "xray_xhttp outline xray ")
	pc.expect(pc.state(), `"protocols":{}`, `"protocolSkipped":{}`)
	same(order("амс", "reset"), "xray xray_xhttp outline ")

	pc.expect(pc.run(2, "protocols", "амс", "only", "awg"), "no such protocol: awg", "xray, xray_xhttp, outline")
	pc.expect(pc.run(2, "protocols", "амс", "only", "x"), "several fit: xray, xray_xhttp")
	for _, wrong := range [][]string{{"only"}, {"only", "xray", "outline"}, {"order"}, {"off"}, {"reset", "xray"}} {
		pc.run(2, append([]string{"protocols", "амс"}, wrong...)...)
	}
	pc.expect(pc.run(1, "protocols", "вена", "only", "xray"), "nothing to choose")

	pc.run(0, "on")
	starts := pc.core.starts
	pc.expect(pc.run(0, "protocols"), "Outline", "45", "the server does not answer the hub yet") // of the city in use
	got := pc.json(0, "protocols", "only", "outline")
	last := got["protocols"].([]any)[2].(map[string]any)
	if got["only"] != "outline" || got["city"].(map[string]any)["id"] != "s1" || last["inUse"] != true || last["delayMs"] != 45.0 {
		t.Error(got)
	}
	if pc.core.starts == starts || pc.core.settings.Protocols["s1"] != "outline" {
		t.Error("the VPN does not know about the choice", pc.core.settings)
	}
	starts = pc.core.starts
	pc.run(0, "protocols", "only", "outline")
	if pc.core.starts != starts {
		t.Error("the VPN was started again for nothing")
	}

	pc.expect(pc.run(0, "__complete", "protocols", "амс", "o"), "order\non\noff\nonly\n")
	pc.expect(pc.run(0, "__complete", "protocols", "амс", "order", "xray", ""), "xray_xhttp\noutline\n")
	pc.expect(pc.run(0, "__complete", "protocols", "re"), "reset\n")
}

func TestSitesFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "on")
	pc.expect(pc.run(0, "direct", "add", "https://New.example/page", "192.0.2.9"), "new.example", "192.0.2.9: now")
	if got := pc.core.settings.Sites; !slices.Equal(got, []string{"new.example", "192.0.2.9/32", "old.example"}) {
		t.Error("the running VPN has:", got)
	}
	before := pc.core.starts
	pc.expect(pc.run(0, "direct", "add", "old.example"), "already")
	pc.expect(pc.run(0, "direct", "remove", "none.example"), "was not in the list")
	if pc.core.starts != before {
		t.Error("connected again for nothing")
	}
	pc.run(0, "direct", "remove", "old.example", "192.0.2.9")
	if got := pc.run(0, "direct"); got != "new.example\n" {
		t.Error(got)
	}
	if got := pc.json(0, "direct"); fmt.Sprint(got) != "map[hubSites:1 inside:[] lists:[banks] onlyChosenInVpn:false sites:[new.example] vpnSites:[]]" {
		t.Error(got)
	}
	pc.run(2, "direct", "add", "nonsense")
}

func TestSitesOfTheReadyListsFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.save(strings.Replace(pc.state(), `"lists": ["banks"]`, `"lists": ["banks", "gov", "ru"], "ruApps": true, "appsInside": ["one.app"]`, 1))
	pc.run(0, "on")
	pc.expect(pc.run(0, "direct", "remove", "https://vk.com/feed", "shop.example", "77.88.55.88", "a.old.example"),
		"vk.com: now uses the VPN", "Russian sites", "the list of the hub", "77.88.55.88: now uses", "as before: old.example")
	if got := pc.core.settings.Inside; !slices.Equal(got, []string{"vk.com", "shop.example", "77.88.55.88/32", "a.old.example"}) {
		t.Error("the running VPN has:", got)
	}
	before := pc.core.starts
	pc.expect(pc.run(0, "direct", "remove", "vk.com", "m.vk.com"), "vk.com: uses the VPN", "m.vk.com: uses the VPN")
	pc.expect(pc.run(0, "direct", "remove", "theins.ru", "example.com"), "theins.ru: was not in the list", "example.com: was not in the list")
	if pc.core.starts != before {
		t.Error("connected again for nothing")
	}
	pc.expect(pc.run(0, "__complete", "direct", "add", "v"), "vk.com\n")
	pc.expect(pc.run(0, "direct", "add", "m.vk.com"), "uses the VPN because of vk.com", "vpnhub direct add vk.com")

	pc.io.Terminal = true
	pc.expect(pc.run(0, "direct"), "Direct besides them: Russian sites, the list of the hub (1)\n", "In the VPN anyway: vk.com, shop.example, 77.88.55.88")
	pc.io.Terminal = false
	if got := pc.run(0, "direct"); got != "m.vk.com\nold.example\n" {
		t.Error("a script reads:", got)
	}

	pc.expect(pc.run(0, "direct", "add", "vk.com"), "vk.com: now goes past the VPN")
	if got := pc.json(0, "direct"); fmt.Sprint(got["inside"], got["sites"], got["lists"]) != "[shop.example 77.88.55.88/32 a.old.example] [vk.com m.vk.com old.example] [banks gov ru]" {
		t.Error(got)
	}
	// its own line goes away, but the list would still lead it past the VPN
	pc.expect(pc.run(0, "direct", "remove", "vk.com"), "vk.com: now uses the VPN")
	pc.expect(pc.state(), `"inside":["vk.com","shop.example"`, `"sites":["m.vk.com","old.example"]`, `"ruApps":true`, `"appsInside":["one.app"]`, `"future":{"kept":1.50}`)
}

func TestTheClosedInternetFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.save(strings.Replace(pc.state(), `"active"`, `"lock": true, "active"`, 1))
	if got := pc.json(0, "on"); got["internetClosed"] != false || got["problem"] != nil {
		t.Error("the VPN works:", got)
	}
	pc.core.silent = true
	pc.expect(pc.run(3), "No answer from the servers", "The internet is closed", "open the internet: vpnhub off")
	if got := pc.json(3); got["internetClosed"] != true || got["problem"] != "no_answer" {
		t.Error(got)
	}
	if text := pc.run(1, "on", "--timeout", "1"); !strings.Contains(text, "The internet is closed") || strings.Count(text, "vpnhub off") != 1 {
		t.Error(text)
	}

	pc.core.picking = true
	pc.expect(pc.run(3), "Finding settings for this network", "The internet is closed")
	if got := pc.json(3); got["problem"] != "no_answer" || got["lookingForSettings"] != true || got["foundSettings"] != nil {
		t.Error(got)
	}
	pc.core.picking = false

	pc.core.listed = true
	started := time.Now()
	pc.expect(pc.run(1, "on"), "only permitted sites", "Wi-Fi", "The internet is closed", "vpnhub off")
	if time.Since(started) > 10*time.Second {
		t.Error("it waited for what will not come")
	}
	if got := pc.json(1, "on"); got["error"].(map[string]any)["code"] != "only_permitted_sites" {
		t.Error(got)
	}
	if got := pc.json(3); got["problem"] != "only_permitted_sites" || got["internetClosed"] != true {
		t.Error(got)
	}
	pc.io.Language = "ru"
	pc.expect(pc.run(3), "разрешённые сайты", "Интернет закрыт", "vpnhub off")
	pc.io.Language = ""

	// it did not turn on, and the internet waits for it
	if err := pc.v.store.Write("profile-h1", `{"profile": {"servers": []}}`); err != nil {
		t.Fatal(err)
	}
	pc.run(1, "city", "auto")
	pc.run(0, "off")
	pc.expect(pc.run(1, "on"), "The VPN is off", "The internet is closed", "To open it: vpnhub off")
	if got := pc.json(3); got["state"] != "off" || got["internetClosed"] != true {
		t.Error(got)
	}
	if got := pc.json(0, "off"); got["internetClosed"] != false {
		t.Error("vpnhub off is the way out:", got)
	}
	pc.expect(pc.run(3), "The VPN is off")

	if err := pc.v.store.Write("profile-h1", `{"profile": `+twoCities+`}`); err != nil {
		t.Fatal(err)
	}
	pc.core.silent, pc.core.listed, pc.core.picked = false, false, "safari"
	usual := lockError
	lockError = func() error { return errors.New("no nftables") }
	t.Cleanup(func() { lockError = usual })
	pc.expect(pc.run(0, "on"), "The VPN is on: ", "with settings found for this network", "could not be closed")
	if got := pc.json(0); got["working"] != true || got["problem"] != "not_closed" || got["internetClosed"] != false || got["foundSettings"] != "safari" {
		t.Error(got)
	}
}

func TestChecksFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.expect(pc.run(0, "check"), "Амстердам\tOutline\tworks, 120 ms", "no data comes", "The VPN works")
	pc.run(0, "city", "варшава")
	pc.expect(pc.run(1, "check"), "vpnhub city auto")
	got := pc.json(1, "check")
	if way := got["connections"].([]any)[1].(map[string]any); got["works"] != false || way["problem"] != "frozen" || way["ms"] != nil {
		t.Error(got)
	}
	journal := filepath.Join(filepath.Dir(pc.v.home), logName)
	if err := os.WriteFile(journal, []byte("the first line\nthe last line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pc.expect(pc.run(0, "logs"), "the first line\nthe last line\n")
	if lines := pc.json(0, "logs")["lines"].([]any); lines[1] != "the last line" {
		t.Error(lines)
	}
	pc.expect(pc.run(0, "version"), "vpnhub 1.2.3")
	if got := pc.json(0, "version"); got["version"] != "1.2.3" || got["service"] != "1.2.3" {
		t.Error(got)
	}
	pc.run(0, "help")
	pc.run(0, "help", "city")
	pc.run(0, "--help")
	pc.expect(pc.run(1, "run", "--yes", "go", "version"), "The VPN is off")
}

// The window keeps its own copy of the choices. Whoever is late hears that and repeats the change on the new ones.
func TestTheWindowAndTheTerminalAtTheSameTime(t *testing.T) {
	pc := newComputer(t)
	window := func(old, next string) bool {
		t.Helper()
		args, _ := json.Marshal(map[string]string{"state": next, "after": client.Revision(old)})
		saved, err := pc.v.Handle("save", args)
		if err != nil {
			t.Fatal(err)
		}
		return saved.(bool)
	}
	revision := func() string {
		var now struct{ Saved string }
		_ = json.Unmarshal([]byte(pc.v.status()), &now)
		return now.Saved
	}

	// the terminal first: the window would bring its old copy back
	copied := pc.state()
	pc.run(0, "city", "варшава")
	if revision() == client.Revision(copied) {
		t.Error("the window does not hear of the change")
	}
	if window(copied, strings.Replace(copied, `"active"`, `"noAds": true, "active"`, 1)) {
		t.Error("the window has overwritten the choice of the terminal")
	}
	copied = pc.state()
	if !window(copied, strings.Replace(copied, `"active"`, `"noAds":true,"active"`, 1)) {
		t.Error("the second try is refused too")
	}
	pc.expect(pc.state(), `"noAds":true`, `"server":"s2"`)

	// the window first, while the terminal has already read the choices
	pc.run(0, "direct", "add", "one.example")
	pc.expect(pc.state(), `"noAds":true`, `"server":"s2"`, `"one.example"`)
	if window("", `{"hubs": []}`) || window(copied, "{}") {
		t.Error("an old copy is taken")
	}

	// both all the time: nothing gets lost
	copied = pc.state()
	if !window(copied, strings.Replace(copied, `"active"`, `"vpnSites":["last"],"active"`, 1)) {
		t.Fatal("the list for the window is not saved")
	}
	var both sync.WaitGroup
	both.Go(func() {
		for i := range 20 {
			for {
				old := pc.state()
				if window(old, strings.Replace(old, `"vpnSites":[`, fmt.Sprintf(`"vpnSites":["w%d.example",`, i), 1)) {
					break
				}
			}
		}
	})
	for i := range 20 {
		args, _ := json.Marshal([]string{"direct", "add", fmt.Sprintf("t%d.example", i)})
		var words []string
		_ = json.Unmarshal(args, &words)
		var out strings.Builder
		pc.io.Out, pc.io.Err = &out, &out
		if code := cli.Run(words, "1", pc.io); code != 0 {
			t.Error(out.String())
		}
	}
	both.Wait()
	for i := range 20 {
		pc.expect(pc.state(), fmt.Sprintf("t%d.example", i), fmt.Sprintf("w%d.example", i))
	}
}

func TestConnectingAHubFromATerminal(t *testing.T) {
	pc := newComputer(t)
	_ = pc.v.store.Delete("state") // a new computer
	var gone []string
	routes := http.NewServeMux()
	say := func(pattern, text string) {
		routes.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) })
	}
	say("GET /vpn/api/v1/client/info", `{"app": "vpn-hub", "login": ["code", "browser"]}`)
	say("POST /vpn/api/v1/client/pair/preview", `{"userName": "Мама", "deviceName": ""}`)
	say("GET /vpn/api/v1/client/profile", twoCities[:strings.LastIndex(twoCities, ",\n")]+"]}")
	routes.HandleFunc("POST /vpn/api/v1/client/pair", func(w http.ResponseWriter, r *http.Request) {
		var ask map[string]string
		_ = json.NewDecoder(r.Body).Decode(&ask)
		if ask["code"] != "ABCD2345" || ask["name"] == "" || ask["platform"] == "" || ask["appVersion"] != "1.2.3" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"message": "The code has expired"}`)
			return
		}
		_, _ = fmt.Fprintf(w, `{"token": "secret-token-%d"}`, time.Now().UnixNano())
	})
	routes.HandleFunc("DELETE /vpn/api/v1/client/device", func(w http.ResponseWriter, r *http.Request) {
		gone = append(gone, r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, `{"ok": true}`)
	})
	hub := httptest.NewServer(routes)
	defer hub.Close()

	link := hub.URL + "/vpn/pair#ABCD2345"
	pc.expect(pc.run(2, "connect", link), "--yes")
	pc.expect(pc.run(1, "connect", hub.URL+"/vpn/pair#WRONG", "--yes"), "The code has expired")
	pc.expect(pc.run(2, "connect", "http://hub.example.com"), "does not look like")
	pc.expect(pc.run(2, "connect", hub.URL+"/vpn/login"), "--code")
	pc.expect(pc.run(1, "connect", "http://127.0.0.1:1"), "does not answer")
	if pc.state() != "" {
		t.Error("something is saved:", pc.state())
	}
	pc.expect(pc.run(0, "connect", link, "--yes"), "Амстердам, Варшава", "vpnhub on")
	pc.expect(pc.state(), `"lists":["banks","gov","ru"]`, `"ruApps":true`, `"user":"Мама"`, `"hubSites":true`)
	pc.run(0, "city", "варшава")
	pc.run(0, "on")

	// once more with the address and the code: it takes the place of the first one and its choices
	var before struct{ Hubs []struct{ ID, Token string } }
	_ = json.Unmarshal([]byte(pc.state()), &before)
	got := pc.json(0, "connect", hub.URL+"/vpn/login", "--code", "ABCD2345")
	if len(got["cities"].([]any)) != 2 || got["hub"].(map[string]any)["url"] != hub.URL+"/vpn" {
		t.Error(got)
	}
	if len(gone) != 1 || gone[0] != "Bearer "+before.Hubs[0].Token {
		t.Error("the hub still has the old device:", gone)
	}
	if text, _ := pc.v.store.Read("profile-" + before.Hubs[0].ID); text != "" || strings.Contains(pc.state(), before.Hubs[0].ID) {
		t.Error("the old connection is still here")
	}
	pc.expect(pc.state(), `"server":"s2"`)
	pc.expect(pc.run(3), "off")
	pc.expect(pc.run(0, "on"), "Варшава")
}

func TestTheAnswerOfTheBrowser(t *testing.T) {
	var s signIn
	const link = "vpnhub://signin?code=1"
	if s.pass(link) {
		t.Error("nobody waits")
	}
	if s.await() != "" || s.pass("https://example.com") || !s.pass(link) || s.await() != link || s.await() != "" {
		t.Error("the link does not arrive, or more than once")
	}
	s.pass(link)
	s.asked = time.Now().Add(-time.Minute)
	if s.await() != "" {
		t.Error("this link was for somebody else")
	}
}

func TestAnUpdateFromATerminal(t *testing.T) {
	v := opened(t, "https://hub.example.com")
	defer func(usual func(string) error) { startInstaller = usual }(startInstaller)
	installed := 0
	startInstaller = func(string) error { installed++; return nil }
	ask := func(method, args string) any {
		t.Helper()
		got, err := v.Handle(method, json.RawMessage(args))
		if err != nil {
			t.Error(err)
		}
		return got
	}
	ask("status", `"terminal"`)
	if v.asked.Load() != 0 {
		t.Error("the terminal is taken for a window, and the app would not update itself")
	}
	v.ready, v.readyVersion = "file", "2.0.0"
	ask("install", `"terminal"`)
	if installed != 1 {
		t.Error("nobody installs")
	}
	ask("status", "null") // a window is open: it installs and opens itself again
	v.ready = "file"
	done := make(chan struct{})
	go func() { defer close(done); ask("install", `"terminal"`) }()
	for !strings.Contains(ask("status", "null").(string), `"install":true`) {
		time.Sleep(10 * time.Millisecond)
	}
	ask("install", "null")
	<-done
	if installed != 2 {
		t.Error("installed", installed, "times")
	}
}

func TestATerminalWithoutTheService(t *testing.T) {
	if runtime.GOOS != "windows" {
		client.Path = filepath.Join(t.TempDir(), "none")
	}
	pc := &computer{t: t, io: cli.IO{}}
	if got := pc.json(1, "status"); got["error"].(map[string]any)["code"] != "no_service" {
		t.Error(got)
	}
	pc.expect(pc.run(1), "If there is no internet", map[bool]string{true: `vpnhub-service.exe" open`, false: "-service open"}[runtime.GOOS == "windows"])
	if _, err := net.Dial("unix", client.Path); err == nil {
		t.Error("somebody listens")
	}
	pc.run(0, "version")
	pc.run(0, "help")
}

func TestOwnWaysInATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.save(strings.Replace(pc.state(), `"active"`, `"own": [{"id": "own-abcd", "name": "Работа", "on": true, "networks": ["0.0.0.0/0"], "core": {}}], "ways": [
		{"set": "youtube", "server": "s2", "name": "Варшава"}, {"sites": ["wiki.example"], "server": "own-abcd", "name": "Работа"},
		{"set": "ai", "server": "s9", "name": "Рига"}, {"app": "/opt/player/", "title": "Player", "server": "s1", "proto": "outline"}], "active"`, 1))
	pc.core.ways = map[string]string{"s2": "ok", "s1/outline": "away"}
	if text := pc.run(3); strings.Contains(text, "YouTube") {
		t.Error("the VPN is off:", text)
	}
	pc.expect(pc.run(0, "on"), "The VPN is on")
	pc.expect(pc.run(0), "YouTube: through Варшава\n", "wiki.example: through Работа\n", "AI services: Рига does not answer, for now it goes the usual way",
		"Player: Амстердам does not answer")
	if got := len(pc.core.settings.Ways); got != 4 {
		t.Error("the core knows ", got)
	}
	pc.core.ownDown = "own-abcd"
	pc.expect(pc.run(0), "wiki.example: Работа does not answer, so it is closed")
	ways := pc.json(0)["ways"].([]any)
	states := ""
	for _, one := range ways {
		states += fmt.Sprint(one.(map[string]any)["state"], " ")
	}
	if states != "ok closed usual usual " || ways[3].(map[string]any)["protocol"] != "outline" || ways[0].(map[string]any)["city"].(map[string]any)["name"] != "Варшава" {
		t.Error(ways)
	}
	pc.expect(pc.run(0, "direct", "add", "m.wiki.example"), "it has a way of its own, which comes first. wiki.example: Работа")
	if text := pc.run(0, "direct", "add", "other.example"); strings.Contains(text, "own") {
		t.Error(text)
	}
}
