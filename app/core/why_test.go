package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func whyOf(t *testing.T, home string, settings any, what ...string) map[string]Reason {
	t.Helper()
	list, out := []Reason{}, map[string]Reason{}
	if err := json.Unmarshal([]byte(Why(home, hubProfile, asText(settings), what)), &list); err != nil {
		t.Fatal(err)
	}
	for _, one := range list {
		out[one.What] = one
	}
	return out
}

// The answer is worth something only if the core does the same.
func TestWhyAgreesWithTheRules(t *testing.T) {
	inner := ownOf(t, openCluster(t, "").file, "own-abcd")
	inner.Names = []string{"cluster.example"}
	usual := map[string]any{
		"own": []Own{inner}, "noAds": true, "fraud": true, "lan": true, "hubSites": true, "lists": []string{"banks", "gov", "ru"},
		"sites": []string{"mine.example", "198.51.100.0/24", "both.example"}, "inside": []string{"both.example", "sberbank.ru"}, "allowed": []string{"doubleclick.net"},
		"ways": []Way{
			{Sites: []string{"way.example"}, Server: "s1"}, {Sites: []string{"part.way.example"}, Server: "s2", Proto: "xray"}, {Set: "telegram", Server: "s2"},
			{Sites: []string{"nowhere.example"}},
		},
		"services": map[string]string{"youtube": "direct", "netflix": "vpn", "discord": "auto", "mine.example": "vpn", "vk.com": "vpn"},
	}
	only := map[string]any{"onlySites": true, "sites": []string{"mine.example"}, "inside": []string{"both.example"}, "lists": []string{"ru"}, "hubSites": true, "services": map[string]string{"youtube": "vpn"}}
	hosts := []string{
		"any.example", "mine.example", "www.mine.example", "notmine.example", "both.example", "a.both.example", "way.example", "www.way.example", "a.part.way.example", "nowhere.example",
		"www.youtube.com", "googlevideo.com", "ads.youtube.com", "netflix.com", "discord.com", "t.me", "149.154.167.51", "vk.com", "yandex.ru", "sberbank.ru", "online.sberbank.ru", "gosuslugi.ru",
		"bank.example", "203.0.113.7", "198.51.100.9", "10.66.0.5", "192.168.1.1", "8.8.8.8", "doubleclick.net", "googleadservices.com", "rutracker.org", "xn--p1ai", "one.xn--p1ai",
	}
	for name, settings := range map[string]map[string]any{"usual": usual, "only": only, "nothing": {}} {
		home := t.TempDir()
		way := wayAt(t, home, asText(settings))
		answers := whyOf(t, home, settings, hosts...)
		for _, host := range hosts {
			got, want := answers[host].Way, way(host)
			switch { // the names of the core
			case want == "DIRECT":
				want = "direct"
			case want == "VPN":
				want = "vpn"
			case want == "REJECT":
				want = "blocked"
			case strings.HasPrefix(want, groupWay):
				want = map[string]string{"way:0": "s1", "way:1": "s2/xray", "way:2": "s2"}[want]
			}
			if got != want {
				t.Errorf("%s: %s: %+v, but the core leads to %s", name, host, answers[host], want)
			}
		}
	}
}

func TestWhy(t *testing.T) {
	home := t.TempDir()
	settings := map[string]any{
		"noAds": true, "sites": []string{"mine.example"}, "lists": []string{"banks"}, "hubSites": true, "apps": []string{"/opt/google/chrome/", "game.exe"},
		"ways": []Way{{App: "browser.exe", Server: "s1"}}, "services": map[string]string{"discord": "auto", "youtube": "direct"},
	}
	got := whyOf(t, home, settings, "https://www.mine.example/page", "youtube", "discord", "cloudflare", "bank.example", "203.0.113.7", "sberbank.ru", "app:game.exe", "app:chrome", "app:browser.exe", "app:other", "not a site", "app:")
	for what, want := range map[string]Reason{
		"https://www.mine.example/page": {Site: "www.mine.example", Way: "direct", Rule: "site", By: "mine.example"},
		"youtube":                       {Site: "www.youtube.com", Way: "direct", Rule: "service", By: "youtube"},
		"discord":                       {Site: got["discord"].Site, Way: "vpn", Rule: "service", By: "discord", Auto: true},
		"cloudflare":                    {Way: "vpn", Rule: "rest"},
		"bank.example":                  {Site: "bank.example", Way: "direct", Rule: "hub", By: "bank.example"},
		"203.0.113.7":                   {Site: "203.0.113.7", Way: "direct", Rule: "hub", By: "203.0.113.0/24"},
		"sberbank.ru":                   {Site: "sberbank.ru", Way: "direct", Rule: "list", By: "banks"},
		"app:game.exe":                  {Way: "direct", Rule: "program", By: "game.exe"},
		"app:chrome":                    {Way: "direct", Rule: "program", By: "/opt/google/chrome/"},
		"app:browser.exe":               {Way: "s1", Rule: "way", By: "browser.exe"},
		"app:other":                     {Way: "vpn", Rule: "rest"},
	} {
		if want.What = what; got[what] != want {
			t.Errorf("%+v, want %+v", got[what], want)
		}
	}
	if len(got) != 11 {
		t.Error(got)
	}
	settings["onlyApps"] = true
	if got := whyOf(t, home, settings, "app:game.exe", "app:other"); got["app:game.exe"].Way != "vpn" || got["app:other"].Way != "direct" {
		t.Error(got)
	}
}
