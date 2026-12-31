package athome

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// A real packed hub: HUB_PACK=dist/vpn-hub-computer-linux-amd64.tar.zst go test -run Real ./athome
// With the tag trial and SERVER, LOGIN and PASSWORD a new server gets a VPN from it, see .github/workflows/computer.yml.
func TestARealHub(t *testing.T) {
	offersReal(t)
	h := newHome(t)
	since := time.Now()
	h.asks(t, map[string]any{"do": "start"})
	h.untilReady(t)
	t.Logf("the first start took %s", time.Since(since).Round(time.Second/10))

	me := h.asks(t, map[string]any{"do": "ask", "path": "/auth/me", "language": "ru"})["body"].(map[string]any)
	if me["name"] != "Владелец" || me["isAdmin"] != true || me["onComputer"] != true {
		t.Fatalf("who is this: %v", me)
	}
	link := h.asks(t, map[string]any{"do": "open", "to": "/devices"})["url"].(string)
	for _, want := range []string{"/devices", "/"} { // the second time it is only the panel, and nobody is let in
		answer, err := local.Get(link)
		if err != nil {
			t.Fatal(err)
		}
		_ = answer.Body.Close()
		if answer.StatusCode != http.StatusSeeOther || answer.Header.Get("Location") != want || (len(answer.Cookies()) > 0) != (want == "/devices") {
			t.Fatalf("%d %s %v", answer.StatusCode, answer.Header.Get("Location"), answer.Cookies())
		}
	}

	// a server that nobody gets to: the program next to the hub has to say so
	var heard []string
	place, cookie, err := h.enter(t.Context(), false, "ru")
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile("../setup/server/finish.py")
	if err != nil {
		t.Fatal(err)
	}
	plan := `{"lang": "ru", "ip": "127.0.0.1", "port": 1, "name": "Тест", "location": "Нигде", "protos": ["xray"], "group": "Семья"}` + "\nkey"
	err = h.script(t.Context(), strings.ReplaceAll(string(program), "\r\n", "\n"),
		[]string{"HUB=" + strings.TrimPrefix(place, "http://"), "HUB_COOKIE=" + cookie, "SSH_USER=root"},
		strings.NewReader(plan), func(line string) { heard = append(heard, line) })
	if err == nil || len(heard) == 0 || heard[0] != "vpn run" || !strings.HasPrefix(heard[len(heard)-1], "vpn fail") {
		t.Fatalf("%q, %v", heard, err)
	}

	if at := os.Getenv("SERVER"); at != "" {
		addsAServer(t, h, at)
	}

	since = time.Now()
	h.asks(t, map[string]any{"do": "stop"})
	for h.State().Kept {
		time.Sleep(50 * time.Millisecond)
	}
	t.Logf("it stopped in %s", time.Since(since).Round(time.Second/10))
	h.asks(t, map[string]any{"do": "remove"})
	if _, err := os.Stat(h.Dir); err == nil {
		t.Fatal("something is left")
	}
}

// offersReal puts the packed hub where the app looks for one.
func offersReal(t *testing.T) {
	t.Helper()
	place := os.Getenv("HUB_PACK")
	if place == "" {
		t.Skip("HUB_PACK is not here")
	}
	file, err := os.ReadFile(place)
	if err != nil {
		t.Fatal(err)
	}
	there := filepath.Join(t.TempDir(), "all")
	since := time.Now()
	if err := unpack(t.Context(), place, there, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	t.Logf("unpacked in %s", time.Since(since).Round(time.Second/10))
	version, err := os.ReadFile(filepath.Join(there, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	shop := newShop(t)
	sum := sha256.Sum256(file)
	build := release.Build{Version: strings.TrimSpace(string(version)), Size: int64(len(file)), SHA256: hex.EncodeToString(sum[:])}
	build.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(shop.key, build.Signed(system)))
	list, _ := json.Marshal(map[string]any{"builds": map[string]release.Build{system: build}})
	shop.files["/app.json"], shop.files["/vpn-hub-"+system+".tar.zst"] = list, file
}

func (h *Home) untilReady(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("hub.log:\n%s\nbase.log:\n%s", h.tail("home/hub.log"), h.tail("home/base.log"))
		}
	})
	for over := time.Now().Add(5 * time.Minute); h.State().Stage != "ready"; time.Sleep(100 * time.Millisecond) {
		if s := h.State(); s.Trouble != nil || time.Now().After(over) {
			t.Fatalf("it does not start: %+v, %v", s, s.Trouble)
		}
	}
}

