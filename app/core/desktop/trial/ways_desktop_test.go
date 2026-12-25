//go:build trial && !phone

package trial

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// ownWays is a person who watches YouTube through AmneziaWG, works in the network of a WireGuard file, and leaves the rest
// to the usual way through another server, all at the same time.
func ownWays(t *testing.T, w *window, first *vpnServer, address string, hub *fakeHub, choices map[string]any, save func(string, any), again func()) {
	entry, tunnel, oslo := &vpnServer{card: first.card}, &vpnServer{card: first.card}, &vpnServer{card: first.card}
	addresses := map[*vpnServer]string{first: address, tunnel: ""}
	port := func(s *vpnServer) string {
		address, err := s.open("127.0.0.1:0")
		must(t, err)
		addresses[s] = address
		_, port, _ := net.SplitHostPort(address)
		return port
	}
	hub.more.Store(secondServer(t, tunnel.openOthers(t)) + shadowsocks("s3", "Берген", "127.0.0.1", port(entry)) + shadowsocks("s4", "Осло", "127.0.0.1", port(oslo)))
	w.ask("refresh", "hub-trial")

	place := openCluster(t)
	path := filepath.Join(t.TempDir(), "cluster.conf")
	must(t, os.WriteFile(path, []byte(place.file("127.0.0.1")), 0o600))
	terminal(t, 0, "import", path, "--name", "Кластер")
	var text string
	var state map[string]any
	must(t, json.Unmarshal(w.ask("read", "state"), &text))
	must(t, json.Unmarshal([]byte(text), &state))

	before := choices["hubs"].([]any)
	hubs := map[string]any{"id": "hub-trial", "url": hub.URL, "name": "Дом", "token": "x", "protocols": map[string]any{}, "server": "s1", "through": "s3"}
	defer func() {
		hub.more.Store("")
		for name, value := range map[string]any{"own": []any{}, "ways": []any{}, "hubs": before} {
			save(name, value)
		}
		w.ask("refresh", "hub-trial")
		again()
	}()
	list := []any{
		map[string]any{"id": "w1", "set": "youtube", "server": "s2", "proto": "awg", "name": "Лондон"},
		map[string]any{"id": "w2", "sites": []string{"python.org"}, "server": "s4", "name": "Осло"},
	}
	save("own", state["own"])
	save("hubs", []any{hubs})
	save("ways", list)
	save("sites", []string{"www.python.org"}) // the own way comes first
	defer func() { save("sites", []string{}) }()
	again()

	usual := []*vpnServer{entry, first} // one after the other
	const video, python = "www.youtube.com", "www.python.org"
	open := func(what, host, path string, visit func(string) string, by ...*vpnServer) {
		t.Helper()
		before := map[*vpnServer]int{}
		seen := func(s *vpnServer) int { // a tunnel gets addresses, and the server that stands first sees the other one
			switch s {
			case tunnel:
				return s.countAll()
			case entry:
				return s.count("127.0.0.1")
			}
			return s.count(host)
		}
		for s := range addresses {
			before[s] = seen(s)
		}
		code := visit("https://" + host + path)
		for name, s := range map[string]*vpnServer{"the first server": first, "the tunnel": tunnel, "Oslo": oslo} {
			want := slices.Contains(by, s)
			if s == tunnel && !want {
				continue // its watcher may ask just now
			}
			if got := seen(s) > before[s]; got != want {
				t.Errorf("%s: %s, through %s: %v", what, code, name, got)
			}
		}
		if len(by) > 1 && seen(entry) == before[entry] {
			t.Error(what, ": not through the server that stands first")
		}
		if code != "200" && code != "204" {
			t.Errorf("%s: %s\n%s", what, code, w.ask("journal", nil))
		}
	}
	other := func(site string) string { code, _ := curl(site); return code }
	everything := func(when string) {
		t.Helper()
		open(when+": YouTube", video, "/generate_204", other, tunnel)
		open(when+": a site", python, "/", other, oslo)
		open(when+": the rest", "example.com", "/", other, usual...)
		for _, site := range []string{insideSite, "node1.cluster.example"} {
			if code, address := curl("http://" + site + "/"); code != "200" || address != insideSite {
				t.Error(when, "the network of the file:", site, code, address)
			}
		}
	}
	everything("at once")
	for started := time.Now(); ; time.Sleep(time.Second) { // the first check of a server may still go on, nothing is said about it then
		got := asJSON(terminalJSON(t, 0)["ways"])
		if strings.Count(got, `"state":"ok"`) == 2 {
			break
		}
		if !strings.Contains(got, `"state":null`) || time.Since(started) > 20*time.Second {
			t.Error("the status:", got)
			break
		}
	}
	if out := terminal(t, 0); strings.Count(out, "Лондон")+strings.Count(out, "Осло") != 2 {
		t.Error(out)
	}
	if got := terminalJSON(t, 0, "check", python); got["way"] != "vpn" || cityIn(got, "city") != "s4" {
		t.Error("the direct list against an own way:", got)
	}
	startWindow(t)
	shot(t, "9-ways")
	for name, s := range map[string]*vpnServer{"the first server": first, "the server before it": entry, "Oslo": oslo} {
		if s.count(video) > 0 || len(s.heardOf()) > 0 {
			t.Error(name, "has heard of what is not its business")
		}
	}

	oslo.close()
	started := time.Now()
	for code := ""; code != "200"; {
		if code, _ = curl("https://" + python); time.Since(started) > time.Minute {
			t.Fatal("the site of a silent server must go the usual way: ", code, string(w.ask("journal", nil)))
		}
	}
	t.Logf("the usual way after %.1f s", time.Since(started).Seconds())
	open("Oslo is silent", python, "/", other, usual...)
	if got := asJSON(terminalJSON(t, 0)["ways"]); !strings.Contains(got, `"state":"usual"`) {
		t.Error("nobody says that Oslo is silent:", got)
	}
	shot(t, "9-ways-silent")
	first.close()
	entry.close()
	for _, site := range []string{"https://" + python, "https://example.com", "https://1.1.1.1"} {
		if code, _ := curl(site); code != "000" {
			t.Error("open while nobody answers:", site, code)
		}
	}
	open("the others are silent", video, "/generate_204", other, tunnel)
	for _, s := range []*vpnServer{first, entry, oslo} {
		_, err := s.open(addresses[s])
		must(t, err)
	}
	w.until("on again", working)
	killProgram(t)

	save("ways", append(list, map[string]any{"id": "w3", "app": curlID, "title": "curl", "server": "s4", "name": "Осло"}))
	again()
	open("a program", "example.com", "/", other, oslo)
	open("the other programs", "example.com", "/", own, usual...)
}

func asJSON(value any) string {
	text, _ := json.Marshal(value)
	return string(text)
}
