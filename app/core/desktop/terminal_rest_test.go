package desktop

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/cli"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/programs"
)

// at puts a hub at the address of the first one.
func (pc *computer) at(hub http.Handler) {
	server := httptest.NewServer(hub)
	pc.t.Cleanup(server.Close)
	pc.save(strings.Replace(pc.state(), "https://hub.example.com", server.URL, 1))
}

// rulesHub keeps the common choice like backend/src/vpnhub/services/route_choices.py.
type rulesHub struct {
	on       bool
	revision int
	items    map[string]any
	heard    []string // the lines of the last change
	changes  int
}

func (h *rulesHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/v1/client/rules" || r.Header.Get("Authorization") == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method == http.MethodPut {
		var ask struct {
			On    *bool
			Items []struct {
				ID  string
				Way *string
				Ago float64
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&ask)
		h.heard, h.changes, h.revision = nil, h.changes+1, h.revision+1
		if ask.On != nil {
			if h.on = *ask.On; !h.on {
				h.items = map[string]any{}
			}
		}
		for _, one := range ask.Items {
			h.heard = append(h.heard, one.ID)
			if delete(h.items, one.ID); one.Way != nil {
				h.items[one.ID] = *one.Way
			}
		}
	}
	items := []map[string]any{}
	for id, way := range h.items {
		items = append(items, map[string]any{"id": id, "way": way, "ago": 100})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"on": h.on, "revision": h.revision, "items": items})
}

func TestTheCommonChoiceFromATerminal(t *testing.T) {
	pc := newComputer(t)
	hub := &rulesHub{on: true, revision: 4, items: map[string]any{"spotify": "direct", "later.example": "sideways"}}
	pc.at(hub)
	pc.run(0, "need", "youtube", "auto")
	if got := fmt.Sprint(pc.saved()["services"]); got != "map[spotify:direct youtube:auto]" || hub.items["youtube"] != "auto" {
		t.Error(got, hub.items)
	}
	if got := pc.json(0, "shared"); got["on"] != true || len(got["unsent"].([]any)) != 0 || got["hub"].(map[string]any)["name"] != "Дом" {
		t.Error(got)
	}

	// what another device removes goes away here, what stays here does not travel
	pc.run(0, "shared", "alone", "youtube")
	delete(hub.items, "spotify")
	hub.items["youtube"], hub.items["twitch"], hub.revision = "vpn", "vpn", hub.revision+1
	pc.run(0, "shared", "sync")
	if got := fmt.Sprint(pc.saved()["services"]); got != "map[twitch:vpn youtube:auto]" {
		t.Error(got)
	}
	changes := hub.changes
	pc.run(0, "need", "youtube", "direct")
	if hub.changes != changes || hub.items["youtube"] != "vpn" {
		t.Error("the hub hears about a line that stays here:", hub.heard)
	}
	pc.run(0, "shared", "together", "youtube")
	if hub.items["youtube"] != "direct" {
		t.Error(hub.items)
	}

	// the older lists: an address and a zone stay where they are
	pc.run(0, "direct", "add", "one.example", "192.0.2.0/24")
	pc.run(0, "shared", "lists")
	if got := pc.saved(); fmt.Sprint(got["sites"]) != "[192.0.2.0/24]" || hub.items["one.example"] != "direct" || hub.items["old.example"] != "direct" {
		t.Error(got["sites"], hub.items)
	}

	pc.expect(pc.run(2, "shared", "off"), "--yes")
	pc.expect(pc.run(0, "shared", "off", "--yes"), "is off")
	if hub.on || len(hub.items) != 0 || fmt.Sprint(pc.saved()["services"]) == "map[]" {
		t.Error("the hub remembers it, or this computer has forgotten its own:", hub.items, pc.saved()["services"])
	}
	changes = hub.changes
	pc.run(0, "need", "twitch", "direct")
	if hub.changes != changes {
		t.Error("the hub hears about a choice that is not common")
	}
	pc.run(0, "shared", "on")
	if hub.items["twitch"] != "direct" || hub.items["youtube"] != "direct" {
		t.Error("the hub did not get everything:", hub.items)
	}
	pc.run(2, "shared", "alone")
	pc.run(2, "shared", "sideways")
	pc.run(2, "shared", "hub", "none")
}