// addsAServer goes the whole way of the person: the check, the VPN on the server and a key for somebody.
func addsAServer(t *testing.T, h *Home, at string) {
	access := map[string]any{"host": at, "user": os.Getenv("LOGIN"), "password": os.Getenv("PASSWORD")}
	text, _ := json.Marshal(map[string]any{"do": "look", "home": true, "access": access})
	said, err := setup.Do(t.Context(), string(text))
	if err != nil {
		t.Fatal(err)
	}
	var looked struct {
		setup.Look
		Trouble *setup.Trouble
	}
	if err := json.Unmarshal([]byte(said), &looked); err != nil || looked.Trouble != nil || !looked.Ready {
		t.Fatalf("%s, %v", said, err)
	}
	access["fingerprint"] = looked.Fingerprint
	h.asks(t, map[string]any{"do": "add", "access": access, "wish": map[string]any{"language": "ru"}})
	since := time.Now()
	for {
		state := h.added()
		if state.Trouble != nil || time.Since(since) > 15*time.Minute {
			t.Fatalf("%v\n%s", state.Trouble, state.Log)
		}
		if state.Done {
			t.Logf("the server was ready in %s: %+v", time.Since(since).Round(time.Second), state.Steps)
			break
		}
		time.Sleep(time.Second)
	}

	type server struct{ ID, IP, Status string }
	var servers []server
	h.says(t, "GET", "/servers", nil, &servers)
	added := slices.IndexFunc(servers, func(s server) bool { return s.IP == at }) // there is one of the first part of the trial too
	if added < 0 || servers[added].Status != "online" {
		t.Fatalf("%+v", servers)
	}
	var phone struct{ ID string }
	h.says(t, "POST", "/me/devices", map[string]string{"name": "Мамин телефон", "platform": "android"}, &phone)
	for way, begin := range map[string]string{"Xray": "vless://", "AmneziaWG": "[Interface]"} {
		var key struct{ Text string }
		h.says(t, "POST", "/configs", map[string]any{"serverId": servers[added].ID, "vpn": "amnezia", "deviceId": phone.ID, "proto": way, "bundle": false}, &key)
		if !strings.HasPrefix(key.Text, begin) || !strings.Contains(key.Text, at) {
			t.Errorf("%s: the key begins with %.12q", way, key.Text)
		}
	}
	h.says(t, "DELETE", "/me/devices/"+phone.ID, nil, &struct{}{})
}

// says asks the hub in the name of its owner.
func (h *Home) says(t *testing.T, method, path string, body any, into any) {
	t.Helper()
	words, _ := json.Marshal(body)
	answer, err := h.ask(t.Context(), method, path, words, "ru")
	if err != nil || answer.Code >= 400 {
		t.Fatalf("%s %s: %d %s, %v", method, path, answer.Code, answer.Body, err)
	}
	if err := json.Unmarshal(answer.Body, into); err != nil {
		t.Fatal(err)
	}
}

