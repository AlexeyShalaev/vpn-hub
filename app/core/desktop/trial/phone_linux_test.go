//go:build trial && phone

package trial

import (
	"encoding/xml"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The app on an emulated phone, driven like a person does it. The computer of the test is 10.0.2.2 for the phone.
const (
	appID    = "io.github.alexeyshalaev.vpnhub"
	computer = "10.0.2.2"
)

func bindTo(uintptr, int) error { return nil } // the VPN is in the phone, not here

func trust(*testing.T, string) bool { return false } // the build for the trial takes http

func adb(t *testing.T, args ...string) string {
	t.Helper()
	return run(t, "adb", args...)
}

type node struct {
	Text    string `xml:"text,attr"`
	About   string `xml:"content-desc,attr"`
	Class   string `xml:"class,attr"`
	Bounds  string `xml:"bounds,attr"`
	Enabled string `xml:"enabled,attr"`
	Focused string `xml:"focused,attr"`
	Inside  []node `xml:"node"`
}

// box is left, top, right and bottom.
func (n node) box() (sides [4]int) {
	for i, side := range number.FindAllString(n.Bounds, 4) {
		sides[i], _ = strconv.Atoi(side)
	}
	return sides
}

func (n node) all() []node {
	out := []node{n}
	for _, inner := range n.Inside {
		out = append(out, inner.all()...)
	}
	return out
}

func screen() []node {
	text := output("adb", "exec-out", "uiautomator", "dump", "/dev/tty")
	start, end := strings.Index(text, "<?xml"), strings.LastIndex(text, "</hierarchy>")
	if start < 0 || end < 0 {
		return nil // it was moving
	}
	var root struct {
		Inside []node `xml:"node"`
	}
	_ = xml.Unmarshal([]byte(text[start:end+len("</hierarchy>")]), &root)
	return node{Inside: root.Inside}.all()
}

// look waits for something that can be read on the screen: exactly this text, or a longer one that begins with it.
func look(t *testing.T, texts ...string) node {
	t.Helper()
	found, nodes := find(40*time.Second, texts...)
	if found != nil {
		return *found
	}
	seen := []string{}
	for _, n := range nodes {
		if n.Text+n.About != "" {
			seen = append(seen, n.Text+n.About)
		}
	}
	photo(t, "missing-"+strings.ReplaceAll(t.Name(), "/", "-"))
	t.Fatalf("not on the screen: %q, but: %q", texts, seen)
	return node{}
}

// find gives nil and all that the screen shows when the text does not come in time.
func find(limit time.Duration, texts ...string) (found *node, nodes []node) {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
		nodes = screen()
		for _, same := range []func(a, b string) bool{strings.EqualFold, strings.HasPrefix} {
			for _, text := range texts {
				for _, n := range nodes {
					if n.Enabled == "true" && (same(strings.TrimSpace(n.Text), text) || same(strings.TrimSpace(n.About), text)) {
						return &n, nodes
					}
				}
			}
		}
	}
	return nil, nodes
}

// messages gives the notifications of the phone without the names of their kinds: one of them is the same as a title.
func messages() string {
	return output("adb", "shell", "dumpsys notification --noredact | grep -v NotificationChannel{")
}

// told waits for a notification. The screen cannot be read while the time in one of them runs.
func told(t *testing.T, texts ...string) {
	t.Helper()
	for started := time.Now(); ; time.Sleep(time.Second) {
		all, missing := messages(), ""
		for _, text := range texts {
			if !strings.Contains(all, text) {
				missing = text
			}
		}
		if missing == "" {
			return
		}
		if time.Since(started) > 40*time.Second {
			t.Fatalf("no notification says %q:\n%s", missing, all)
		}
	}
}

var number = regexp.MustCompile(`\d+`)

func tap(t *testing.T, texts ...string) {
	t.Helper()
	touch(t, look(t, texts...))
}

