//go:build trial && !phone

package trial

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop"
	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
)

// TestRPM goes the way of a person on Fedora or openSUSE, see rpm.sh: installs the package, turns the VPN on, gets a new
// version with a click, removes the app. The program is the same as in the .deb, the rest of it is tried there.
func TestRPM(t *testing.T) {
	old, fresh := os.Getenv("OLD"), os.Getenv("SETUP") // the old one looks for new versions here and trusts TRIAL_KEY
	if old == "" {
		t.Skip("no OLD")
	}
	install, remove := []string{"dnf", "install", "-y"}, []string{"dnf", "remove", "-y"}
	if _, err := exec.LookPath("dnf"); err != nil {
		install = []string{"zypper", "--non-interactive", "install", "--allow-unsigned-rpm"}
		remove = []string{"zypper", "--non-interactive", "remove"}
	}
	t.Log(run(t, "sudo", append(install, old)...))
	untilItListens()
	defer func() {
		if t.Failed() {
			t.Log(serviceLog(), setupLog(), network(), output("cat", os.Getenv("SHOTS")+"/program.log"))
		}
	}()
	if said := output("systemctl", "is-enabled", service, "vpn-hub-lock.service"); strings.Count(said, "enabled") != 2 {
		t.Error("it does not start with the computer:", said)
	}
	t.Log(output("sh", "-c", "getenforce; ps -eZ | grep vpnhub"))

	server := &vpnServer{card: defaultCard(t)}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)
	hub := openHub(t, "127.0.0.1", port)
	w := openWindow(t)
	save := func(lock bool) {
		t.Helper()
		text, _ := json.Marshal(map[string]any{
			"hubs":   []any{map[string]any{"id": "hub-trial", "url": hub.URL, "name": "Дом", "token": "x", "protocols": map[string]any{}}},
			"active": "hub-trial", "lan": true, "language": "ru", "lock": lock, "autoUpdate": false,
		})
		w.ask("save", string(text))
	}
	through := func() {
		t.Helper()
		before := server.count("example.com")
		if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") || server.count("example.com") == before {
			t.Error("past the VPN:", code, ip)
		}
	}
	past := func() {
		t.Helper()
		if code, ip := curl("https://example.com"); code != "200" || strings.HasPrefix(ip, "198.18.") {
			t.Error("the internet does not work without the VPN:", code, ip)
		}
	}
	past()
	save(false)
	if got := string(w.ask("refresh", "hub-trial")); got != `"updated"` {
		t.Fatal(got)
	}
	w.ask("start", nil)
	w.until("on", working)
	through()
	if out := run(t, "nslookup", "www.wikipedia.org", "8.8.8.8"); !strings.Contains(out, "198.18.") {
		t.Error("DNS went past the VPN:", out)
	}

	save(true)
	w.until("closed without the VPN", func(s status) bool { return working(s) && s.Lock == "closed" })
	stopService(t)
	if code, _ := curl("https://example.com"); code != "000" {
		t.Error("open without the VPN:", code)
	}
	startService(t)
	*w = *openWindow(t)
	save(false) // the server of this trial is closed too, unlike in lock_test.go
	w.until("on after a start of the service", working)
	through()

	// a click in the window, and the rest happens by itself
	text, err := os.ReadFile(os.Getenv("TRIAL_KEY"))
	must(t, err)
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(text)))
	must(t, err)
	installer, err := os.ReadFile(fresh)
	must(t, err)
	version := run(t, "rpm", "-qp", "--queryformat", "%{VERSION}", fresh)
	system := desktop.System()
	files := http.NewServeMux()
	files.HandleFunc("/app.json", func(answer http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(answer).Encode(map[string]any{"builds": map[string]any{
			system: signed(installer, version, ed25519.NewKeyFromSeed(seed)), "linux": release.Build{Version: "9.9.9"},
		}})
	})
	files.HandleFunc("/"+desktop.UpdateFiles[system], func(answer http.ResponseWriter, _ *http.Request) { _, _ = answer.Write(installer) })
	place, err := net.Listen("tcp4", "127.0.0.1:18099") // the old package has this address inside, see app-linux.yml
	must(t, err)
	go func() { _ = http.Serve(place, files) }()

	openLink(t, "vpnhub://pair?url="+url.QueryEscape(hub.URL)+"&code=ABCD2345") // it opens the window too
	shot(t, "rpm-link")
	killProgram(t)
	startWindow(t)
	shot(t, "rpm-new-version")
	shot(t, "none", updateButton)
	shot(t, "none", updateConfirm) // the window may close at any moment now
	started := time.Now()
	wait := func(what string, limit time.Duration, done func() bool) {
		t.Helper()
		for !done() {
			if time.Since(started) > limit {
				t.Fatalf("%s: not in %s", what, limit)
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Logf("%s after %.0f s", what, time.Since(started).Seconds())
	}
	wait("the window is closed", 2*time.Minute, func() bool { return !programRuns() })
	wait("the new version", 3*time.Minute, func() bool {
		var now struct{ Version, Service string }
		_ = json.Unmarshal([]byte(output(commandPath, "version", "--json")), &now)
		return now.Version == version && now.Service == version
	})
	wait("the window is open again", time.Minute, programRuns) // after 4 minutes it opens in any case, see openAfterUpdate
	if got := run(t, "rpm", "-q", "--queryformat", "%{VERSION} ", "vpn-hub"); got != version+" " {
		t.Error("installed:", got)
	}
	*w = *openWindow(t)
	w.until("on after the update", working) // so the keys and the choices are still there
	through()
	time.Sleep(5 * time.Second)
	shot(t, "rpm-updated")

	run(t, "sudo", append(remove, "vpn-hub")...)
	for _, path := range everything {
		if _, err := os.Lstat(path); err == nil {
			t.Error("left behind:", path)
		}
	}
	if serviceExists() || rulesLeft() != "" || programRuns() {
		t.Error("left behind: the service, the rules or the window")
	}
	past()
}
