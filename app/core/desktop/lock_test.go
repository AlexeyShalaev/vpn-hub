package desktop

import (
	"encoding/json"
	"errors"
	"net/netip"
	"path/filepath"
	"slices"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// theirServer is of another VPN.
var theirServer = []netip.Addr{netip.MustParseAddr("203.0.113.7")}

// watchLock stands for the system, where another VPN is connected to its server.
func watchLock(t *testing.T) (closed *bool) {
	closed = new(bool)
	beforeClose, beforeOpen := closeInternet, openInternet
	closeInternet = func(known []netip.Addr, keep func([]netip.Addr)) error {
		*closed = true
		if keep(known); known == nil {
			keep(theirServer)
		}
		return nil
	}
	openInternet = func() error { *closed = false; return nil }
	t.Cleanup(func() { closeInternet, openInternet = beforeClose, beforeOpen })
	return closed
}

const (
	lockedState = `{"hubs": [{"id": "h1", "url": "https://hub.example.com", "token": "secret", "protocols": {}}], "active": "h1", "lock": true, "autoStart": false}`
	openState   = `{"hubs": [{"id": "h1", "url": "https://hub.example.com", "token": "secret", "protocols": {}}], "active": "h1"}`
	noHubState  = `{"hubs": [], "active": "", "lock": true}`
)

func TestTheInternetIsClosedFromTheSwitchToTheSwitch(t *testing.T) {
	closed := watchLock(t)
	before := client.Path
	client.Path += "-of-no-service" // the app may be installed on this very computer
	t.Cleanup(func() { client.Path = before })
	v := opened(t, "https://hub.example.com")
	started := errors.New("no")
	startDesktop = func(string, string, string) error { return started }
	startPauses = nil
	t.Cleanup(func() { startDesktop = core.StartDesktop })
	if err := v.store.Write("profile-h1", `{"profile": `+profile+`}`); err != nil {
		t.Fatal(err)
	}
	step := func(what string, do func(), want bool) {
		t.Helper()
		do()
		v.wait(func() {})
		if *closed != want {
			t.Errorf("%s: closed is %v", what, *closed)
		}
		if isClosed(asJSON(v.status())) != want {
			t.Errorf("%s: %s", what, v.status())
		}
	}
	save := func(text string) func() {
		return func() {
			if _, err := v.Handle("save", asJSON(text)); err != nil {
				t.Fatal(err)
			}
		}
	}
	step("the setting alone", save(lockedState), false)
	step("turning on, without success", v.start, true)
	step("a hub without keys", func() { v.wait(func() { v.shutDown("no_server") }) }, true)
	step("turning off", v.stop, false)
	started = nil
	step("turning on", v.start, true)
	step("without the setting", save(openState), false)
	step("with it again", save(lockedState), true)
	step("the last hub is removed", save(noHubState), false)
	step("and is back", save(lockedState), true)
	step("the service ends", v.Close, true)

	*closed = false // as on a Mac after a restart of the computer
	next, err := Open(dirOf(v), "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if !*closed || !next.isWanted() {
		t.Error("the next start does not continue")
	}
	if known := serversIn(&next.store); !slices.Equal(known, theirServer) {
		t.Error("the next start cuts the other VPN off", known)
	}
	if err := OpenInternet(dirOf(v)); err != nil || *closed {
		t.Error("the way out does not work", err)
	}
	if err := LockAtStart(dirOf(v)); err != nil || *closed {
		t.Error("closed again after the way out", err)
	}
	*closed = true // left by a service whose files are gone
	if _, err := Open(t.TempDir(), "1.2.3"); err != nil || *closed {
		t.Error("a new service leaves old rules", err)
	}
}

func asJSON(text string) []byte { out, _ := json.Marshal(text); return out }

func dirOf(v *VPN) string { return filepath.Dir(v.home) }
