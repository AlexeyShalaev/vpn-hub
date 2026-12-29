package desktop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// What an assistant uses: it sees everything at once, shows a plan, carries it out and takes it back.

// used writes down traffic as if it was counted today.
func (pc *computer) used(vpn map[string]int64) {
	pc.t.Helper()
	day := map[string]map[string]int64{}
	for what, bytes := range vpn {
		day[what] = map[string]int64{"vpn": bytes}
	}
	text, _ := json.Marshal(map[string]any{time.Now().Format(time.DateOnly): day})
	if err := os.WriteFile(filepath.Join(pc.v.home, "usage.json"), text, 0o600); err != nil {
		pc.t.Fatal(err)
	}
}

func TestWhyFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.expect(pc.run(0, "why", "www.old.example"), "www.old.example: direct. old.example is in the list of vpnhub direct")
	pc.expect(pc.run(0, "why", "shop.example"), "direct", "the list of the hub")
	pc.expect(pc.run(0, "why", "any.example"), "any.example: through the VPN. There is no rule for it")
	pc.run(0, "ways", "add", "way.example", "--to", "warsaw")
	pc.run(0, "need", "youtube", "auto")
	pc.expect(pc.run(0, "why", "way.example", "youtube"), "through the city Варшава. Chosen for way.example", "www.youtube.com: through the VPN. YouTube finds its way itself")
	got := pc.json(0, "why", "way.example")["sites"].([]any)[0].(map[string]any)
	if got["way"] != "city" || got["rule"] != "way" || got["by"] != "way.example" || got["city"].(map[string]any)["id"] != "s2" {
		t.Error(got)
	}
	pc.run(2, "why")
	pc.run(2, "why", "not a site")
}

func TestAPlanChangesNothing(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "on")
	pc.save(strings.Replace(pc.state(), `"active"`, `"usage": true, "active"`, 1))
	pc.used(map[string]int64{"youtube": 3 << 30, "netflix": 1 << 30, "big.example": 1 << 30, "-": 5, "app:game.exe": 7})
	before, starts := pc.state(), pc.core.starts
	text := pc.run(0, "plan", "need youtube direct", "vpnhub direct add big.example", "direct add old.example", "ways add netflix.com --to warsaw", "city warsaw")
	pc.expect(text, "it is like that already", "5.0 GB went through the VPN, with these rules it would be 1.0 GB", "YouTube, 3.0 GB: through the VPN → direct",
		"Netflix, 1.0 GB: through the VPN → through the city Варшава", "connects again")
	got := pc.json(0, "plan", "need youtube direct")
	if got["reconnects"] != false || len(got["moves"].([]any)) != 1 || got["vpnBytesAfter"].(float64) != 2<<30+12 {
		t.Error(got)
	}
	if pc.state() != before || pc.core.starts != starts {
		t.Error("the plan has changed something")
	}
	for _, wrong := range []string{"off", "traffic forget", "settings count-traffic off", "need youtube check", "need youtube sideways", `ways add "a`, "city nowhere", "direct add -"} {
		pc.expect(pc.run(2, "plan", "direct add new.example", wrong), "command 2, “"+wrong+"”")
	}
	pc.run(2, "plan")
	if pc.state() != before {
		t.Error("a wrong plan has changed something")
	}
}

func TestAPlanIsCarriedOutAndTakenBack(t *testing.T) {
	pc := newComputer(t)
	pc.at(http.NewServeMux())
	pc.run(0, "on")
	before, starts := pc.saved(), pc.core.starts
	steps := []string{"apply", "need youtube direct", "direct add new.example", "settings block-ads on", "ways add way.example --to warsaw", "city warsaw"}
	pc.run(2, steps...) // nobody has agreed
	if fmt.Sprint(pc.saved()) != fmt.Sprint(before) {
		t.Error("changed without a consent")
	}
	pc.expect(pc.run(0, append(steps, "--yes")...), "vpnhub undo")
	if got := pc.core.settings; pc.core.starts != starts+1 || got.Server != "s2" || !got.NoAds || got.Services["youtube"] != "direct" || len(got.Ways) != 1 {
		t.Error(pc.core.starts-starts, got)
	}
	if text, _ := pc.v.store.Read("last-plan"); text == "" || regexp.MustCompile("secret-token|secret-password").MatchString(text) {
		t.Error("what is kept for later:", text)
	}
	pc.run(0, "direct", "add", "later.example")
	if got := pc.json(0, "undo")["undone"].([]any); len(got) != 5 {
		t.Error(got)
	}
	after := pc.saved()
	if got := fmt.Sprint(after["sites"]); got != "[later.example old.example]" {
		t.Error(got)
	}
	if after["noAds"] == true || pc.hub()["server"] != "" || pc.hub()["token"] != "secret-token" || len(texts(after["ways"])) != 0 || fmt.Sprint(after["services"]) != "map[]" && after["services"] != nil {
		t.Error(after)
	}
	if got := fmt.Sprint(after["shared"].(map[string]any)["unsent"]); got != "[youtube]" { // the other devices hear about it too
		t.Error(got)
	}
	pc.expect(pc.run(1, "undo"), "nothing to go back to")
	pc.expect(pc.state(), `"future":{"kept":1.50}`)

	starts = pc.core.starts
	pc.expect(pc.run(0, "apply", "direct add old.example", "--yes"), "nothing to change")
	if pc.core.starts != starts {
		t.Error("connected again for nothing")
	}
}