func TestAHubThatKeepsNoCommonChoice(t *testing.T) {
	pc := newComputer(t)
	pc.at(http.NewServeMux())
	pc.run(0, "need", "youtube", "auto")
	pc.expect(pc.run(1, "shared", "sync"), "needs a newer version")
	pc.expect(pc.run(0, "shared"), "does not know yet: youtube")
}

func TestHubsFromATerminal(t *testing.T) {
	pc := newComputer(t)
	gone := []string{}
	routes := http.NewServeMux()
	routes.HandleFunc("DELETE /api/v1/client/device", func(w http.ResponseWriter, r *http.Request) {
		gone = append(gone, r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, `{"ok": true}`)
	})
	routes.HandleFunc("GET /api/v1/client/profile", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, twoCities) })
	pc.at(routes)
	pc.save(strings.Replace(pc.state(), `"hubs": [`, `"hubs": [{"id": "h2", "url": "http://127.0.0.1:1", "name": "Дача", "token": "secret-token-2", "server": "", "protocols": {}}, `, 1))
	if got := pc.json(0, "hubs")["hubs"].([]any); len(got) != 2 || got[1].(map[string]any)["active"] != true || got[0].(map[string]any)["active"] != false {
		t.Error(got)
	}
	pc.run(0, "on")
	pc.run(0, "hubs", "rename", "дом", "--name", "Квартира")
	pc.run(2, "hubs", "rename", "Квартира")
	pc.run(2, "hubs", "rename", "Квартира", "--name", strings.Repeat("a", 41))
	pc.run(0, "hubs", "refresh", "квар")
	pc.expect(pc.run(1, "hubs", "refresh"), "Дача: the hub does not answer")
	pc.expect(pc.run(2, "hubs", "use", "none"), "Дача, Квартира")
	pc.expect(pc.run(2, "hubs", "remove", "Квартира"), "--yes")
	if len(gone) != 0 {
		t.Error("removed without a yes")
	}
	pc.run(0, "hubs", "remove", "Квартира", "--yes")
	if got := pc.saved(); len(got["hubs"].([]any)) != 1 || got["active"] != "h2" || !slices.Equal(gone, []string{"Bearer secret-token"}) {
		t.Error(got["active"], gone)
	}
	if text, _ := pc.v.store.Read("profile-h1"); text != "" {
		t.Error("the keys are still here")
	}
	if got := pc.json(3); got["state"] != "off" {
		t.Error("the VPN runs with keys that are gone:", got)
	}
}

