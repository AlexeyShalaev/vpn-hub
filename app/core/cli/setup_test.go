package cli_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core/cli"
	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// asked is what the package setup hears from the command.
type asked struct {
	Do     string
	Access setup.Access
	Wish   setup.Wish
	Fresh  string
}

const (
	unfit = `{"fingerprint": "SHA256:own", "ready": false, "findings": [
		{"id": "memory", "level": "stop", "title": {"ru": "Мало памяти", "en": "Too little memory"}, "text": {"ru": "Нужен 1 ГБ", "en": "1 GB is needed"}}]}`
	fits = `{"fingerprint": "SHA256:own", "ready": true, "country": {"ru": "Нидерланды", "en": "The Netherlands"}, "findings": [
		{"id": "system", "level": "ok", "title": {"ru": "Ubuntu 24.04", "en": "Ubuntu 24.04"}, "text": {"ru": "Подходит", "en": "Fits"}},
		{"id": "neighbours", "level": "ask", "agree": "neighbours: nginx", "title": {"ru": "На сервере что-то есть", "en": "The server is not empty"}, "text": {"ru": "Работает nginx.", "en": "nginx runs there."}}]}`
	expired = `{"trouble": {"id": "password_expired", "fingerprint": "SHA256:own", "title": {"ru": "Пароль истёк", "en": "The password has expired"}, "text": {"ru": "Нужен новый", "en": "A new one is needed"}}}`
)

// putHub runs the command with a server that answers by the function, and gives what was asked.
func putHub(t *testing.T, language string, want int, server func(asked) string, typed []string, env map[string]string, args ...string) (string, []asked) {
	t.Helper()
	var heard []asked
	defer cli.Servers(func(_ context.Context, text string) (string, error) {
		var one asked
		if err := json.Unmarshal([]byte(text), &one); err != nil {
			t.Error(err)
		}
		heard = append(heard, one)
		return server(one), nil
	})()
	var out strings.Builder
	io := cli.IO{Language: language, Out: &out, Err: &out, Env: func(name string) string { return env[name] }}
	if typed != nil {
		io.Reads, io.Terminal = true, true
		io.In = strings.NewReader("да\n+7 900 123-45-67\n")
		io.Secret = func() (string, error) {
			if len(typed) == 0 {
				t.Error("nobody has this password")
				return "", nil
			}
			next := typed[0]
			typed = typed[1:]
			return next, nil
		}
	}
	code := cli.Run(append([]string{"setup"}, args...), "1", io)
	t.Logf("vpnhub setup %s → %d\n%s", strings.Join(args, " "), code, out.String())
	if code != want {
		t.Errorf("%q: %d, not %d", args, code, want)
	}
	if strings.Contains(out.String(), "secret") {
		t.Error("a password is told")
	}
	return out.String(), heard
}

func dos(heard []asked) (out []string) {
	for _, one := range heard {
		out = append(out, one.Do)
	}
	return slices.Compact(out)
}