func TestAPlanThatBreaksTheInternetIsTakenBack(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "on")
	before := pc.saved()
	pc.core.mu.Lock()
	pc.core.deaf = "s2"
	pc.core.mu.Unlock()
	pc.expect(pc.run(1, "apply", "city warsaw", "direct add new.example", "--yes", "--timeout", "1"), "everything is as before")
	after := pc.saved()
	if fmt.Sprint(after["hubs"], after["sites"]) != fmt.Sprint(before["hubs"], before["sites"]) || pc.core.settings.Server != "" {
		t.Error(after)
	}
}

func TestASnapshot(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "on")
	pc.save(strings.Replace(pc.state(), `"active"`, `"usage": true, "dns": "https://dns.example.com/my-name", "own": [{"id": "own-abcd", "name": "Дом", "on": false, "networks": ["10.0.0.0/8"], "core": {"private-key": "secret-password"}}], "active"`, 1))
	pc.used(map[string]int64{"youtube": 3, "old.example": 2, "-": 5})
	pc.core.visits = []map[string]string{{"id": "1", "site": "old.example", "way": "DIRECT"}}
	pc.run(0, "need", "youtube", "auto")
	text := pc.run(0, "snapshot")
	for _, secret := range []string{"hub.example.com", "192.0.2.", "my-name"} {
		if strings.Contains(text, secret) {
			t.Error("a snapshot tells", secret)
		}
	}
	got := pc.json(0, "snapshot")
	items := got["traffic"].(map[string]any)["items"].([]any)
	if first, second := items[1].(map[string]any), items[2].(map[string]any); first["id"] != "youtube" || first["goes"] != "vpn" || first["rule"] != "service" || second["goes"] != "direct" || second["by"] != "old.example" {
		t.Error(items)
	}
	if open := got["connections"].(map[string]any)["connections"].([]any)[0].(map[string]any); open["way"] != "direct" || open["rule"] != "site" {
		t.Error(open)
	}
	if set := got["settings"].(map[string]any); set["dns"] != "own" || set["block-ads"] != "off" || got["status"].(map[string]any)["working"] != true || len(got["cities"].(map[string]any)["cities"].([]any)) != 3 {
		t.Error(got)
	}
	pc.save(`{}`)
	pc.run(0, "off")
	pc.run(0, "snapshot") // also without a hub
}

// The instructions may name only what is there.
func TestTheInstructionsForAnAssistant(t *testing.T) {
	pc := newComputer(t)
	known, options := map[string]bool{}, map[string]bool{"--json": true}
	for _, one := range pc.json(0, "help")["commands"].([]any) {
		one := one.(map[string]any)
		known[one["name"].(string)] = true
		for _, option := range one["options"].([]any) {
			options[option.(string)] = true
		}
	}
	for _, one := range pc.json(0, "settings")["settings"].([]any) {
		known["settings "+one.(map[string]any)["name"].(string)] = true
	}
	for _, language := range []string{"en", "ru"} {
		pc.io.Language, pc.io.Terminal = language, true
		text := pc.run(0, "ai")
		pc.expect(text, "vpnhub snapshot --json", "- `vpnhub undo`", "need youtube auto")
		for _, found := range regexp.MustCompile("`vpnhub ([a-z]+)( [a-z-]+)?").FindAllStringSubmatch(text, -1) {
			if !known[found[1]] || found[1] == "settings" && found[2] != "" && !known["settings"+found[2]] {
				t.Error("no such command:", found[0])
			}
		}
		for _, found := range regexp.MustCompile("`settings ([a-z-]+)").FindAllStringSubmatch(text, -1) {
			if !known["settings "+found[1]] {
				t.Error("no such setting:", found[1])
			}
		}
		for _, found := range regexp.MustCompile("--[a-z]+").FindAllString(text, -1) {
			if !options[found] {
				t.Error("no such option:", found)
			}
		}
	}
}
