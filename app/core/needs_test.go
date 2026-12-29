package core

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWhatNeedsTheVPN(t *testing.T) {
	home := t.TempDir()
	settings := map[string]any{
		"noAds": true, "lists": []string{"ru"}, "sites": []string{"netflix.com"}, "inside": []string{"twitch.tv"},
		"ways": []Way{{Sites: []string{"music.youtube.com"}, Server: "s1"}},
		"services": map[string]string{
			"youtube": "direct", "netflix": "vpn", "telegram": "vpn", "site.example": "direct", "in.site.example": "vpn", "shop.ru": "vpn",
			"cloudflare": "direct", "steam": "someday", "discord": "auto", "tomorrow": "direct", "10.0.0.0/8": "vpn", "twitch": "direct",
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
		"www.cloudflare.com": "VPN", "store.steampowered.com": "VPN", "any.example": "VPN", "discord.com": "VPN", // nothing is chosen for them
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

// A service with "auto" goes past the VPN only in the networks where it opens without it.
func TestAServiceChoosesItsWayInEveryNetwork(t *testing.T) {
	home, ask := t.TempDir(), askPast
	var mu sync.Mutex
	asked, opens := []string{}, map[string]string{}
	answer := func(what, result string) {
		mu.Lock()
		defer mu.Unlock()
		opens[what] = result
	}
	askPast = func(home, what string) string {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, what)
		one := passedOne{ID: what, Result: opens[what], At: clock()}
		if one.Result != pastUnsure {
			passed.keep(home, placeNow(), what, one)
		}
		text, _ := json.Marshal(one)
		return string(text)
	}
	NetworkIs("at home")
	way := wayAt(t, home, `{"services": {"steam": "auto", "youtube": "auto", "spotify": "auto", "netflix": "vpn"}}`)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	start := func() {
		go func() { defer close(done); watchNeeds(ctx) }()
	}
	defer func() {
		stop()
		<-done
		askPast = ask
		NetworkIs("")
		opensHere.Store(&map[string]bool{})
	}()
	becomes := func(when, want string) {
		t.Helper()
		got := ""
		for range 200 {
			if got = way("store.steampowered.com") + " " + way("www.youtube.com") + " " + way("open.spotify.com"); got == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Errorf("%s: %s, want %s", when, got, want)
	}
	times := func() int {
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		return len(asked)
	}
	becomes("before any answer", "VPN VPN VPN")
	answer("steam", pastOpens)
	answer("youtube", pastCloses)
	answer("spotify", pastUnsure)
	start()
	becomes("at home", "DIRECT VPN VPN")
	if n := times(); n != 3 || slices.Contains(asked, "netflix") {
		t.Error("asked about", asked)
	}

	NetworkIs("abroad")
	answer("steam", pastRefuses)
	answer("youtube", pastOpens)
	NetworkChanged("")
	becomes("abroad", "VPN DIRECT VPN")
	NetworkIs("at home")
	NetworkChanged("")
	becomes("at home again", "DIRECT VPN VPN")
	if n := times(); n != 7 { // three abroad, and the one with a doubt at home
		t.Error("asked about", asked)
	}
}

func TestAnOldAnswerIsAskedForAgain(t *testing.T) {
	home, place := t.TempDir(), "here"
	passed.keep(home, place, "steam", passedOne{Result: pastOpens, At: clock().Add(-needsAgain)})
	defer opensHere.Store(&map[string]bool{})
	if next := lookHere(home, place, []string{"steam"}, nil); next != "steam" || !(*opensHere.Load())["steam"] {
		t.Error("it stays until there is another answer:", next)
	}
	if next := lookHere(home, place, []string{"steam"}, map[string]time.Time{"steam": time.Now().Add(time.Minute)}); next != "" {
		t.Error("it is not the time yet")
	}
	if next := lookHere(home, "", []string{"steam"}, nil); next != "" || len(*opensHere.Load()) != 0 {
		t.Error("nothing is known about a network that is like any other:", next)
	}
}

func TestAboutAService(t *testing.T) {
	for what, want := range map[string]string{
		"youtube": `{"id":"youtube","kind":"video","name":"YouTube","sites":[`, "https://rr1.googlevideo.com/x": `{"id":"youtube"`,
		"www.nobody.co.uk": `{"id":"nobody.co.uk","kind":"site","name":"nobody.co.uk","sites":["nobody.co.uk"]}`,
	} {
		if got := AboutService(what); !strings.HasPrefix(got, want) {
			t.Error(what, got)
		}
	}
	if got := AboutService("youtube"); !strings.Contains(got, `"googlevideo.com"`) || strings.Contains(got, `"steampowered.com"`) {
		t.Error(got)
	}
	for _, what := range []string{"", "nothing", "10.0.0.1"} {
		if got := AboutService(what); got != "" {
			t.Error(what, got)
		}
	}
}
