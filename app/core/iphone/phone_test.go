//go:build darwin

package iphone

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func profile(servers ...string) string {
	list := []any{}
	for i, protos := range servers {
		connections := []any{}
		for _, proto := range strings.Fields(protos) {
			name, off := strings.CutPrefix(proto, "-")
			state := "ready"
			if off {
				state = "paused"
			}
			connections = append(connections, map[string]any{"proto": name, "state": state, "core": map[string]any{
				"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x"}})
		}
		list = append(list, map[string]any{"id": fmt.Sprint("s", i+1), "state": "ready", "connections": connections})
	}
	text, _ := json.Marshal(map[string]any{"revision": "r1", "directSites": []string{"example.com"}, "servers": list})
	return string(text)
}

func TestOnlyWhatFitsIntoTheMemory(t *testing.T) {
	all := "xray xray_xhttp hysteria2 awg outline -openvpn"
	for _, c := range []struct {
		servers  []string
		settings string
		round    int
		want     string
		sets     int
	}{
		{[]string{all}, `{}`, 0, "s1:xray,awg,outline", 2},
		{[]string{all}, `{}`, 1, "s1:hysteria2", 2},
		{[]string{all}, `{}`, 2, "s1:xray,awg,outline", 2},
		{[]string{all}, `{"protocols": {"s1": "hysteria2"}}`, 0, "s1:hysteria2", 1},
		{[]string{all}, `{"protocols": {"s1": "xray_xhttp"}}`, 0, "", 0},
		{[]string{all}, `{"protocolSkipped": {"s1": ["xray", "awg"]}}`, 0, "s1:hysteria2,outline", 1},
		{[]string{all}, `{"protocolOrder": {"s1": ["hysteria2", "xray_xhttp", "awg", "xray"]}}`, 0, "s1:xray,hysteria2,awg", 2},
		{[]string{all}, `{"protocolOrder": {"s1": ["hysteria2", "xray_xhttp", "awg", "xray"]}}`, 1, "s1:outline", 2},
		{[]string{"xray_xhttp"}, `{}`, 0, "", 0},
		{[]string{"xray awg", "outline", "xray hysteria2"}, `{}`, 0, "s1:xray s2:outline s3:xray", 2},
		{[]string{"xray awg", "outline", "xray hysteria2"}, `{}`, 1, "s1:awg s3:hysteria2", 2},
		{[]string{"xray awg", "outline", "xray hysteria2"}, `{"server": "s3"}`, 0, "s3:xray,hysteria2", 1},
	} {
		text, sets, err := fit(profile(c.servers...), c.settings, c.round)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			DirectSites []string
			Servers     []struct {
				ID          string
				Connections []struct{ Proto string }
			}
		}
		if err := json.Unmarshal([]byte(text), &got); err != nil || len(got.DirectSites) != 1 {
			t.Fatal(text, err)
		}
		said := []string{}
		for _, s := range got.Servers {
			names := []string{}
			for _, connection := range s.Connections {
				names = append(names, connection.Proto)
			}
			said = append(said, s.ID+":"+strings.Join(names, ","))
		}
		if now := strings.Join(said, " "); now != c.want || sets != c.sets {
			t.Errorf("%v %s %d: %q of %d, want %q of %d", c.servers, c.settings, c.round, now, sets, c.want, c.sets)
		}
	}
}

