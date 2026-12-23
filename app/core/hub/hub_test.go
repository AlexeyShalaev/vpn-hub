package hub

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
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

func TestAddressesForTheToken(t *testing.T) {
	for address, want := range map[string]bool{
		"https://hub.example.com": true, "http://127.0.0.1:8000": true,
		"http://hub.example.com": false, "file:///etc/passwd": false, "http://127.0.0.1.example.com": false, "": false,
	} {
		if AllowedAddress(address) != want {
			t.Error(address)
		}
	}
}

func TestNamesOfFilesStayInTheStore(t *testing.T) {
	c := opened(t, "https://hub.example.com")
	for _, name := range []string{"../state", `..\state`, "a/b", "", "C:"} {
		if err := c.Store.Write(name, "x"); err == nil {
			t.Error("written:", name)
		}
	}
	if err := os.WriteFile(filepath.Join(c.Store.Dir, "profile-h1"), nil, 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Store.Plan(); err == nil || err == ErrNoHub {
		t.Error("a storage error looks like a computer without hubs:", err)
	}
}
