//go:build trial && !phone

package trial

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// adsAndFraud is a person with Russian sites past the VPN whose hub gives lists of ads and fraud, changes them during a
// download, and gives none in the end.
func adsAndFraud(t *testing.T, w *window, server *vpnServer, hub *fakeHub, save func(string, any), again func()) {
	const ad, fraud, russian, other = "example.net", "example.org", "ya.ru", "www.python.org"
	type running struct {
		State string
		Since int64
	}
	now := func() (out running) {
		var text string
		must(t, json.Unmarshal(w.ask("status", nil), &text))
		must(t, json.Unmarshal([]byte(text), &out))
		return out
	}
	open := func(when, site string, want bool) {
		t.Helper()
		before := server.count(site)
		code, _ := curl("https://" + site + "/")
		if (code != "000") != want {
			t.Errorf("%s: %s must be open: %v, but: %s\n%s", when, site, want, code, w.ask("journal", nil))
		}
		if used := server.count(site) > before; used && (!want || site == russian) {
			t.Errorf("%s: %s has reached the server", when, site)
		}
	}
	// a new list comes aside, after the answer of the hub
	until := func(what string, ok func() bool) {
		t.Helper()
		w.ask("refresh", "hub-trial")
		started := time.Now()
		for !ok() {
			if time.Since(started) > 20*time.Second {
				t.Fatalf("not %s:\n%s", what, w.ask("journal", nil))
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("%s after %.1f s", what, time.Since(started).Seconds())
	}
	closed := func(site string) func() bool {
		return func() bool { code, _ := curl("https://" + site + "/"); return code == "000" }
	}
	defer func() {
		hub.lists.Store(map[string]packedList(nil))
		for name, value := range map[string]any{"lists": []string{}, "sites": []string{}, "allowed": []string{}, "noAds": false} {
			save(name, value)
		}
		w.ask("refresh", "hub-trial")
		w.ask("stop", "wait") // the line about a closed site would move what the next parts press
		w.ask("start", "wait")
		w.until("on", working)
		time.Sleep(3 * time.Second)
	}()

	save("lists", []string{"ru"})
	again()
	for _, site := range []string{ad, fraud, russian} {
		open("a hub without lists", site, true)
	}
	t.Logf("memory of the service without lists: %s", memory())

	hub.offer(t, map[string][]string{"ads": {ad}, "fraud": {fraud, russian}})
	until("the lists of the hub", closed(fraud))
	open("fraud in a direct zone", russian, false)
	open("ads are not blocked at first", ad, true)
	save("noAds", true)
	w.ask("guard", nil)
	until("the list of ads", closed(ad))
	open("a site from no list", other, true)
	t.Logf("memory of the service with both lists: %s", memory())
	var text string
	must(t, json.Unmarshal(w.ask("closed", nil), &text))
	for _, want := range []string{`"site":"` + ad + `","list":"ads"`, `"site":"` + fraud + `","list":"fraud"`, `"site":"` + russian + `","list":"fraud"`} {
		if !strings.Contains(text, want) {
			t.Error("not told as closed:", want, text)
		}
	}
	if got := terminal(t, 1, "check", russian); !strings.Contains(got, "мошенник") && !strings.Contains(got, "fraud") {
		t.Error("the terminal does not say why:", got)
	}
	startWindow(t)
	shot(t, "9-fraud")

	// what the button "Allow" does
	since := now().Since
	save("allowed", []string{russian, ad})
	w.ask("guard", nil)
	open("allowed", russian, true)
	open("allowed", ad, true)
	open("another one", fraud, false)

	// the same connection goes on while the lists change
	done, held := download("/slow"), download("/", "--limit-rate", "10M", "-m", "40")
	time.Sleep(2 * time.Second)
	hub.offer(t, map[string][]string{"ads": {ad}, "fraud": {other}})
	until("another list", closed(other))
	open("not in the list any more", fraud, true)
	save("sites", []string{fraud}) // and while a site is sent past the VPN
	again()
	before := server.count(fraud)
	if open("past the VPN", fraud, true); server.count(fraud) > before {
		t.Error("the new choice does nothing")
	}
	select {
	case got := <-done:
		t.Fatal("the download was too short to try anything:", got)
	default:
	}
	if got := <-done; got != wholeDownload {
		t.Errorf("the download was broken: %s\n%s", got, w.ask("journal", nil))
	}
	if got := now(); got.State != "on" || got.Since != since {
		t.Error("the VPN has started again:", got)
	}

	if got := <-held; got != wholeDownload {
		t.Errorf("a download that the program itself holds back: %s\n%s", got, w.ask("journal", nil))
	}

	again() // the list comes from the disk
	open("after a new start", other, false)
	t.Logf("memory of the service after a new start: %s", memory())

	save("allowed", []string{})
	hub.lists.Store(map[string]packedList(nil))
	until("no lists of the hub", func() bool { return !closed(other)() })
	open("no lists any more", ad, true)
	open("the list in the app", "doubleclick.net", false)
}

const wholeDownload = "200 209715200 1 <nil>"

// download gives the code of the answer, the size and the error in the end.
func download(path string, more ...string) chan string {
	done := make(chan string)
	args := append([]string{"-4", "-sS", "-m", "60", "-o", os.DevNull, "-w", "%{http_code} %{size_download} %{num_connects}"}, more...)
	go func() {
		out, err := exec.Command("curl", append(args, "http://"+speedSite+path)...).CombinedOutput()
		done <- fmt.Sprint(string(out), " ", err)
	}()
	return done
}

func memory() string {
	if runtime.GOOS == "windows" {
		return strings.Join(strings.Fields(output("tasklist", "/FI", "IMAGENAME eq vpnhub-service.exe", "/NH")), " ")
	}
	return strings.TrimSpace(output("sh", "-c", "ps -axo rss=,args= | grep '[v]pnhub-service'"))
}
