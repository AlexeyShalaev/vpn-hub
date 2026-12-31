//go:build trial && !phone

package trial

import (
	"fmt"
	"strings"
	"testing"
)

// withoutHub is a person with nothing but a key: it is the server, and everything else is as usual.
func withoutHub(t *testing.T, w *window, server *vpnServer, address string, choices map[string]any, save func(string, any)) {
	const name = "Дача"
	hubs := choices["hubs"]
	off := func() {
		t.Helper()
		w.until("off", func(s status) bool { return s.State == "off" && s.Error == "" })
	}
	w.ask("stop", nil)
	off()
	save("active", "")
	save("hubs", []any{})
	defer func() {
		killProgram(t)
		w.ask("stop", nil)
		off()
		save("hubs", hubs) // the key is not among these choices
		save("active", "hub-trial")
		w.ask("refresh", "hub-trial")
		w.ask("start", nil)
		w.until("on with the hub again", working)
	}()

	terminal(t, 1, "on")
	startWindow(t)
	shot(t, "8-without-a-hub-first")
	killProgram(t)

	if out := terminal(t, 0, "import", ownKey(address), "--name", name); strings.Contains(out, ownKey(address)) {
		t.Error("the key is told:", out)
	}
	terminal(t, 0, "on")
	w.until("on", working)
	before := server.count("example.com")
	if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") || server.count("example.com") == before {
		t.Error("past the VPN:", code, ip, network(), serviceLog())
	}
	if got := terminalJSON(t, 0); got["hub"] != nil || !strings.Contains(fmt.Sprint(got["city"]), name) {
		t.Error(got)
	}
	startWindow(t)
	shot(t, "8-without-a-hub")

	server.close()
	if code, _ := curl("https://example.com"); code != "000" {
		t.Error("open without the server:", code)
	}
	_, err := server.open(address)
	must(t, err)
	w.until("on again", working)

	terminal(t, 0, "own", "off", name) // nothing is left to connect to
	off()
	if code, ip := curl("https://example.com"); code != "200" || strings.HasPrefix(ip, "198.18.") {
		t.Error("the internet does not work after the last server:", code, ip, network())
	}
	terminal(t, 1, "on")
	terminal(t, 0, "own", "remove", name, "--yes")
	if strings.Contains(string(w.ask("read", "state")), ownKey(address)[5:]) || strings.Contains(string(w.ask("read", "state")), name) {
		t.Error("the key stays")
	}
}
