package cli_test

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// knows is a hub that this computer is connected to already.
func knows(t *testing.T, address, token string) string {
	t.Helper()
	listener, err := net.Listen("tcp", address+":0")
	if err != nil {
		t.Skip("this system has only one address of its own") // macOS
	}
	page := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"revision": "1", "servers": []}`)
	}))
	_ = page.Listener.Close()
	page.Listener = listener
	page.Start()
	t.Cleanup(page.Close)
	return page.URL
}

type mover struct {
	t            *testing.T
	line         client.Link
	place        string // of the state, JSON
	home         string // where the hub of this computer is
	moved        string // the address in the end
	heard        []homeAsked
	taken, login bool
	begun        string // which copy is on the server
	silent       bool   // it does not answer to "stay"
}

func (m *mover) answer(ask homeAsked) string {
	m.heard = append(m.heard, ask)
	switch ask.Do {
	case "state":
		if ask.Access.Host != "" { // of the server
			if m.begun == "" {
				return `{"trouble": {"id": "nothing", ` + words + `}}`
			}
			return `{"done": true, "sent": "` + m.begun + `", "url": "` + m.moved + `", "steps": [{"id": "restore", "state": "ok", "title": {"ru": "Люди", "en": "People"}}]}`
		}
		if m.place != "" {
			return `{"stage": "off", "kept": false, "place": ` + m.place + `}`
		}
		return `{"stage": "ready", "kept": true, "version": "1.2.3", "url": "` + m.home + `"}`
	case "here":
		if m.taken && !ask.Sure {
			return `{"trouble": {"id": "taken", ` + words + `}}`
		}
	case "moving":
		return `{"done": true, "url": "` + m.moved + `", "steps": [{"id": "data", "state": "ok", "title": {"ru": "Люди", "en": "People"}}]}`
	case "look":
		if m.begun == "" {
			return fits
		}
		return strings.Replace(fits, `"ready": true`, `"ready": true, "begun": true, "sent": "`+m.begun+`"`, 1)
	case "opens":
		return `{"version": "1.2.3", "sent": "of a file"}`
	case "stay":
		if m.silent && !ask.Sure {
			return `{"trouble": {"id": "silent", ` + words + `}}`
		}
	case "away":
		if m.login && (ask.Wish.Phone == "" || ask.Wish.Password == "") {
			return `{"trouble": {"id": "login", ` + words + `}}`
		}
		if m.begun = "of this hub"; ask.Copy != "" {
			m.begun = "of a file"
		}
		return `{"started": true, "ready": true}`
	case "copies":
		return `{"folder": "/copies", "hubs": {"h1": {"name": "Family", "at": 1798700000, "trouble": {"id": "silent", ` + words + `}}}, "files": [{"path": "/copies/one.vhb"}]}`
	}
	return `{}`
}

func (m *mover) does(want int, args ...string) (string, string) {
	m.t.Helper()
	m.heard = nil
	if args == nil || args[0] != "copies" {
		args = append([]string{"home"}, args...)
	}
	return runs(m.t, want, m.answer, map[string]string{
		"VPNHUB_PANEL_PASSWORD": "p4ss word", "VPNHUB_RECOVERY_KEY": "the-key", "VPNHUB_SERVER_PASSWORD": "secret-old",
	}, args...)
}

func (m *mover) one(do string) homeAsked {
	m.t.Helper()
	i := slices.IndexFunc(m.heard, func(one homeAsked) bool { return one.Do == do })
	if i < 0 {
		m.t.Fatalf("nobody has asked for %s", do)
	}
	return m.heard[len(m.heard)-1-slices.IndexFunc(reversed(m.heard), func(one homeAsked) bool { return one.Do == do })]
}

func reversed(list []homeAsked) []homeAsked {
	list = slices.Clone(list)
	slices.Reverse(list)
	return list
}

func (m *mover) has(name, url string) {
	m.t.Helper()
	text := ""
	said, err := m.line.Ask("read", json.RawMessage(`"state"`))
	if err != nil || json.Unmarshal(said, &text) != nil {
		m.t.Fatal(err)
	}
	var state struct {
		Hubs []struct{ Name, URL, Token string }
	}
	if _ = json.Unmarshal([]byte(text), &state); len(state.Hubs) != 1 || state.Hubs[0].Name != name || state.Hubs[0].URL != url || state.Hubs[0].Token != "token-1" {
		m.t.Errorf("%+v", state.Hubs)
	}
}

func TestAHubMovesBothWays(t *testing.T) {
	ownService(t)
	there, here := knows(t, "127.0.0.2", "token-1"), knows(t, "127.0.0.1", "token-1")
	m := &mover{t: t, home: here, moved: here, taken: true}
	defer m.line.Close()
	state, _ := json.Marshal(map[string]any{"active": "h1", "hubs": []any{map[string]any{"id": "h1", "name": strings.TrimPrefix(there, "http://"), "url": there, "token": "token-1"}}})
	ask, _ := json.Marshal(map[string]string{"state": string(state), "after": ""})
	if _, err := m.line.Ask("save", ask); err != nil {
		t.Fatal(err)
	}
	host := strings.TrimPrefix(there, "http://")

	copies := func(args ...string) (string, string) {
		t.Helper()
		out, heard := m.does(0, append([]string{"copies"}, args...)...)
		return out, heard
	}
	out, heard := copies("on")
	if one := m.one("allow"); heard != "allow copies" || one.Password != "p4ss word" || one.Hub.ID != "h1" || one.Hub.Token != "token-1" || one.Hub.URL != there {
		t.Errorf("%s %+v", heard, one)
	}
	if !strings.Contains(out, "Family: every day, the last copy 2026-") || !strings.Contains(out, "  Trouble. What to do") || !strings.Contains(out, "/copies/one.vhb") {
		t.Error(out)
	}
	if _, heard = copies("now", host); heard != "take copies" {
		t.Error(heard)
	}
	if _, heard = copies("off"); heard != "forbid copies" {
		t.Error(heard)
	}

	if _, heard = m.does(2, "take", host); heard != "" {
		t.Error("nobody has agreed: ", heard)
	}
	if _, heard = m.does(0, "take", host, "--yes"); heard != "here moving state" {
		t.Error(heard)
	}
	if one := m.one("here"); !one.Sure || one.Key != "the-key" || one.Password != "p4ss word" || one.Hub.URL != there || one.Name == "" || one.Copy != "" {
		t.Errorf("%+v", one)
	}
	m.has("On this computer", here)
	if out, _ = m.does(1, "take", "On this computer", "--yes"); !strings.Contains(out, "is on this computer already") {
		t.Error(out)
	}

	m.moved = there
	if _, heard = m.does(0, "back", "--yes"); heard != "back moving state" {
		t.Error(heard)
	}
	if one := m.one("back"); one.Password != "p4ss word" || one.Hub.Token != "token-1" {
		t.Errorf("%+v", one)
	}
	m.has(host, there)

	// from a file, and the connection of this computer goes on
	m.moved, m.taken = here, false
	if m.does(0, "take", "one.VHB"); !strings.HasSuffix(m.one("here").Copy, "one.VHB") || m.one("here").Hub.URL != "" {
		t.Errorf("%+v", m.one("here"))
	}
	m.has("On this computer", here)

	// to a new server
	m.moved, m.login = there, true
	if out, _ = m.does(2, "move", "203.0.113.7", "--yes"); !strings.Contains(out, "--phone") {
		t.Error(out)
	}
	out, heard = m.does(0, "move", "203.0.113.7", "--yes", "--phone", "+12025550123")
	if heard != "state look away state gone" || !strings.Contains(out, "The hub has moved. The panel: "+there) {
		t.Error(heard)
	}
	if one := m.one("away"); m.one("gone").Sent != "of this hub" || one.Wish.Password != "p4ss word" || one.Access.Password != "secret-old" || len(one.Wish.Agreed) != 1 || m.one("gone").URL != there {
		t.Errorf("%+v", one)
	}
	m.has(host, there)

	// the command was stopped in the middle
	m.place = `{"host": "203.0.113.7", "sent": "of this hub", "nameless": true}`
	if out, _ = m.does(0); !strings.Contains(out, "vpnhub home move 203.0.113.7") || !strings.Contains(out, "vpnhub home cancel 203.0.113.7") {
		t.Error(out)
	}
	if _, heard = m.does(1, "move", "203.0.113.8"); heard != "state look" {
		t.Error("two servers at once: ", heard)
	}
	if _, heard = m.does(0, "move", "203.0.113.7"); heard != "state look state gone" {
		t.Error("it is ready there: ", heard)
	}
	m.begun = "of an earlier try" // the hub has changed since then
	if _, heard = m.does(0, "move", "203.0.113.7", "--yes", "--phone", "+12025550123"); heard != "state look away state gone" || m.one("gone").Sent != "of this hub" {
		t.Error("what is there is not this hub: ", heard)
	}
	if _, heard = m.does(0, "cancel", "203.0.113.7"); heard != "state look stay state" || m.one("stay").Sure || m.one("stay").Access.Host == "" {
		t.Errorf("%s %+v", heard, m.one("stay"))
	}
	m.silent = true
	if out, heard = m.does(2, "cancel", "203.0.113.7"); heard != "state look stay" || !strings.Contains(out, "What to do") || !strings.Contains(out, "may be at work already") {
		t.Error("two hubs may work: ", heard)
	}
	if _, heard = m.does(0, "cancel", "203.0.113.7", "--yes"); heard != "state look stay state" || !m.one("stay").Sure {
		t.Error(heard)
	}
	m.silent = false
	m.does(2, "cancel")
	if m.does(0, "cancel", "--yes"); !m.one("stay").Sure {
		t.Error("the server is not asked, and nobody knows it")
	}
	m.place = `{"from": "` + there + `", "comes": true}`
	if m.does(0, "cancel"); m.one("stay").Hub.Token != "token-1" {
		t.Errorf("%+v", m.one("stay"))
	}
	m.place = `{"to": "https://hub.example.com"}`
	if out, _ = m.does(0); !strings.Contains(out, "vpnhub home start --yes") {
		t.Error(out)
	}
	if out, _ = m.does(1, "move", "203.0.113.7"); !strings.Contains(out, "https://hub.example.com") {
		t.Error(out)
	}
	m.place = ""
	if out, _ = m.does(1, "cancel"); !strings.Contains(out, "is not moving") {
		t.Error(out)
	}

	// a copy on a new server, where another one was begun
	setup := func() (string, string) {
		m.heard = nil
		return runs(t, 0, m.answer, map[string]string{"VPNHUB_RECOVERY_KEY": "the-key", "VPNHUB_SERVER_PASSWORD": "secret-old"},
			"setup", "203.0.113.7", "--copy", "one.vhb", "--yes", "--phone", "+12025550123")
	}
	m.login = false
	if _, heard = setup(); heard != "look opens away state" || m.one("away").Key != "the-key" {
		t.Error("somebody else's hub is taken for the one in the file: ", heard)
	}
	if _, heard = setup(); heard != "look opens state" {
		t.Error("it is ready there: ", heard)
	}
}