// Two real hubs: one stands for the server, and it moves here and back.
func TestARealMove(t *testing.T) {
	offersReal(t)
	there, here := newHome(t), newHome(t)
	there.asks(t, map[string]any{"do": "start"})
	there.untilReady(t)
	key := there.asks(t, map[string]any{"do": "key"})["key"].(string)

	// on a server the owner has a password, and here one comes with a copy
	copied, err := there.pack(t.Context(), "ru")
	if err != nil {
		t.Fatal(err)
	}
	form, kind := parts(copied, map[string]string{"key": key, "phone": "+79001112233", "password": "Panel12345"})
	if answer, err := there.send(t.Context(), http.MethodPost, "/admin/system/backups/import", form, kind, "ru"); err != nil || answer.Code >= 300 {
		t.Fatalf("%d %s, %v", answer.Code, answer.Body, err)
	}
	var made struct{ Code, Token string }
	there.says(t, "POST", "/client/pairings", map[string]string{"name": "Ноутбук"}, &made)
	words, _ := json.Marshal(map[string]string{"code": made.Code, "name": "Ноутбук", "platform": strings.Replace(runtime.GOOS, "darwin", "macos", 1)})
	server := Remote{ID: "h1", Name: "Дом", URL: there.State().URL}
	said, err := server.call(t.Context(), http.MethodPost, "/client/pair", words, "", "ru")
	if err != nil || json.Unmarshal(said, &made) != nil || made.Token == "" {
		t.Fatalf("%s, %v", said, err)
	}
	server.Token = made.Token

	if bad := here.asks(t, map[string]any{"do": "allow", "hub": server, "password": "wrong", "language": "ru"})["trouble"]; bad == nil {
		t.Fatal("any password will do")
	}
	here.asks(t, map[string]any{"do": "allow", "hub": server, "password": "Panel12345", "language": "ru"})
	files := here.files("*")
	if len(files) != 1 {
		t.Fatalf("%+v", files)
	}
	if said := here.asks(t, map[string]any{"do": "opens", "copy": files[0].Path, "key": key}); said["version"] != there.State().Version {
		t.Fatalf("%v", said)
	}

	moves := func(what string, ask map[string]any) {
		t.Helper()
		since := time.Now()
		if bad := here.asks(t, ask)["trouble"]; bad != nil {
			t.Fatalf("%s: %v", what, bad)
		}
		for here.moves().Running {
			time.Sleep(50 * time.Millisecond)
		}
		if s := here.moves(); !s.Done {
			t.Fatalf("%s: %v %v", what, s.Steps, s.Trouble)
		}
		t.Logf("%s: %s", what, time.Since(since).Round(time.Second/10))
	}
	names := func(h *Home) string {
		t.Helper()
		var all []struct{ Name string }
		h.says(t, "GET", "/me/devices", nil, &all)
		var out []string
		for _, one := range all {
			out = append(out, one.Name)
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}

	moves("to this computer", map[string]any{"do": "here", "hub": server, "password": "Panel12345", "key": key, "name": "Ноутбук", "language": "ru"})
	works := func(r Remote) bool {
		_, err := r.rests(t.Context(), "ru")
		if err != nil && known(err, "").ID != "works_there" {
			t.Fatal(err)
		}
		return err != nil
	}
	if works(server) {
		t.Fatal("both work")
	}
	same := Remote{URL: here.State().URL, Token: server.Token}
	if !works(same) {
		t.Fatal("none of them works")
	}
	if rests, err := server.refuses(t.Context(), "ru"); !rests || err != nil { // as after an answer that was lost
		t.Fatalf("%v, %v", rests, err)
	}
	here.says(t, "POST", "/me/devices", map[string]string{"name": "Мамин телефон", "platform": "android"}, &struct{}{})
	if answer, err := there.ask(t.Context(), http.MethodPost, "/me/devices", []byte(`{"name": "Чужой", "platform": "android"}`), "ru"); err != nil || answer.Code < 400 {
		t.Fatalf("the hub that rests has changed something: %d %s, %v", answer.Code, answer.Body, err)
	}

	moves("back", map[string]any{"do": "back", "hub": same, "password": "Panel12345", "language": "ru"})
	if rests, err := server.refuses(t.Context(), "ru"); rests || err != nil || !works(server) {
		t.Fatalf("it does not work again: %v, %v", rests, err)
	}
	if p := here.State().Place; p == nil || p.To != server.URL {
		t.Fatalf("%+v", p)
	}
	if now := names(there); now != "Мамин телефон, Ноутбук" {
		t.Fatal(now)
	}

	there.asks(t, map[string]any{"do": "stop"}) // the server is lost
	for there.State().Kept {
		time.Sleep(50 * time.Millisecond)
	}
	moves("from the copy of that day", map[string]any{"do": "here", "copy": files[0].Path, "key": key, "language": "ru"})
	if now := names(here); now != "Ноутбук" {
		t.Fatal(now)
	}
	here.asks(t, map[string]any{"do": "remove"})
}
