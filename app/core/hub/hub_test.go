package hub

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const profile = `{"schema": 1, "revision": "r1", "servers": [{"id": "s1", "state": "ready", "connections": []}]}`

func opened(t *testing.T, address string) Client {
	t.Helper()
	c := Client{Store: &Store{Dir: t.TempDir()}, Version: "1.2.3"}
	text := fmt.Sprintf(`{"hubs": [{"id": "h1", "url": %q, "token": "secret", "protocols": {}}], "active": "h1"}`, address)
	if err := c.Store.Write("state", text); err != nil {
		t.Fatal(err)
	}
	return c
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
	c := opened(t, server.URL)
	step := func(newCode int, newBody, want string) {
		t.Helper()
		code, body = newCode, newBody
		if got := c.Refresh("h1"); got != want {
			t.Errorf("%d %.30s: %s, want %s", newCode, newBody, got, want)
		}
	}
	step(200, profile, Updated)
	step(200, profile, Same)
	step(401, "<html>Sign in to the Wi-Fi", Offline)
	step(401, `{"code": "OTHER"}`, Offline)
	step(503, "", Offline)
	if p, err := c.Store.Plan(); err != nil || p.Revision != "r1" {
		t.Error("the last profile is lost:", p, err)
	}
	step(401, `{"code": "UNAUTHORIZED"}`, Revoked)
	if _, err := c.Store.Plan(); err != ErrNoHub {
		t.Error("the keys are still here:", err)
	}
	step(200, profile, Updated) // the owner let the computer in again
	step(200, "", Same)
	if got := c.Refresh("gone"); got != Revoked {
		t.Error(got)
	}
	if text, _ := c.Store.Read("profile-gone"); text != "" {
		t.Error("a removed hub came back")
	}
}

func TestBrokenAnswerIsNotSaved(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"revision": "r2"}`)
	}))
	defer server.Close()
	c := opened(t, server.URL)
	if got := c.Refresh("h1"); got != Offline {
		t.Error(got)
	}
}

// site is a hub at one more address. What it says can change while the test runs.
type site struct {
	*httptest.Server
	code  int
	body  string
	wait  time.Duration
	asked atomic.Int32
}

func opensSite(t *testing.T, code int, body string) *site {
	s := &site{code: code, body: body}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.asked.Add(1)
		code, body := s.code, s.body
		time.Sleep(s.wait)
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(s.Close)
	return s
}

func TestTheHubIsReachedAtItsOtherAddresses(t *testing.T) {
	defer func(before time.Duration) { headStart = before }(headStart)
	headStart = 100 * time.Millisecond
	first, second := opensSite(t, 200, ""), opensSite(t, 200, "")
	c := opened(t, first.URL)
	naming := func(revision string, listed ...*site) string {
		text := []string{}
		for _, one := range listed {
			text = append(text, strconv.Quote(one.URL))
		}
		return fmt.Sprintf(`{"revision": %q, "servers": [], "addresses": [%s]}`, revision, strings.Join(text, ","))
	}
	at := func(want *site, result, wanted string) {
		t.Helper()
		st, _ := c.Store.State()
		if got := c.Store.At(st.Hubs[0]); got != want.URL || result != wanted {
			t.Errorf("%s at %s, want %s at %s", result, got, wanted, want.URL)
		}
	}
	both := func(code int, body string) { first.code, first.body, second.code, second.body = code, body, code, body }

	both(200, naming("r1", first, second))
	at(first, c.Refresh("h1"), Updated)
	if second.asked.Load() != 0 {
		t.Error("the spare address is asked without a need")
	}
	first.code, first.body = 200, "<html>This name is for sale" // its answer makes no sense
	at(second, c.Refresh("h1"), Same)
	first.code, first.body = 401, `{"code": "UNAUTHORIZED"}` // a stranger's hub: the own one still knows this computer
	at(second, c.Refresh("h1"), Same)
	both(200, naming("r1", first, second))
	first.wait = time.Second // slower than the head start
	at(second, c.Refresh("h1"), Same)
	first.wait = 0
	at(first, c.Refresh("h1"), Same)

	both(200, naming("r2", second)) // the hub has moved and gives up the old address
	at(first, c.Refresh("h1"), Updated)
	at(second, c.Refresh("h1"), Same)
	before := first.asked.Load()
	at(second, c.Refresh("h1"), Same)
	second.code = 503
	at(second, c.Refresh("h1"), Offline)
	if first.asked.Load() != before {
		t.Error("the token goes to an address that the hub has given up")
	}
	both(401, `{"code": "UNAUTHORIZED"}`)
	if got := c.Refresh("h1"); got != Revoked {
		t.Error(got)
	}
}

func TestNamesOfFilesStayInTheStore(t *testing.T) {
	c := opened(t, "https://hub.example.com")
	for _, name := range []string{"../state", `..\state`, "a/b", "", "C:"} {
		if err := c.Store.Write(name, "x"); err == nil {
			t.Error("written:", name)
		}
	}
	if err := os.Mkdir(filepath.Join(c.Store.Dir, "profile-h1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Store.Plan(); err == nil || err == ErrNoHub {
		t.Error("a storage error looks like a computer without hubs:", err)
	}
}