func TestPutAHubOnAServer(t *testing.T) {
	routes := http.NewServeMux()
	say := func(pattern, text string) {
		routes.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) })
	}
	say("GET /api/v1/client/info", `{"app": "vpn-hub", "login": ["code", "browser"]}`)
	say("GET /api/v1/client/profile", `{"revision": "1", "servers": []}`)
	login := map[string]string{}
	routes.HandleFunc("POST /api/v1/client/login", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&login)
		_, _ = io.WriteString(w, `{"token": "secret-token"}`)
	})
	hub := httptest.NewServer(routes)
	defer hub.Close()
	ownService(t)

	states := []string{
		`{"running": true, "steps": [{"id": "docker", "state": "run", "title": {"ru": "Docker", "en": "Docker"}}]}`,
		`{"trouble": {"id": "no_answer", "title": {"ru": "Молчит", "en": "Silent"}, "text": {"ru": "Сервер не отвечает", "en": "The server does not answer"}}}`,
		`{"running": true, "steps": [{"id": "docker", "state": "ok", "title": {"ru": "Docker стоит", "en": "Docker is there"}}, {"id": "hub", "state": "run", "title": {"ru": "Хаб", "en": "The hub"}}]}`,
		`{"done": true, "url": "` + hub.URL + `", "key": "the-recovery-key", "steps": [{"id": "docker", "state": "ok", "title": {"ru": "Docker стоит", "en": "Docker is there"}}, {"id": "hub", "state": "ok", "title": {"ru": "Хаб работает", "en": "The hub works"}}]}`,
	}
	server := func(ask asked) string {
		switch {
		case ask.Do == "look" && ask.Access.Password == "secret-old":
			return expired
		case ask.Do == "look":
			return fits
		case ask.Do == "renew":
			return `{}`
		case ask.Do == "start":
			return `{"started": true, "ready": true}`
		}
		next := states[0]
		states = states[1:]
		return next
	}
	out, heard := putHub(t, "ru", 0, server, []string{"secret-old", "secret-new", "secret-panel"}, nil,
		"ubuntu@203.0.113.7:2222", "--name", "Дом")
	if got := strings.Join(dos(heard), " "); got != "look renew look start state" {
		t.Error("the order: ", got)
	}
	for i, one := range heard[1:] { // the server that was checked, and nobody in its place
		password := "secret-new"
		if i == 0 {
			password = "secret-old"
		}
		if a := one.Access; a.Host != "203.0.113.7" || a.Port != 2222 || a.User != "ubuntu" || a.Password != password || a.Fingerprint != "SHA256:own" {
			t.Errorf("%s: %+v", one.Do, a)
		}
	}
	if w := heard[3].Wish; w.Phone != "+7 900 123-45-67" || w.Password != "secret-panel" || w.Name != "Дом" || w.Language != "ru" || !slices.Equal(w.Agreed, []string{"neighbours: nginx"}) {
		t.Errorf("the wish: %+v", w)
	}
	if login["phone"] != "+7 900 123-45-67" || login["password"] != "secret-panel" {
		t.Error("this computer signs in as ", login)
	}
	for _, part := range []string{"На сервере что-то есть. Работает nginx.", "✓ Docker стоит\n", "✓ Хаб работает\n", "Панель: " + hub.URL, "the-recovery-key"} {
		if strings.Count(out, part) != 1 && part != "На сервере что-то есть. Работает nginx." || !strings.Contains(out, part) {
			t.Errorf("not once: %s", part)
		}
	}
}

func TestAServerThatIsOnlyChecked(t *testing.T) {
	env := map[string]string{"VPNHUB_SERVER_PASSWORD": "secret-old"}
	always := func(text string) func(asked) string { return func(asked) string { return text } }

	out, heard := putHub(t, "en", 0, always(fits), nil, env, "203.0.113.7", "--check", "--json")
	var look setup.Look
	if err := json.Unmarshal([]byte(out), &look); err != nil || !look.Ready || look.Country == nil || look.Country.Ru != "Нидерланды" || len(look.Findings) != 2 {
		t.Error(err, look)
	}
	if len(heard) != 1 || heard[0].Access.Password != "secret-old" {
		t.Error(heard)
	}
	// Whatever the person says, a hub does not go there.
	for name, text := range map[string]string{"server_unfit": unfit, "hub_is_there": `{"ready": true, "hub": "https://hub.example.com"}`, "password_expired": expired} {
		out, heard = putHub(t, "en", 1, always(text), nil, env, "203.0.113.7", "--phone", "+79001234567", "--yes", "--json")
		if !strings.Contains(out, name) || len(heard) != 1 {
			t.Error(name, dos(heard))
		}
	}
	// Nobody agrees for the person, and nobody waits for a password in a script.
	for _, args := range [][]string{{"203.0.113.7", "--phone", "+79001234567"}, {"203.0.113.7", "--yes"}, {"203.0.113.7", "--phone", "+79001234567", "--yes"}} {
		if _, heard = putHub(t, "en", 2, always(fits), nil, env, args...); len(heard) != 1 {
			t.Error(args, dos(heard))
		}
	}
	for _, args := range [][]string{{}, {"203.0.113.7:ssh"}, {"203.0.113.7", "203.0.113.8"}, {"203.0.113.7", "--key", filepath.Join(t.TempDir(), "none")}} {
		if _, heard = putHub(t, "en", 2, always(fits), nil, env, args...); heard != nil {
			t.Error(args, dos(heard))
		}
	}
	if _, heard = putHub(t, "en", 2, always(fits), nil, nil, "203.0.113.7"); heard != nil {
		t.Error("without a password: ", dos(heard))
	}
}