// The hub has moved, or answers at a spare address, and its owner says something to everybody.
func TestAnotherAddressAndAnnouncementsFromATerminal(t *testing.T) {
	pc := newComputer(t)
	said := ""
	profile := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"code": "UNAUTHORIZED", "message": "Sign in again"}`)
			return
		}
		_, _ = io.WriteString(w, strings.Replace(twoCities, "{", "{"+said, 1))
	}
	hubAt := func(answer http.HandlerFunc) string {
		routes := http.NewServeMux()
		routes.HandleFunc("GET /api/v1/client/info", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"app": "vpn-hub"}`) })
		routes.HandleFunc("GET /api/v1/client/profile", answer)
		server := httptest.NewServer(routes)
		t.Cleanup(server.Close)
		return server.URL
	}
	pc.at(http.NewServeMux())
	next := hubAt(profile)
	other := hubAt(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"code": "UNAUTHORIZED", "message": "Sign in again"}`)
	})

	pc.run(2, "hubs", "address", "Дом")
	pc.run(2, "hubs", "address", "Дом", "--to", "not an address")
	pc.expect(pc.run(1, "hubs", "address", "Дом", "--to", other), "another hub is at this address")
	pc.expect(pc.run(0, "hubs", "address", "Дом", "--to", next), next)
	if h := pc.saved()["hubs"].([]any)[0].(map[string]any); h["url"] != next || h["token"] != "secret-token" || h["name"] != "Дом" {
		t.Error(h)
	}

	pc.expect(pc.run(0, "notice"), "no announcements")
	now := time.Now().Unix()
	said = fmt.Sprintf(`"addresses": [%q, "https://spare.example.com"], "notice": {"id": "n1", "text": "No VPN tonight\u001b[2J", "at": %d, "until": %d},`, next, now, now+3600)
	pc.run(0, "hubs", "refresh")
	if h := pc.json(0, "hubs")["hubs"].([]any)[0].(map[string]any); fmt.Sprint(h["url"], h["otherAddresses"]) != next+"[https://spare.example.com]" {
		t.Error(h)
	}
	pc.run(0, "hubs", "refresh", "spare.example.com")
	pc.expect(pc.run(3), "Дом", "No VPN tonight[2J\n", "vpnhub notice done")
	if got := pc.json(3)["notices"].([]any); len(got) != 1 || got[0].(map[string]any)["text"] != "No VPN tonight[2J" {
		t.Error(got)
	}
	pc.expect(pc.run(0, "notice", "done"), "no announcements")
	if got := pc.run(3); strings.Contains(got, "tonight") {
		t.Error("closed and still here:", got)
	}
	said = strings.Replace(said, `"n1"`, `"n2"`, 1)
	pc.run(0, "hubs", "refresh")
	pc.expect(pc.run(0, "notice"), "tonight")
	pc.run(2, "notice", "close")
}

func TestProgramsFromATerminal(t *testing.T) {
	defer func(usual func() ([]programs.Program, error)) { cli.Installed = usual }(cli.Installed)
	browser, player, file := "/opt/browser/", "/opt/player/", "/opt/other/run"
	if runtime.GOOS == "windows" {
		browser, player, file = "browser.exe", "player.exe", "other.exe"
	}
	cli.Installed = func() ([]programs.Program, error) {
		return []programs.Program{{ID: player, Name: "Player"}, {ID: browser, Name: "Browser"}, {ID: "x" + browser, Name: "Browser Beta"}}, nil
	}
	pc := newComputer(t)
	pc.run(0, "on")
	starts := pc.core.starts
	pc.expect(pc.run(0, "programs", "add", "browser", "play", file), "Browser\t", "Player\t")
	if got := texts(pc.saved()["apps"]); !slices.Equal(got, []string{browser, player, file}) || pc.core.starts != starts+1 {
		t.Error(got, pc.core.starts-starts)
	}
	if got := pc.json(0, "programs", "all")["programs"].([]any); len(got) != 4 {
		t.Error(got)
	}
	pc.run(0, "programs", "remove", "player", file)
	pc.run(0, "settings", "only-programs", "on")
	pc.run(0, "programs", "add", "player")
	if got := pc.saved(); fmt.Sprint(got["apps"], got["vpnApps"], got["onlyApps"]) != fmt.Sprintf("[%s] [%s] true", browser, player) {
		t.Error(got["apps"], got["vpnApps"], got["onlyApps"])
	}
	pc.expect(pc.run(2, "programs", "add", "brows"), "Browser, Browser Beta")
	pc.expect(pc.run(2, "programs", "add", "nothing"), "programs all")
	pc.run(2, "programs", "add")

	pc.expect(pc.run(0, "ways", "add", "--app", "player", "--to", "варшава"), "Player: ")
	if got := pc.core.settings.Ways; len(got) != 1 || got[0].App != player || got[0].Server != "s2" {
		t.Errorf("the running VPN has: %+v", got)
	}
	pc.run(0, "ways", "add", "--app", "player", "--to", "амстердам")
	if got := pc.core.settings.Ways; len(got) != 1 || got[0].Server != "s1" {
		t.Errorf("the running VPN has: %+v", got)
	}
}

func texts(list any) (out []string) {
	all, _ := list.([]any)
	for _, one := range all {
		out = append(out, one.(string))
	}
	return out
}

func TestOtherVPNsFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.expect(pc.run(1, "others", "off", "x"), "no other VPN")
	pc.core.others = []map[string]any{
		{"id": "wg", "card": "wg0", "name": "WireGuard", "tunnel": "office", "clashes": true},
		{"id": "side", "card": "tun7", "name": "Tailscale"}, {"id": "firm", "card": "tun8", "name": "Firm VPN", "clashes": true, "stops": true, "work": true},
	}
	pc.run(0, "on")
	pc.expect(pc.run(0, "others"), "WireGuard office\tin the way\n", "Tailscale\tthey work together\n")
	pc.run(0, "others", "leave", "wireguard")
	if got := pc.json(0, "others")["others"].([]any); fmt.Sprint(pc.saved()["leftVpns"]) != "[wg]" || got[0].(map[string]any)["left"] != true || got[0].(map[string]any)["canTurnOff"] != false {
		t.Error(got)
	}
	pc.run(0, "others", "ask", "wireguard")
	if got := fmt.Sprint(pc.saved()["leftVpns"]); got != "[]" {
		t.Error(got)
	}
	pc.expect(pc.run(1, "others", "off", "wireguard"), "only its own program")
	pc.expect(pc.run(1, "others", "off", "tailscale"), "not in the way")
	pc.expect(pc.run(2, "others", "off", "firm"), "VPN of a company", "--yes")
	pc.expect(pc.run(2, "others", "leave"), "which of them")
}

func TestABackupFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.at(http.NewServeMux())
	pc.save(strings.Replace(pc.state(), `"active"`, `"own": [{"id": "own-abcd", "name": "Работа", "on": false, "networks": ["0.0.0.0/0"], "core": {"key": "key-of-the-server"}}],
		"ways": [{"id": "a", "set": "youtube", "server": "s2", "name": "Варшава", "proto": ""}], "advice": {"id": "zoom"}, "lock": true, "active"`, 1))
	pc.run(0, "settings", "dns", "9.9.9.9")
	pc.run(0, "need", "spotify", "direct")
	pc.run(0, "allow", "add", "ads.example")
	file := filepath.Join(t.TempDir(), "settings.json")
	pc.run(0, "backup", "save", file)
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret", "key-of-the-server", "127.0.0.1", "Дом", "zoom", "lock", "proxy", "shared"} {
		if strings.Contains(string(text), secret) {
			t.Errorf("the file has %q: %s", secret, text)
		}
	}
	pc.expect(pc.run(2, "backup", "save", file), "--yes")
	pc.run(0, "backup", "save", file, "--yes")
	pc.expect(pc.run(0, "backup", "save", "-"), `"vpnHubSettings": 1`)

	pc.expect(pc.run(2, "backup", "reset"), "--yes")
	pc.run(0, "backup", "reset", "--yes")
	got := pc.saved()
	if len(got["hubs"].([]any)) != 1 || len(got["own"].([]any)) != 1 || fmt.Sprint(got["lists"], got["ruApps"]) != "[banks gov ru] true" || got["dns"] != nil || got["services"] != nil || got["ways"] != nil {
		t.Error(got)
	}

	// another hub has the city under another id, and one bad line does not matter
	changed := strings.NewReplacer(`"s2"`, `"s77"`, `"9.9.9.9"`, `"no dns"`, `"old.example"`, `"old.example", "not a site", 5`).Replace(string(text))
	if err := os.WriteFile(file, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	pc.run(0, "backup", "load", file)
	got = pc.saved()
	if fmt.Sprint(got["sites"], got["allowed"], got["lists"], got["services"]) != "[old.example] [ads.example] [banks] map[spotify:direct]" || got["lock"] == true || got["dns"] != "" {
		t.Error(got)
	}
	if ways := got["ways"].([]any); len(ways) != 1 || ways[0].(map[string]any)["server"] != "s2" {
		t.Error(ways)
	}
	if got := fmt.Sprint(got["shared"].(map[string]any)["unsent"]); got != "[spotify]" {
		t.Error("the other devices will not hear about it:", got)
	}
	pc.io.In = strings.NewReader(`{"some": "file"}`)
	pc.expect(pc.run(1, "backup", "load", "-"), "not a file with VPN Hub settings")
	pc.run(1, "backup", "load", filepath.Join(t.TempDir(), "none"))
	pc.run(2, "backup")
	pc.run(2, "backup", "save")
}

func TestTheAdviceFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.at(http.NewServeMux())
	pc.expect(pc.run(1, "advice", "yes"), "no advice")
	advise := func(id string) {
		state := pc.saved()
		state["usage"] = true
		state["advice"] = map[string]any{"id": id, "name": id, "vpn": 6 << 30, "all": 20 << 30, "at": time.Now().UnixMilli()}
		text, _ := json.Marshal(state)
		pc.save(string(text))
	}
	advise("youtube")
	pc.expect(pc.run(0, "advice"), "youtube took 6.0 GB of 20 GB", "vpnhub need youtube check")
	if got := pc.json(0, "advice")["advice"].(map[string]any); got["id"] != "youtube" || got["vpnBytes"] != float64(6<<30) {
		t.Error(got)
	}
	pc.run(0, "advice", "yes")
	if got := pc.saved(); fmt.Sprint(got["services"]) != "map[youtube:auto]" || got["advice"].(map[string]any)["answered"] != true {
		t.Error(got)
	}
	if got := pc.json(0, "advice"); got["advice"] != nil {
		t.Error(got)
	}
	advise("spotify")
	pc.run(2, "advice", "maybe")
	pc.run(0, "advice", "never")
	if got := pc.json(0, "advice"); fmt.Sprint(got["quiet"]) != "[spotify]" || got["advice"] != nil {
		t.Error(got)
	}
}

func TestAskingTheOwnerFromATerminal(t *testing.T) {
	pc := newComputer(t)
	heard, request := []string{}, "null"
	routes := http.NewServeMux()
	routes.HandleFunc("GET /api/v1/client/info", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"app": "vpn-hub"}`) })
	routes.HandleFunc("GET /api/v1/client/profile", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.TrimSuffix(twoCities, "}")+`, "help": {"request": `+request+`}}`)
	})
	routes.HandleFunc("POST /api/v1/client/help", func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		heard = append(heard, string(text))
		request = `{"at": 1.5, "kind": "slow", "text": "Долго", "closed": false, "answer": null}`
		_, _ = io.WriteString(w, `{"request": `+request+`}`)
	})
	routes.HandleFunc("DELETE /api/v1/client/help", func(w http.ResponseWriter, _ *http.Request) {
		request = "null"
		_, _ = io.WriteString(w, `{"ok": true}`)
	})
	pc.at(routes)
	pc.expect(pc.run(1, "ask", "Долго"), "takes no messages") // the last answer of the hub is older than this
	pc.expect(pc.run(0, "ask"), "no questions")

	pc.run(0, "on")
	pc.core.visits = []map[string]string{{"id": "1", "site": "private.example", "way": "s1/outline"}}
	shown := pc.run(2, "ask", "Долго", "--about", "slow")
	pc.expect(shown, "It is slow", "Долго", "the VPN is on, the city is chosen automatically", "the app thinks: everything works",
		"Амстердам, Outline: answers", "Варшава, Outline: stands still", "--yes")
	if len(heard) != 0 {
		t.Error("sent without a yes")
	}
	if got := pc.json(0, "ask", "Долго", "--about", "slow", "--yes")["request"].(map[string]any); got["state"] != "waiting" || got["text"] != "Долго" {
		t.Error(got)
	}
	var sent struct {
		Kind, Text string
		Seen       map[string]any
	}
	if err := json.Unmarshal([]byte(heard[0]), &sent); err != nil || sent.Kind != "slow" || sent.Text != "Долго" ||
		fmt.Sprint(sent.Seen) != "map[city: found:fine servers:map[s1:map[outline:ok] s2:map[outline:frozen]] vpn:on]" {
		t.Error(heard[0])
	}
	if strings.Contains(heard[0], ".example") || strings.Contains(heard[0], "192.0.2") {
		t.Error("a site or an address is sent:", heard[0])
	}

	request = `{"at": 1.5, "kind": "slow", "text": "Долго", "closed": false, "answer": {"at": 2, "text": "Смените город", "do": {"do": "city", "server": "s2"}}}`
	pc.expect(pc.run(0, "ask"), "Смените город", "vpnhub city Варшава")
	request = `{"at": "a newer hub says it like this"}`
	pc.expect(pc.run(0, "ask"), "no questions")
	pc.run(0, "status")
	request = `{"at": 1.5, "closed": true}`
	pc.expect(pc.run(0, "ask"), "solved")
	pc.expect(pc.run(0, "ask", "done"), "The question is closed")
	pc.run(1, "ask", "done")
	pc.run(2, "ask", "x", "--about", "everything")
	pc.run(2, "ask", strings.Repeat("я", 501), "--yes")
}

