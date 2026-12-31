package hub

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

func ownAt(id, host string, on bool, network string) string {
	key := "QUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUE="
	text, _ := json.Marshal(map[string]any{
		"id": id, "name": id, "on": on, "networks": []string{network}, "names": []string{}, "dns": []string{},
		"core": map[string]any{"type": "wireguard", "server": host, "port": 51820, "ip": "10.8.0.2", "private-key": key, "public-key": key},
	})
	return string(text)
}

func TestADeviceWithoutAHub(t *testing.T) {
	c := opened(t, "https://hub.example.com")
	save := func(text string) {
		t.Helper()
		if err := c.Store.Write("state", text); err != nil {
			t.Fatal(err)
		}
	}
	whole := ownAt("own-aaaa", "a.example.com", true, "0.0.0.0/0")
	work := ownAt("own-bbbb", "b.example.com", true, "10.1.0.0/16")
	for _, own := range []string{"", work, ownAt("own-aaaa", "a.example.com", false, "0.0.0.0/0")} {
		save(`{"hubs": [], "active": "", "own": [` + own + `]}`)
		if _, err := c.Store.Plan(); err != ErrNothing {
			t.Error("nothing leads to the internet:", own, err)
		}
	}

	save(`{"hubs": [], "active": "", "alone": {"id": "own", "url": "https://x.example", "token": "x", "server": "own-aaaa", "skipped": ["own-cccc"]}, "own": [` + whole + `,` + work + `]}`)
	plan, err := c.Store.Plan()
	if err != nil || plan.HubID != core.Alone || plan.Revision == "" || !strings.Contains(plan.Profile, "own-aaaa") || strings.Contains(plan.Profile, "own-bbbb") {
		t.Fatal(plan, err)
	}
	var settings core.Settings
	if err := json.Unmarshal([]byte(plan.Settings), &settings); err != nil || settings.Server != "own-aaaa" || len(settings.Own) != 2 || len(settings.Hubs) != 0 || settings.Skipped[0] != "own-cccc" {
		t.Error(settings, err)
	}
	if _, err := core.Build(plan.Profile, plan.Settings); err != nil {
		t.Error(err)
	}
	if got := c.Refresh(core.Alone); got != Same || c.News() {
		t.Error("it asks a hub that is not there:", got)
	}

	// what the person has chosen while there was no hub does not matter as long as there is one
	save(`{"hubs": [{"id": "h1", "url": "https://hub.example.com", "token": "secret"}], "active": "h1", "alone": {"server": "own-aaaa"}, "own": [` + whole + `]}`)
	if err := c.Store.Write("profile-h1", `{"profile": `+profile+`}`); err != nil {
		t.Fatal(err)
	}
	if plan, err = c.Store.Plan(); err != nil || plan.HubID != "h1" || strings.Contains(plan.Settings, `"server":"own-aaaa"`) {
		t.Error(plan, err)
	}
}

func TestWhereTheChoicesLeadWithoutAHub(t *testing.T) {
	c := opened(t, "https://hub.example.com")
	draft := func(own string) string {
		return `{"hubs": [], "own": [` + own + `], "ways": [{"id": "w1", "sites": ["site.example"], "server": "own-bbbb"}]}`
	}
	both := ownAt("own-aaaa", "a.example.com", true, "0.0.0.0/0") + "," + ownAt("own-bbbb", "b.example.com", true, "0.0.0.0/0")
	text, err := c.Store.Why(t.TempDir(), draft(both), []string{"site.example"})
	if err != nil || !strings.Contains(text, "own-bbbb") {
		t.Error("the choices that are not saved yet:", text, err)
	}
	if _, err := c.Store.Why(t.TempDir(), draft(""), []string{"site.example"}); err != nil {
		t.Error("nothing to connect to:", err)
	}
}
