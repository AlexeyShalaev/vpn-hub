//go:build trial && !phone

package trial

import (
	"encoding/json"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestMovingToAnotherServer measures how long a computer has no internet when its server dies: with every protocol, and
// all the way through the installed app. It runs before the test that removes the app.
func TestMovingToAnotherServer(t *testing.T) {
	card := defaultCard(t)
	next := &vpnServer{card: card}
	address, err := next.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)
	hub := openHub(t, "127.0.0.1", port)

	first := &vpnServer{card: card}
	connections, wires := first.openOthers(t), map[string]*wire{}
	address, err = first.open("127.0.0.1:0")
	must(t, err)
	_, port, _ = net.SplitHostPort(address)
	number, _ := strconv.Atoi(port)
	connections["outline"] = map[string]any{"type": "ss", "server": "127.0.0.1", "port": number, "cipher": "chacha20-ietf-poly1305", "password": password}
	for proto, connection := range connections {
		network := "tcp4"
		if proto == "awg" || proto == "hysteria2" {
			network = "udp4"
		}
		wires[proto] = openWire(t, network, connection["port"].(int))
		connection["port"] = wires[proto].port
	}
	hub.more.Store(secondServer(t, connections))

	w := openWindow(t)
	save := func(proto string) {
		t.Helper()
		state, _ := json.Marshal(map[string]any{
			"hubs": []any{map[string]any{"id": "hub-trial", "url": hub.URL, "name": "Дом", "token": "x",
				"order": []string{"s2", "s1"}, "protocols": map[string]any{"s2": proto}}},
			"active": "hub-trial", "lan": true, "language": "ru",
		})
		w.ask("save", string(state))
	}
	save("outline")
	w.ask("refresh", "hub-trial")
	w.ask("start", nil)
	defer func() {
		w.t = t
		w.ask("stop", nil)
		w.until("off", func(s status) bool { return s.State == "off" })
		w.ask("save", `{"hubs": []}`)
		w.ask("forget", "hub-trial")
	}()

	through := func(id string) func(status) bool {
		return func(s status) bool { return working(s) && slices.Contains(s.Core.Chain, id) }
	}
	for _, proto := range []string{"outline", "xray", "xray_xhttp", "awg", "hysteria2"} {
		t.Run(proto, func(t *testing.T) {
			w.t = t
			save(proto)
			w.ask("restart", nil)
			w.until("on", through("s2/"+proto))
			if code, ip := curl("https://example.com", "-I"); code != "200" || !strings.HasPrefix(ip, "198.18.") {
				t.Fatal("does not work: ", code, ip)
			}
			wires[proto].cut.Store(true)
			started := time.Now()
			for {
				code, ip := curl("https://example.com", "-I")
				if code == "200" && strings.HasPrefix(ip, "198.18.") {
					break
				}
				t.Logf("after %.1f s: %s %s", time.Since(started).Seconds(), code, ip)
				if time.Since(started) > time.Minute {
					break
				}
			}
			took := time.Since(started)
			t.Logf("%s: %.1f s without the internet", proto, took.Seconds())
			if took > 15*time.Second { // six or seven, but the internet of these computers stumbles now and then
				t.Error("too long: ", string(w.ask("journal", nil)))
			}
			w.until("on another server", through("s1/outline"))
		})
	}

	t.Run("the server refuses", func(t *testing.T) {
		w.t = t
		wires["outline"].cut.Store(false)
		save("outline")
		w.ask("restart", nil)
		w.until("on", through("s2/outline"))
		first.close()
		wires["outline"].refuse()
		started := time.Now()
		for code := ""; code != "200" && time.Since(started) < time.Minute; {
			code, _ = curl("https://example.com", "-I")
		}
		took := time.Since(started)
		if t.Logf("%.1f s without the internet", took.Seconds()); took > 10*time.Second {
			t.Error("too long: ", string(w.ask("journal", nil)))
		}
		w.until("on another server", through("s1/outline"))
	})
}
