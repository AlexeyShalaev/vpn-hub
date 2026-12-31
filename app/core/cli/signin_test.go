package cli_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core/cli"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// ownService is the service of a computer that nobody uses.
func ownService(t *testing.T) *desktop.VPN {
	t.Helper()
	client.Path = `\\.\pipe\vpnhub-cli-test` // other tests may be running
	if runtime.GOOS != "windows" {
		dir, err := os.MkdirTemp("", "") // the name of a socket has to be short
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		client.Path = filepath.Join(dir, "s")
	}
	listener, err := desktop.Listen()
	if runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(1307)) { // ERROR_INVALID_OWNER
		t.Skip("only an administrator can open a pipe for the system")
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	service, err := desktop.Open(t.TempDir(), "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = service.Serve(listener) }()
	return service
}

// The person signs in on the page of the hub, the window gets the link and hands it over to the service.
func TestSigningInWithTheBrowser(t *testing.T) {
	service := ownService(t)
	routes := http.NewServeMux()
	say := func(pattern, text string) {
		routes.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) })
	}
	say("GET /api/v1/client/info", `{"app": "vpn-hub", "login": ["code", "browser"]}`)
	say("GET /api/v1/client/profile", `{"revision": "1", "servers": []}`)
	challenge := ""
	routes.HandleFunc("POST /api/v1/client/pair", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Code, Verifier string }
		_ = json.NewDecoder(r.Body).Decode(&ask)
		sum := sha256.Sum256([]byte(ask.Verifier))
		if ask.Code != "from-the-page" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"token": "secret-token"}`)
	})
	hub := httptest.NewServer(routes)
	defer hub.Close()

	for back, want := range map[string]int{hub.URL: 0, "https://another.example": 1} {
		undo := cli.OpenPages(func(page string) error {
			u, _ := url.Parse(page)
			shown, _ := url.ParseQuery(u.Fragment)
			challenge = shown.Get("challenge")
			link := url.Values{"url": {back}, "code": {"from-the-page"}}.Encode()
			args, _ := json.Marshal("vpnhub://signin?" + link)
			if taken, err := service.Handle("signIn", args); taken != true || err != nil {
				t.Error("nobody waits for the browser:", taken, err)
			}
			return nil
		})
		var out strings.Builder
		code := cli.Run([]string{"connect", hub.URL}, "1", cli.IO{
			Out: &out, Err: &out, Reads: true, Terminal: true, Env: func(name string) string { return map[string]string{"DISPLAY": ":0"}[name] },
		})
		undo()
		t.Log(out.String())
		if code != want || strings.Contains(out.String(), "secret-token") {
			t.Errorf("%s: %d", back, code)
		}
	}
}
