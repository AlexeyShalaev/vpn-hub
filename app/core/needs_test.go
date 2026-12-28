package core

import (
	"strings"
	"testing"
)

func TestWhatNeedsTheVPN(t *testing.T) {
	home := t.TempDir()
	settings := map[string]any{
		"noAds": true, "lists": []string{"ru"}, "sites": []string{"netflix.com"}, "inside": []string{"twitch.tv"},
		"ways": []Way{{Sites: []string{"music.youtube.com"}, Server: "s1"}},
		"services": map[string]string{
			"youtube": "direct", "netflix": "vpn", "telegram": "vpn", "site.example": "direct", "in.site.example": "vpn", "shop.ru": "vpn",
			"cloudflare": "direct", "steam": "auto", "tomorrow": "direct", "10.0.0.0/8": "vpn", "twitch": "direct",
		},
	}
	way := wayAt(t, home, asText(settings))
	for host, want := range map[string]string{
		"www.youtube.com": "DIRECT", "RR3.googlevideo.com.": "DIRECT", "i.ytimg.com": "DIRECT", "music.youtube.com": "way:0",
		"ads.youtube.com": "REJECT",                                                 // a whole zone has ads too
		"www.netflix.com": "VPN", "nflxvideo.net": "VPN", "www.twitch.tv": "DIRECT", // it stands before the lists
		"web.telegram.org": "VPN", "149.154.167.50": "VPN",
		"site.example": "DIRECT", "www.site.example": "DIRECT", "in.site.example": "VPN", "a.in.site.example": "VPN", "notsite.example": "VPN",
		"www.shop.ru": "VPN", "other.ru": "DIRECT",
		"www.cloudflare.com": "VPN", "store.steampowered.com": "VPN", "any.example": "VPN", // nothing is chosen for them
	} {
		if got := way(host); got != want {
			t.Errorf("%s: %s, want %s", host, got, want)
		}
	}

	settings["services"] = map[string]string{"steam": "direct"}
	Guard(home, asText(settings))
	if got := way("www.youtube.com") + way("store.steampowered.com") + way("www.netflix.com"); got != "VPNDIRECTDIRECT" {
		t.Error("after a change:", got)
	}
}

// With programs that never use the VPN, or alone use it, that choice is the first.
func TestProgramsStandBeforeServices(t *testing.T) {
	text, err := Build(hubProfile, `{"apps": ["/usr/bin/one"], "services": {"youtube": "vpn"}}`)
	if err != nil {
		t.Fatal(err)
	}
	program, need, last := strings.Index(text, "PROCESS-PATH,/usr/bin/one,DIRECT"), strings.Index(text, "RULE-SET,"+pastRule), strings.LastIndex(text, "MATCH,")
	if program < 0 || need < program || last < need {
		t.Error(program, need, last)
	}
}
