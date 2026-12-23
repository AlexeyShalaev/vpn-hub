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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

const profile = `{"schema": 1, "revision": "r1", "device": {"name": "PC"}, "servers": [{"id": "s1", "name": "A", "state": "ready",
 "connections": [{"proto": "outline", "state": "ready", "core": {"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x"}}]}]}`

func opened(t *testing.T, address string) *VPN {
	t.Helper()
	v, err := Open(t.TempDir(), "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf(`{"hubs": [{"id": "h1", "url": %q, "token": "secret", "protocols": {}}], "active": "h1"}`, address)
	if err := v.store.write("state", text); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestOnlyTheHubTakesTheKeysAway(t *testing.T) {
	code, body := 200, profile
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" || r.Header.Get("X-App-Version") != "1.2.3" {
			t.Error(r.Header)
		}
		if code == 200 && r.Header.Get("If-None-Match") == `"e1"` {
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", `"e1"`)
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	v := opened(t, server.URL)
	step := func(newCode int, newBody, want string) {
		t.Helper()
		code, body = newCode, newBody
		if got := v.refresh("h1"); got != want {
			t.Errorf("%d %.30s: %s, want %s", newCode, newBody, got, want)
		}
	}
	step(200, profile, updated)
	step(200, profile, same)
	step(401, "<html>Sign in to the Wi-Fi", offline)
	step(401, `{"code": "OTHER"}`, offline)
	step(503, "", offline)
	if p, err := v.store.plan(); err != nil || p.revision != "r1" {
		t.Error("the last profile is lost:", p, err)
	}
	step(401, `{"code": "UNAUTHORIZED"}`, revoked)
	if _, err := v.store.plan(); err != errNoHub {
		t.Error("the keys are still here:", err)
	}
	step(200, profile, updated) // the owner let the computer in again
	step(200, "", same)
	if got := v.refresh("gone"); got != revoked {
		t.Error(got)
	}
	if text, _ := v.store.read("profile-gone"); text != "" {
		t.Error("a removed hub came back")
	}
}

func TestBrokenAnswerIsNotSaved(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"revision": "r2"}`)
	}))
	defer server.Close()
	v := opened(t, server.URL)
	if got := v.refresh("h1"); got != offline {
		t.Error(got)
	}
}

func TestAddressesForTheToken(t *testing.T) {
	for address, want := range map[string]bool{
		"https://hub.example.com": true, "http://127.0.0.1:8000": true,
		"http://hub.example.com": false, "file:///etc/passwd": false, "http://127.0.0.1.example.com": false, "": false,
	} {
		if allowedAddress(address) != want {
			t.Error(address)
		}
	}
}

func TestNamesOfFilesStayInTheStore(t *testing.T) {
	v := opened(t, "https://hub.example.com")
	for _, name := range []string{"../state", `..\state`, "a/b", "", "C:"} {
		if err := v.store.write(name, "x"); err == nil {
			t.Error("written:", name)
		}
	}
	if err := os.WriteFile(filepath.Join(v.store.dir, "profile-h1"), nil, 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := v.store.plan(); err == nil || err == errNoHub {
		t.Error("a storage error looks like a computer without hubs:", err)
	}
}

// the window → the helper → the service and back
func TestWindowTalksToTheService(t *testing.T) {
	if runtime.GOOS != "windows" {
		socketPath = filepath.Join(t.TempDir(), "s")
	}
	listener, err := Listen()
	if err != nil {
		t.Fatal(err)
	}
	v := opened(t, "https://hub.example.com")
	go func() { _ = v.Serve(listener) }()
	in, write := io.Pipe()
	read, out := io.Pipe()
	go Bridge(in, out)
	answers := bufio.NewScanner(read)
	id := 0
	ask := func(method string, args any) response {
		t.Helper()
		id++
		text, _ := json.Marshal(map[string]any{"id": id, "method": method, "args": args})
		_, _ = write.Write(append(text, '\n'))
		if !answers.Scan() {
			t.Fatal("no answer")
		}
		var got response
		if err := json.Unmarshal(answers.Bytes(), &got); err != nil || got.ID != id {
			t.Fatal(answers.Text(), err)
		}
		return got
	}
	if got := ask("device", nil); got.Result.(map[string]any)["version"] != "1.2.3" {
		t.Error(got)
	}
	if got := ask("site", "https://Shop.ru/x"); got.Result != "shop.ru" {
		t.Error(got)
	}
	if got := ask("read", "profile-none"); got.Result != nil || got.Error != "" {
		t.Error(got)
	}
	if got := ask("nonsense", nil); got.Error == "" {
		t.Error(got)
	}
	ask("start", nil) // no profile yet
	v.wait(func() {})
	var status struct{ State, Error string }
	if err := json.Unmarshal([]byte(ask("status", nil).Result.(string)), &status); err != nil || status.State != off || status.Error != "no_hub" {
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
	ask := func(url string, follow bool) (any, error) {
		text, _ := json.Marshal(webRequest{Method: "POST", URL: url, Headers: map[string]string{"X-A": "1"}, Body: "тело", Follow: follow})
		return web(text)
	}
	if got, err := ask(open.URL, false); err != nil || fmt.Sprint(got) != "map[body:POST1тело code:418]" {
		t.Error(got, err)
	}
	if got, err := ask(open.URL+"/moved", false); err != nil || got.(map[string]any)["code"] != 302 {
		t.Error("followed a redirect:", got, err)
	}
	if got, err := ask(open.URL+"/moved", true); err != nil || got.(map[string]any)["code"] != 418 {
		t.Error(got, err)
	}
	if _, err := ask(secret.URL, false); err == nil || err.Error() != "certificate" {
		t.Error("trusted an unknown certificate:", err)
	}
	if _, err := ask("http://127.0.0.1:1", false); err == nil || err.Error() != "offline" {
		t.Error(err)
	}
}

func TestAServiceThatCrashesWithTheVPNStaysOff(t *testing.T) {
	dir := t.TempDir()
	for start := 1; start <= 5; start++ {
		v, err := Open(dir, "1") // every start is a new process that never comes to Close
		if err != nil {
			t.Fatal(err)
		}
		if err := v.store.write("on", "1"); err != nil {
			t.Fatal(err)
		}
		want := "no_hub" // it was tried
		if start > 3 {
			want = "failed"
		}
		v.Resume()
		if state, why := v.now(); state != off || why != want {
			t.Errorf("start %d: %s %s", start, state, why)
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
	defer func(start func(_, _, _ string) error, pauses []time.Duration) {
		startDesktop, startPauses = start, pauses
	}(startDesktop, startPauses)
	startPauses = []time.Duration{0, 0}
	for failures, want := range map[int]string{0: on, 2: on, 3: off} {
		v := opened(t, "https://hub.example.com")
		must := func(err error) {
			if err != nil {
				t.Fatal(err)
			}
		}
		must(v.store.write("profile-h1", `{"profile": `+profile+`}`))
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
	state, err := v.store.read("state")
	if err != nil {
		t.Fatal(err)
	}
	state = strings.Replace(state, `"id"`, `"order": ["s2", "s1"], "skipped": ["s3"], "id"`, 1)
	for name, text := range map[string]string{"state": state, "profile-h1": `{"profile": ` + profile + `}`} {
		if err := v.store.write(name, text); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := v.store.plan()
	if err != nil || !strings.Contains(plan.settings, `"order":["s2","s1"]`) || !strings.Contains(plan.settings, `"skipped":["s3"]`) {
		t.Error(plan.settings, err)
	}
}
