package desktop

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/hub"
)

const profile = `{"schema": 1, "revision": "r1", "device": {"name": "PC"}, "servers": [{"id": "s1", "name": "A", "state": "ready",
 "connections": [{"proto": "outline", "state": "ready", "core": {"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x"}}]}]}`

// no test may touch the network of this computer
func init() {
	closeInternet = func([]netip.Addr, func([]netip.Addr)) error { return nil }
	openInternet, lockError = func() error { return nil }, func() error { return nil }
}

func opened(t *testing.T, address string) *VPN {
	t.Helper()
	v, err := Open(t.TempDir(), "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf(`{"hubs": [{"id": "h1", "url": %q, "token": "secret", "protocols": {}}], "active": "h1"}`, address)
	if err := v.store.Write("state", text); err != nil {
		t.Fatal(err)
	}
	return v
}

// the window → the helper → the service and back
func TestWindowTalksToTheService(t *testing.T) {
	client.Path = pipe()
	if runtime.GOOS != "windows" {
		client.Path = filepath.Join(t.TempDir(), "s")
	}
	listener, err := Listen()
	if err != nil {
		t.Fatal(err)
	}
	v := opened(t, "https://hub.example.com")
	go func() { _ = v.Serve(listener) }()
	in, write := io.Pipe()
	read, out := io.Pipe()
	go Bridge(in, out, "1.2.3")
	answers := bufio.NewScanner(read)
	id := 0
	ask := func(method string, args any) client.Response {
		t.Helper()
		id++
		text, _ := json.Marshal(map[string]any{"id": id, "method": method, "args": args})
		_, _ = write.Write(append(text, '\n'))
		if !answers.Scan() {
			t.Fatal("no answer")
		}
		var got client.Response
		if err := json.Unmarshal(answers.Bytes(), &got); err != nil || got.ID != id {
			t.Fatal(answers.Text(), err)
		}
		return got
	}
	if got := ask("device", nil); !strings.Contains(string(got.Result), `"version":"1.2.3"`) {
		t.Error(got)
	}
	if got := ask("site", "https://Shop.ru/x"); string(got.Result) != `"shop.ru"` {
		t.Error(got)
	}
	if got := ask("read", "profile-none"); string(got.Result) != "null" || got.Error != "" {
		t.Error(got)
	}
	if got := ask("nonsense", nil); got.Error == "" {
		t.Error(got)
	}
	if got := ask("home", `{"do": "state"}`); got.Error != "" || !strings.Contains(string(got.Result), `\"stage\":\"none\"`) {
		t.Error("the hub of this computer: ", string(got.Result), got.Error)
	}
	ask("start", nil) // no profile yet
	v.wait(func() {})
	var status struct{ State, Error string }
	text := ""
	if err := json.Unmarshal(ask("status", nil).Result, &text); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(text), &status); err != nil || status.State != off || status.Error != "no_hub" {
		t.Error(status, err)
	}
	listener.Close()
}

func TestRequestsOfTheWindow(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, r.Method+r.Header.Get("X-A")+string(body))
	})
	open, secret := httptest.NewServer(handler), httptest.NewTLSServer(handler)
	defer open.Close()
	defer secret.Close()
	ask := func(url string, follow bool) (*client.WebAnswer, error) {
		return client.Web(client.WebRequest{Method: "POST", URL: url, Headers: map[string]string{"X-A": "1"}, Body: "тело", Follow: follow})
	}
	if got, err := ask(open.URL, false); err != nil || *got != (client.WebAnswer{Code: 418, Body: "POST1тело"}) {
		t.Error(got, err)
	}
	if got, err := ask(open.URL+"/moved", false); err != nil || got.Code != 302 {
		t.Error("followed a redirect:", got, err)
	}
	if got, err := ask(open.URL+"/moved", true); err != nil || got.Code != 418 {
		t.Error(got, err)
	}
	if _, err := ask(secret.URL, false); err == nil || err.Error() != "certificate" {
		t.Error("trusted an unknown certificate:", err)
	}
	if _, err := ask("http://127.0.0.1:1", false); err == nil || err.Error() != "offline" {
		t.Error(err)
	}
}

func TestAServiceThatCrashesWithTheVPNRests(t *testing.T) {
	kept := crashRest
	defer func() { crashRest = kept }()
	crashRest = 300 * time.Millisecond
	dir := t.TempDir()
	for start := 1; start <= 5; start++ {
		v, err := Open(dir, "1") // every start is a new process that never comes to Close
		if err != nil {
			t.Fatal(err)
		}
		if err := v.store.Write("on", "1"); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { defer close(done); v.Resume() }()
		if start > 3 {
			time.Sleep(crashRest / 3)
			if state, why := v.now(); state != off || why != "failed" {
				t.Errorf("start %d does not rest: %s %s", start, state, why)
			}
		}
		<-done
		if state, why := v.now(); state != off || why != "no_hub" {
			t.Errorf("start %d was not tried: %s %s", start, state, why)
		}
	}
	v, err := Open(dir, "1")
	if err != nil {
		t.Fatal(err)
	}
	v.Close() // a proper end
	if got := v.crashes(); got != 1 {
		t.Error("still counted:", got)
	}
}

