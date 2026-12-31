package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// A computer without a hub: only the person's own connections.

func TestWithoutAHubFromATerminal(t *testing.T) {
	if client.Alone != core.Alone {
		t.Fatal("the window and the service call the place differently")
	}
	pc := newComputer(t)
	usual := probeOwn
	probeOwn = func(string) string { return `{"ms": 30}` }
	t.Cleanup(func() { probeOwn = usual })
	pc.save(`{"hubs": [], "active": ""}`)
	dir := t.TempDir()
	put := func(name, text string) string {
		path := filepath.Join(dir, name+".conf")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ids := func() (ids []string) {
		for _, one := range pc.core.settings.Own {
			ids = append(ids, one.ID)
		}
		return ids
	}

	pc.expect(pc.run(1, "on"), "vpnhub connect", "vpnhub import")
	pc.expect(pc.run(1, "cities"), "vpnhub import")
	pc.expect(pc.run(0, "import", put("work", fileFor("10.66.0.0/24"))), "work: on", "leads only to its own networks", "vpnhub import")
	pc.expect(pc.run(1, "on"), "leads only to its own networks")
	pc.expect(pc.run(0, "import", put("Rome", fileFor("0.0.0.0/0"))), "Rome: added", "vpnhub on")
	pc.expect(pc.run(0, "cities"), "Rome")

	name := pc.saved()["own"].([]any)[1].(map[string]any)["id"].(string)
	pc.core.usual = name
	pc.expect(pc.run(0, "on"), "The VPN is on: Rome")
	if got := pc.json(0); got["hub"] != nil || got["chosen"] != nil || got["city"].(map[string]any)["id"] != name || pc.core.settings.Hub != "own" {
		t.Error(got, pc.core.settings)
	}
	starts := pc.core.starts
	pc.expect(pc.run(0, "import", put("Oslo", fileFor("0.0.0.0/0"))), "one more city")
	if pc.core.starts == starts || len(ids()) != 3 {
		t.Error("the automatic choice does not know the new one:", ids())
	}
	oslo := ids()[2]
	pc.run(0, "auto", "order", "oslo")
	pc.run(0, "auto", "off", "rome")
	if got := pc.core.settings; got.Order[0] != oslo || got.Skipped[0] != name {
		t.Error("the running VPN has:", got.Order, got.Skipped)
	}
	pc.expect(pc.run(1, "auto", "off", "oslo"), "at least one")
	pc.run(0, "auto", "reset")

	pc.expect(pc.run(0, "city", "oslo"), "Oslo")
	if got := pc.saved(); pc.core.settings.Server != oslo || got["active"] != "" || got["alone"].(map[string]any)["server"] != oslo {
		t.Error("the chosen one:", pc.core.settings.Server, got)
	}
	pc.run(0, "through", "rome")
	if got := pc.core.settings.Through; got != name {
		t.Error("the first one:", got)
	}
	pc.run(0, "through", "off")
	pc.run(0, "ways", "add", "site.example", "--to", "rome")
	if got := pc.core.settings.Ways; len(got) != 1 || got[0].Server != name {
		t.Error("a site with a server of its own:", got)
	}
	if got := pc.json(0, "check"); got["works"] != true || got["hubAnswers"] != nil || got["hub"] != nil || len(got["connections"].([]any)) != 2 {
		t.Error(got)
	}
	pc.run(0, "hubs")
	pc.run(1, "hubs", "refresh")
	pc.run(0, "snapshot")

	pc.expect(pc.run(0, "own", "remove", "oslo"), "removed with its keys")
	if pc.core.settings.Server != "" || strings.Contains(pc.state(), oslo) {
		t.Error("the city is gone, but it is chosen:", pc.state())
	}
	pc.run(0, "own", "off", "rome")
	if state, why := pc.v.now(); state != off || why != "" {
		t.Error("the VPN goes on with a server that is off:", state, why)
	}
	pc.expect(pc.run(1, "on"), "Your own server is off", "vpnhub own on Rome")
}

// ownPlace is a computer without a hub that has these servers of its own.
func ownPlace(t *testing.T, names ...string) (pc *computer, ids map[string]string) {
	t.Helper()
	pc = newComputer(t)
	usual := probeOwn
	probeOwn = func(string) string { return `{"ms": 30}` }
	t.Cleanup(func() { probeOwn = usual })
	pc.save(`{"hubs": [], "active": ""}`)
	ids = map[string]string{}
	for i, name := range names {
		pc.io.In = strings.NewReader(fileFor("0.0.0.0/0"))
		pc.run(0, "import", "-", "--name", name)
		ids[name] = pc.saved()["own"].([]any)[i].(map[string]any)["id"].(string)
	}
	return pc, ids
}

func TestAServerThatIsGoneIsNotUsedAnyMore(t *testing.T) {
	pc, ids := ownPlace(t, "Rome", "Oslo")
	pc.core.usual = ids["Oslo"]
	pc.run(0, "auto", "off", "rome")
	pc.run(0, "on")
	pc.run(0, "own", "remove", "oslo", "--yes")
	if got := pc.core.settings; len(got.Own) != 1 || len(got.Skipped) != 0 {
		t.Error("the only one that is left was left out, and the VPN has:", got.Own, got.Skipped)
	}
	pc.core.usual = ids["Rome"]
	pc.expect(pc.run(0, "status"), "Rome")

	pc, ids = ownPlace(t, "Rome", "Oslo", "Riga")
	pc.run(0, "city", "rome")
	pc.run(0, "through", "oslo")
	pc.run(0, "on")
	pc.run(0, "own", "off", "oslo")
	if got := pc.core.settings; len(got.Own) != 3 || got.Through != "auto" || got.Server != ids["Rome"] {
		t.Error("another one stands first, not", got.Through)
	}
	pc.run(0, "through", "riga")
	pc.run(0, "own", "remove", "riga", "--yes")
	if got := pc.core.settings; got.Through != "" || len(got.Own) != 2 {
		t.Error("nobody can stand first, but the VPN wants", got.Through)
	}
	pc.run(0, "off")
	pc.run(0, "on")
}

// A new hub may have no server yet. Until then the VPN goes on as before, but not with a key that is gone.
func TestANewHubWithNothingReady(t *testing.T) {
	pc, ids := ownPlace(t, "Rome")
	usual, gone := coreGone, false
	coreGone = func(string) bool { return gone }
	t.Cleanup(func() { coreGone = usual })
	pc.core.usual = ids["Rome"]
	pc.run(0, "on")
	state := strings.Replace(pc.state(), `"hubs":[]`, `"hubs":[{"id":"h2","url":"https://hub.example.com","name":"Дом","token":"secret-token","server":"","protocols":{},"hubSites":true}]`, 1)
	state = strings.Replace(state, `"active":""`, `"active":"h2"`, 1)
	if !strings.Contains(state, "h2") {
		t.Fatal(state)
	}
	if err := pc.v.store.Write("profile-h2", `{"profile": {"schema": 1, "revision": "r1", "directSites": [], "servers": []}}`); err != nil {
		t.Fatal(err)
	}
	pc.save(state)
	pc.v.restart()
	pc.v.wait(func() {})
	if state, why := pc.v.now(); state != on || why != "no_server" {
		t.Error("the VPN does not go on:", state, why)
	}
	gone = true
	pc.v.restart()
	pc.v.wait(func() {})
	if state, why := pc.v.now(); state != off || why != "no_server" {
		t.Error("the VPN goes on with a key that is gone:", state, why)
	}
}

func TestWhatAFormerHubSaidMeansNothing(t *testing.T) {
	pc := newComputer(t)
	if err := pc.v.store.Write("profile-h1", `{"revoked": true}`); err != nil {
		t.Fatal(err)
	}
	pc.expect(pc.run(1, "on"), "disconnected from the hub")
	pc.run(0, "hubs", "remove", "Дом", "--yes")
	usual := probeOwn
	probeOwn = func(string) string { return `{"ms": 30}` }
	t.Cleanup(func() { probeOwn = usual })
	pc.io.In = strings.NewReader(fileFor("0.0.0.0/0"))
	pc.run(0, "import", "-", "--name", "Rome")
	if text := pc.run(3, "status"); strings.Contains(text, "own on") || strings.Contains(text, "hub") {
		t.Error("the state is about the hub that is gone:", text)
	}
}

func TestTheInternetIsClosedWithoutAHubToo(t *testing.T) {
	closed := watchLock(t)
	pc := newComputer(t)
	usual := probeOwn
	probeOwn = func(string) string { return `{"ms": 30}` }
	t.Cleanup(func() { probeOwn = usual })
	pc.save(`{"hubs": [], "active": "", "lock": true, "autoStart": false}`)
	pc.run(1, "on")
	if *closed {
		t.Error("closed with nothing to connect to")
	}
	pc.io.In = strings.NewReader(fileFor("0.0.0.0/0"))
	pc.run(0, "import", "-", "--name", "Rome")
	pc.core.usual = pc.saved()["own"].([]any)[0].(map[string]any)["id"].(string)
	pc.run(0, "on")
	if !*closed {
		t.Error("the setting does nothing without a hub")
	}
	kept := pc.state()
	if err := pc.v.store.Delete("state"); err != nil {
		t.Fatal(err)
	}
	pc.v.restart()
	pc.v.wait(func() {})
	if state, _ := pc.v.now(); state != on || !*closed {
		t.Error("the choices are lost, and the internet is open:", state)
	}
	pc.save(kept)
	pc.run(0, "own", "remove", "rome", "--yes")
	if *closed {
		t.Error("still closed")
	}
}
