package core

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/tunnel"
)

func ownKey(t *testing.T, id, host string) Own {
	t.Helper()
	own, _, err := ReadOwn("vless://" + someone + "@" + host + ":443?security=reality&pbk=" + realityKey + "&sid=10f8&sni=www.example.com#" + id)
	if err != nil {
		t.Fatal(err)
	}
	own.ID, own.On = id, true
	return own
}

// profileIn takes the profile out of what is kept for the place without a hub.
func profileIn(t *testing.T, state string) string {
	t.Helper()
	var saved struct{ Profile json.RawMessage }
	if err := json.Unmarshal([]byte(OwnProfile(state)), &saved); err != nil {
		t.Fatal(err)
	}
	return string(saved.Profile)
}

func revisionIn(t *testing.T, saved string) string {
	t.Helper()
	var out struct{ Profile struct{ Revision string } }
	if err := json.Unmarshal([]byte(saved), &out); err != nil || out.Profile.Revision == "" {
		t.Fatal(saved, err)
	}
	return out.Profile.Revision
}

func groupsIn(t *testing.T, config string) map[string][]string {
	t.Helper()
	var out struct {
		Groups []struct {
			Name    string
			Proxies []string
		} `json:"proxy-groups"`
	}
	if err := json.Unmarshal([]byte(config), &out); err != nil {
		t.Fatal(err)
	}
	groups := map[string][]string{}
	for _, g := range out.Groups {
		groups[g.Name] = g.Proxies
	}
	return groups
}

// builtAlone makes the config of a device without a hub out of the same choices that the device keeps.
func builtAlone(t *testing.T, choices map[string]any) (groups map[string][]string, text string) {
	t.Helper()
	settings := asText(choices)
	text, err := Build(profileIn(t, settings), settings)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := parse(t.TempDir(), text)
	if err != nil {
		t.Fatalf("the core refuses the config: %v", err)
	}
	closeProxies(cfg.Proxies)
	return groupsIn(t, text), text
}

func TestOwnServersWithoutAHub(t *testing.T) {
	first, second := ownKey(t, "own-aaaa", "a.example.com"), ownKey(t, "own-bbbb", "203.0.113.7")
	wire := ownOf(t, strings.Replace(openCluster(t, "").file, "10.66.0.0/24", "0.0.0.0/0, ::/0", 1), "own-cccc")
	work := ownOf(t, openCluster(t, "").file, "own-dddd")
	off, broken := ownKey(t, "own-eeee", "e.example.com"), ownKey(t, "own-ffff", "f.example.com")
	off.On, broken.Core = false, map[string]any{"type": "vless"}
	all := []Own{first, second, wire, work, off, broken}

	groups, _ := builtAlone(t, map[string]any{"own": all, "order": []string{"own-cccc", "own-gone"}, "skipped": []string{"own-aaaa"}})
	if !reflect.DeepEqual(groups["auto"], []string{"own-cccc", "own-bbbb"}) || !reflect.DeepEqual(groups["own-cccc"], []string{"own-cccc/wireguard"}) {
		t.Error("the automatic choice:", groups)
	}
	for _, id := range []string{"own-bbbb", "own-cccc"} {
		groups, text := builtAlone(t, map[string]any{"own": all, "server": id})
		if !reflect.DeepEqual(groups["VPN"], []string{id}) || strings.Count(text, `"name":"`+id+`/`) != 1 {
			t.Error("the chosen one:", id, groups)
		}
	}
	two := asText(map[string]any{"own": all, "server": "own-cccc", "through": "own-bbbb"})
	cfg, err := prepare(t.TempDir(), profileIn(t, two), two)
	if err != nil {
		t.Fatal(err)
	}
	if first := serversOf(entryOf(cfg.Proxies).way); !reflect.DeepEqual(first, []string{"own-bbbb"}) || serverOf(inUse(cfg.Proxies)) != "own-cccc" {
		t.Error("one through another:", first, inUse(cfg.Proxies))
	}
	closeProxies(cfg.Proxies)
	groups, text := builtAlone(t, map[string]any{"own": all, "ways": []Way{{Server: "own-bbbb", Sites: []string{"site.example"}}}})
	if strings.Count(text, `"server":"203.0.113.7"`) != 1 || !strings.Contains(text, "site.example") || !reflect.DeepEqual(groups["auto"], []string{"own-aaaa", "own-bbbb", "own-cccc"}) {
		t.Error("a site with a server of its own:", groups)
	}
}

func TestTheProfileWithoutAHub(t *testing.T) {
	one, two := ownKey(t, "own-aaaa", "a.example.com"), ownKey(t, "own-bbbb", "b.example.com")
	of := func(own ...Own) string { return OwnProfile(asText(map[string]any{"own": own})) }
	before := of(one, two)
	named := one
	named.Name = "Another name"
	if revisionIn(t, of(named, two)) != revisionIn(t, before) {
		t.Error("a new name connects again")
	}
	other := ownKey(t, "own-aaaa", "c.example.com")
	if revisionIn(t, of(other, two)) == revisionIn(t, before) || revisionIn(t, of(one)) == revisionIn(t, before) {
		t.Error("nobody notices another key")
	}
	if strings.Count(of(one, one), `"id":"own-aaaa"`) != 1 {
		t.Error("the same server twice")
	}
	work := ownOf(t, openCluster(t, "").file, "own-dddd")
	one.On = false
	if got := of(one, work); got != "" {
		t.Error("nothing here carries the whole internet:", got)
	}
	for _, text := range []string{"", "{}", "x", `{"own": [{"id": "s1", "on": true, "networks": ["0.0.0.0/0"], "core": {}}]}`} {
		if got := OwnProfile(text); got != "" {
			t.Error(text, got)
		}
	}
}

func TestAnOwnServerWithoutAHubAtWork(t *testing.T) {
	place := openCluster(t, "")
	own := ownOf(t, strings.Replace(place.file, "10.66.0.0/24", "0.0.0.0/0, ::/0", 1), "own-abcd")
	settings := asText(map[string]any{"own": []Own{own}})
	r := runOwnIn(t, profileIn(t, settings), map[string]any{"own": []Own{own}})
	if got := r.open("10.66.0.5"); got != "inside 10.66.0.5" {
		t.Error(got)
	}
	if got := inUse(tunnel.Proxies()); got != "own-abcd/wireguard" {
		t.Error("the way out is", got)
	}
}
