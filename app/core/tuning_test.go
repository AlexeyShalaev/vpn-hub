package core

import (
	"encoding/json"
	"strings"
	"testing"
)

const tunedProfile = `{"servers": [{"id": "s1", "connections": [
 {"proto": "awg", "state": "ready", "core": {"type": "wireguard", "server": "192.0.2.1", "port": 1, "ip": "10.8.0.2", "mtu": 1280,
  "private-key": "6O5PJyCRzxH2AW2YJfVUDdJfTYYVcGbYQRIKNkjW00c=", "public-key": "6O5PJyCRzxH2AW2YJfVUDdJfTYYVcGbYQRIKNkjW00c="}},
 {"proto": "xray", "state": "ready", "core": {"type": "vless", "server": "192.0.2.1", "port": 2, "tls": true, "client-fingerprint": "chrome",
  "uuid": "b831381d-6324-4d53-ad4f-8cda48b30811"}},
 {"proto": "hysteria2", "state": "ready", "core": {"type": "hysteria2", "server": "192.0.2.1", "port": 3, "password": "x"}}]}]}`

func TestTuning(t *testing.T) {
	for settings, want := range map[string][]any{
		`{}`: {1280.0, "chrome", nil, nil},
		`{"mtu": 1200, "browser": "firefox", "up": 20, "down": 100}`:    {1200.0, "firefox", "20 Mbps", "100 Mbps"},
		`{"mtu": 1400, "down": 50}`:                                     {1280.0, "chrome", nil, "50 Mbps"},
		`{"mtu": 3, "browser": "lynx", "up": -1, "down": 100000000000}`: {1280.0, "chrome", nil, nil},
		`{"browser": "edge"}`:                                           {1280.0, "chrome", nil, nil},
	} {
		text, err := Build(tunedProfile, settings)
		if err != nil {
			t.Fatal(settings, err)
		}
		if _, err := parse(t.TempDir(), text); err != nil {
			t.Error(settings, err)
		}
		var out struct{ Proxies []map[string]any }
		_ = json.Unmarshal([]byte(text), &out)
		got := []any{out.Proxies[0]["mtu"], out.Proxies[1]["client-fingerprint"], out.Proxies[2]["up"], out.Proxies[2]["down"]}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: %v instead of %v", settings, got, want)
				break
			}
		}
	}
	if got := tuningOf(`{"mtu": 1200, "server": "s9", "proxy": {"port": 5}}`); strings.Contains(got, "s9") || !strings.Contains(got, "1200") {
		t.Error(got)
	}
}
