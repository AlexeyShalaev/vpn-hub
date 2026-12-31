//go:build trial && !phone

package trial

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop"
	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
)

// signed is the entry of the installer in app.json.
func signed(installer []byte, version string, key ed25519.PrivateKey) release.Build {
	hash := sha256.Sum256(installer)
	build := release.Build{Version: version, Size: int64(len(installer)), SHA256: hex.EncodeToString(hash[:])}
	build.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, build.Signed(desktop.System())))
	return build
}

// updateByItself puts an old service in the place of the installed one. It trusts another key and looks for new
// versions here, and finds the real installer. A person then clicks in the window, and everything else happens by
// itself. At the end the installed app is the real one again.
func updateByItself(t *testing.T) {
	system := desktop.System()
	var device struct{ Version string }
	must(t, json.Unmarshal(openWindow(t).ask("device", nil), &device))

	public, private, err := ed25519.GenerateKey(rand.Reader)
	must(t, err)
	installer, err := os.ReadFile(os.Getenv("SETUP"))
	must(t, err)
	build := signed(installer, device.Version, private)
	damaged := atomic.Bool{}
	damaged.Store(true)
	files := http.NewServeMux()
	files.HandleFunc("/app.json", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"builds": map[string]any{system: build}})
	})
	files.HandleFunc("/"+desktop.UpdateFiles[system], func(w http.ResponseWriter, _ *http.Request) {
		if damaged.Load() {
			_, _ = w.Write(append([]byte{^installer[0]}, installer[1:]...))
			return
		}
		_, _ = w.Write(installer)
	})
	place := httptest.NewServer(files)
	defer place.Close()

	oldService := func(more ...string) string {
		t.Helper()
		file, flags := filepath.Join(t.TempDir(), "old-service"), "-s -w -X main.version=0.0.1"
		for _, one := range append(more, "release.From="+place.URL, "release.Key="+base64.StdEncoding.EncodeToString(public)) {
			flags += " -X github.com/AlexeyShalaev/vpn-hub/app/core/" + one
		}
		command := exec.Command("go", "build", "-trimpath", "-tags", os.Getenv("TAGS"), "-o", file, "-ldflags", flags,
			"../../cmd/vpnhub-service")
		command.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return file
	}
	killProgram(t)
	old := oldService()
	replaceService(t, old)

	w := openWindow(t)
	w.until("on with the old service", working)
	if got := string(w.ask("offer", nil)); got != `"`+device.Version+`"` {
		t.Fatal("offered:", got)
	}
	if answer, trouble := w.try("update", nil); trouble == "" {
		t.Error("a damaged file is taken:", string(answer))
	}
	if answer, trouble := w.try("install", nil); trouble == "" {
		t.Fatal("installed without a good file:", string(answer))
	}
	damaged.Store(false)

	startWindow(t)
	shot(t, "8-new-version")
	shot(t, "8-question", updateButton)
	shot(t, "none", updateConfirm) // the window may close at any moment now
	started := time.Now()
	installed := func() {
		t.Helper()
		var now struct{ Version string }
		w = openWindow(t)
		must(t, json.Unmarshal(w.ask("device", nil), &now))
		if now.Version != device.Version {
			t.Errorf("still %s\n%s\n%s", now.Version, serviceLog(), setupLog())
		}
		w.until("on again", working)
		// Windows may refuse the first time, a Mac only when something of the service before is still there
		text := serviceLog()
		if text = text[max(0, strings.LastIndex(text, "installing ")):]; runtime.GOOS == "darwin" && strings.Contains(text, "cannot start") {
			t.Error("the VPN did not start at once:", text)
		}
		if code, ip := curl("https://example.com"); code != "200" || !strings.HasPrefix(ip, "198.18.") {
			t.Error(code, ip)
		}
	}
	wait := func(what string, limit time.Duration, done func() bool) {
		t.Helper()
		for !done() {
			if time.Since(started) > limit {
				t.Fatalf("%s: not in %s\n%s\nthe installer:\n%s", what, limit, serviceLog(), setupLog())
			}
			time.Sleep(300 * time.Millisecond)
		}
		t.Logf("%s after %.0f s", what, time.Since(started).Seconds())
	}
	wait("the window is closed", time.Minute, func() bool { return !programRuns() })
	wait("the window is open again", 3*time.Minute, programRuns)
	time.Sleep(5 * time.Second)
	shot(t, "8-updated")

	installed()

	// and once more without the click, while the program is only an icon next to the clock
	killProgram(t)
	replaceService(t, oldService("desktop.autoFirst=25s", "desktop.autoQuiet=5s"))
	openWindow(t).until("on with the old service", working)
	startWindow(t)
	closeWindow(t)
	if !programRuns() {
		t.Fatal("the program has ended before the update")
	}
	started = time.Now()
	wait("without a click: the window is closed", 4*time.Minute, func() bool { return !programRuns() })
	wait("without a click: the window is open again", 7*time.Minute, programRuns)
	time.Sleep(5 * time.Second)
	startWindow(t) // it has come back as the icon
	shot(t, "8-updated-without-a-click")
	installed()

	// and from the terminal, without any window
	killProgram(t)
	replaceService(t, old)
	openWindow(t).until("on with the old service", working)
	terminal(t, 0, "update")
	started = time.Now()
	wait("from the terminal", 3*time.Minute, func() bool {
		var now struct{ Version, Service string }
		_ = json.Unmarshal([]byte(output(commandPath, "version", "--json")), &now)
		return now.Version == device.Version && now.Service == device.Version
	})
	installed()
	startWindow(t)
}
