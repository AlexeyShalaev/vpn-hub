//go:build trial

package trial

import (
	"encoding/json"
	"net"
	"testing"
	"time"
)

// The owner has given the server another address, and the old one is dead. Nobody touches the app: it has to notice the
// silence, ask the hub and connect to the new address. Dies ends the old one, opens asks for a site through the VPN.
func serverMoves(t *testing.T, hub *fakeHub, next *vpnServer, dies func(), opens func() string) {
	t.Helper()
	address, err := next.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)
	hub.port.Store(port)
	dies()
	started := time.Now()
	for next.count("example.com") == 0 {
		answer := opens()
		if t.Logf("after %.1f s: %s", time.Since(started).Seconds(), answer); time.Since(started) > 3*time.Minute {
			t.Fatal("the app does not know the new address")
		}
		time.Sleep(time.Second)
	}
	t.Logf("%.1f s without the internet", time.Since(started).Seconds())
}

// saidAbout reads the last words of the app about the servers. They have nothing else in them.
func saidAbout(t *testing.T, hub *fakeHub) map[string]map[string][3]int {
	t.Helper()
	text, _ := hub.words.Load().(string)
	if text == "" {
		return nil
	}
	var all map[string]json.RawMessage
	must(t, json.Unmarshal([]byte(text), &all))
	for name := range all {
		if name != "v" && name != "net" && name != "rev" && name != "seen" {
			t.Error("the hub hears more than it should:", name)
		}
	}
	seen := map[string]map[string][3]int{}
	must(t, json.Unmarshal(all["seen"], &seen))
	t.Log("said:", text)
	return seen
}
