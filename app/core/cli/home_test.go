package cli_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core/athome"
	"github.com/AlexeyShalaev/vpn-hub/app/core/cli"
)

// homeAsked is what the package athome hears from the command.
type homeAsked struct {
	asked
	To, Method, Path, Language string
	Body                       json.RawMessage

	Hub                            struct{ ID, URL, Token string }
	Password, Key, Copy, Name, URL string
	Sent                           string
	Sure                           bool
}

// atHome runs commands with a hub that answers by the function, and gives what was asked.
func atHome(t *testing.T, want int, hub func(homeAsked) string, env map[string]string, args ...string) (string, string) {
	t.Helper()
	return runs(t, want, hub, env, append([]string{"home"}, args...)...)
}

func runs(t *testing.T, want int, hub func(homeAsked) string, env map[string]string, args ...string) (string, string) {
	t.Helper()
	heard := []string{}
	do := func(_ context.Context, text string) (string, error) {
		var one homeAsked
		if err := json.Unmarshal([]byte(text), &one); err != nil {
			t.Error(err)
		}
		if len(heard) == 0 || heard[len(heard)-1] != one.Do {
			heard = append(heard, one.Do)
		}
		return hub(one), nil
	}
	defer cli.Homes(do, func(context.Context, func() []athome.Remote) error { heard = append(heard, "kept"); return nil })()
	defer cli.Servers(func(ctx context.Context, text string) (string, error) { return do(ctx, text) })()
	var out strings.Builder
	code := cli.Run(args, "1", cli.IO{
		Language: "en", Out: &out, Err: &out, Terminal: true, Env: func(name string) string { return env[name] },
	})
	t.Logf("vpnhub %s → %d\n%s", strings.Join(args, " "), code, out.String())
	if code != want {
		t.Errorf("%q: %d, not %d", args, code, want)
	}
	return out.String(), strings.Join(heard, " ")
}

const words = `"title": {"ru": "Беда", "en": "Trouble"}, "text": {"ru": "Что делать", "en": "What to do"}`

func TestTheHubOfThisComputer(t *testing.T) {
	routes := http.NewServeMux()
	say := func(pattern, text string) {
		routes.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) })
	}
	say("GET /api/v1/client/info", `{"app": "vpn-hub", "login": ["code", "browser"]}`)
	say("GET /api/v1/client/profile", `{"revision": "1", "servers": []}`)
	paired := map[string]string{}
	routes.HandleFunc("POST /api/v1/client/pair", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&paired)
		_, _ = io.WriteString(w, `{"token": "secret-token"}`)
	})
	server := httptest.NewServer(routes)
	defer server.Close()
	ownService(t)

	on, steps := false, []string{`"stage": "loading", "step": "file"`, `"stage": "starting", "step": "base"`}
	hub := func(ask homeAsked) string {
		switch ask.Do {
		case "start":
			on = true
		case "stop":
			on = false
		case "state":
			if !on {
				return `{"stage": "off", "kept": false}`
			}
			if len(steps) > 0 {
				step := steps[0]
				steps = steps[1:]
				return `{` + step + `, "kept": true}`
			}
			return `{"stage": "ready", "kept": true, "version": "1.2.3", "url": "` + server.URL + `"}`
		case "ask":
			if ask.Method == "POST" && ask.Path == "/client/pairings" && strings.Contains(string(ask.Body), `"name"`) {
				return `{"code": 200, "body": {"code": "ABCD2345"}}`
			}
			return `{"code": 403, "body": {"message": "No, ` + ask.Method + " " + ask.Path + `"}}`
		}
		return `{}`
	}
	out, heard := atHome(t, 0, hub, nil, "start")
	if heard != "state start state ask state" || paired["code"] != "ABCD2345" {
		t.Error(heard, paired)
	}
	for _, part := range []string{"Downloading the hub…", "Starting…", "Connecting this computer…", "The hub runs: " + server.URL + ", version 1.2.3"} {
		if !strings.Contains(out, part) {
			t.Errorf("no %q", part)
		}
	}
	if _, heard = atHome(t, 0, hub, nil, "start"); heard != "state start state" {
		t.Error("this computer is connected already: ", heard)
	}
	if out, _ = atHome(t, 1, hub, nil, "api", "delete", "/servers/1"); !strings.Contains(out, "No, DELETE /servers/1") {
		t.Error(out)
	}
	if out, _ = atHome(t, 0, hub, nil, "stop"); !strings.Contains(out, "The hub is off") {
		t.Error(out)
	}
}