func TestThePersonEndsTheRestAfterCrashes(t *testing.T) {
	v := opened(t, "https://hub.example")
	v.setWanted(true)
	if !v.restsOff(10 * time.Millisecond) {
		t.Error("nobody has decided anything")
	}
	v.state = on // by hand
	if v.restsOff(time.Hour) {
		t.Error("it is on already")
	}
	v.state = off
	v.setWanted(false)
	if v.restsOff(time.Hour) {
		t.Error("the person has turned it off")
	}
}

func TestOnlyAVPNThatWasOnIsTriedAgain(t *testing.T) {
	v := opened(t, "https://hub.example")
	v.setWanted(true)
	v.shutDown("failed")
	if v.isBroken() {
		t.Error("it has never been on")
	}
	v.state = on
	v.shutDown("failed")
	v.shutDown("failed") // the next try failed too
	if !v.isBroken() {
		t.Error("the person still waits for it")
	}
	v.setWanted(false)
	if v.isBroken() {
		t.Error("switched off by the person")
	}
}

func TestTheLogDoesNotGrow(t *testing.T) {
	dir := t.TempDir()
	file, err := LogTo(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { log.SetOutput(os.Stderr); core.LogTo(os.Stderr); file.Close() }()
	for range 3000 {
		log.Print(strings.Repeat("x", 5000))
	}
	log.Print("the last line")
	path := filepath.Join(dir, logName)
	if info, err := os.Stat(path); err != nil || info.Size() > logLimit+2*logLine {
		t.Error(info.Size(), err)
	}
	if text := lastLines(path); !strings.HasSuffix(text, "the last line\n") || len(text) > 16<<10 {
		t.Error(len(text), text[max(0, len(text)-100):])
	}
}

func TestAStartThatFailsOnceIsTriedAgain(t *testing.T) {
	defer func(start func(_, _, _ string) error, await func(), pauses []time.Duration) {
		startDesktop, awaitOldCard, startPauses = start, await, pauses
	}(startDesktop, awaitOldCard, startPauses)
	startPauses, awaitOldCard = []time.Duration{0, 0}, func() {}
	for failures, want := range map[int]string{0: on, 2: on, 3: off} {
		v := opened(t, "https://hub.example.com")
		must := func(err error) {
			if err != nil {
				t.Fatal(err)
			}
		}
		must(v.store.Write("profile-h1", `{"profile": `+profile+`}`))
		left := failures
		startDesktop = func(_, _, _ string) error {
			if left--; left >= 0 {
				return errors.New("no interface")
			}
			return nil
		}
		v.setWanted(true)
		v.wait(v.connect)
		if state, why := v.now(); state != want || (why == "failed") != (want == off) {
			t.Errorf("%d failures: %s %s", failures, state, why)
		}
	}
}

func TestTheOrderOfTheServersReachesTheVPN(t *testing.T) {
	v := opened(t, "https://hub.example.com")
	state, err := v.store.Read("state")
	if err != nil {
		t.Fatal(err)
	}
	state = strings.Replace(state, `"id"`, `"order": ["s2", "s1"], "skipped": ["s3"], "through": "auto",
		"protocolOrder": {"s1": ["awg"]}, "protocolSkipped": {"s1": ["xray"]}, "id"`, 1)
	for name, text := range map[string]string{"state": state, "profile-h1": `{"profile": ` + profile + `}`} {
		if err := v.store.Write(name, text); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := v.store.Plan()
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`"order":["s2","s1"]`, `"skipped":["s3"]`, `"through":"auto"`, `"protocolOrder":{"s1":["awg"]}`, `"protocolSkipped":{"s1":["xray"]}`} {
		if !strings.Contains(plan.Settings, part) {
			t.Error(plan.Settings, "is without", part)
		}
	}
}

func TestANewServerOfTheHubDoesNotBreakTheConnection(t *testing.T) {
	v, starts, waits := opened(t, "https://hub.example.com"), 0, true
	usual := []any{startDesktop, coreCanWait}
	startDesktop = func(string, string, string) error { starts++; return nil }
	coreCanWait = func(string, string) bool { return waits }
	t.Cleanup(func() {
		v.wait(func() {})
		startDesktop, coreCanWait = usual[0].(func(_, _, _ string) error), usual[1].(func(_, _ string) bool)
	})
	hears := func(result, revision string, want int, later bool) {
		t.Helper()
		if err := v.store.Write("profile-h1", `{"profile": `+strings.Replace(twoCities, `"r1"`, `"`+revision+`"`, 1)+`}`); err != nil {
			t.Fatal(err)
		}
		v.apply("h1", result)
		v.wait(func() {})
		if starts != want || v.isLater() != later {
			t.Error(result, revision, "starts:", starts, "waits:", v.isLater())
		}
	}
	hears(hub.Updated, "r1", 0, false) // the VPN is off
	v.start()
	hears(hub.Same, "r1", 1, false)
	hears(hub.Updated, "r2", 1, true)
	hears(hub.Same, "r2", 1, true)
	hears(hub.Updated, "r1", 1, false) // the owner has thought better of it
	hears(hub.Updated, "r3", 1, true)
	waits = false
	hears(hub.Same, "r3", 2, false)
	waits = true
	hears(hub.Updated, "r4", 2, true)
	v.restart() // the person has chosen something
	hears(hub.Same, "r4", 3, false)
	hears(hub.Revoked, "r4", 4, false)
}
