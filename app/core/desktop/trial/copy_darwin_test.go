//go:build trial

package trial

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCopy opens a copy of the app that a person has put on the desktop, see macos/Runner/Copy.swift.
func TestCopy(t *testing.T) {
	if os.Getenv("MENU") == "" {
		t.Skip("no MENU")
	}
	const installed, name, link = "/Applications/VPN Hub.app", "/Contents/MacOS/VPN Hub", "vpnhub://pair?url=https%3A%2F%2F127.0.0.1%3A9&code=ABCD2345"
	home, err := os.UserHomeDir()
	must(t, err)
	copied := filepath.Join(home, "Desktop", "VPN Hub.app")
	run(t, "ditto", installed, copied)
	defer func() {
		_ = os.RemoveAll(copied)
		if programRuns() {
			killProgram(t)
		}
	}()

	// running gives the numbers of the processes of the installed app, or of the copy.
	running := func(app string) (pids []string) {
		for line := range strings.Lines(output("ps", "-axo", "pid=,comm=")) {
			if pid, path, _ := strings.Cut(strings.TrimSpace(line), " "); strings.TrimSpace(path) == app+name {
				pids = append(pids, pid)
			}
		}
		return pids
	}
	only := func(t *testing.T, app string) string {
		t.Helper()
		time.Sleep(8 * time.Second)
		here, there := running(installed), running(copied)
		if app == copied {
			here, there = there, here
		}
		if len(here) != 1 || len(there) != 0 {
			t.Fatalf("%s: %v run, and of the other %v", app, here, there)
		}
		return here[0]
	}
	windows := func(t *testing.T, want string) {
		t.Helper()
		if got := strings.TrimSpace(run(t, "osascript", "-e", `tell application "System Events" to tell process "VPN Hub" to count windows`)); got != want {
			t.Errorf("%s windows instead of %s", got, want)
		}
	}
	picture := func(t *testing.T, name string) []byte {
		t.Helper()
		shot(t, name)
		text, err := os.ReadFile(filepath.Join(os.Getenv("SHOTS"), name+".png"))
		must(t, err)
		return text
	}
	if programRuns() {
		killProgram(t)
	}

	t.Run("nothing runs", func(t *testing.T) {
		run(t, "open", copied)
		only(t, installed)
		windows(t, "1")
	})
	home1 := picture(t, "c-1-opened")
	t.Run("the installed one is in the menu bar", func(t *testing.T) {
		before := only(t, installed)
		closeWindow(t)
		windows(t, "0")
		run(t, "open", copied)
		if now := only(t, installed); now != before {
			t.Error("it was started again")
		}
		windows(t, "1")
	})
	t.Run("a link for the copy", func(t *testing.T) {
		before := only(t, installed)
		run(t, "open", "-a", copied, link)
		if now := only(t, installed); now != before {
			t.Error("it was started again")
		}
		if bytes.Equal(home1, picture(t, "c-2-link")) {
			t.Error("the link is lost")
		}
	})
	killProgram(t)
	t.Run("a link while nothing runs", func(t *testing.T) {
		run(t, "open", "-a", copied, link)
		only(t, installed)
		if bytes.Equal(home1, picture(t, "c-3-link")) {
			t.Error("the link is lost")
		}
	})
	killProgram(t)
	t.Run("only the icon", func(t *testing.T) {
		run(t, "open", "-g", copied, "--args", "--tray")
		only(t, installed)
		windows(t, "0")
	})
	killProgram(t)
	t.Run("the installed one does not open", func(t *testing.T) {
		run(t, "sudo", "chmod", "a-x", installed+name)
		defer run(t, "sudo", "chmod", "a+x", installed+name)
		run(t, "open", copied)
		only(t, copied)
		windows(t, "1")
	})
	next(t, "screen", "c-4-broken")
	killProgram(t)
	t.Run("nothing is installed", func(t *testing.T) {
		run(t, "sudo", "mv", installed, installed+".away")
		defer run(t, "sudo", "mv", installed+".away", installed)
		run(t, "open", copied)
		only(t, copied)
		windows(t, "1")
	})
	if _, err := os.Stat(copied + name); err != nil {
		t.Error("the copy of the person: ", err)
	}
}
