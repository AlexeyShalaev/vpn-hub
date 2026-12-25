package core

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func packedList(names ...string) (string, guardHead) {
	var out bytes.Buffer
	pack := gzip.NewWriter(&out)
	_, _ = pack.Write([]byte(strings.Join(names, "\n") + "\n"))
	_ = pack.Close()
	sum := sha256.Sum256(out.Bytes())
	return out.String(), guardHead{Digest: hex.EncodeToString(sum[:])[:32], Count: len(names), At: 1_766_000_000}
}

// offering plays a hub that has lists. It counts how often the app takes one.
type offering struct {
	packed map[string]string
	heads  map[string]guardHead
	taken  int
}

func offer(lists map[string][]string) *offering {
	hub := &offering{map[string]string{}, map[string]guardHead{}, 0}
	for list, names := range lists {
		hub.packed[list], hub.heads[list] = packedList(names...)
	}
	return hub
}

func (hub *offering) refresh(home, settings string) {
	refreshLists(home, "h1", asText(map[string]any{"lists": hub.heads}), settings, func(list string) (*Answer, error) {
		hub.taken++
		if hub.packed[list] == "" {
			return nil, errors.New("no way to the hub")
		}
		return &Answer{Code: 200, Body: hub.packed[list]}, nil
	})
}

func TestWhatTheGuardCloses(t *testing.T) {
	home := t.TempDir()
	settings := map[string]any{
		"hub": "h1", "hubs": []string{"https://hub.example:8443/x"}, "noAds": true, "fraud": true, "allowed": []string{"wanted.example", "good.swindle.ru"},
		"lists": []string{"ru"}, "sites": []string{"mine.example", "sites.swindle.ru"}, "own": []Own{ownOf(t, openCluster(t, "").file, "own-abcd")},
		"ways": []Way{{Set: "youtube", Server: "s1"}, {Sites: []string{"way.example"}, Server: "s1"}},
	}
	hub := offer(map[string][]string{
		"ads":   {"banner.example", "ads.mine.example", "adv.shop.ru", "wanted.example", "ads.youtube.com", "hub.example"},
		"fraud": {"swindle.ru", "bad.example", "bad.mine.example", "bad.way.example", "hub.example", "10.66.0.5"},
	})
	hub.refresh(home, asText(settings))
	way := wayAt(t, home, asText(settings))
	for host, want := range map[string]string{
		"banner.example": "REJECT", "a.BANNER.example.": "REJECT", "notbanner.example": "VPN", "adv.shop.ru": "REJECT", "shop.ru": "DIRECT",
		"an.yandex.ru":     "REJECT", // built in
		"ads.mine.example": "DIRECT", // ads do not touch own sites
		"ads.youtube.com":  "REJECT", "www.youtube.com": "way:0",
		"swindle.ru": "REJECT", "www.swindle.ru": "REJECT", "sites.swindle.ru": "REJECT", "good.swindle.ru": "DIRECT", // a Russian zone
		"bad.example": "REJECT", "bad.mine.example": "REJECT", "bad.way.example": "REJECT", "way.example": "way:0",
		"wanted.example": "VPN", "www.wanted.example": "VPN", "hub.example": "VPN", "10.66.0.5": "own-abcd",
	} {
		if got := way(host); got != want {
			t.Errorf("%s: %s, want %s", host, got, want)
		}
	}

	// a choice takes effect without a new config
	settings["allowed"], settings["noAds"] = []string{"swindle.ru"}, false
	Guard(home, asText(settings))
	if got := way("www.swindle.ru") + way("banner.example") + way("an.yandex.ru") + way("bad.example"); got != "DIRECTVPNDIRECTREJECT" {
		t.Error("after a change:", got)
	}
	settings["fraud"] = false
	Guard(home, asText(settings))
	if got := way("bad.example"); got != "VPN" {
		t.Error("fraud is off:", got)
	}
	leaveGuard()
	if got := way("bad.example"); got != "VPN" {
		t.Error("after a stop:", got)
	}
}