// openPage taps once more when the page has not opened: the button moves when the app finds a new version just then.
func openPage(t *testing.T, button, page string) {
	t.Helper()
	tap(t, button)
	if found, _ := find(5*time.Second, page); found == nil {
		// a slow phone may open it right now, and then the button is gone
		if again, _ := find(time.Second, button); again != nil {
			t.Logf("%q has not opened, once more", button)
			touch(t, *again)
		}
	}
	look(t, page)
}

func touch(t *testing.T, what node) {
	t.Helper()
	at := what.box()
	adb(t, "shell", "input", "tap", strconv.Itoa((at[0]+at[2])/2), strconv.Itoa((at[1]+at[3])/2))
	time.Sleep(time.Second)
}

// write fills the open field. A busy emulator sometimes repeats a letter.
func write(t *testing.T, text string) {
	t.Helper()
	for range 4 {
		adb(t, "shell", "input", "text", text)
		time.Sleep(time.Second)
		for _, n := range screen() {
			if n.Text == text || strings.HasPrefix(n.Text, text+",") || strings.HasPrefix(n.Text, text+"\n") {
				return
			}
		}
		adb(t, "shell", "input keyevent KEYCODE_MOVE_END"+strings.Repeat(" KEYCODE_DEL", 2*len(text)))
	}
	t.Fatalf("could not write %q", text)
}

// seek writes into the field of the open page and taps what it has found.
func seek(t *testing.T, text, found string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(time.Second) {
		nodes := screen()
		if i := slices.IndexFunc(nodes, func(n node) bool { return n.Class == "android.widget.EditText" }); i >= 0 {
			touch(t, nodes[i])
			break
		}
		if time.Now().After(end) {
			t.Fatal("no field on the screen")
		}
	}
	write(t, text)
	tap(t, found)
}

// further finds what stands lower on a long page.
func further(t *testing.T, texts ...string) node {
	t.Helper()
	for range 8 {
		if found, _ := find(3*time.Second, texts...); found != nil {
			return *found
		}
		adb(t, "shell", "input", "swipe", "540", "1500", "540", "900", "400")
		time.Sleep(time.Second)
	}
	return look(t, texts...)
}

func photo(t *testing.T, name string) {
	t.Helper()
	picture, err := prepared("adb", "exec-out", "screencap", "-p").Output()
	if err != nil {
		t.Error(name, err)
	}
	must(t, os.WriteFile(filepath.Join(os.Getenv("SHOTS"), name+".png"), picture, 0o644))
}

// version is the number of Android for programs: 26 is Android 8, 36 is Android 16.
func version(t *testing.T) int {
	t.Helper()
	n, err := strconv.Atoi(strings.TrimSpace(adb(t, "shell", "getprop", "ro.build.version.sdk")))
	must(t, err)
	return n
}

func airplane(t *testing.T, on bool) {
	t.Helper()
	word, number := "disable", "0"
	if on {
		word, number = "enable", "1"
	}
	if version(t) >= 30 {
		adb(t, "shell", "cmd", "connectivity", "airplane-mode", word)
		return
	}
	adb(t, "shell", "su 0 settings put global airplane_mode_on "+number)
	adb(t, "shell", "su 0 am broadcast -a android.intent.action.AIRPLANE_MODE")
}

const visitor = "/data/local/tmp/visit"

func visit(site string) (code, address string) { return visitAs("", site) }

// visitAs opens the site with something before the program: another person, or a variable.
func visitAs(who, site string) (code, address string) {
	out := output("adb", "shell", who+" env SSL_CERT_DIR=/system/etc/security/cacerts "+visitor+" "+site)
	code, address, _ = strings.Cut(strings.TrimSpace(out), " ")
	return answered(site, code), address
}

