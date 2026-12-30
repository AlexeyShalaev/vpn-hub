package core

import (
	"strings"
	"testing"
	"time"
)

const laterProfile = `{"revision": "r1", "directSites": ["shop.example"], "servers": [
 {"id": "s1", "connections": [{"proto": "awg", "state": "ready", "core": {"server": "192.0.2.1", "amnezia-wg-option": {"jc": 4}}},
  {"proto": "xray", "state": "ready", "core": {"server": "192.0.2.1"}}]},
 {"id": "s2", "connections": [{"proto": "awg", "state": "ready", "core": {"server": "192.0.2.2"}}]},
 {"id": "s3", "connections": [{"proto": "awg", "state": "preparing", "core": null}]}]}`

func TestWhatAChangeOfTheHubTouches(t *testing.T) {
	ready := []string{`"preparing", "core": null`, `"ready", "core": {"server": "192.0.2.3"}`}
	for _, c := range []struct {
		what, settings string
		used           []string
		change         []string
		same           bool
	}{
		{"one more server", `{}`, []string{"s1/awg"}, ready, true},
		{"the address of another server", `{}`, []string{"s1/awg"}, []string{"192.0.2.2", "192.0.2.9"}, true},
		{"the address of a way", `{}`, []string{"s1/awg", "s2/awg"}, []string{"192.0.2.2", "192.0.2.9"}, false},
		{"another protocol of the same server", `{}`, []string{"s1/awg"}, []string{`{"server": "192.0.2.1"}`, `{"server": "192.0.2.9"}`}, true},
		{"new settings", `{}`, []string{"s1/awg"}, []string{`"jc": 4`, `"jc": 5`}, false},
		{"the server is closed", `{}`, []string{"s2/awg"}, []string{`"s2"`, `"s4"`}, false},
		{"the person waits for this one", `{"server": "s3"}`, []string{"s1/awg"}, ready, false},
		{"or for it as the first of two", `{"through": "s3"}`, []string{"s1/awg"}, ready, false},
		{"or for a site", `{"ways": [{"sites": ["a.example"], "server": "s3"}]}`, []string{"s1/awg"}, ready, false},
		{"or for this protocol", `{"server": "s2", "protocols": {"s2": "xray"}}`, []string{"s2/awg"},
			[]string{`{"id": "s2", "connections": [`, `{"id": "s2", "connections": [{"proto": "xray", "state": "ready", "core": {}}, `}, false},
		{"a file of the person", `{}`, []string{"own-abcd"}, ready, true},
		{"the list of sites", `{"hubSites": true}`, []string{"s1/awg"}, []string{"shop.example", "bank.example"}, false},
		{"a list that is not in use", `{}`, []string{"s1/awg"}, []string{"shop.example", "bank.example"}, true},
	} {
		after := strings.Replace(laterProfile, c.change[0], c.change[1], 1)
		if after == laterProfile {
			t.Fatal(c.what, "changes nothing")
		}
		if got := sameWays(laterProfile, after, c.settings, c.used); got != c.same {
			t.Error(c.what, got)
		}
	}
}

// A call goes on while the owner of the hub gives the family one more server.
func TestANewServerWaitsForAQuietMoment(t *testing.T) {
	w := newWorld(t, time.Second, map[string]any{}, "s1", []string{"outline"}, "s2", []string{"outline"})
	w.comes("other.example", "s1", 5*time.Second)
	now, usual, before := time.Now(), clock, atWork
	clock = func() time.Time { return now }
	mu.Lock()
	running = true
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		running, clock, atWork, calm.since = false, usual, before, time.Time{}
		mu.Unlock()
	})
	profile := func(first string) string {
		return `{"servers": [{"id": "s1", "connections": [{"proto": "outline", "core": {"server": "` + first + `"}}]}, {"id": "s2", "connections": []}]}`
	}
	atWork.profile, atWork.settings = profile("192.0.2.1"), `{}`
	calm.since = time.Time{}
	next := strings.Replace(profile("192.0.2.1"), `"connections": []`, `"connections": [{"proto": "outline", "core": {}}]`, 1)
	if !CanWait(next, `{}`) {
		t.Error("it breaks what is open", Status())
	}
	if !CanWait(next, `{"noAds": true, "guests": {"port": 11090}}`) {
		t.Error("a choice that works at once breaks what is open")
	}
	if CanWait(next, `{"lan": true}`) || CanWait(profile("192.0.2.9"), `{}`) {
		t.Error("other settings or another address wait")
	}
	now = now.Add(quietFor - time.Second)
	calm.went -= quietBytes + 1 // so much has gone through since then
	if !CanWait(next, `{}`) {
		t.Error("too early")
	}
	now = now.Add(2 * time.Second)
	if !CanWait(next, `{}`) {
		t.Error("the moment has not been quiet for long")
	}
	now = now.Add(quietFor)
	if CanWait(next, `{}`) {
		t.Error("it is quiet now")
	}
}