func TestListsFollowTheHub(t *testing.T) {
	home, settings := t.TempDir(), `{"hub": "h1", "noAds": true, "fraud": true}`
	way := wayAt(t, home, settings)
	hub := offer(map[string][]string{"ads": {"one.example"}, "fraud": {"two.example"}})
	hub.refresh(home, settings)
	hub.refresh(home, settings)
	if got := way("one.example") + way("two.example"); got != "REJECTREJECT" || hub.taken != 2 {
		t.Error(got, hub.taken)
	}
	var status struct {
		Ads, Fraud struct{ Count, At int }
	}
	_ = json.Unmarshal([]byte(asText(guardStatus())), &status)
	if status.Ads.Count != 1 || status.Fraud.At != 1_766_000_000 {
		t.Error(status)
	}

	fresh := offer(map[string][]string{"ads": {"one.example"}, "fraud": {"three.example"}})
	fresh.refresh(home, settings)
	if got := way("two.example") + way("three.example"); got != "VPNREJECT" || fresh.taken != 1 {
		t.Error("a new list:", got, fresh.taken)
	}

	// whatever is wrong with the next one, the last good one stays
	many := make([]string, mostNames+1)
	for i := range many {
		many[i] = fmt.Sprintf("s%d.example", i)
	}
	_, honest := packedList("four.example")
	plain := sha256.Sum256([]byte("four.example"))
	for what, bad := range map[string]*offering{
		"another list": {map[string]string{"fraud": "x"}, map[string]guardHead{"ads": hub.heads["ads"], "fraud": honest}, 0},
		"no answer":    {nil, map[string]guardHead{"ads": hub.heads["ads"], "fraud": honest}, 0},
		"not packed":   {map[string]string{"fraud": "four.example"}, map[string]guardHead{"ads": hub.heads["ads"], "fraud": {Digest: hex.EncodeToString(plain[:])}}, 0},
		"no digest":    {map[string]string{"fraud": "four.example"}, map[string]guardHead{"ads": hub.heads["ads"], "fraud": {}}, 0},
		"no names":     offer(map[string][]string{"ads": {"one.example"}, "fraud": {"com", "co.uk", "github.io", "<html>", "UPPER.example", "a..b", "*.example"}}),
		"too many":     offer(map[string][]string{"ads": {"one.example"}, "fraud": many}),
		"a bomb":       offer(map[string][]string{"ads": {"one.example"}, "fraud": {strings.Repeat("# nothing\n", mostText/10+1)}}),
	} {
		bad.refresh(home, settings)
		if got := way("three.example") + way("four.example"); got != "REJECTVPN" || bad.taken != 1 {
			t.Error(what, got, bad.taken)
		}
	}

	path := filepath.Join(home, "lists", "h1-fraud")
	text, _ := os.ReadFile(path)
	text[len(text)-1] ^= 1
	_ = os.WriteFile(path, text, 0o600)
	Guard(home, settings)
	if _, err := os.Stat(path); err == nil || way("three.example") != "VPN" {
		t.Error("a damaged file is used")
	}
	fresh.refresh(home, settings)
	if got := way("three.example"); got != "REJECT" {
		t.Error("the hub gives it again:", got)
	}

	offer(nil).refresh(home, settings) // an old hub, or the owner has turned them off
	if got := way("three.example") + way("one.example") + way("an.yandex.ru"); got != "VPNVPNREJECT" {
		t.Error("without lists of the hub:", got)
	}
	fresh.refresh(home, settings)
	ForgetLists(home, "h1")
	ForgetLists(home, "../h1")
	if left, _ := os.ReadDir(filepath.Join(home, "lists")); len(left) != 0 {
		t.Error("left of a forgotten hub:", left)
	}
}

func TestOnlyWantedListsAreTaken(t *testing.T) {
	hub := offer(map[string][]string{"ads": {"one.example"}, "fraud": {"two.example"}})
	hub.refresh(t.TempDir(), `{"hub": "h1", "fraud": true}`)
	if hub.taken != 1 {
		t.Error(hub.taken)
	}
	hub.refresh("", `{"hub": "h1", "fraud": true}`)
	hub.refresh(t.TempDir(), `broken`)
	if hub.taken != 1 {
		t.Error(hub.taken)
	}
}

func TestWhatWasClosed(t *testing.T) {
	home, settings := t.TempDir(), `{"hub": "h1", "noAds": true, "fraud": true}`
	many := []string{"one.example"}
	for i := range mostClosed + 5 {
		many = append(many, fmt.Sprintf("s%d.example", i))
	}
	offer(map[string][]string{"ads": many, "fraud": {"two.example", "three.example"}}).refresh(home, settings)
	way := wayAt(t, home, settings)
	closedNow := func() (all []closedSite) {
		if err := json.Unmarshal([]byte(Closed()), &all); err != nil {
			t.Fatal(err)
		}
		return all
	}
	if got := closedNow(); got == nil || len(got) != 0 || ClosedNews() != "" {
		t.Error(got)
	}
	way("a.one.example")
	way("b.one.example")
	way("open.example")
	if got := closedNow(); len(got) != 1 || got[0].Site != "one.example" || got[0].List != "ads" || got[0].Count != 2 || got[0].At == 0 {
		t.Error(got)
	}
	if ClosedNews() != "" {
		t.Error("news about ads")
	}
	way("www.two.example")
	way("two.example")
	if got := ClosedNews() + ClosedNews(); got != "two.example" {
		t.Error(got)
	}
	way("three.example") // within the same minute
	if got := ClosedNews(); got != "" {
		t.Error("too many messages:", got)
	}
	for _, name := range many {
		way(name)
	}
	ads := 0
	for _, site := range closedNow() {
		if site.List == "ads" {
			ads++
		}
	}
	if total := guardStatus()["closed"]; ads != mostClosed || !reflect.DeepEqual(total, map[string]int{"ads": 2 + len(many), "fraud": 3}) {
		t.Error(ads, total)
	}
}
