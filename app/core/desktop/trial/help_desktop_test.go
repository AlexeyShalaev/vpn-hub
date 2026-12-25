//go:build trial && !phone

package trial

import (
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

// asksForHelp is a person whose city has gone silent: the window finds it out, the request goes to the hub, and the answer
// comes back with a button. Until it is pressed nothing changes.
func asksForHelp(t *testing.T, w *window, first *vpnServer, address string, hub *fakeHub, choices map[string]any, save func(string, any), again func()) {
	second := &vpnServer{card: first.card}
	other, err := second.open("127.0.0.1:0")
	must(t, err)
	defer second.close()
	_, port, _ := net.SplitHostPort(other)
	hub.more.Store(shadowsocks("s2", "Варшава", "127.0.0.1", port))
	w.ask("refresh", "hub-trial")

	before := choices["hubs"].([]any)
	mine := maps.Clone(before[0].(map[string]any))
	mine["server"] = "s1"
	if programRuns() {
		killProgram(t)
	}
	save("hubs", []any{mine})
	defer func() {
		if programRuns() {
			killProgram(t)
		}
		first.close()
		if _, err := first.open(address); err != nil {
			t.Error(err)
		}
		hub.more.Store("")
		hub.help.Store("")
		save("hubs", before)
		w.ask("refresh", "hub-trial")
		again()
	}()
	again()

	// the places in the window of Linux, the others have a frame around it
	var x, y int
	_, _ = fmt.Sscanf(back, "%d,%d", &x, &y)
	at := func(right, down int) string { return fmt.Sprintf("%d,%d", right+x-28, down+y-26) }
	helpMe, write, nothing, send := at(131, 484), at(170, 525), at(119, 145), at(170, 525)
	offer, thanks := at(170, 441), at(170, 489)

	startWindow(t) // before the trouble: somebody who looks at the window gets no message of the system over it
	shot(t, "6-before")
	first.close()
	go curl("https://example.com") // so that the VPN notices it
	w.until("silent", func(s status) bool { return s.State == "on" && s.Core.Health == "down" })
	time.Sleep(3 * time.Second)
	shot(t, "6-trouble")
	shot(t, "6-help", helpMe)
	time.Sleep(12 * time.Second) // it tries every city
	shot(t, "6-help-found")
	shot(t, "6-help-write", write, nothing)
	if asked, _ := hub.asked.Load().(string); asked != "" {
		t.Error("sent before the button: ", asked)
	}
	shot(t, "6-help-sent", send)
	lookAtRequest(t, hub, "127.0.0.1", port)

	answerHelp(hub, "s2")
	for started := time.Now(); !hub.heard.Load(); time.Sleep(time.Second) {
		if time.Since(started) > 90*time.Second {
			t.Fatal("the window does not ask for the answer")
		}
	}
	shot(t, "6-help-answer")
	if got := string(w.ask("read", "state")); !strings.Contains(got, `\"server\":\"s1\"`) {
		t.Error("another city without a click: ", got)
	}
	shot(t, "6-help-taken", offer)
	w.until("in the offered city", func(s status) bool { return working(s) && slices.Contains(s.Core.Chain, "s2/outline") })
	seen := second.count("example.com")
	if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") || second.count("example.com") == seen {
		t.Error("not through the offered city: ", code, ip)
	}
	time.Sleep(5 * time.Second)
	shot(t, "6-help-closed", thanks)
	if help, _ := hub.help.Load().(string); help != "" {
		t.Error("the request is still open: ", help)
	}
}
