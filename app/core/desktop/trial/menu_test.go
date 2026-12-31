//go:build trial && !phone

package trial

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMenu uses what is next to the clock like a person does: the menu, the hotkey and the messages. It has a step of its
// own before the big trial, see app-windows.yml.
func TestMenu(t *testing.T) {
	if os.Getenv("MENU") == "" {
		t.Skip("no MENU")
	}
	card := defaultCard(t)
	servers, ports := [2]*vpnServer{}, [2]string{}
	for i := range servers {
		servers[i] = &vpnServer{card: card}
		address, err := servers[i].open("127.0.0.1:0")
		must(t, err)
		_, ports[i], _ = net.SplitHostPort(address)
	}
	first, second := servers[0], servers[1]
	hub := openHub(t, "127.0.0.1", ports[0])
	more := ""
	for i, city := range strings.Fields("Хельсинки Франкфурт Осло Варшава Прага Вена Милан Мадрид Лиссабон Дублин Рига Стокгольм") {
		more += fmt.Sprintf(`, {"id": "s%d", "name": %q, "location": "", "state": "ready", "usage": {"used": 0, "limit": null}, "connections": [
			{"proto": "outline", "state": "ready", "core": {"type": "ss", "server": "127.0.0.1", "port": %s,
			 "cipher": "chacha20-ietf-poly1305", "password": %q, "udp": false}}]}`, i+2, city, ports[1], password)
	}
	hub.more.Store(more)

	w := openWindow(t)
	state, _ := json.Marshal(map[string]any{
		"hubs":   []any{map[string]any{"id": "hub-menu", "url": hub.URL, "name": "Дом", "token": "x", "protocols": map[string]any{}}},
		"active": "hub-menu", "lan": true, "language": "ru",
	})
	w.ask("save", string(state))
	w.ask("refresh", "hub-menu")
	loud := false
	defer func() {
		if t.Failed() {
			next(t, "screen", "m-failed")
		}
		if loud {
			next(t, "quiet")
		}
		if programRuns() {
			killProgram(t)
		}
		w.ask("stop", nil)
		w.until("off", func(s status) bool { return s.State == "off" })
		w.ask("save", `{"hubs": []}`)
		w.ask("forget", "hub-menu")
	}()

	off := func(s status) bool { return s.State == "off" && s.Error == "" }
	through := func(t *testing.T, server *vpnServer, name string) {
		t.Helper()
		before := server.count("example.com")
		if code, ip := curl("https://example.com"); code != "200" || server.count("example.com") == before {
			t.Errorf("not through %s: %s %s", name, code, ip)
		}
	}
	at := func(id string) func(status) bool {
		return func(s status) bool { return working(s) && slices.Contains(s.Core.Chain, id+"/outline") }
	}
	// asIcon starts the program and leaves only the icon.
	asIcon := func(t *testing.T) {
		t.Helper()
		if programRuns() {
			killProgram(t)
		}
		for range 3 {
			startWindow(t)
			closeWindow(t)
			if programRuns() {
				return
			}
			t.Log("the window was closed before the program knew that it has an icon") // a slow machine, the first start
		}
	}
	part := func(name string, run func(t *testing.T)) {
		t.Run(name, func(sub *testing.T) {
			w.t = sub
			defer func() { w.t = t }()
			run(sub)
		})
	}

	asIcon(t)
	part("the menu", func(t *testing.T) {
		t.Log(next(t, "pick", "m-1-off", "Включить"))
		w.until("on", at("s1"))
		through(t, first, "Амстердам")
		time.Sleep(6 * time.Second)
		t.Log(next(t, "pick", "m-2-on", "Хельсинки"))
		w.until("in the other city", at("s2"))
		through(t, second, "Хельсинки")
		t.Log(next(t, "pick", "m-3-city", "Ещё…"))
		time.Sleep(2 * time.Second)
		shot(t, "m-4-more")
		closeWindow(t)
	})
	part("a pause", func(t *testing.T) {
		paused := func(s status) bool { return off(s) && s.Pause > 0 }
		t.Log(next(t, "pick", "m-4-pause", "Пауза: 15 минут"))
		w.until("paused", paused)
		t.Log(next(t, "pick", "m-4-paused", "Включить сейчас"))
		w.until("on", at("s2"))
		time.Sleep(3 * time.Second)
		t.Log(next(t, "pick", "m-4-pause-again", "Пауза: 1 час"))
		w.until("paused", paused)
		t.Log(next(t, "pick", "m-4-paused-again", "Не включать"))
		w.until("off", func(s status) bool { return off(s) && s.Pause == 0 })
		w.ask("start", nil)
		w.until("on", at("s2"))
		time.Sleep(3 * time.Second)
	})
	part("the settings", func(t *testing.T) {
		killProgram(t) // it still shows the cities
		startWindow(t)
		shot(t, "m-5-settings", settings)
		shot(t, "m-5-keys", appPart, hotkeyRow)
		next(t, "press") // only the window hears it now
		time.Sleep(3 * time.Second)
		if s := w.status(); s.State != "on" {
			t.Error("the keys work while the person chooses others: ", s)
		}
		killProgram(t)
	})
	part("the keys are taken", func(t *testing.T) {
		other := otherProgram()
		out, err := other.StdoutPipe()
		must(t, err)
		must(t, other.Start())
		defer func() { _ = other.Process.Kill(); _ = other.Wait() }()
		if line, _ := bufio.NewReader(out).ReadString('\n'); strings.TrimSpace(line) != "held" {
			t.Fatal("the other program: ", line)
		}
		startWindow(t)
		shot(t, "m-6-taken", settings)
		next(t, "press")
		time.Sleep(3 * time.Second)
		if s := w.status(); s.State != "on" {
			t.Error("another program has these keys: ", s)
		}
		closeWindow(t)
		t.Log(next(t, "pick", "m-6-taken-menu", "Авто"))
		w.until("back to the first city", at("s1"))
	})
	part("the hotkey", func(t *testing.T) {
		asIcon(t) // the keys are free again
		next(t, "loud")
		loud = true
		next(t, "press")
		w.until("off", off)
		time.Sleep(time.Second)
		t.Log(next(t, "allow"))
		next(t, "screen", "m-7-hotkey-off")
		if secondLanguage(t, true) {
			defer secondLanguage(t, false)
		}
		next(t, "press")
		w.until("on", at("s1"))
		time.Sleep(2 * time.Second)
		next(t, "screen", "m-7-hotkey-on")
	})
	part("the buttons of a message", func(t *testing.T) {
		asIcon(t)
		for i, press := range messageButtons {
			w.ask("start", nil)
			w.until("on", working)
			time.Sleep(3 * time.Second)
			for _, server := range servers {
				server.close()
			}
			for range 6 { // the VPN looks at its servers again when somebody needs them
				go curl("https://example.com")
			}
			w.until("no answer", func(s status) bool { return s.Core.Health == "down" })
			t.Log(next(t, press[0], fmt.Sprintf("m-8-message-%d", i+1), press[1]))
			if press[1] == "Выключить" {
				w.until("off", off)
			} else {
				time.Sleep(3 * time.Second)
				t.Log(next(t, "screen", "m-8-cities")) // the window comes to the front by itself
				closeWindow(t)
			}
			for j, server := range servers {
				_, err := server.open("127.0.0.1:" + ports[j])
				must(t, err)
			}
		}
	})
}
