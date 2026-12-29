package core

import (
	"net/netip"
	"runtime"
	"strings"
	"testing"
)

func TestServicesByName(t *testing.T) {
	for host, want := range map[string]string{
		"youtube.com": "youtube", "rr3---sn-4g5e6nz7.googlevideo.com": "youtube", "i.ytimg.com": "youtube", "youtubei.googleapis.com": "youtube",
		"play.googleapis.com": "googleplay", "www.googleapis.com": "google", "drive.google.com": "googledrive", "www.google.co.uk": "google",
		"steamcdn-a.akamaihd.net": "steam", "other-a.akamaihd.net": "akamai", "cache1.steamcontent.com": "steam",
		"d2.cloudfront.net": "aws", "au.download.windowsupdate.com": "windowsupdate", "www.microsoft.com": "microsoft",
		"swcdn.apple.com": "appleupdates", "p1-buy.itunes.apple.com": "appstore", "www.apple.com": "apple", "gateway.icloud.com": "icloud",
		"notyoutube.com": "", "youtube.com.example.org": "", "com": "", "": "", ".": "", "example.com": "", "zzzz.zz": "", "0.0": "",
		"storage.googleapis.com": "googlecloud", "web.telegram.org": "telegram", "cdn.oaistatic.com": "chatgpt", "x.com": "twitter",
	} {
		if got := serviceOf(host); got != want {
			t.Errorf("%s: %q, not %q", host, got, want)
		}
	}
	if got := serviceAtAddress(netip.MustParseAddr("149.154.167.51")) + serviceAtAddress(netip.MustParseAddr("8.8.8.8")); got != "telegram" {
		t.Error(got)
	}
}

func TestServicesWhileTyping(t *testing.T) {
	for text, want := range map[string]string{
		"you": `"id":"youtube"`, " YouTube ": `"id":"youtube"`, "кино": `"id":"kinopoisk"`, "music": `"id":"applemusic"`, "chatg": `"id":"chatgpt"`,
	} {
		if got := FindServices(text); !strings.Contains(got, want) {
			t.Errorf("%q: %s", text, got)
		}
	}
	for _, text := range []string{"", " ", "ube", "cloudfl", "zzzz"} { // the middle of a word, and a network of everybody
		if got := FindServices(text); got != "[]" {
			t.Errorf("%q: %s", text, got)
		}
	}
}

func TestCatalogueIsWhole(t *testing.T) {
	kinds, last, count := map[string]int{}, "", 0
	for id, one := range services() {
		kinds[one.Kind]++
		if id == "" || one.Name == "" || strings.Contains(id, ".") || (len(one.pages) == 0) != (one.Kind == sharedKind) {
			t.Error("a wrong line:", one)
		}
		for i, page := range one.pages {
			host, _, _ := strings.Cut(strings.TrimPrefix(page, "~"), "/")
			if serviceOf(host) == "" || i == 0 && strings.HasPrefix(page, "~") {
				t.Error(id, "is checked by a page of nobody:", page)
			}
		}
	}
	if len(services()) != strings.Count(servicesText, "\n") || len(services()) > 160 || kinds[sharedKind] < 5 {
		t.Error(len(services()), kinds)
	}
	for line := range strings.Lines(serviceNames) {
		name, id, _ := strings.Cut(strings.TrimSpace(line), " ")
		if name <= last || name != strings.ToLower(name) {
			t.Fatal("out of order:", last, name)
		}
		if services()[id].ID == "" || serviceAt(name) != id {
			t.Fatal("not found:", name, id)
		}
		last = name
		count++
	}
	if count < 3000 || count > 8000 || len(serviceNames) > 200_000 {
		t.Error(count, "names,", len(serviceNames), "bytes")
	}
}

// heapOf tells how much memory the things take that make gives.
func heapOf[T any](make func() T) int64 {
	const times = 20
	heap := func() int64 {
		var now runtime.MemStats
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&now)
		return int64(now.HeapAlloc)
	}
	all, before := [times]T{}, heap()
	for i := range all {
		all[i] = make()
	}
	took := heap() - before
	runtime.KeepAlive(&all)
	return took / times
}

func TestCatalogueTakesLittleMemory(t *testing.T) {
	took := heapOf(readServices)
	t.Logf("%d bytes on the heap, %d in the program", took, len(serviceNames)+len(servicesText))
	if took > 100_000 {
		t.Error("too much for an iPhone")
	}
}

func BenchmarkServiceOf(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		serviceOf("rr3---sn-4g5e6nz7.c.example.co.uk")
	}
}

func TestServicesInAFileOfWindows(t *testing.T) {
	was := serviceNames
	defer func() { serviceNames = was }()
	if !strings.Contains(was, "\r\n") {
		serviceNames = strings.ReplaceAll(was, "\n", "\r\n")
	}
	for name, id := range map[string]string{"i.ytimg.com": "youtube", "steamcontent.com": "steam", "example.com": ""} {
		if got := serviceOf(name); got != id {
			t.Errorf("%s: %q, not %q", name, got, id)
		}
	}
}
