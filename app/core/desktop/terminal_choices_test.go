package desktop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Everything that the window can change, the terminal can change too: people let scripts and assistants do it.

func (pc *computer) saved() map[string]any {
	pc.t.Helper()
	out := map[string]any{}
	if err := json.Unmarshal([]byte(pc.state()), &out); err != nil {
		pc.t.Fatal(err)
	}
	return out
}

func (pc *computer) hub() map[string]any { return pc.saved()["hubs"].([]any)[0].(map[string]any) }

func TestTheTerminalKnowsEveryChoiceOfTheWindow(t *testing.T) {
	text, err := os.ReadFile("../../lib/model.dart")
	if err != nil {
		t.Fatal(err)
	}
	keys := regexp.MustCompile(`'(\w+)':`)
	named := func(from string) (found []string) {
		_, body, _ := strings.Cut(string(text), "\nclass "+from)
		_, body, _ = strings.Cut(body, "Map<String, dynamic> toJson() => {")
		body, _, _ = strings.Cut(body, "};")
		for _, one := range keys.FindAllStringSubmatch(body, -1) {
			found = append(found, one[1])
		}
		return found
	}
	window := slices.Concat(named("AppModel "), named("Tuning "))
	if len(window) < 30 {
		t.Fatal("lib/model.dart looks different now:", window)
	}

	// a choice that a command of its own changes, or why there is none
	other := map[string]string{
		"hubs": "connect, city, auto, through, protocols", "alone": "the same without a hub", "active": "city", "sites": "direct", "inside": "direct", "vpnSites": "only",
		"allowed": "allow", "services": "need", "shared": "shared", "ways": "ways", "own": "import, own", "subs": "import, subs", "advice": "advice",
		"ruApps": "only on a phone", "appsInside": "only on a phone", "news": "a message in the window",
		"apps": "programs", "vpnApps": "programs", "leftVpns": "others", "quiet": "advice",
	}
	pc := newComputer(t)
	changed := map[string]bool{}
	for _, one := range pc.json(0, "settings")["settings"].([]any) {
		one := one.(map[string]any)
		name, now := one["name"].(string), one["value"].(string)
		next := map[string]string{
			"dns": "9.9.9.9", "packet-size": "1280", "download-mbit": "100", "upload-mbit": "50", "proxy-port": "12080", "guests-port": "12090", "own-pause": "25", "hotkey": "ctrl+shift+k",
		}[name]
		if next == "" {
			values := one["values"].([]any)
			next = values[slices.IndexFunc(values, func(value any) bool { return value != now })].(string)
		}
		before := pc.saved()
		if got := pc.json(0, "settings", name, next); got["value"] != next {
			t.Error(name, next, got)
		}
		for key, value := range pc.saved() {
			if fmt.Sprint(before[key]) != fmt.Sprint(value) {
				changed[key] = true
			}
		}
		if got := pc.json(0, "settings", name, "usual"); got["value"] != one["usual"] {
			t.Error(name, "usual", got)
		}
	}
	for _, key := range window {
		if !changed[key] && other[key] == "" {
			t.Errorf("the window saves %q, but no command of the terminal changes it: add a line to cli/settings.go", key)
		}
	}
}

func TestSettingsFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "settings", "block-ads", "on")
	pc.run(0, "settings", "home-network", "off")
	if pc.core.starts != 0 {
		t.Error("a VPN that was off was started")
	}
	pc.run(0, "on")
	starts := pc.core.starts
	pc.expect(pc.run(0, "settings", "autostart", "ВЫКЛ"), "autostart: off")
	pc.run(0, "settings", "block-ads", "on")
	if pc.core.starts != starts {
		t.Error("the VPN connected again for nothing")
	}
	pc.expect(pc.run(0, "settings", "dns", "tls://dns.example.com"), "dns: tls://dns.example.com")
	if got := pc.core.settings; pc.core.starts != starts+1 || got.DNS != "tls://dns.example.com" || got.LAN || !got.NoAds {
		t.Error("the running VPN has:", got)
	}
	pc.expect(pc.run(0, "settings", "dns"), "tls://dns.example.com\n")
	pc.run(0, "settings", "direct-russian", "off")
	if got := fmt.Sprint(pc.saved()["lists"]); got != "[banks]" {
		t.Error(got)
	}
	pc.run(0, "settings", "direct-hub", "off")
	if pc.hub()["hubSites"] != false {
		t.Error(pc.hub())
	}
	pc.expect(pc.state(), `"future":{"kept":1.50}`)

	pc.expect(pc.run(2, "settings", "nonsense"), "no such setting", "vpnhub settings")
	pc.expect(pc.run(2, "settings", "dns", "no dns"), "tls://dns.example.com")
	pc.expect(pc.run(2, "settings", "packet-size", "20"), "from 1000 to 1500")
	pc.expect(pc.run(2, "settings", "block-ads", "maybe"), "on, off")
	pc.expect(pc.run(2, "settings", "hotkey", "k"), "ctrl+alt+v")
	pc.expect(pc.run(2, "settings", "block-ads", "on", "off"), "too much")

	pc.expect(pc.run(0, "__complete", "settings", "block"), "block-ads\nblock-fraud\n")
	pc.expect(pc.run(0, "__complete", "settings", "looks-like", ""), "chrome\n", "usual\n")
}

func TestTheProxyFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.save(strings.Replace(pc.state(), `, "proxy": {"on": false, "port": 11080, "password": "secret-password"}`, "", 1))
	pc.run(0, "settings", "proxy", "on")
	proxy := pc.saved()["proxy"].(map[string]any)
	if password, _ := proxy["password"].(string); len(password) != 20 || proxy["on"] != true || proxy["port"] != 11080.0 {
		t.Error(proxy)
	} else if strings.Contains(pc.run(0, "settings"), password) {
		t.Error("the terminal tells the password")
	}
}

func TestServicesFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.at(http.NewServeMux()) // an old hub: the lines wait for a newer one
	pc.run(0, "on")
	starts := pc.core.starts
	pc.expect(pc.run(0, "need", "https://www.youtube.com/watch", "direct"), "YouTube: direct", "not checked yet")
	pc.expect(pc.run(0, "need", "unknown.example", "auto"), "unknown.example: by itself, now through the VPN")
	saved := pc.saved()
	if got := fmt.Sprint(saved["services"]); got != "map[unknown.example:auto youtube:direct]" {
		t.Error(got)
	}
	// the window sends these to the hub, see Shared in lib/shared.dart
	shared := saved["shared"].(map[string]any)
	if got := fmt.Sprint(shared["unsent"], shared["on"]); got != "[unknown.example youtube] true" || shared["at"].(map[string]any)["youtube"].(float64) < 1e9 {
		t.Error(shared)
	}
	first := shared["at"].(map[string]any)["youtube"].(float64)
	pc.run(0, "need", "youtube", "vpn")
	if got := pc.saved()["shared"].(map[string]any)["at"].(map[string]any)["youtube"].(float64); got <= first {
		t.Error("two changes in one second look the same")
	}
	if pc.core.starts != starts {
		t.Error("connected again")
	}
	got := pc.json(0, "need", "youtube")
	if got["id"] != "youtube" || got["kind"] != "video" || got["way"] != "vpn" || got["now"] != "vpn" || got["withoutVpn"] != nil || len(got["sites"].([]any)) < 3 {
		t.Error(got)
	}
	pc.run(0, "need", "youtube", "usual")
	if got := pc.json(0, "need")["needs"].([]any); len(got) != 1 || got[0].(map[string]any)["id"] != "unknown.example" {
		t.Error(got)
	}
	if got := pc.json(0, "need", "youtube"); got["way"] != nil || got["now"] != nil {
		t.Error(got)
	}
	pc.run(2, "need", "nonsense", "vpn")
	pc.run(2, "need", "youtube", "sideways")
	pc.expect(pc.run(0, "__complete", "need", "youtube", ""), "vpn\ndirect\nauto\nusual\ncheck\n")
}

