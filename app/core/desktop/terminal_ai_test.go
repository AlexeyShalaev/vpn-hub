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
	if got := pc.json(0, "plan", "direct add new.example", "need youtube direct", "settings home-network off"); got["reconnects"] != false {
		t.Error("a site does not need a new connection:", got)
	}
	if got := pc.json(0, "plan", "direct add new.example", "city warsaw"); got["reconnects"] != true {
		t.Error("another city needs one:", got)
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

// talk gives the answers of the MCP server by the ids of the requests.
func (pc *computer) talk(options []string, lines ...string) map[string]map[string]any {
	pc.t.Helper()
	pc.io.In = strings.NewReader(strings.Join(lines, "\n") + "\n")
	out := map[string]map[string]any{}
	for line := range strings.Lines(pc.run(0, append([]string{"mcp"}, options...)...)) {
		var one map[string]any
		if err := json.Unmarshal([]byte(line), &one); err != nil || one["jsonrpc"] != "2.0" {
			pc.t.Errorf("not an answer: %s", line)
		}
		out[fmt.Sprint(one["id"])] = one
	}
	return out
}

const modern = `"_meta": {"io.modelcontextprotocol/protocolVersion": "2026-07-28", "io.modelcontextprotocol/clientCapabilities": {}}`

func TestTheMCPServer(t *testing.T) {
	pc := newComputer(t)
	pc.run(0, "on")
	starts := pc.core.starts
	call := func(id int, name, arguments string) string {
		return fmt.Sprintf(`{"jsonrpc": "2.0", "id": %d, "method": "tools/call", "params": {"name": %q, "arguments": %s, %s}}`, id, name, arguments, modern)
	}
	got := pc.talk(nil,
		`{"jsonrpc": "2.0", "id": "d", "method": "server/discover", "params": {`+modern+`}}`,
		`{"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {`+modern+`}}`,
		call(2, "why", `{"sites": ["old.example"]}`),
		call(3, "plan", `{"commands": ["direct add new.example"]}`),
		call(4, "apply", `{"commands": ["direct add new.example", "settings block-ads on"]}`),
		call(5, "apply", `{"commands": ["off"]}`),
		call(6, "why", `{}`),
		call(7, "why", `{"sites": ["--json"]}`),
		call(8, "format", `{}`),
		call(9, "snapshot", `{}`),
		call(10, "guide", `{}`),
		call(11, "switch", `{"to": "off"}`),
		`{"jsonrpc": "2.0", "id": 12, "method": "resources/list", "params": {`+modern+`}}`,
		`{"jsonrpc": "2.0", "id": 13, "method": "tools/list", "params": {"_meta": {"io.modelcontextprotocol/protocolVersion": "2030-01-01"}}}`,
		`{"jsonrpc": "2.0", "id": 14, "method": "tools/list", "params": {"_meta": {"io.modelcontextprotocol/protocolVersion": "2026-07-28"}}}`,
		`nonsense`,
	)
	result := func(id string) map[string]any { out, _ := got[id]["result"].(map[string]any); return out }
	text := func(id string) string { return result(id)["content"].([]any)[0].(map[string]any)["text"].(string) }
	code := func(id string) any { out, _ := got[id]["error"].(map[string]any); return out["code"] }
	if d := result("d"); fmt.Sprint(d["supportedVersions"]) != "[2026-07-28]" || d["resultType"] != "complete" || d["cacheScope"] != "private" || d["ttlMs"] == nil {
		t.Error(got["d"])
	}
	if tools := result("1")["tools"].([]any); len(tools) != 11 {
		t.Error(tools)
	}
	pc.expect(text("2"), `"rule":"site"`)
	pc.expect(text("3"), `"changes":true`)
	pc.expect(text("4"), `"applied":true`)
	pc.expect(text("5"), "bad_plan")
	pc.expect(text("9"), `"block-ads":"on"`)
	pc.expect(text("10"), "vpnhub why <site>")
	if strings.Contains(fmt.Sprint(got), "hub.example.com") {
		t.Error("the tools tell the address of the hub")
	}
	for id, wrong := range map[string]bool{"2": false, "4": false, "5": true, "6": true, "7": true, "9": false, "11": false} {
		if result(id)["isError"] != wrong || result(id)["resultType"] != "complete" {
			t.Error(got[id])
		}
	}
	if code("8") != -32602.0 || code("12") != -32601.0 || code("13") != -32022.0 || code("14") != -32602.0 || code("<nil>") != -32700.0 {
		t.Error(got)
	}
	if state, _ := pc.v.now(); state != off || pc.core.starts != starts+1 || pc.saved()["noAds"] != true {
		t.Error("the tools did not do their work:", state, pc.core.starts-starts)
	}
}

func TestAnOlderMCPClient(t *testing.T) {
	pc := newComputer(t)
	got := pc.talk([]string{"--read-only"},
		`{"jsonrpc": "2.0", "id": 0, "method": "server/discover"}`,
		`{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "old", "version": "1"}}}`,
		`{"jsonrpc": "2.0", "method": "notifications/initialized"}`,
		`{"jsonrpc": "2.0", "method": "notifications/cancelled", "params": {"requestId": 5}}`,
		`{"jsonrpc": "2.0", "id": 2, "method": "tools/list"}`,
		`{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": {"name": "apply", "arguments": {"commands": ["direct add new.example"]}}}`,
		`{"jsonrpc": "2.0", "id": 4, "method": "ping"}`,
		`{"jsonrpc": "2.0", "id": 5, "method": "ping"}`,
		`{"jsonrpc": "2.0", "id": 6, "method": "initialize", "params": {"protocolVersion": "1999-01-01"}}`,
	)
	first := got["1"]["result"].(map[string]any)
	if first["protocolVersion"] != "2025-06-18" || first["serverInfo"].(map[string]any)["name"] != "vpnhub" || first["resultType"] != nil || got["6"]["result"].(map[string]any)["protocolVersion"] != "2025-11-25" {
		t.Error(got)
	}
	for _, one := range got["2"]["result"].(map[string]any)["tools"].([]any) {
		if one.(map[string]any)["annotations"].(map[string]any)["readOnlyHint"] != true {
			t.Error("not only for looking:", one)
		}
	}
	if got["0"]["error"] == nil || got["3"]["error"] == nil || got["4"]["result"] == nil || got["5"] != nil {
		t.Error(got)
	}
}

func TestAChatThatRunsNothing(t *testing.T) {
	pc := newComputer(t)
	pc.io.Language = "ru"
	text := pc.json(0, "ai", "--chat")["guide"].(string)
	pc.expect(text, "Команды выполнять ты здесь не можешь", "vpnhub plan", "```json\n{", "Амстердам", "old.example")
	if strings.Contains(text, "hub.example.com") || strings.Contains(text, "192.0.2") {
		t.Error("it tells an address")
	}
	pc.io.In = strings.NewReader("Вот что я советую:\r\n\r\n```\r\nneed youtube direct\r\nvpnhub city warsaw\r\n```\r\n")
	pc.expect(pc.run(0, "plan", "-"), "need youtube direct", "city warsaw")
}

// The window makes its plans with the command line, which its helper carries out.
func TestTheWindowUsesTheCommandLine(t *testing.T) {
	pc := newComputer(t)
	ask := func(in string, args ...string) (out map[string]any) {
		t.Helper()
		text, _ := json.Marshal(map[string]any{"args": args, "in": in, "language": "ru"})
		got, err := terminal(text, "1.2.3")
		if err == nil {
			err = json.Unmarshal(got, &out)
		}
		if err != nil {
			t.Fatal(string(got), err)
		}
		return out
	}
	if got := ask("```\nneed youtube direct\n```", "plan", "-"); len(got["commands"].([]any)) != 1 || got["reconnects"] != false {
		t.Error(got)
	}
	if got := ask("hello", "plan", "-"); !strings.Contains(got["error"].(map[string]any)["message"].(string), "в план входят только") {
		t.Error(got)
	}
	if got := ask("need youtube direct", "apply", "-", "--yes"); got["applied"] != true {
		t.Error(got)
	}
	pc.expect(pc.state(), `"youtube":"direct"`)
	if got := ask("", "undo"); len(got["undone"].([]any)) != 1 {
		t.Error(got)
	}
}

func TestWhereASiteOpens(t *testing.T) {
	pc := newComputer(t)
	before := pc.state()
	pc.core.opens = map[string]string{"-": `"result": "closed", "why": "frozen"`, "s1/outline": `"result": "refuses", "ms": 30`, "s2/outline": `"result": "opens", "ms": 210`}
	text := pc.run(0, "compare", "bank.example")
	pc.expect(text, "bank.example:", "Without the VPN\topens, but stands still", "Варшава\topens, 210 ms", "Амстердам\topens, but does not let you in")
	if strings.Index(text, "Варшава") > strings.Index(text, "Амстердам") || strings.Contains(text, "Вена") {
		t.Error("the best comes first, and only what is ready:", text)
	}
	got := pc.json(0, "compare", "youtube")
	if got["id"] != "youtube" || got["withoutVpn"].(map[string]any)["why"] != "frozen" || got["cities"].([]any)[0].(map[string]any)["protocol"] != "outline" {
		t.Error(got)
	}
	pc.core.opens["s2/outline"] = `"result": "unsure", "why": "network"`
	pc.expect(pc.run(1, "compare", "bank.example"), "Варшава\tthe city does not answer")
	pc.io.Terminal = true
	pc.core.opens["-"] = `"result": "opens", "ms": 5`
	pc.expect(pc.run(0, "compare", "bank.example"), "vpnhub need bank.example auto")
	pc.run(2, "compare")
	pc.run(2, "compare", "akamai")
	pc.run(2, "compare", "nonsense")
	if pc.state() != before {
		t.Error("something has changed")
	}
}
