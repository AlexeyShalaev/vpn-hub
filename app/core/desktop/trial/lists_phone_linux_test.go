//go:build trial && phone

package trial

import (
	"strings"
	"testing"
	"time"
)

// adsAndFraud is a person who lets a closed site through with a tap, while Russian sites go past the VPN.
func adsAndFraud(t *testing.T, server *vpnServer, hub *fakeHub, openApp func(*testing.T)) {
	const ad, fraud, russian, next = "example.net", "example.org", "ya.ru", "iana.org"
	reopen := func() {
		adb(t, "shell", "input", "keyevent", "HOME")
		time.Sleep(time.Second)
		openApp(t) // it asks the hub every time it is opened
	}
	refresh := func() {
		reopen()
		look(t, "VPN is on")
	}
	opens := func(site string) bool { code, _ := visit("https://" + site + "/"); return code != "000" }
	until := func(what, site string, open bool) {
		t.Helper()
		for started := time.Now(); opens(site) != open; time.Sleep(300 * time.Millisecond) {
			if time.Since(started) > 30*time.Second {
				photo(t, "5-lists")
				t.Fatalf("%s: %s must be open: %v", what, site, open)
			}
		}
	}
	back := func() { adb(t, "shell", "input", "keyevent", "BACK"); time.Sleep(time.Second) }
	defer func() {
		hub.lists.Store(map[string]packedList(nil))
		refresh()
		until("the end", next, true)
	}()

	until("a hub without lists", russian, true)
	hub.offer(t, map[string][]string{"ads": {ad}, "fraud": {fraud, russian}})
	refresh()
	time.Sleep(5 * time.Second)
	adb(t, "shell", "input", "keyevent", "HOME") // the open app shows it by itself and needs no notification
	time.Sleep(time.Second)
	until("the list of the hub, in a direct zone", russian, false)
	adb(t, "shell", "cmd", "statusbar", "expand-notifications")
	told(t, "Closed: "+russian)
	time.Sleep(2 * time.Second)
	photo(t, "5-fraud")
	output("adb", "shell", "cmd", "statusbar", "collapse")
	until("ads are not blocked at first", ad, true)
	openApp(t)

	tap(t, "A fraud site was closed: "+russian)
	look(t, "Closed since the VPN is on")
	photo(t, "5-closed")
	before := server.count(russian)
	tap(t, "Allow "+russian)
	look(t, "Open "+russian+"?")
	photo(t, "5-allow")
	tap(t, "Open it anyway")
	until("allowed by a tap", russian, true)
	if server.count(russian) != before {
		t.Error("the allowed site must go directly as before")
	}
	if opens(fraud) {
		t.Error("the rest of the list must stay closed")
	}
	tap(t, "Block ads")
	until("the list of ads", ad, false)
	look(t, "Allow "+ad)
	photo(t, "5-ads")
	tap(t, "Allow "+ad) // without a question
	until("an allowed ad", ad, true)
	tap(t, "Block ads")
	back()

	// the same connection goes on while the list changes
	done := make(chan string)
	go func() { _, got := visit("http://" + speedSite + "/ slow"); done <- got }()
	time.Sleep(2 * time.Second)
	hub.offer(t, map[string][]string{"fraud": {next}})
	reopen() // the speed on the screen changes all the time now, and Android 8 cannot read such a screen
	until("another list", next, false)
	until("not in the list any more", fraud, true)
	select {
	case got := <-done:
		t.Fatal("the download was too short to try anything:", got)
	default:
	}
	if got := <-done; !strings.Contains(got, "200 MB <nil>") {
		t.Error("the download was broken:", got)
	}
	t.Log(output("adb", "shell", "dumpsys meminfo "+appID+" | grep -E 'TOTAL|Native Heap' | head -4"))
}