func TestTrafficFromATerminal(t *testing.T) {
	pc := newComputer(t)
	if got := pc.json(0, "traffic"); got["counting"] != false || got["days"] != 30.0 || got["from"] != nil || len(got["items"].([]any)) != 0 {
		t.Error(got)
	}
	pc.save(strings.Replace(pc.state(), `"active"`, `"advice": {"id": "youtube"}, "active"`, 1))
	pc.run(0, "settings", "count-traffic", "on")
	pc.run(0, "traffic", "forget")
	if _, left := pc.saved()["advice"]; left || pc.saved()["usage"] != true {
		t.Error(pc.state())
	}
	pc.run(2, "traffic", "31")
	pc.run(2, "traffic", "much")

	pc.run(0, "on")
	pc.core.visits = []map[string]string{{"id": "1", "site": "one.example", "way": "s1/outline"}, {"id": "2", "site": "one.example", "way": "s1/outline"}, {"id": "3", "site": "two.example", "way": "DIRECT"}}
	got := pc.json(0, "connections")["connections"].([]any)
	if len(got) != 2 || got[0].(map[string]any)["way"] != "vpn" || got[0].(map[string]any)["city"].(map[string]any)["id"] != "s1" || got[1].(map[string]any)["way"] != "direct" {
		t.Error(got)
	}
	pc.expect(pc.run(0, "connections"), "one.example\tVPN, Амстердам\t0 B\n", "two.example\tdirect")
}

func TestClosedAndAllowedSitesFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "on")
	starts := pc.core.starts
	if got := pc.run(0, "allow", "add", "https://Ads.example/x", "two.example"); got != "ads.example\ntwo.example\n" {
		t.Error(got)
	}
	pc.run(0, "allow", "remove", "two.example")
	if got := pc.json(0, "blocked"); got["ads"] != false || got["fraud"] != true || fmt.Sprint(got["allowed"]) != "[ads.example]" {
		t.Error(got)
	}
	pc.run(0, "only", "add", "one.example")
	if pc.core.starts != starts {
		t.Error("connected again for nothing")
	}
	pc.run(0, "settings", "only-chosen", "on")
	pc.run(0, "only", "add", "two.example")
	if got := pc.core.settings; pc.core.starts != starts+2 || !got.OnlySites {
		t.Error("the running VPN has:", got)
	}
	if got := pc.json(0, "only"); got["on"] != true || fmt.Sprint(got["sites"]) != "[two.example one.example]" {
		t.Error(got)
	}
	pc.expect(pc.run(1, "direct", "add", "three.example"), "vpnhub settings only-chosen off")
	pc.run(2, "allow", "add")
	pc.run(2, "only", "take", "one.example")
	pc.expect(pc.run(0, "__complete", "only", "remove", "o"), "one.example\n")
}

func TestTheAutomaticChoiceFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "on")
	starts := pc.core.starts
	if got := pc.run(0, "auto", "order", "варшава"); !strings.HasPrefix(got, "Варшава\t") {
		t.Error(got)
	}
	pc.run(0, "auto", "off", "амс")
	if got := pc.core.settings; pc.core.starts != starts+2 || !slices.Equal(got.Order, []string{"s2", "s1", "s3"}) || !slices.Equal(got.Skipped, []string{"s1"}) {
		t.Error("the running VPN has:", got)
	}
	pc.expect(pc.run(1, "auto", "off", "варшава", "вена"), "at least one")
	got := pc.json(0, "auto")
	if cities := got["cities"].([]any); got["chosen"] != true || cities[1].(map[string]any)["on"] != false || cities[2].(map[string]any)["ready"] != false {
		t.Error(got)
	}
	pc.run(0, "auto", "reset")
	if got := pc.hub(); fmt.Sprint(got["order"], got["skipped"]) != "[] []" {
		t.Error(got)
	}
	pc.run(2, "auto", "order")
	pc.run(2, "auto", "reset", "варшава")
	pc.run(2, "auto", "sideways", "варшава")
}

func TestAnotherServerFirstFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "city", "амстердам")
	pc.run(0, "on")
	if got := pc.run(0, "through"); got != "off\n" {
		t.Error(got)
	}
	pc.expect(pc.run(0, "through", "warsaw"), "Варшава")
	if got := pc.core.settings.Through; got != "s2" {
		t.Error("the running VPN has:", got)
	}
	if got := pc.json(0, "through", "auto"); got["on"] != true || got["auto"] != true || got["city"] != nil {
		t.Error(got)
	}
	pc.expect(pc.run(2, "through", "амстердам"), "cannot stand first")
	pc.run(1, "through", "вена")
	pc.run(0, "through", "off")
	if got := pc.hub()["through"]; got != "" {
		t.Error(got)
	}
}

func TestOwnWaysAreMadeInATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.save(strings.Replace(pc.state(), `"active"`, `"own": [{"id": "own-abcd", "name": "Работа", "on": false, "networks": ["0.0.0.0/0"], "core": {}}], "ways": [
		{"id": "a", "app": "/opt/player/", "title": "Player", "server": "s1", "proto": "", "later": 1}], "active"`, 1))
	pc.run(0, "on")
	pc.expect(pc.run(0, "ways", "add", "youtube", "one.example", "https://two.example/x", "--to", "варш"), "YouTube: ", "one.example, two.example: ")
	pc.run(0, "ways", "add", "three.example", "--to", "s2")
	pc.run(0, "ways", "add", "one.example", "youtube", "--to", "амстердам", "--protocol", "outline")
	got := pc.core.settings.Ways
	if len(got) != 4 || got[1].Server != "s2" || !slices.Equal(got[1].Sites, []string{"two.example", "three.example"}) ||
		got[2].Set != "youtube" || got[2].Server != "s1" || got[2].Proto != "outline" || !slices.Equal(got[3].Sites, []string{"one.example"}) {
		t.Errorf("the running VPN has: %+v", got)
	}
	pc.expect(pc.state(), `"later":1`)
	pc.run(0, "ways", "add", "ai", "--to", "Работа")
	if file := pc.saved()["own"].([]any)[0].(map[string]any); file["on"] != true {
		t.Error("the file is still off:", file)
	}
	if got := pc.json(0, "ways")["ways"].([]any); len(got) != 5 || got[4].(map[string]any)["set"] != "ai" {
		t.Error(got)
	}
	pc.run(0, "ways", "remove", "youtube", "player", "two.example", "ai")
	if got := pc.run(0, "ways"); strings.Count(got, "\n") != 2 || strings.Contains(got, "two.example") {
		t.Error(got)
	}
	pc.expect(pc.run(0, "ways", "add", "spotify", "four.example", "--to", "s2"), "Spotify: Варшава", "three.example, four.example: ")
	pc.run(0, "ways", "add", "five.example", "--to", "s2")
	if got := pc.core.settings.Ways; !slices.Contains(got[2].Sites, "scdn.co") || slices.Contains(got[2].Sites, "five.example") {
		t.Errorf("a service with its sites: %+v", got)
	}
	pc.run(0, "ways", "remove", "spotify")
	if got := pc.run(0, "ways"); strings.Contains(got, "Spotify") || !strings.Contains(got, "five.example") {
		t.Error(got)
	}
	pc.run(1, "ways", "remove", "none.example")
	pc.run(2, "ways", "add", "youtube")
	pc.run(2, "ways", "add", "youtube", "--to", "луна")
	pc.run(1, "ways", "add", "youtube", "--to", "вена")
	pc.run(2, "ways", "add", "youtube", "--to", "амстердам", "--protocol", "xray")
}
