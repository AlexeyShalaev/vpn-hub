//go:build !android

package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/proxy"
)

// flat is a home where the tests are the guests: everything stays on this computer.
type flat struct {
	t            *testing.T
	router, card string // the number of the router, and of the guest
	folder       string
	asked        Guests
}

func openFlat(t *testing.T) *flat {
	f := &flat{t: t, router: "02:00:00:00:00:01", card: "02:00:00:00:00:07", folder: t.TempDir(), asked: Guests{Port: nextPort(), Password: "kf7mx2pq9d"}}
	usual, usualRouter, usualHardware, usualAt, wasRunning := besideMe, routerNow, hardware, guestsAt, running
	besideMe = func(netip.Addr) netip.Prefix { return netip.MustParsePrefix("127.0.0.1/8") }
	routerNow = func() netip.Addr { return netip.MustParseAddr("127.0.0.9") }
	hardware = func(of netip.Addr) string {
		if of == routerNow() {
			return f.router
		}
		return f.card
	}
	guestsAt, running = "127.0.0.1", true
	t.Cleanup(func() {
		f.let(Guests{})
		besideMe, routerNow, hardware, guestsAt, running = usual, usualRouter, usualHardware, usualAt, wasRunning
	})
	return f
}

func (f *flat) let(asked Guests) {
	if asked.Port != 0 {
		f.asked = asked
	}
	text, _ := json.Marshal(map[string]any{"guests": asked})
	LetGuests(f.folder, string(text))
}

// moves brings the computer to another network.
func (f *flat) moves(router string) {
	guests.Lock()
	defer guests.Unlock()
	f.router, guests.looked = router, time.Time{}
}

func (f *flat) status() (state string, came []guest) {
	f.t.Helper()
	var now struct {
		State string
		Came  []guest
	}
	text, _ := json.Marshal(guestsStatus())
	if err := json.Unmarshal(text, &now); err != nil {
		f.t.Fatal(err)
	}
	return now.State, now.Came
}

// get opens a page like a console does, and tells the answer or "shut".
func (f *flat) get(kind, password, page string) string {
	f.t.Helper()
	at := fmt.Sprint("127.0.0.1:", f.asked.Port)
	way := &http.Transport{DisableKeepAlives: true}
	defer way.CloseIdleConnections()
	if kind == "http" {
		way.Proxy = http.ProxyURL(&url.URL{Scheme: kind, Host: at})
		if password != "" {
			way.Proxy = http.ProxyURL(&url.URL{Scheme: kind, Host: at, User: url.UserPassword(DoorUser, password)})
		}
	} else {
		var who *proxy.Auth
		if password != "" {
			who = &proxy.Auth{User: DoorUser, Password: password}
		}
		dialer, _ := proxy.SOCKS5("tcp", at, who, proxy.Direct)
		way.DialContext = func(_ context.Context, network, address string) (net.Conn, error) {
			return dialer.Dial(network, address)
		}
	}
	client := http.Client{Transport: way, Timeout: 5 * time.Second}
	answer, err := client.Get(page)
	if err != nil {
		return "shut"
	}
	defer answer.Body.Close()
	_, _ = io.Copy(io.Discard, answer.Body)
	return fmt.Sprint(answer.StatusCode)
}

func TestGuestsComeInWithThePasswordOrByTheirCard(t *testing.T) {
	r := runOwn(t, map[string]any{"lan": true, "sites": []string{"shop.example"}})
	f := openFlat(t)
	f.let(f.asked)
	enters := func(about string, want bool, kind, password string) {
		t.Helper()
		name := strings.ReplaceAll(about, " ", "-") + "-" + kind + ".example.org"
		answer := f.get(kind, password, "http://"+name+"/")
		if got := r.others.heard(name); got != want {
			t.Errorf("%s, %s: %v, %s", about, kind, got, answer)
		}
	}
	both := func(about string, want bool, password string) {
		t.Helper()
		for _, kind := range []string{"http", "socks5"} {
			enters(about, want, kind, password)
		}
	}
	both("no password", false, "")
	both("a wrong one", false, "kf7mx2pq9x")
	if state, came := f.status(); state != "open" || len(came) != 1 || came[0].Card != f.card || came[0].In {
		t.Error("somebody at the door:", state, came)
	}
	both("the right one", true, f.asked.Password)
	if _, came := f.status(); len(came) != 1 || !came[0].In {
		t.Error("the guest is in:", came)
	}
	first := guests.open
	f.let(Guests{f.asked.Port, f.asked.Password, []string{f.card}})
	if guests.open != first {
		t.Error("others lose their connections because one more is let in")
	}
	both("a card that is known", true, "")
	f.card = "02:00:00:00:00:08"
	both("another card", false, "")
	f.card = ""
	both("a card without a number", false, "")
	f.card = "02:00:00:00:00:07"
	f.let(Guests{f.asked.Port, f.asked.Password, nil})
	both("a card not known any more", false, "")

	f.let(Guests{f.asked.Port, "a new word 1", nil})
	both("the old password", false, "kf7mx2pq9d")
	both("the new password", true, "a new word 1")

	for _, weak := range []Guests{{f.asked.Port, "", nil}, {f.asked.Port, "short", nil}, {80, "kf7mx2pq9d", nil}} {
		if f.let(weak); guests.open != nil {
			t.Error("opened with", weak)
		}
	}
	if f.let(Guests{}); guestsStatus() != nil {
		t.Error("nobody is wanted, and the door is there")
	}
}

