package core

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// call is a connection that a program keeps open.
type call struct {
	net.Conn
	pages *bufio.Reader
	host  string
}

func (w *world) call(host, program string) *call {
	w.t.Helper()
	near, far := net.Pipe()
	to := &C.Metadata{NetWork: C.TCP, Type: C.TUN, SrcIP: netip.MustParseAddr(TunAddress()), SrcPort: 40000, Host: host, Process: program}
	_, _ = fmt.Sscan(w.port, &to.DstPort)
	go tunnel.Tunnel.HandleTCPConn(far, to)
	c := &call{near, bufio.NewReader(near), host}
	w.t.Cleanup(func() { near.Close() })
	if !c.goesOn() {
		w.t.Fatal(host, "does not open\n", Journal())
	}
	return c
}

func (c *call) goesOn() bool {
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(c, "GET / HTTP/1.1\r\nHost: %s:80\r\n\r\n", c.host); err != nil {
		return false
	}
	answer, err := http.ReadResponse(c.pages, nil)
	if err != nil {
		return false
	}
	page, err := io.ReadAll(answer.Body)
	return err == nil && string(page) == "page of "+c.host
}

// A call and a download go on while the person sends a site another way.
func TestOtherRulesKeepWhatIsOpen(t *testing.T) {
	usual := []Way{{Sites: []string{"video.example"}, Server: "s2"}}
	w := newWorld(t, time.Minute, map[string]any{"server": "s1", "ways": usual, "sites": []string{"past.example"}}, "s1", []string{"outline"}, "s2", []string{"outline"})
	before := atWork
	mu.Lock()
	running = true
	atWork.home, atWork.profile, atWork.settings = w.home, w.profile, w.settings
	ruling.rules = tunnel.Rules()
	mu.Unlock()
	t.Cleanup(func() {
		leaveGuard()
		mu.Lock()
		running, atWork = false, before
		ruling.rules, ruling.parts = nil, nil
		mu.Unlock()
	})
	var now map[string]any
	_ = json.Unmarshal([]byte(w.settings), &now)
	take := func(key string, value any) bool {
		mu.Lock()
		defer mu.Unlock()
		now[key] = value
		return rerule(w.home, w.profile, asText(now), func(*config.Config) {})
	}
	w.comes("other.example", "s1", 5*time.Second)
	w.comes("video.example", "s2", 5*time.Second)
	chat, shop, video, player := w.call("chat.example", ""), w.call("shop.example", ""), w.call("video.example", ""), w.call("game.example", "player.exe")
	state := func(when string, open map[*call]bool) {
		t.Helper()
		for c, want := range open {
			if got := c.goesOn(); got != want {
				t.Errorf("%s: %s is open: %v\n%s", when, c.host, got, Journal())
			}
		}
	}

	if !take("sites", []string{"past.example", "shop.example"}) {
		t.Fatal("one more site starts the VPN again")
	}
	state("a site goes past the VPN", map[*call]bool{chat: true, shop: false, video: true, player: true})
	if w.goes("shop.example"); !w.others.heard("shop.example") {
		t.Error("the site does not go past the VPN")
	}
	if !take("ways", []Way{{Sites: []string{"video.example", "chat.example"}, Server: "s2"}}) {
		t.Fatal("one more site of a way starts the VPN again")
	}
	state("a site goes another way", map[*call]bool{chat: false, video: true, player: true})
	if got := w.goes("chat.example"); got != "s2" {
		t.Error("the site goes by", got)
	}
	if !take("apps", []string{"player.exe"}) {
		t.Fatal("a program starts the VPN again")
	}
	state("a program goes past the VPN", map[*call]bool{video: true, player: false})
	if !take("noAds", true) || !take("lists", []string{"ru"}) {
		t.Fatal("a list starts the VPN again")
	}
	state("a list", map[*call]bool{video: true})
	if w.goes("page.ru"); !w.others.heard("page.ru") {
		t.Error("the list does nothing")
	}

	// a server that has been silent for a while is asked at once when the person sends something more to it
	w.cities["s2"].lost.Store(true)
	w.comes("video.example", "s1", 20*time.Second)
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
		w.goes("video.example")
	}
	w.cities["s2"].lost.Store(false)
	if !take("ways", []Way{{Sites: []string{"video.example", "chat.example", "news.example"}, Server: "s2"}}) {
		t.Fatal("one more site for a silent server starts the VPN again")
	}
	if got := w.goes("news.example"); got != "s2" {
		t.Error("the silent server is not asked again, the site goes by", got, "\n", Journal())
	}
	if got := waysHealth(tunnel.Proxies())["s2"]; got == "away" {
		t.Error("the server still counts as silent")
	}
	video = w.call("video.example", "")

	if take("lists", []string{"ru"}) {
		t.Error("nothing new, somebody wants a new start")
	}
	for key, value := range map[string]any{
		"server": "s2", "dns": "192.0.2.54", "mtu": 1300, "ways": []Way{{Sites: []string{"video.example"}, Server: "s1"}}, "proxy": Door{Port: 20808, Password: "long enough to be good"},
	} {
		was := now[key]
		if take(key, value) {
			t.Error("the VPN has to start again for", key)
		}
		now[key] = was
	}
	state("a refused change", map[*call]bool{video: true})
}
