//go:build trial && phone

package trial

import (
	"net"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/tunnelserver"
)

// ownWays gives YouTube, a site and an app servers of their own, while the network of a WireGuard file is open and the
// rest goes through two servers. The site is in the direct list too, and its own way comes first.
func ownWays(t *testing.T, android int, first *vpnServer, address string, hub *fakeHub, openApp func(*testing.T)) {
	entry, tunnel, oslo := &vpnServer{}, &vpnServer{}, &vpnServer{}
	addresses := map[*vpnServer]string{first: address}
	port := func(s *vpnServer) string {
		address, err := s.open("127.0.0.1:0")
		must(t, err)
		t.Cleanup(s.close)
		addresses[s] = address
		_, port, _ := net.SplitHostPort(address)
		return port
	}
	awg := tunnelserver.Open(t, func(conn net.Conn, target string) { tunnel.forward(conn, conn, target) }, tunnel.sendUDP)
	awg["server"] = computer
	refresh := func(more string) {
		hub.more.Store(more)
		adb(t, "shell", "input", "keyevent", "HOME")
		time.Sleep(time.Second)
		openApp(t) // it asks the hub every time it is opened
		look(t, "VPN is on")
		time.Sleep(3 * time.Second)
	}
	refresh(secondServer(t, map[string]map[string]any{"awg": awg}) + shadowsocks("s3", "Берген", computer, port(entry)) + shadowsocks("s4", "Осло", computer, port(oslo)))

	back := func(times int) {
		for range times {
			adb(t, "shell", "input", "keyevent", "BACK")
			time.Sleep(time.Second)
		}
	}
	through := func(city, before string) {
		openPage(t, "Change the city", "Through another server")
		tap(t, city)
		if found, _ := find(3*time.Second, "Through another server"); found == nil { // the choice has closed the page
			openPage(t, "Change the city", "Through another server")
		}
		tap(t, "Through another server")
		look(t, "Off")
		tap(t, before)
		time.Sleep(time.Second)
		photo(t, "5-through")
		back(2)
		look(t, "VPN is on")
	}
	through("Амстердам", "Берген")
	defer func() {
		through("Automatic", "Off")
		refresh("")
	}()

	// app is a program of its own, when it is not empty
	open := func(what, app, site string, by *vpnServer) {
		t.Helper()
		host := strings.Split(site, "/")[2]
		seen := func(s *vpnServer) int { // a tunnel gets addresses
			if s == tunnel {
				return s.countAll()
			}
			return s.count(host)
		}
		code := ""
		for started := time.Now(); time.Since(started) < 25*time.Second; time.Sleep(time.Second) { // the VPN starts anew after every change
			before, others := seen(by), first.count(host)+entry.count(host)+oslo.count(host)
			if by != tunnel {
				others -= before
			}
			code, _ = visitAs(app, site)
			after, now := seen(by), first.count(host)+entry.count(host)+oslo.count(host)
			if by != tunnel {
				now -= after
			}
			if now > others {
				t.Logf("%s: %s, but by another server", what, code)
			} else if (code == "200" || code == "204") && after > before {
				t.Logf("%s after %.1f s", what, time.Since(started).Seconds())
				return
			}
		}
		t.Error(what, "does not go its way:", code)
	}
	openPage(t, "Settings", "What goes where")
	openPage(t, "What goes where", "Everything else")
	// city leaves the page of a service, a site or an app with a city of its own
	city := func(name string) {
		t.Helper()
		tap(t, "Through one city")
		look(t, "Where")
		photo(t, "5-ways-where")
		tap(t, name)
		look(t, "Through one city\nThrough "+name)
		photo(t, "5-ways-page")
		back(1)
	}
	seek(t, "youtube", "YouTube\nThe service")
	city("Лондон")
	look(t, "YouTube\nThrough Лондон")
	seek(t, "python.org", "python.org\nThe site")
	city("Осло")
	look(t, "python.org\nThrough Осло")
	photo(t, "5-ways")
	count := 2
	it := ""
	if android >= 29 { // an older one does not tell which app it is
		const player = "org.example.player"
		file := filepath.Join(t.TempDir(), "player.apk")
		run(t, "./listed.sh", player, file)
		adb(t, "install", file)
		defer output("adb", "uninstall", player)
		uid := regexp.MustCompile(`(?:userId|appId)=(\d+)`).FindStringSubmatch(adb(t, "shell", "dumpsys", "package", player))[1]
		adb(t, "shell", "cmd deviceidle whitelist +"+player) // Android gives no network to an app that nobody has opened
		it = "su " + uid + "," + uid + ",3003"
		seek(t, "Listed", "Listed app\nAn app")
		city("Осло")
		look(t, "Listed app\nThrough Осло")
		count++
	}
	back(2)
	look(t, "Own way: YouTube, cluster and ") // one line, as everything works
	photo(t, "5-ways-home")

	open("YouTube", "", "https://www.youtube.com/generate_204", tunnel)
	open("a site", "", "https://www.python.org/", oslo)
	open("the rest", "", "https://example.com/", first)
	if entry.count(computer) == 0 {
		t.Error("not through the server that stands first")
	}
	if it != "" {
		open("an app", it, "https://example.com/", oslo)
	}
	if code, address := visit("http://" + insideSite + "/"); code != "200" || address != insideSite {
		t.Error("the network of the file:", code, address)
	}
	if entry.count("www.python.org")+first.count("www.youtube.com")+oslo.count("www.youtube.com") > 0 {
		t.Error("a server has heard of what is not its business")
	}

	oslo.close()
	open("Oslo is silent", "", "https://www.python.org/", first)
	look(t, "python.org: Осло does not answer")
	photo(t, "5-ways-silent")
	first.close()
	entry.close()
	for _, site := range []string{"https://www.python.org", "https://example.com"} {
		if code, _ := visit(site); code != "000" {
			t.Error("open while nobody answers:", site, code)
		}
	}
	open("the others are silent", "", "https://www.youtube.com/generate_204", tunnel)
	for _, s := range []*vpnServer{first, entry, oslo} {
		_, err := s.open(addresses[s])
		must(t, err)
	}
	openPage(t, "Settings", "What goes where")
	openPage(t, "What goes where", "Everything else")
	for range count {
		row, before := look(t, "YouTube\nThrough", "python.org\nThrough", "python.org\nОсло", "Listed app\nThrough", "Listed app\nОсло"), "In the VPN"
		if strings.HasPrefix(row.Text+row.About, "python.org") {
			before = "Direct"
		}
		touch(t, row)
		look(t, "Which way")
		tap(t, before)
		back(1)
		time.Sleep(2 * time.Second)
	}
	back(2)
	look(t, "VPN is on")
}