func TestGuestsOnlyAtHome(t *testing.T) {
	r := runOwn(t, map[string]any{"lan": true})
	f := openFlat(t)
	f.let(f.asked)
	enters := func(name string) bool {
		f.get("http", f.asked.Password, "http://"+name+"/")
		return r.others.heard(name)
	}
	if !enters("home.example.org") {
		t.Error("not at home")
	}
	f.moves("02:00:00:00:00:02")
	if state, _ := f.status(); state != "elsewhere" || enters("cafe.example.org") {
		t.Error("the door is open in a cafe:", state)
	}
	f.let(f.asked) // the VPN starts again there
	if enters("again.example.org") {
		t.Error("the door is open in a cafe after a new start")
	}
	GuestsHere()
	if state, _ := f.status(); state != "open" || !enters("summer.example.org") {
		t.Error("the person has allowed it here:", state)
	}
	f.moves("")
	if state, _ := f.status(); state != "alone" || enters("unknown.example.org") {
		t.Error("a network without a number:", state)
	}
	f.moves("02:00:00:00:00:01")
	if state, _ := f.status(); state != "open" || !enters("back.example.org") {
		t.Error("back at home:", state)
	}
	besideMe = func(netip.Addr) netip.Prefix { return netip.MustParsePrefix("127.0.0.5/8") }
	f.moves("02:00:00:00:00:01")
	if enters("other.example.org") {
		t.Error("through another address of this computer")
	}
	if _, err := os.Stat(filepath.Join(f.folder, guestsFile)); err != nil {
		t.Error(err)
	}
	f.let(Guests{})
	if _, err := os.Stat(filepath.Join(f.folder, guestsFile)); err == nil {
		t.Error("the networks stay after it is turned off")
	}
}

func TestTheWindowDoesNotWaitForASilentRouter(t *testing.T) {
	f := openFlat(t)
	f.let(f.asked)
	quick, silent := hardware, make(chan struct{})
	defer func() { hardware = quick }()
	hardware = func(of netip.Addr) string { <-silent; return "02:00:00:00:00:03" }
	guests.Lock()
	guests.looked = time.Now().Add(-time.Minute)
	guests.Unlock()
	said := make(chan string, 1)
	go func() { state, _ := f.status(); said <- state }()
	select {
	case state := <-said:
		if state != "open" {
			t.Error("before the router answers:", state)
		}
	case <-time.After(3 * time.Second):
		t.Error("the window waits")
	}
	close(silent)
	for range 100 {
		if state, _ := f.status(); state == "elsewhere" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the other network was not noticed")
}

func TestABusyPortOfGuests(t *testing.T) {
	f := openFlat(t)
	busy, err := net.Listen("tcp4", fmt.Sprint("127.0.0.1:", f.asked.Port))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	f.let(f.asked)
	if state, _ := f.status(); state != "busy" {
		t.Error(state)
	}
}

func TestWhereGuestsMayGo(t *testing.T) {
	place := openCluster(t, "")
	own := ownOf(t, place.file, "own-abcd")
	whole := own
	whole.ID, whole.Networks = "own-whole", []string{everything}
	r := runOwn(t, map[string]any{
		"lan": true, "own": []Own{own, whole}, "sites": []string{"shop.example", "trap.example", "gone.example"}, "apps": []string{"other.exe"},
		"ways": []Way{{Sites: []string{"wiki.example"}, Server: "own-whole"}},
	})
	usual := leadsTo
	leadsTo = func(_ context.Context, name string) (netip.Addr, error) {
		if ip, ok := map[string]string{"shop.example": "203.0.113.7", "trap.example": "127.0.0.1", "nas.trap.example": "192.168.1.5"}[name]; ok {
			return netip.ParseAddr(ip)
		}
		return netip.Addr{}, net.ErrClosed
	}
	t.Cleanup(func() { leadsTo = usual })
	f := openFlat(t)
	f.let(f.asked)
	for _, one := range []struct{ to, heard string }{
		{"www.example.org", "www.example.org:80"},
		{"198.51.100.4", "198.51.100.4:80"},
		{"shop.example", "203.0.113.7:80"}, // past the VPN, as on this computer
		{"trap.example", ""}, {"nas.trap.example", ""}, {"gone.example", ""},
		{"127.0.0.1", ""}, {"192.168.1.1", ""}, {"10.66.0.5", ""}, {"169.254.1.1", ""}, {"100.100.1.1", ""}, {"198.18.0.7", ""}, {"[::1]", ""}, {"[2001:db8::1]", ""},
		{"localhost", ""}, {"printer", ""}, {"printer.local", ""}, {"db.internal", ""},
		{"node1.cluster.example", "node1.cluster.example:80"}, // the usual way, where nobody knows this name
		{"wiki.example", ""},
	} {
		for _, kind := range []string{"http", "socks5"} {
			r.others.mu.Lock()
			r.others.asked = nil
			r.others.mu.Unlock()
			answer := f.get(kind, f.asked.Password, "http://"+one.to+"/")
			r.others.mu.Lock()
			asked := slices.Clone(r.others.asked)
			r.others.mu.Unlock()
			if got := strings.Join(asked, " "); got != one.heard || answer == "200" {
				t.Errorf("%s, %s: %q, %s", one.to, kind, got, answer)
			}
		}
	}
}