func TestAHubThatNobodyKeeps(t *testing.T) {
	off := func(homeAsked) string { return `{"stage": "off", "kept": false}` }
	if out, _ := atHome(t, 1, off, nil, "start"); !strings.Contains(out, "vpnhub home run") {
		t.Error(out)
	}
	if _, heard := atHome(t, 0, off, nil, "run"); heard != "start kept" {
		t.Error(heard)
	}
	bad := func(homeAsked) string {
		return `{"stage": "trouble", "kept": true, "trouble": {"id": "load", ` + words + `}}`
	}
	if out, _ := atHome(t, 1, bad, nil, "start"); !strings.Contains(out, "Trouble. What to do") {
		t.Error(out)
	}
}

func TestAServerForTheHubOfThisComputer(t *testing.T) {
	env := map[string]string{"VPNHUB_SERVER_PASSWORD": "secret-old"}
	states := []string{
		`{"running": true, "steps": [{"id": "server", "state": "run", "title": {"ru": "Сервер", "en": "The server"}}]}`,
		`{"done": true, "steps": [{"id": "server", "state": "ok", "title": {"ru": "Сервер", "en": "The server"}}, {"id": "xray", "state": "ok", "title": {"ru": "VPN: Xray", "en": "VPN: Xray"}}]}`,
	}
	hub := func(ask homeAsked) string {
		switch ask.Do {
		case "look":
			return fits
		case "add":
			if ask.Access.Password != "secret-old" || ask.Access.Fingerprint != "SHA256:own" || ask.Wish.Name != "Home" || len(ask.Wish.Agreed) != 1 {
				t.Errorf("%+v", ask)
			}
			return `{}`
		}
		next := states[0]
		if len(states) > 1 {
			states = states[1:]
		}
		return next
	}
	out, heard := atHome(t, 0, hub, env, "add", "203.0.113.7", "--name", "Home", "--yes")
	if heard != "look add added" || !strings.Contains(out, "✓ VPN: Xray") || !strings.Contains(out, "The VPN on the server is ready.") {
		t.Error(heard)
	}
	states = []string{`{"trouble": {"id": "no_answer", ` + words + `}}`}
	if out, _ = atHome(t, 1, hub, env, "add", "203.0.113.7", "--name", "Home", "--yes"); !strings.Contains(out, "Trouble. What to do") {
		t.Error(out)
	}
	if _, heard = atHome(t, 0, hub, env, "add", "203.0.113.7", "--check"); heard != "look" {
		t.Error(heard)
	}
}

func TestWhatTheHubOfThisComputerIsAsked(t *testing.T) {
	hub := func(ask homeAsked) string {
		switch {
		case ask.Do == "ask" && ask.Path == "/servers" && ask.Language == "en" && ask.Method == "GET" && ask.Body == nil:
			return `{"code": 200, "body": [{"id": "s1"}]}`
		case ask.Do == "open" && ask.To == "/devices":
			return `{"url": "http://127.0.0.1:20000/x"}`
		case ask.Do == "key":
			return `{"key": "the-key"}`
		case ask.Do == "state":
			return `{"stage": "none"}`
		}
		return `{}`
	}
	for want, args := range map[string][]string{
		`[{"id":"s1"}]`:                      {"api", "get", "/servers"},
		`{"url":"http://127.0.0.1:20000/x"}`: {"open", "/devices", "--json"},
		"the-key":                            {"key"},
		"vpnhub home start":                  {},
		`"stage":"none"`:                     {"--json"},
		"There is no hub":                    {"remove", "--yes"},
	} {
		if out, _ := atHome(t, 0, hub, nil, args...); !strings.Contains(out, want) {
			t.Errorf("%q: no %s", args, want)
		}
	}
	for _, args := range [][]string{{"dance"}, {"add"}, {"api", "GET"}, {"api", "GET", "servers"}, {"api", "POST", "/groups", "{"}, {"start", "now"}, {"remove"}} {
		if _, heard := atHome(t, 2, hub, nil, args...); heard != "" {
			t.Errorf("%q: %s", args, heard)
		}
	}
}