func TestARenamedFileAndANewPassword(t *testing.T) {
	pc := newComputer(t)
	pc.save(strings.Replace(pc.state(), `"active"`, `"own": [{"id": "own-abcd", "name": "Работа", "on": false, "networks": ["192.0.2.0/24"], "core": {}},
		{"id": "own-efgh", "name": "Учёба", "on": false, "networks": ["198.51.100.0/24"], "core": {}}], "active"`, 1))
	pc.expect(pc.run(0, "own", "rename", "Работа", "--name", "Кластер"), "Кластер")
	pc.expect(pc.run(1, "own", "rename", "Кластер", "--name", "учёба"), "already")
	pc.run(2, "own", "rename", "Кластер")

	pc.expect(pc.run(0, "proxy"), "is off")
	pc.expect(pc.run(0, "proxy", "on"), "127.0.0.1:11080", "vpnhub")
	shown := pc.run(0, "proxy", "new-password") + pc.run(0, "proxy", "--json")
	if password, _ := pc.saved()["proxy"].(map[string]any)["password"].(string); len(password) != 20 || strings.Contains(shown, password) {
		t.Error("no new password, or the terminal tells it:", shown)
	}
	pc.run(0, "proxy", "off")
	pc.run(2, "proxy", "sideways")
}

func TestListsFromTheStandardInput(t *testing.T) {
	pc := newComputer(t)
	pc.io.In = strings.NewReader("one.example # mine\nhttps://two.example/x\n\nnot_a site\n")
	pc.run(0, "direct", "add", "-")
	if got := texts(pc.saved()["sites"]); !slices.Contains(got, "one.example") || !slices.Contains(got, "two.example") || !slices.Contains(got, "old.example") {
		t.Error(got)
	}
	pc.io.In = strings.NewReader(`[{"hostname": "three.example", "ip": ""}, "four.example"]`) // as Amnezia saves it
	if got := pc.run(0, "only", "add", "-"); got != "three.example\nfour.example\n" {
		t.Error(got)
	}
	pc.io.In = strings.NewReader("# nothing\n")
	pc.expect(pc.run(2, "allow", "add", "-"), "no sites in the file")
}
