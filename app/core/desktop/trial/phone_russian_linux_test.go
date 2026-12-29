//go:build trial && phone

package trial

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// russian tries what goes past the VPN from the first start: Russian sites, and the whole of a Russian app that comes
// when the VPN is on already. The app is an empty one with the name of VK.
func russian(t *testing.T, android int, server *vpnServer) {
	went := func(who, site string) (code string, through bool) {
		host := strings.Split(site, "/")[2]
		before := server.count(host)
		code, _ = visitAs(who, site)
		return code, server.count(host) > before
	}
	usual := server.count("ya.ru")
	if code, _ := patiently(t, func() (string, string) { return visit("https://ya.ru/robots.txt") }); code != "200" || server.count("ya.ru") != usual {
		t.Error("a Russian site must see the usual address:", code)
	}
	if _, through := went("", "https://4pda.ru/"); !through {
		t.Error("a Russian site that is closed in Russia must be opened through the VPN")
	}
	if code, through := went("", "https://example.com/"); code != "200" || !through {
		t.Error("a foreign site must see the address of the server:", code, through)
	}

	const vk = "com.vkontakte.android"
	file := filepath.Join(t.TempDir(), "vk.apk")
	run(t, "./listed.sh", vk, file)
	adb(t, "install", file)
	defer output("adb", "uninstall", vk)
	uid := regexp.MustCompile(`(?:userId|appId)=(\d+)`).FindStringSubmatch(adb(t, "shell", "dumpsys", "package", vk))[1]
	adb(t, "shell", "cmd deviceidle whitelist +"+vk) // Android gives no network to an app that nobody has opened
	it := "su " + uid + "," + uid + ",3003"
	until := func(inside bool) {
		t.Helper()
		for started := time.Now(); ; time.Sleep(time.Second) {
			code, through := went(it, "https://example.com/")
			if code == "200" && through == inside {
				t.Logf("the app is in the VPN: %v, after %.1f s", inside, time.Since(started).Seconds())
				return
			}
			if time.Since(started) > 30*time.Second {
				t.Fatalf("the app must be in the VPN: %v, but: %s %v", inside, code, through)
			}
		}
	}
	until(false)
	refused := func() {
		t.Helper()
		tunnel := regexp.MustCompile(`tun\d+`).FindString(adb(t, "shell", "ip -o -4 addr")) // another one after every start
		if tunnel == "" {
			t.Fatal("no interface of the VPN")
		}
		code, through := went(it+" env BIND="+tunnel, "https://1.1.1.1/")
		t.Log("straight into the interface:", code, through)
		if android >= 29 && (code != "000" || through) {
			t.Error("an app outside the VPN must not see the address of the server")
		}
	}
	refused()
	// Android takes the old interface away before the new one when the apps change, for up to half a second on a slow phone,
	// see HubVpnService.installed
	for started := time.Now(); ; time.Sleep(300 * time.Millisecond) {
		code, through := went("", "https://example.com/")
		if code == "200" && through {
			t.Logf("the other apps are in the VPN after %.1f s", time.Since(started).Seconds())
			break
		}
		t.Log("the other apps for a moment:", code, through)
		if time.Since(started) > 5*time.Second {
			t.Error("the other apps stay in the VPN:", code, through)
			break
		}
	}

	page := func(line, page string) {
		t.Helper()
		openPage(t, line, page)
		touch(t, further(t, "Apps"))
		look(t, "Only the marked in the VPN")
	}
	mark := func() {
		t.Helper()
		for range 5 {
			if found, _ := find(4*time.Second, "Listed app"); found != nil {
				break
			}
			adb(t, "shell", "input", "swipe", "540", "1500", "540", "900", "400")
		}
		tap(t, "Listed app")
	}
	leave := func() {
		adb(t, "shell", "input", "keyevent", "BACK")
		time.Sleep(time.Second)
		adb(t, "shell", "input", "keyevent", "BACK")
		look(t, "VPN is on")
	}
	page("Direct", "Russian apps")
	photo(t, "5-apps")
	mark()
	leave()
	until(true)
	page("Direct", "Russian apps")
	mark()
	leave()
	until(false)
	refused()

	if android < 29 {
		return
	}
	// only this app in the VPN: Android then asks the private DNS of the person for it, and that is no app at all
	page("Direct", "Russian apps")
	tap(t, "Only the marked in the VPN")
	mark()
	leave()
	until(true)
	adb(t, "shell", "settings put global private_dns_specifier dns.google; settings put global private_dns_mode hostname")
	for started := time.Now(); !strings.Contains(output("adb", "shell", it+" ping -c 1 -W 2 www.wikipedia.org"), "PING "); {
		if time.Since(started) > 30*time.Second {
			t.Error("private DNS does not work for the only app of the VPN")
			break
		}
	}
	adb(t, "shell", "settings put global private_dns_mode opportunistic; settings delete global private_dns_specifier")
	page("The rest direct", "Everything else")
	tap(t, "All in the VPN except the marked")
	leave()
	until(false)
}
