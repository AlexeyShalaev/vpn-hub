//go:build trial && phone

package trial

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// tvCall is the code on the screen of a television, see lib/tv.dart.
type tvCall struct {
	challenge, name string
	at              []string
	key             []byte
}

func (c tvCall) cipher(t *testing.T) cipher.AEAD {
	t.Helper()
	block, err := aes.NewCipher(c.key)
	must(t, err)
	sealed, err := cipher.NewGCM(block)
	must(t, err)
	return sealed
}

func (c tvCall) about() []byte { return []byte("vpnhub-tv-1 " + c.challenge) }

// seal makes the line that a phone sends.
func (c tvCall) seal(t *testing.T, hub, code string) string {
	t.Helper()
	text, _ := json.Marshal(map[string]string{"url": hub, "code": code})
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	return base64.RawURLEncoding.EncodeToString(c.cipher(t).Seal(nonce, nonce, text, c.about()))
}

// buttons presses the keys of the remote.
func buttons(t *testing.T, keys ...string) {
	t.Helper()
	for _, key := range keys {
		adb(t, "shell", "input", "keyevent", key)
		time.Sleep(400 * time.Millisecond)
	}
}

// walk goes with the arrows to what is called so, as a person does who sees the frame and the goal. It does not press.
func walk(t *testing.T, texts ...string) {
	t.Helper()
	for range 40 {
		var at *node
		for _, n := range screen() {
			if box := n.box(); n.Focused == "true" && box[3] > box[1] && box[3]-box[1] < 800 { // not the window itself
				at = &n
			}
		}
		goal, _ := find(3*time.Second, texts...)
		key := "DPAD_DOWN" // it may be further down
		if at != nil && goal != nil {
			from, to := at.box(), goal.box()
			switch {
			case to[0] < from[2] && from[0] < to[2] && to[1] < from[3] && from[1] < to[3]:
				return
			case to[1] >= from[3]: // it is lower
			case to[3] <= from[1]:
				key = "DPAD_UP"
			case to[0] >= from[2]:
				key = "DPAD_RIGHT"
			default:
				key = "DPAD_LEFT"
			}
		}
		buttons(t, key)
	}
	goal := look(t, texts...)
	photo(t, "not-reached")
	t.Fatalf("the arrows do not lead to %q at %s:\n%s", texts, goal.Bounds, output("adb", "exec-out", "uiautomator", "dump", "/dev/tty"))
}

func choose(t *testing.T, texts ...string) {
	t.Helper()
	walk(t, texts...)
	buttons(t, "DPAD_CENTER")
	time.Sleep(time.Second)
}

