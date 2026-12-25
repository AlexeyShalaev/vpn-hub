//go:build trial && phone

package trial

import (
	"net"
	"strings"
	"testing"
	"time"
)

// asksForHelp is a person whose city has gone silent: the app finds it out, the request goes to the hub, the phone tells
// about the answer while the app is closed, and its button changes the city.
func asksForHelp(t *testing.T, way *wire, hub *fakeHub, openApp func(*testing.T)) {
	second := &vpnServer{}
	address, err := second.open("127.0.0.1:0")
	must(t, err)
	defer second.close()
	_, port, _ := net.SplitHostPort(address)
	home := func() {
		adb(t, "shell", "input", "keyevent", "HOME")
		time.Sleep(time.Second)
	}
	choose := func(city string) {
		openPage(t, "Change the city", "Automatic")
		tap(t, city)
		if found, _ := find(3*time.Second, "Add a hub"); found != nil { // the choice has not closed the page
			adb(t, "shell", "input", "keyevent", "BACK")
		}
	}
	hub.more.Store(shadowsocks("s2", "Варшава", computer, port))
	home()
	openApp(t)
	look(t, "VPN is on")
	time.Sleep(3 * time.Second)
	choose("Амстердам")
	look(t, "VPN is on")
	defer func() {
		way.cut.Store(false)
		hub.help.Store("")
		hub.more.Store("")
		if t.Failed() { // some screen of the app is open
			t.Logf("log of the phone:\n%s", output("adb", "logcat", "-d", "-b", "main,system,crash", "-s", "VpnHub:*", "AndroidRuntime:E", "GoLog:*", "Go:*", "libc:F", "DEBUG:*",
				"ActivityManager:I", "ActivityTaskManager:I", "lowmemorykiller:*"))
			for range 4 {
				adb(t, "shell", "input", "keyevent", "BACK")
				time.Sleep(time.Second)
			}
			openApp(t)
		}
		choose("Automatic")
		home()
		openApp(t)
	}()

	way.cut.Store(true)
	go visit("https://example.com") // so that the VPN notices it
	look(t, "No answer from the servers")
	photo(t, "6-trouble")
	tap(t, "Help me")
	look(t, "Go to Варшава")
	photo(t, "6-help-found")
	tap(t, "Write to the owner")
	tap(t, "Nothing opens")
	photo(t, "6-help-write")
	if asked, _ := hub.asked.Load().(string); asked != "" {
		t.Error("sent before the button: ", asked)
	}
	tap(t, "Send")
	look(t, "Sent")
	photo(t, "6-help-sent")
	lookAtRequest(t, hub, computer, port)

	// the app is closed: the VPN asks the hub right after its server has fallen silent, and then every five minutes
	home()
	answerHelp(hub, "s2")
	way.cut.Store(false)
	for started := time.Now(); ; time.Sleep(time.Second) { // the notification of the VPN tells what the VPN itself knows
		visit("https://example.com")
		if !strings.Contains(output("adb", "shell", "dumpsys", "notification", "--noredact"), "No answer") {
			break
		}
		if time.Since(started) > 2*time.Minute {
			t.Fatal("the city does not come back")
		}
	}
	way.cut.Store(true)
	go visit("https://example.com")
	for started := time.Now(); ; time.Sleep(2 * time.Second) {
		if hub.heard.Load() {
			t.Logf("the phone knows the answer after %.0f s", time.Since(started).Seconds())
			break
		}
		if time.Since(started) > 330*time.Second {
			t.Fatal("the phone does not ask for the answer")
		}
	}
	adb(t, "shell", "cmd", "statusbar", "expand-notifications")
	told(t, "The owner has answered", "Возьми другой город")
	time.Sleep(2 * time.Second)
	photo(t, "6-help-told")
	output("adb", "shell", "cmd", "statusbar", "collapse")

	adb(t, "shell", "am", "start", "-n", appID+"/.MainActivity", "-a", appID+".HELP")
	look(t, "The owner has answered\nВозьми другой город")
	photo(t, "6-help-answer")
	seen := func() bool {
		before := second.count("example.com")
		code, ip := visit("https://example.com")
		return code == "200" && strings.HasPrefix(ip, "198.18.") && second.count("example.com") > before
	}
	if seen() {
		t.Error("another city without a tap")
	}
	tap(t, "Go to Варшава")
	for started := time.Now(); !seen(); time.Sleep(time.Second) {
		if time.Since(started) > 45*time.Second {
			photo(t, "6-help-not-taken")
			t.Fatal("not through the offered city")
		}
	}
	photo(t, "6-help-taken")
	tap(t, "It works, thanks")
	look(t, "Write to the owner")
	if help, _ := hub.help.Load().(string); help != "" {
		t.Error("the request is still open: ", help)
	}
	adb(t, "shell", "input", "keyevent", "BACK")
	look(t, "VPN is on")
}