func opened(t *testing.T) *Phone {
	t.Helper()
	p, err := Open(t.TempDir(), "1.2.3", "iOS 18.0")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func ask(t *testing.T, p *Phone, method string, args any) string {
	t.Helper()
	text, _ := json.Marshal(args)
	out, err := p.Call(method, string(text))
	if err != nil {
		t.Fatal(method, err)
	}
	return out
}

func TestTheAppLearnsWhyTheVPNIsOff(t *testing.T) {
	p := opened(t)
	app := &Phone{store: p.store, hubs: p.hubs, dir: p.dir} // the other program
	why := func() string {
		var text string
		_ = json.Unmarshal([]byte(ask(t, app, "status", nil)), &text)
		var status struct{ State, Error string }
		if err := json.Unmarshal([]byte(text), &status); err != nil || status.State != "off" {
			t.Fatal(text, err)
		}
		return status.Error
	}
	if why() != "" || ask(t, app, "read", "state") != "null" {
		t.Error("not empty at the beginning")
	}
	if p.Prepare("en0") == nil || why() != "no_hub" {
		t.Error("without a hub:", why())
	}
	ask(t, app, "save", `{"hubs": [{"id": "h1", "url": "https://hub.example.com", "token": "x"}], "active": "h1"}`)
	for protos, want := range map[string]string{"xray_xhttp": "no_server", "outline": "no_server"} {
		if err := p.store.Write("profile-h1", `{"profile": `+profile(protos)+`}`); err != nil {
			t.Fatal(err)
		}
		if err := p.Prepare("en0"); (err == nil) != (protos == "outline") {
			t.Error(protos, err)
		} else if err != nil && why() != want {
			t.Error(protos, why())
		}
	}
	ask(t, app, "save", `{"hubs": [{"id": "h1", "through": "auto"}], "active": "h1", "onlyApps": true, "vpnApps": ["chrome.exe"], "ways": [{"set": "ai", "server": "s1"}],
		"usage": true, "services": {"youtube": "direct"}}`)
	if plan, err := p.plan(); err != nil || strings.Contains(plan.Settings, "pps") || strings.Contains(plan.Settings, "through") || strings.Contains(plan.Settings, "ways") ||
		!strings.Contains(plan.Settings, `"services":{"youtube":"direct"}`) || !strings.Contains(plan.Settings, `"usage":true`) {
		t.Error("programs or two servers are chosen:", plan.Settings, err)
	}
	if p.Start() == nil || why() != "failed" { // a test has no VPN interface
		t.Error("started without an interface:", why())
	}
	p.Stop()
	if why() != "" {
		t.Error("switched off by the person:", why())
	}
	if got := ask(t, app, "site", "https://Example.com/x"); got != `"example.com"` {
		t.Error(got)
	}
}

func TestDNSOfTheNetwork(t *testing.T) {
	for _, card := range []string{"en0", "no such card"} {
		servers := networkDNS(card)
		t.Log(card, servers)
		for _, server := range servers {
			if ip, err := netip.ParseAddr(server); err != nil || !ip.Is4() {
				t.Error(card, server, err)
			}
		}
		if len(servers) == 0 {
			t.Error("no servers for", card)
		}
	}
}

// Only the extension counts. The app reads the file while the VPN is off, and takes it away when the person says so.
func TestTheAppReadsWhatTheExtensionCounted(t *testing.T) {
	p := opened(t)
	app := &Phone{store: p.store, hubs: p.hubs, dir: p.dir}
	file := filepath.Join(p.home(), "usage.json")
	if err := os.MkdirAll(p.home(), 0o700); err != nil {
		t.Fatal(err)
	}
	put := func(bytes int) {
		text := fmt.Sprintf(`{%q: {"youtube": {"vpn": %d}}}`, time.Now().Format(time.DateOnly), bytes)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	used := func() (text string) {
		_ = json.Unmarshal([]byte(ask(t, app, "used", 7)), &text)
		return text
	}
	ask(t, app, "save", `{"usage": true}`)
	for _, bytes := range []int{1000, 2000} {
		put(bytes)
		ask(t, app, "guard", nil)
		if got := used(); !strings.Contains(got, fmt.Sprintf(`"name":"YouTube","vpn":%d`, bytes)) {
			t.Error(got)
		}
	}
	ask(t, app, "forgetUsed", nil)
	if got := used(); !strings.Contains(got, `"items":[]`) {
		t.Error("after clearing:", got)
	}
	put(3000)
	ask(t, app, "save", `{"usage": false}`)
	ask(t, app, "guard", nil)
	if _, err := os.Stat(file); err == nil {
		t.Error("the person does not want it, and the file stays")
	}
	if got := ask(t, app, "openedPast", nil); got != `"{}"` {
		t.Error(got)
	}
}
