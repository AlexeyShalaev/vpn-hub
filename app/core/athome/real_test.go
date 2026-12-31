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

	h := newHome(t)
	defer func() {
		if t.Failed() {
			t.Logf("hub.log:\n%s\nbase.log:\n%s", h.tail("home/hub.log"), h.tail("home/base.log"))
		}
	}()
	since = time.Now()
	h.asks(t, map[string]any{"do": "start"})
	for over := time.Now().Add(5 * time.Minute); h.State().Stage != "ready"; time.Sleep(100 * time.Millisecond) {
		if s := h.State(); s.Trouble != nil || time.Now().After(over) {
			t.Fatalf("it does not start: %+v, %v", s, s.Trouble)
		}
	}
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

	hub := func(method, path string, body any, into any) {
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
	type server struct{ ID, IP, Status string }
	var servers []server
	hub("GET", "/servers", nil, &servers)
	added := slices.IndexFunc(servers, func(s server) bool { return s.IP == at }) // there is one of the first part of the trial too
	if added < 0 || servers[added].Status != "online" {
		t.Fatalf("%+v", servers)
	}
	var phone struct{ ID string }
	hub("POST", "/me/devices", map[string]string{"name": "Мамин телефон", "platform": "android"}, &phone)
	for way, begin := range map[string]string{"Xray": "vless://", "AmneziaWG": "[Interface]"} {
		var key struct{ Text string }
		hub("POST", "/configs", map[string]any{"serverId": servers[added].ID, "vpn": "amnezia", "deviceId": phone.ID, "proto": way, "bundle": false}, &key)
		if !strings.HasPrefix(key.Text, begin) || !strings.Contains(key.Text, at) {
			t.Errorf("%s: the key begins with %.12q", way, key.Text)
		}
	}
	hub("DELETE", "/me/devices/"+phone.ID, nil, &struct{}{})
}
