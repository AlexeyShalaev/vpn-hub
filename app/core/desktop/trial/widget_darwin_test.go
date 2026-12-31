//go:build trial

package trial

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestWidget puts the widgets on the desktop out of the gallery of macOS and uses them like a person does. It
// goes together with TestMenu. The machines of GitHub run without System Integrity Protection, a Mac at home has it.
func TestWidget(t *testing.T) {
	if os.Getenv("MENU") == "" {
		t.Skip("no MENU")
	}
	if known := output("pluginkit", "-m", "-i", id+".widget"); !strings.Contains(known, id+".widget") {
		t.Fatalf("macOS does not know the widget: %s", known)
	}
	if runtime.GOARCH == "amd64" {
		t.Skip("the Notification Center crashes when the gallery opens: Metal does not work in GitHub's Macs with Intel")
	}
	desk := func(t *testing.T, what string, args ...string) string {
		t.Helper()
		return run(t, "bash", append([]string{"widget.sh", what}, args...)...)
	}
	picture := func(t *testing.T, name string) {
		t.Helper()
		time.Sleep(2 * time.Second)
		desk(t, "screen", name)
	}
	card := defaultCard(t)
	servers, ports := [2]*vpnServer{}, [2]string{}
	for i := range servers {
		servers[i] = &vpnServer{card: card}
		address, err := servers[i].open("127.0.0.1:0")
		must(t, err)
		_, ports[i], _ = net.SplitHostPort(address)
	}
	hub, more := openHub(t, "127.0.0.1", ports[0]), ""
	for i, city := range strings.Fields("Хельсинки Франкфурт Осло") {
		more += fmt.Sprintf(`, {"id": "s%d", "name": %q, "location": "", "state": "ready", "usage": {"used": 0, "limit": null}, "connections": [
			{"proto": "outline", "state": "ready", "core": {"type": "ss", "server": "127.0.0.1", "port": %s,
			 "cipher": "chacha20-ietf-poly1305", "password": %q, "udp": false}}]}`, i+2, city, ports[1], password)
	}
	hub.more.Store(more)

	w := openWindow(t)
	state, _ := json.Marshal(map[string]any{
		"hubs":   []any{map[string]any{"id": "hub-widget", "url": hub.URL, "name": "Дом", "token": "x", "protocols": map[string]any{}}},
		"active": "hub-widget", "lan": true, "language": "ru", "pause": 90,
	})
	next(t, "loud") // the same program of macOS draws messages and widgets
	defer func() {
		if t.Failed() {
			_ = os.WriteFile(os.Getenv("SHOTS")+"/w-failed.txt", []byte(output("bash", "widget.sh", "dump")), 0o600)
			desk(t, "screen", "w-failed")
		}
		if programRuns() {
			killProgram(t)
		}
		w.ask("stop", nil)
		w.until("off", func(s status) bool { return s.State == "off" })
		w.ask("save", `{"hubs": []}`)
		w.ask("forget", "hub-widget")
		next(t, "quiet")
	}()
	off := func(s status) bool { return s.State == "off" && s.Error == "" && s.Pause == 0 }
	paused := func(s status) bool { return s.State == "off" && s.Pause > 0 }
	at := func(id string) func(status) bool {
		return func(s status) bool { return working(s) && slices.Contains(s.Core.Chain, id+"/outline") }
	}
	through := func(t *testing.T, server *vpnServer) {
		t.Helper()
		before := server.count("example.com")
		if code, ip := curl("https://example.com"); code != "200" || server.count("example.com") == before {
			t.Errorf("not through the VPN: %s %s", code, ip)
		}
	}
	part := func(name string, run func(t *testing.T)) {
		t.Run(name, func(sub *testing.T) {
			w.t = sub
			defer func() { w.t = t }()
			defer func() {
				if sub.Failed() {
					_ = output("bash", "widget_why.sh", "w-why-"+strings.ReplaceAll(name, " ", "-"))
				}
			}()
			run(sub)
		})
	}

	startWindow(t) // macOS offers the widgets of a program that was opened once
	closeWindow(t)
	part("the gallery", func(t *testing.T) {
		desk(t, "add", "w-1-gallery", "1")
		desk(t, "see", "Not set up yet") // the machines of GitHub speak English
		desk(t, "see", "VPN Hub")
		picture(t, "w-1-no-hub")
	})
	if t.Failed() {
		return // there is nothing to press
	}
	w.ask("save", string(state))
	w.ask("refresh", "hub-widget")
	killProgram(t)
	startWindow(t)
	closeWindow(t)
	part("the small one", func(t *testing.T) {
		desk(t, "see", "VPN выключен")
		picture(t, "w-2-off")
		desk(t, "press", "Включить")
		w.until("on", at("s1"))
		through(t, servers[0])
		desk(t, "see", "VPN включён")
		desk(t, "see", "Выключить")
		picture(t, "w-2-on")
	})
	part("an old copy goes to the trash", func(t *testing.T) { // see macos/Runner/Copy.swift
		copied := os.Getenv("HOME") + "/Desktop/VPN Hub.app"
		trash := func() {
			finder := `tell application "Finder" to `
			run(t, "osascript", "-e", finder+`delete (POSIX file "`+copied+`" as alias)`)
			time.Sleep(4 * time.Second)
			run(t, "osascript", "-e", finder+"empty trash")
			time.Sleep(12 * time.Second)
		}
		for _, runs := range []bool{true, false} {
			run(t, "ditto", "/Applications/VPN Hub.app", copied)
			run(t, "open", copied)
			time.Sleep(8 * time.Second)
			if runs {
				trash()
			} else {
				killProgram(t)
				trash()
				startWindow(t)
			}
			closeWindow(t)
			desk(t, "press", "Выключить")
			w.until("off", off)
			desk(t, "press", "Включить")
			w.until("on", working)
		}
	})
	part("the medium one", func(t *testing.T) {
		desk(t, "add", "w-3-gallery", "2")
		desk(t, "see", "Outline")
		picture(t, "w-3-medium")
		desk(t, "press", "Хельсинки")
		w.until("in the other city", at("s2"))
		through(t, servers[1])
		time.Sleep(3 * time.Second)
		picture(t, "w-3-city")
		desk(t, "press", "Пауза 1 ч 30 мин")
		w.until("paused", paused)
		desk(t, "see", "Пауза до")
		picture(t, "w-3-paused")
		desk(t, "press", "Не включать")
		w.until("off", off)
		desk(t, "press", "Авто")
		time.Sleep(time.Second)
		desk(t, "press", "Включить")
		w.until("back to the first city", at("s1"))
	})
	part("the look", func(t *testing.T) {
		desk(t, "see", "Outline")
		desk(t, "dark", "yes")
		time.Sleep(3 * time.Second)
		picture(t, "w-4-dark")
		desk(t, "beside")
		time.Sleep(3 * time.Second)
		picture(t, "w-4-opened") // the window, and the widgets behind another program
		closeWindow(t)
		desk(t, "dark", "no")
	})
	part("a change from elsewhere", func(t *testing.T) {
		w.ask("stop", nil)
		w.until("off", off)
		desk(t, "see", "VPN выключен")
		for _, server := range servers {
			server.close()
		}
		w.ask("start", nil)
		desk(t, "see", "Нет ответа")
		picture(t, "w-5-no-answer")
		for i, server := range servers {
			_, err := server.open("127.0.0.1:" + ports[i])
			must(t, err)
		}
		w.until("on", working)
		desk(t, "see", "VPN включён")
	})
	part("without the program", func(t *testing.T) {
		killProgram(t)
		desk(t, "press", "Выключить")
		w.until("off", off)
		desk(t, "see", "VPN выключен")
		desk(t, "press", "Включить")
		w.until("on", working)
		desk(t, "see", "VPN включён")
	})
	part("after a crash of the service", func(t *testing.T) {
		killService(t)
		time.Sleep(3 * time.Second)
		w.until("on", working)
		startWindow(t)
		closeWindow(t)
		desk(t, "press", "Выключить")
		w.until("off", off)
		desk(t, "see", "VPN выключен")
		picture(t, "w-6-crash")
	})
	part("after an update", func(t *testing.T) {
		before := strings.Fields(output("pgrep", "-x", "VPNHubWidget"))
		if len(before) == 0 {
			t.Log("the widget does not run, so nothing shows whether an update ends it")
		}
		setup(t)
		// this is the same version again; the widget of an older one would draw what macOS refuses
		for _, one := range strings.Fields(output("pgrep", "-x", "VPNHubWidget")) {
			if slices.Contains(before, one) {
				t.Errorf("the widget from before the update still runs: %s", one)
			}
		}
		time.Sleep(5 * time.Second)
		picture(t, "w-7-updated") // nobody has started the program yet
		desk(t, "press", "Включить")
		w.until("on", working)
		desk(t, "see", "VPN включён")
		startWindow(t)
		closeWindow(t)
		picture(t, "w-7-on")
		desk(t, "press", "Выключить")
		w.until("off", off)
	})
}