// scanned reads the code on the screen, as the camera of a phone does.
func scanned(t *testing.T, name string) *url.URL {
	t.Helper()
	for range 20 {
		photo(t, name)
		text := output("zbarimg", "--quiet", "--raw", "-Sdisable", "-Sqrcode.enable", filepath.Join(os.Getenv("SHOTS"), name+".png"))
		if at, err := url.Parse(strings.TrimSpace(text)); err == nil && at.Scheme != "" {
			return at
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatal("no code on the screen")
	return nil
}

func readTv(t *testing.T, text string) (call tvCall) {
	t.Helper()
	parts, err := url.ParseQuery(text)
	must(t, err)
	call = tvCall{challenge: parts.Get("c"), name: parts.Get("n"), at: strings.Split(parts.Get("a"), ",")}
	call.key, err = base64.RawURLEncoding.DecodeString(parts.Get("k"))
	must(t, err)
	return call
}

// TestTelevision uses nothing but the keys of a remote. The phone is played by the test.
func TestTelevision(t *testing.T) {
	if !strings.Contains(adb(t, "shell", "pm list features"), "android.software.leanback") {
		t.Skip("not a television")
	}
	server := &vpnServer{}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	defer server.close()
	hub := openHub(t, computer, address[strings.LastIndex(address, ":")+1:])
	home := strings.Replace(hub.URL, "127.0.0.1", computer, 1)
	openApp := func() {
		adb(t, "shell", "am start -a android.intent.action.MAIN -c android.intent.category.LEANBACK_LAUNCHER -n "+appID+"/.MainActivity")
	}
	opens := func(t *testing.T, vpn bool, limit time.Duration) {
		t.Helper()
		for started := time.Now(); ; time.Sleep(time.Second) {
			before := server.count("example.com")
			code, ip := visit("https://example.com")
			if inside := strings.HasPrefix(ip, "198.18.") && server.count("example.com") > before; code == "200" && inside == vpn {
				t.Logf("example.com opens, through the VPN: %v, after %.0f s", vpn, time.Since(started).Seconds())
				return
			}
			if time.Since(started) > limit {
				photo(t, "no-internet")
				t.Fatalf("wanted the VPN: %v, but %s %s", vpn, code, ip)
			}
		}
	}
	memory := func(when string) {
		text := output("adb", "shell", "dumpsys meminfo "+appID+"; cat /proc/meminfo")
		t.Log(when, regexp.MustCompile(`TOTAL(?: PSS:)? +\d+|Mem\w+: +\d+`).FindAllString(text, 4))
	}
	defer func() {
		if t.Failed() {
			t.Logf("log of the television:\n%s", output("adb", "logcat", "-d", "-s", "VpnHub:*", "AndroidRuntime:*", "flutter:*", "GoLog:*",
				"DEBUG:*", "ActivityTaskManager:*", "lowmemorykiller:*"))
		}
	}()

	program := filepath.Join(t.TempDir(), "visit")
	build := exec.Command("go", "build", "-o", program, "./visit")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	adb(t, "push", program, visitor)
	opens(t, false, 90*time.Second)
	adb(t, "install", "-r", os.Getenv("APK"))
	if list := adb(t, "shell", "cmd package query-activities --brief -a android.intent.action.MAIN -c android.intent.category.LEANBACK_LAUNCHER"); !strings.Contains(list, appID) {
		t.Error("not among the apps of the television:", list)
	}
	openApp()
	look(t, "Enter the address")

	t.Run("a phone at home", func(t *testing.T) { // this hub is older than televisions
		page := scanned(t, "tv-1-code")
		if !strings.HasPrefix(page.String(), "https://alexeyshalaev.github.io/vpn-hub/tv/#") {
			t.Error("the camera would open", page)
		}
		call := readTv(t, page.Fragment)
		t.Logf("%q at %v", call.name, call.at)
		_, port, err := net.SplitHostPort(call.at[0])
		must(t, err)
		door := strings.TrimSpace(adb(t, "forward", "tcp:0", "tcp:"+port))
		tell := func(line string) string {
			line += "\n"
			wire, err := net.DialTimeout("tcp", "127.0.0.1:"+door, 5*time.Second)
			if err != nil {
				return "closed"
			}
			defer wire.Close()
			_ = wire.SetDeadline(time.Now().Add(10 * time.Second))
			_, _ = io.WriteString(wire, line)
			said, _ := io.ReadAll(wire)
			return strings.TrimSpace(string(said))
		}
		stranger := call
		stranger.key = make([]byte, 16)
		for what, line := range map[string]string{
			"nonsense": "GET / HTTP/1.1", "another key": stranger.seal(t, home, call.challenge),
			"much": strings.Repeat("A", 100_000), "not a hub": call.seal(t, "file:///etc", call.challenge),
		} {
			if said := tell(line); said == "ok" {
				t.Errorf("%s: %q", what, said)
			}
		}
		if after := scanned(t, "tv-1-code"); after.String() != page.String() {
			t.Error("a stranger has changed the code")
		}
		answer := call.seal(t, home, call.challenge) // the code that this hub gives for the challenge, see hub_test.go
		if said := tell(answer); said != "ok" {
			t.Fatalf("the television says %q", said)
		}
		if said := tell(answer); said == "ok" {
			t.Error("the same message twice")
		}
		look(t, "Connect this hub?")
		look(t, strings.TrimPrefix(home, "http://"))
		photo(t, "tv-2-question")
		buttons(t, "DPAD_CENTER") // the button has the focus already
		look(t, "The servers are ready")
		photo(t, "tv-3-ready")
		choose(t, "Continue")
		look(t, "VPN is off")
		photo(t, "tv-4-off")
	})

	t.Run("on and off", func(t *testing.T) {
		choose(t, "Turn the VPN on")
		look(t, "OK") // the question of Android itself
		photo(t, "tv-5-permission")
		choose(t, "OK")
		look(t, "VPN is on")
		photo(t, "tv-6-on")
		opens(t, true, 20*time.Second)
		memory("the VPN is on, and the window is open:")
		choose(t, "Turn off")
		look(t, "VPN is off")
		opens(t, false, 20*time.Second)
		choose(t, "Turn the VPN on")
		look(t, "VPN is on")
		opens(t, true, 20*time.Second)
		buttons(t, "HOME")
		time.Sleep(3 * time.Second)
		photo(t, "tv-7-home")
		opens(t, true, 10*time.Second)
		memory("the VPN is on, and the window is closed:")
	})

	t.Run("around the settings", func(t *testing.T) {
		openApp()
		look(t, "VPN is on")
		choose(t, "Settings")
		look(t, "Hubs")
		photo(t, "tv-8-settings")
		choose(t, "Help")
		choose(t, "Check the connection")
		look(t, "Everything works")
		photo(t, "tv-8-check")
		buttons(t, "BACK")
		look(t, "Check the connection")
		buttons(t, "BACK")
		buttons(t, "BACK")
		look(t, "VPN is on")
	})

	restart := func(t *testing.T) {
		t.Helper()
		adb(t, "reboot")
		time.Sleep(5 * time.Second)
		for started := time.Now(); strings.TrimSpace(output("timeout", "9", "adb", "shell", "getprop", "sys.boot_completed")) != "1"; time.Sleep(2 * time.Second) {
			if time.Since(started) > 5*time.Minute {
				t.Fatal("it does not start again")
			}
		}
	}
	t.Run("the television is switched off and on", func(t *testing.T) {
		restart(t)
		opens(t, true, 3*time.Minute)
		openApp()
		look(t, "VPN is on")
	})

	t.Run("an update", func(t *testing.T) {
		installed := func() string {
			return regexp.MustCompile(`lastUpdateTime=.*`).FindString(output("adb", "shell", "dumpsys", "package", appID))
		}
		before := installed() // the file is the same version, so only the time tells
		choose(t, "Update")
		look(t, "Version 99.0.0")
		photo(t, "tv-8-update")
		choose(t, "Update")
		look(t, "For your security", "Allow VPN Hub to install apps?") // Android does not know yet that this app may install
		photo(t, "tv-8-permission")
		choose(t, "Settings")
		look(t, "Allow from this source", "VPN Hub")
		photo(t, "tv-8-source")
		choose(t, "Allow from this source", "VPN Hub")
		photo(t, "tv-8-allowed")
		if found, _ := find(8*time.Second, "Do you want to"); found == nil { // a newer Android asks at once
			buttons(t, "BACK")
		}
		look(t, "Do you want to")
		photo(t, "tv-8-android-asks")
		choose(t, "Update", "Install")
		for started := time.Now(); installed() == before; time.Sleep(time.Second) {
			if time.Since(started) > time.Minute {
				photo(t, "tv-8-not-installed")
				t.Fatal("not installed")
			}
		}
		opens(t, true, 45*time.Second)
	})

	t.Run("it stays off after a restart when the person has turned it off", func(t *testing.T) {
		openApp()
		choose(t, "Turn off")
		look(t, "VPN is off")
		restart(t)
		time.Sleep(30 * time.Second)
		opens(t, false, time.Minute)
	})

	t.Run("any phone through the hub", func(t *testing.T) {
		hub.waits.Store(true)
		adb(t, "shell", "pm clear "+appID)
		openApp()
		choose(t, "Enter the address")
		write(t, home)
		photo(t, "tv-9-address")
		buttons(t, "ENTER")
		look(t, "Enter a code from the panel")
		page := scanned(t, "tv-9-code")
		if !strings.HasPrefix(page.String(), home+"/connect#") {
			t.Error("the camera would open", page)
		}
		parts, err := url.ParseQuery(page.Fragment)
		must(t, err)
		if parts.Get("tv") != "1" || parts.Get("wait") != "1" {
			t.Error("the page does not know that it is a television:", parts)
		}
		time.Sleep(5 * time.Second)
		look(t, "Enter a code from the panel") // nothing happens before the person says yes
		hub.said.Store(parts.Get("challenge"), true)
		look(t, "Connect this hub?")
		buttons(t, "DPAD_CENTER")
		look(t, "The servers are ready")
	})
}

// connectsTelevision goes the way of a phone: the code, the page of the hub, the message to the television, which is
// played by the test. The phone is connected to the hub already.
func connectsTelevision(t *testing.T, home string) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	must(t, err)
	defer listener.Close()
	call := tvCall{challenge: "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", key: make([]byte, 16)}
	_, _ = rand.Read(call.key)
	got := make(chan string, 1)
	go func() {
		for {
			wire, err := listener.Accept()
			if err != nil {
				return
			}
			line, err := bufio.NewReader(wire).ReadString('\n')
			if err == nil { // otherwise the phone only looks whether the television is there
				_, _ = io.WriteString(wire, "ok\n")
				got <- strings.TrimSpace(line)
			}
			_ = wire.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	link := "vpnhub://tv?" + url.Values{"c": {call.challenge}, "n": {"Living room"}, "a": {computer + ":" + port},
		"k": {base64.RawURLEncoding.EncodeToString(call.key)}}.Encode()
	adb(t, "shell", "am start -a android.intent.action.VIEW -d '"+link+"'")
	look(t, "Connect Living room?")
	look(t, "92 30")
	photo(t, "8-tv-question")
	tap(t, "Connect")
	button := look(t, "Allow this phone")
	for range 3 { // see above
		touch(t, button)
		if found, _ := find(15*time.Second, "Press OK on the remote", "Going back"); found != nil {
			break
		}
	}
	look(t, "Press OK on the remote")
	photo(t, "8-tv-done")
	sealed, err := base64.RawURLEncoding.DecodeString(<-got)
	must(t, err)
	text, err := call.cipher(t).Open(nil, sealed[:12], sealed[12:], call.about())
	must(t, err)
	if want := fmt.Sprintf(`{"url":%q,"code":%q}`, home, call.challenge); string(text) != want {
		t.Errorf("the television has got %s instead of %s", text, want)
	}
}
