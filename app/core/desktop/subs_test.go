package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const linkOfAList = "https://seller.example/sub/secret-link"

func TestSubscriptionsFromATerminal(t *testing.T) {
	pc := newComputer(t)
	city := func(name, key string) map[string]any {
		return map[string]any{
			"name": name, "item": name, "networks": []string{"0.0.0.0/0"}, "names": []string{}, "dns": []string{},
			"core": map[string]any{"type": "trojan", "server": strings.ToLower(name) + ".example.com", "port": 443, "password": key},
		}
	}
	list := map[string]any{
		"title": "Продавец", "list": []any{city("Berlin", "key-1"), city("Riga", "key-1"), city("Riga 2", "key-1")},
		"skipped": []any{map[string]any{"name": "Oslo", "why": map[string]string{"ru": "Не умеет", "en": "Cannot"}}},
		"used":    1 << 30, "limit": 10 << 30, "expires": 1900000000, "site": "https://seller.example", "support": "",
	}
	usual := loadOwn
	t.Cleanup(func() { loadOwn = usual })
	loadOwn = func(text string) string {
		var ask struct {
			URL string
			Own []map[string]any
		}
		if err := json.Unmarshal([]byte(text), &ask); err != nil || ask.URL != linkOfAList {
			t.Error("asked for", text, err)
		}
		// the files that came before get what the list has now
		answer, gone, changed := map[string]any{}, []string{}, []string{}
		for key, value := range list {
			answer[key] = value
		}
		for _, file := range ask.Own {
			id, _ := file["id"].(string)
			found := false
			for _, one := range list["list"].([]any) {
				if one := one.(map[string]any); one["item"] == file["item"] {
					found = true
					if one["core"].(map[string]any)["password"] != file["core"].(map[string]any)["password"] {
						changed = append(changed, id)
					}
					file["core"] = one["core"]
				}
			}
			if !found {
				gone = append(gone, id)
			}
		}
		answer["own"], answer["gone"], answer["changed"] = ask.Own, gone, changed
		out, _ := json.Marshal(answer)
		return string(out)
	}
	run := func(want int, args ...string) string {
		t.Helper()
		out := pc.run(want, args...)
		if strings.Contains(out, "key-") || strings.Contains(out, "secret-link") {
			t.Error("a secret is printed:", out)
		}
		return out
	}
	pc.expect(run(0, "subs"), "")
	pc.expect(run(2, "subs", "update", "x"), "no subscriptions yet")
	pc.expect(run(2, "import", linkOfAList, "--servers", "Paris"), "no such server: paris", "Berlin, Riga, Riga 2")
	pc.expect(run(0, "import", linkOfAList, "--servers", "berlin, Riga"), "New cities: Berlin, Riga", "vpnhub city Berlin", "Oslo: Cannot")
	pc.expect(run(1, "import", linkOfAList), "already: Продавец")
	pc.expect(run(0, "subs"), "Продавец", "1.0 GB of 10 GB", "2030-03-17", "Berlin, Riga\n")
	pc.expect(run(0, "cities"), "Berlin", "Riga")
	run(0, "city", "Riga")
	run(0, "on")
	if got := pc.core.settings.Own; len(got) != 2 || got[1].Core["password"] != "key-1" {
		t.Fatal("the running VPN has:", got)
	}

	// the list has new keys and lost a server
	starts := pc.core.starts
	pc.expect(run(0, "subs", "update"), "the keys are the same")
	if pc.core.starts != starts {
		t.Error("the VPN connected again for nothing")
	}
	list["list"] = []any{city("Riga", "key-2"), city("Riga 2", "key-1")}
	pc.expect(run(0, "subs", "update", "прод"), "new keys: 1")
	if got := pc.core.settings.Own; pc.core.starts != starts+1 || got[1].Core["password"] != "key-2" || got[0].Core["password"] != "key-1" {
		t.Error("the running VPN has:", got)
	}
	pc.expect(run(0, "subs"), "Berlin (no longer in the list), Riga")
	if got := pc.json(0, "subs")["subs"].([]any)[0].(map[string]any); got["name"] != "Продавец" || len(got["gone"].([]any)) != 1 || got["limitBytes"] != float64(10<<30) || got["updated"] == nil {
		t.Error(got)
	}

	pc.expect(run(0, "subs", "servers", "Продавец"), "Riga\ttrojan\tyes\n", "Riga 2\ttrojan\tno\n")
	if got := pc.json(0, "subs", "servers", "Продавец"); len(got["servers"].([]any)) != 2 || len(got["skipped"].([]any)) != 1 {
		t.Error(got)
	}
	run(0, "subs", "servers", "Продавец", "--servers", "Riga 2")
	if got := pc.core.settings; got.Server != "" || strings.Contains(pc.state(), "key-2") {
		t.Error("the city is gone, but it is chosen:", got.Server, pc.state())
	}
	pc.expect(run(0, "subs", "rename", "Продавец", "--name", "Работа"), "Работа", "Berlin (no longer in the list), Riga 2")
	run(2, "subs", "rename", "Работа")
	if got := pc.json(0, "own")["own"].([]any)[0].(map[string]any); got["subscription"] != "Работа" || got["city"] != true {
		t.Error(got)
	}
	pc.expect(pc.run(0, "backup", "save", "-"), "vpnHubSettings")
	if text := run(0, "backup", "save", "-"); strings.Contains(text, "seller.example") {
		t.Error("the file with settings has the link:", text)
	}
	pc.expect(run(2, "subs", "remove", "Работа"), "--yes")
	pc.expect(run(0, "subs", "remove", "Работа", "--yes"), "removed")
	pc.expect(pc.state(), `"subs":[]`, `"own":[]`)

	// what is wrong with a list is told, and a list may stand in a file
	list["error"] = map[string]string{"ru": "Ссылка не открывается", "en": "The link does not open"}
	pc.expect(run(1, "import", linkOfAList), "The link does not open")
	file := filepath.Join(t.TempDir(), "keys.txt")
	keys := ""
	for _, name := range []string{"A", "B", "C", "D", "E", "F"} {
		keys += "trojan://key-9@vpn.example.com:443#" + name + "\n"
	}
	if err := os.WriteFile(file, []byte(keys), 0o600); err != nil {
		t.Fatal(err)
	}
	pc.expect(run(2, "import", file), "servers in the list: 6", "--servers all")
	run(0, "import", file, "--servers", "all")
	if got := pc.json(0, "own")["own"].([]any); len(got) != 6 || got[0].(map[string]any)["subscription"] != nil {
		t.Error(got)
	}
	run(2, "import", "trojan://key-9@vpn.example.com:443#G", "--servers", "all")
	usualProbe := probeOwn
	probeOwn = func(string) string { return `{"ms": 30}` }
	t.Cleanup(func() { probeOwn = usualProbe })
	pc.expect(run(0, "import", "trojan://key-9@vpn.example.com:443#G"), "G: one more city")
}