func TestPhone(t *testing.T) {
	android := version(t)
	server := &vpnServer{}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)
	number, _ := strconv.Atoi(port)
	way := openWire(t, "tcp4", number)
	hub := openHub(t, computer, strconv.Itoa(way.port))
	home := strings.Replace(hub.URL, "127.0.0.1", computer, 1)

	openApp := func(t *testing.T) {
		t.Helper()
		adb(t, "shell", "am", "start", "-n", appID+"/.MainActivity")
	}
	throughTheVPN := func(t *testing.T, limit time.Duration) {
		t.Helper()
		started := time.Now()
		for {
			before := server.count("example.com")
			code, ip := visit("https://example.com")
			if code == "200" && strings.HasPrefix(ip, "198.18.") && server.count("example.com") > before {
				t.Logf("through the VPN after %.1f s", time.Since(started).Seconds())
				return
			}
			if time.Since(started) > limit {
				photo(t, "no-vpn")
				t.Fatalf("not through the VPN: %s %s", code, ip)
			}
			time.Sleep(time.Second)
		}
	}
	defer func() {
		if t.Failed() {
			t.Logf("log of the phone:\n%s", output("adb", "logcat", "-d", "-s", "VpnHub:*", "AndroidRuntime:E", "flutter:*", "GoLog:*",
				"ActivityTaskManager:*", "GrantPermissionsActivity:*", "GrantPermissionsViewModel:*"))
		}
	}()

	program := filepath.Join(t.TempDir(), "visit")
	build := exec.Command("go", "build", "-o", program, "./visit")
	build.Env = append(os.Environ(), "CGO_ENABLED=0") // the emulated phone has the processor of this computer
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	adb(t, "push", program, visitor)
	for started := time.Now(); ; time.Sleep(2 * time.Second) { // the phone has just been switched on
		code, ip := visit("https://example.com")
		if code == "200" && !strings.HasPrefix(ip, "198.18.") {
			break
		}
		if time.Since(started) > 90*time.Second {
			t.Fatalf("the internet of the phone does not work before the test: %s %s\n%s", code, ip,
				output("adb", "shell", "ip addr; ip route show table all; dumpsys wifi | head -30"))
		}
	}
	adb(t, "install", "-r", os.Getenv("APK"))
	openApp(t)
	look(t, "Where do we start?")
	photo(t, "1-first-start")

	link := "vpnhub://pair?url=" + url.QueryEscape(home) + "&code=ABCD2345"
	adb(t, "shell", "am start -a android.intent.action.VIEW -d '"+link+"'")
	look(t, "Connect this hub?")
	photo(t, "2-link")
	openPage(t, "Connect", "The servers are ready") // a phone that has just started may drop a touch
	tap(t, "Continue")
	look(t, "VPN is off")
	tap(t, "Turn the VPN on")
	look(t, "OK") // the question of Android itself
	photo(t, "3-permission")
	tap(t, "OK")
	if android >= 33 {
		// Android 13 now and then does not show its question about notifications
		if question, _ := find(20*time.Second, "Allow"); question != nil {
			touch(t, *question)
		} else if state := adb(t, "shell", "dumpsys package "+appID+" | grep POST_NOTIFICATIONS"); strings.Contains(state, "granted=true") {
			t.Log("notifications are allowed without a question")
		} else {
			t.Log("no question about notifications, the app must ask again: ", state)
			tap(t, "Turn off")
			tap(t, "Turn the VPN on")
			tap(t, "Allow")
		}
	}
	look(t, "VPN is on")
	photo(t, "4-on")
	throughTheVPN(t, 10*time.Second)

	t.Run("speed", func(t *testing.T) { // an emulated phone is slow by itself, so this is only for the log
		_, got := visit("http://" + speedSite + "/ load")
		if t.Log(got); !strings.Contains(got, "Mbit/s <nil>") {
			t.Error("not loaded")
		}
	})

	t.Run("sites past the VPN", func(t *testing.T) {
		tap(t, "Direct")
		photo(t, "5-past")
		seek(t, "python.org", "python.org\nThe site")
		look(t, "Which way")
		photo(t, "5-which-way")
		talk := make(chan string) // a call goes on meanwhile
		go func() { _, got := visit("http://" + speedSite + "/talk talk"); talk <- got }()
		time.Sleep(2 * time.Second)
		tap(t, "Direct")
		adb(t, "shell", "input", "keyevent", "BACK")
		look(t, "python.org")
		adb(t, "shell", "input", "keyevent", "BACK")
		if got := <-talk; !strings.Contains(got, "connections: 1 <nil>") {
			t.Error("a new rule has broken what was open:", got)
		}
		look(t, "VPN is on")
		time.Sleep(3 * time.Second)
		before := server.count("www.python.org")
		code, _ := patiently(t, func() (string, string) { return visit("https://www.python.org") })
		if code != "200" || server.count("www.python.org") != before {
			t.Error("the site must go past the VPN:", code)
		}
	})

	t.Run("Russian sites and apps", func(t *testing.T) { russian(t, android, server) })

	t.Run("ads and fraud", func(t *testing.T) { adsAndFraud(t, server, hub, openApp) })

	t.Run("a WireGuard file of the person", func(t *testing.T) {
		ownFile(t, server, func(t *testing.T) { ownWays(t, android, server, address, hub, openApp) })
	})

	t.Run("the list of open sites", func(t *testing.T) {
		openPage(t, "Settings", "What goes where")
		openPage(t, "What goes where", "Everything else")
		touch(t, further(t, "Traffic of services"))
		tap(t, "Count the traffic of services")
		look(t, "Counting")
		photo(t, "5-counting")
		adb(t, "shell", "input", "keyevent", "BACK")
		touch(t, further(t, "Open now"))
		look(t, "This session")
		done := make(chan bool)
		go func() {
			visit("https://example.com stay")
			visit("https://www.python.org stay")
			close(done)
		}()
		look(t, "python.org")
		photo(t, "5-open")
		const question = "Open this site directly, past the VPN?"
		tap(t, "example.com")
		if found, _ := find(5*time.Second, question); found == nil { // the list has moved, and it was another site
			tap(t, "Cancel")
			tap(t, "example.com")
		}
		look(t, question)
		photo(t, "5-change")
		tap(t, "Cancel")
		<-done
		for range 3 { // the open sites, what goes where and the settings
			adb(t, "shell", "input", "keyevent", "BACK")
		}
		look(t, "VPN is on")
	})

	t.Run("the network goes away and comes back", func(t *testing.T) {
		airplane(t, true)
		time.Sleep(8 * time.Second)
		photo(t, "6-airplane")
		airplane(t, false)
		throughTheVPN(t, time.Minute)
	})

	t.Run("nothing leaks when the server is silent", func(t *testing.T) {
		server.close()
		for _, site := range []string{"https://example.com", "https://1.1.1.1"} {
			if code, _ := visit(site); code != "000" {
				t.Error("open:", site, code)
			}
		}
		_, err := server.open(address)
		must(t, err)
		throughTheVPN(t, 45*time.Second)
	})

	t.Run("the server dies", func(t *testing.T) {
		next := &vpnServer{}
		address, err := next.open("127.0.0.1:0")
		must(t, err)
		defer next.close()
		_, port, _ := net.SplitHostPort(address)
		refresh := func(more string) {
			hub.more.Store(more)
			adb(t, "shell", "input", "keyevent", "HOME")
			time.Sleep(time.Second)
			openApp(t) // it asks the hub every time it is opened
		}
		refresh(fmt.Sprintf(`, {"id": "s2", "name": "Осло", "location": "Норвегия", "state": "ready", "connections": [{"proto": "outline",
			"state": "ready", "core": {"type": "ss", "server": %q, "port": %s, "cipher": "chacha20-ietf-poly1305", "password": %q, "udp": false}}]}`,
			computer, port, password))
		throughTheVPN(t, 20*time.Second)
		time.Sleep(5 * time.Second)
		if next.countAll() != 0 {
			t.Error("one more server has broken what was open, see core/later.go")
		}
		way.cut.Store(true)
		started := time.Now()
		for next.count("example.com") == 0 && time.Since(started) < time.Minute {
			code, _ := visit("https://example.com")
			t.Logf("after %.1f s: %s", time.Since(started).Seconds(), code)
		}
		took := time.Since(started)
		if t.Logf("%.1f s without the internet", took.Seconds()); took > 20*time.Second { // ten, and the emulated phone is slow
			t.Error("too long")
		}
		photo(t, "6-another-server")
		way.cut.Store(false)
		refresh("")
		throughTheVPN(t, 45*time.Second)
	})

	t.Run("a request for help", func(t *testing.T) { asksForHelp(t, way, hub, openApp) })

	t.Run("the server moves to another address", func(t *testing.T) {
		adb(t, "shell", "input", "keyevent", "HOME")
		next := &vpnServer{}
		serverMoves(t, hub, next, func() { way.cut.Store(true) }, func() string { code, _ := visit("https://example.com"); return code })
		openApp(t) // it asks the hub every time it is opened
		for started := time.Now(); saidAbout(t, hub)["s1"]["outline"][0] == 0; time.Sleep(time.Second) {
			if time.Since(started) > 20*time.Second {
				t.Fatal("the hub does not hear that the server answers")
			}
		}
		photo(t, "6-another-address")
		way.cut.Store(false)
		hub.port.Store("")
		adb(t, "shell", "input", "keyevent", "HOME")
		time.Sleep(time.Second)
		openApp(t)
		throughTheVPN(t, 45*time.Second)
		next.close()
		throughTheVPN(t, 45*time.Second)
	})

	t.Run("an update with the VPN on", func(t *testing.T) {
		times := 1
		if android == 30 { // it sometimes refused to tell a just updated app about the network
			times = 6
		}
		for range times {
			adb(t, "install", "-r", os.Getenv("APK"))
			throughTheVPN(t, 45*time.Second)
		}
		t.Log(output("adb", "logcat", "-d", "-s", "VpnHub:*"))
	})

	t.Run("the report", func(t *testing.T) {
		openApp(t)
		openPage(t, "Settings", "Protection")
		photo(t, "7-settings")
		openPage(t, "Help", "Check the connection")
		tap(t, "Check the connection")
		look(t, "Everything works")
		photo(t, "7-check")
		tap(t, "Save a report")
		tap(t, "Save") // the question of the app
		photo(t, "7-file")
		tap(t, "Save") // the choice of the folder
		look(t, "Everything works")
		text := adb(t, "shell", "cat /sdcard/Download/vpn-hub-report.txt || cat /sdcard/Documents/vpn-hub-report.txt")
		t.Log(text)
		for _, part := range []string{"Амстердам, Outline: ok", "works, ", " 1 direct,"} {
			if !strings.Contains(text, part) {
				t.Error("not in the report:", part)
			}
		}
		for _, secret := range []string{"python", "example.net", "token-of", computer} {
			if strings.Contains(text, secret) {
				t.Error("in the report:", secret)
			}
		}
		for range 3 {
			adb(t, "shell", "input", "keyevent", "BACK")
		}
	})

	t.Run("the home screen", func(t *testing.T) { homeScreen(t, android, hub, server, openApp) })

	t.Run("an update by itself", func(t *testing.T) {
		installed := func() string {
			return regexp.MustCompile(`lastUpdateTime=.*`).FindString(output("adb", "shell", "dumpsys", "package", appID))
		}
		background := func() { adb(t, "shell", "cmd", "jobscheduler", "run", "-f", appID, "1") }
		changed := func(before string) {
			t.Helper()
			for started := time.Now(); installed() == before; time.Sleep(time.Second) {
				if time.Since(started) > time.Minute {
					photo(t, "8-not-installed")
					t.Fatal("not installed")
				}
			}
			throughTheVPN(t, 45*time.Second)
		}
		// without the permission of the person it only tells about the version
		first := installed()
		adb(t, "shell", "input", "keyevent", "HOME")
		time.Sleep(2 * time.Second)
		background()
		time.Sleep(5 * time.Second)
		adb(t, "shell", "cmd", "statusbar", "expand-notifications")
		told(t, "Version 99.0.0 is out. Tap to update")
		time.Sleep(2 * time.Second)
		photo(t, "8-told")
		output("adb", "shell", "cmd", "statusbar", "collapse")
		if installed() != first {
			t.Error("installed without a permission")
		}

		change := func(ask func()) { // the file is the same version, so only the time tells
			before := installed()
			openApp(t)
			look(t, "VPN is on") // before that the button moves
			time.Sleep(time.Second)
			tap(t, "Update")
			look(t, "Version 99.0.0")
			photo(t, "8-question")
			tap(t, "Update")
			ask()
			changed(before)
			adb(t, "shell", "cmd", "statusbar", "expand-notifications")
			told(t, "The app is updated. Tap to open it")
			time.Sleep(2 * time.Second)
			photo(t, "8-updated")
			output("adb", "shell", "cmd", "statusbar", "collapse")
		}
		change(func() {
			// Android does not know yet that this app may install
			look(t, "For your security", "Allow VPN Hub to install apps?")
			photo(t, "8-permission")
			if android >= 37 {
				tap(t, "Always allow")
			} else {
				tap(t, "Settings") // the window of the app has such a button, too
				tap(t, "Allow from this source")
			}
			if android < 31 { // a newer one comes back to its question by itself
				adb(t, "shell", "input", "keyevent", "BACK")
				time.Sleep(2 * time.Second)
			}
			look(t, "Update", "Install")
			photo(t, "8-android-asks")
			tap(t, "Update", "Install")
		})
		if android < 31 { // an older Android asks every time
			change(func() {
				// the app itself says "Installing…", so the question is known by its words
				const question = "Do you want to install an update"
				look(t, question)
				photo(t, "8-android-asks-again")
				adb(t, "shell", "input", "tap", "540", "200") // beside it
				time.Sleep(2 * time.Second)
				if still, _ := find(3*time.Second, question); still != nil {
					t.Log("a touch beside the question does not close it")
				} else {
					look(t, "VPN is on")
					tap(t, "Update") // the button is back
					look(t, "Version 99.0.0")
					tap(t, "Update")
					look(t, question)
				}
				tap(t, "Update", "Install")
			})
			return
		}
		change(func() {}) // from now on without questions

		// and without a click, when nobody uses the phone
		openApp(t)
		look(t, "VPN is on")
		before := installed()
		background()
		time.Sleep(20 * time.Second)
		if installed() != before {
			t.Error("the app has closed under the eyes of the person")
		}
		adb(t, "shell", "input", "keyevent", "HOME")
		time.Sleep(2 * time.Second)
		background()
		changed(before)
	})

	t.Run("the hub takes the keys away", func(t *testing.T) {
		hub.revoked.Store(true)
		adb(t, "shell", "input", "keyevent", "HOME")
		time.Sleep(time.Second)
		openApp(t) // it asks the hub every time it is opened
		look(t, "Disconnected from the hub")
		photo(t, "8-revoked")
		// the servers have refused the keys by now, this one does not: what goes there stays inside the VPN
		before := server.count("example.com")
		if code, ip := visit("https://example.com"); code == "200" && (!strings.HasPrefix(ip, "198.18.") || server.count("example.com") == before) {
			t.Error("past the VPN:", ip)
		}
	})

	openApp(t) // the home screen may be in front
	tap(t, "Turn off")
	look(t, "VPN is off")
	time.Sleep(2 * time.Second)
	if code, ip := visit("https://example.com"); code != "200" || strings.HasPrefix(ip, "198.18.") {
		t.Error("the internet is not back:", code, ip)
	}
	photo(t, "9-off")
}