func TestTheKeyOfAServer(t *testing.T) {
	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte("the key"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := func(ask asked) string {
		if ask.Access.Key != "the key" || ask.Access.Password != "" {
			t.Errorf("%+v", ask.Access)
		}
		if ask.Access.Passphrase != "secret-word" {
			return `{"trouble": {"id": "key_locked", "title": {"ru": "Ключ с паролем", "en": "The key has a password"}, "text": {"ru": "Введите его", "en": "Type it"}}}`
		}
		return fits
	}
	if _, heard := putHub(t, "en", 0, server, []string{"secret-word"}, nil, "203.0.113.7", "--key", file, "--check"); len(heard) != 2 {
		t.Error(dos(heard))
	}
	if _, heard := putHub(t, "en", 0, server, nil, map[string]string{"VPNHUB_SERVER_PASSWORD": "secret-word"}, "203.0.113.7", "--key", file, "--check"); len(heard) != 1 {
		t.Error(dos(heard))
	}
}

func TestAnInstallationThatStops(t *testing.T) {
	env := map[string]string{"VPNHUB_SERVER_PASSWORD": "secret-old", "VPNHUB_PANEL_PASSWORD": "secret-panel"}
	server := func(ask asked) string {
		switch ask.Do {
		case "look":
			return fits
		case "start":
			return `{"started": true, "ready": true}`
		}
		return `{"steps": [{"id": "certificate", "state": "fail", "title": {"ru": "Сертификат", "en": "The certificate"}}],
			"trouble": {"id": "port80", "title": {"ru": "Порт 80 закрыт", "en": "Port 80 is closed"}, "text": {"ru": "Откройте его", "en": "Open it"},
			"steps": [{"ru": "Зайдите к хостеру", "en": "Go to the hosting company"}], "said": "timeout"}}`
	}
	out, _ := putHub(t, "en", 1, server, nil, env, "203.0.113.7", "--phone", "+79001234567", "--yes")
	for _, part := range []string{"Port 80 is closed. Open it", "1. Go to the hosting company", "timeout"} {
		if !strings.Contains(out, part) {
			t.Errorf("no %q", part)
		}
	}
}

// The command was stopped, and the server has gone on without it.
func TestAnInstallationThatHasEndedMeanwhile(t *testing.T) {
	env := map[string]string{"VPNHUB_SERVER_PASSWORD": "secret-old"}
	server := func(ask asked) string {
		if ask.Do == "look" {
			return strings.Replace(fits, "{", `{"begun": true, `, 1)
		}
		return `{"done": true, "url": "https://203.0.113.7:8443", "key": "the-recovery-key", "steps": []}`
	}
	out, heard := putHub(t, "en", 0, server, nil, env, "203.0.113.7")
	if got := strings.Join(dos(heard), " "); got != "look state" {
		t.Error("the order: ", got)
	}
	for _, part := range []string{"the-recovery-key", "vpnhub connect https://203.0.113.7:8443"} {
		if !strings.Contains(out, part) {
			t.Errorf("no %q", part)
		}
	}
}

func TestWhereToRentAServer(t *testing.T) {
	run := func(want int, args ...string) string {
		t.Helper()
		var out strings.Builder
		none := func(string) string { return "" }
		if code := cli.Run(append([]string{"hosters"}, args...), "1", cli.IO{Language: "ru", Out: &out, Err: &out, Env: none}); code != want {
			t.Errorf("%q: %d\n%.300s", args, code, out.String())
		}
		return out.String()
	}
	if out := run(0); !strings.Contains(out, "Нидерланды") {
		t.Errorf("%.300s", out)
	}
	byCode, byName := run(0, "nl", "--pay", "sbp"), run(0, "Нидерланды", "--pay", "sbp")
	if byCode != byName || !strings.Contains(byCode, "СБП") || !strings.Contains(byCode, "https://") {
		t.Errorf("%.300s", byCode)
	}
	var got struct{ Hosters []setup.Hoster }
	if err := json.Unmarshal([]byte(run(0, "nl", "--json")), &got); err != nil || len(got.Hosters) < 100 {
		t.Error(err, len(got.Hosters))
	}
	run(2, "atlantis")
	run(2, "nl", "--pay", "gold")
}
