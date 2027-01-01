package athome

import (
	"archive/tar"
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
	"github.com/klauspost/compress/zstd"
)

// The packed hub of the tests has this program in place of Python.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "-I" {
		if strings.HasSuffix(os.Args[4], "keeper.py") {
			os.Exit(keeper(filepath.Dir(os.Args[4])))
		}
		in, _ := io.ReadAll(os.Stdin)
		fmt.Printf("%s %s %s\n", os.Args[5], in, os.Getenv("HUB"))
		return
	}
	glance = 20 * time.Millisecond
	os.Exit(m.Run())
}

// keeper answers like deploy/computer/keeper.py. How it behaves is in the file "behaviour" of its program.
func keeper(program string) int {
	lines := bufio.NewReader(os.Stdin)
	first, _ := lines.ReadBytes('\n')
	var plan struct {
		Home, Database, Master, Entry string
		Port                          int
	}
	if json.Unmarshal(first, &plan) != nil || plan.Database == "" || plan.Master == "" || os.Getenv("VPNHUB_SECRET")+os.Getenv("PGHOST") != "" {
		return 3
	}
	say := func(name, value string) { fmt.Printf("{%q: %q}\n", name, value) }
	behaviour, _ := os.ReadFile(filepath.Join(program, "behaviour"))
	version, _ := os.ReadFile(filepath.Join(program, "VERSION"))
	data := filepath.Join(plan.Home, "data")
	_ = os.MkdirAll(data, 0o700)
	if string(behaviour) == "breaks" { // it changes the data and falls
		_ = os.Rename(data, data+".before")
		_ = os.WriteFile(data+".before.for", version, 0o600)
		_ = os.MkdirAll(data, 0o700)
		_ = os.WriteFile(filepath.Join(plan.Home, "hub.log"), []byte("cannot migrate"), 0o600)
		say("step", "base")
		return 1
	}
	say("step", "base")
	door, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", plan.Port))
	if err != nil {
		say("trouble", "port")
		return 1
	}
	_ = os.WriteFile(filepath.Join(data, "seen"), version, 0o600)
	session := ""
	go http.Serve(door, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch cookie, _ := r.Cookie("hub"); {
		case r.URL.Path == "/api/v1/auth/entry":
			sign := hmac.New(sha256.New, []byte(plan.Entry))
			_, _ = fmt.Fprintf(sign, "%s\n%s\n%s", q.Get("until"), q.Get("nonce"), q.Get("to"))
			if hex.EncodeToString(sign.Sum(nil)) == q.Get("sign") {
				session = q.Get("nonce")
				http.SetCookie(w, &http.Cookie{Name: "hub", Value: session})
			}
			http.Redirect(w, r, q.Get("to"), http.StatusSeeOther)
		case cookie == nil || cookie.Value != session || r.Header.Get("X-Requested-With") == "":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/api/v1/forget":
			session = "nobody"
		case r.URL.Path == "/api/v1/auth/me":
			_, _ = w.Write([]byte(`{"phone": ""}`))
		case r.URL.Path == "/api/v1/servers":
			_, _ = w.Write([]byte(cmp.Or(words(data, "servers"), "[]")))
		case r.URL.Path == "/api/v1/put": // the person changes something
			body, _ := io.ReadAll(r.Body)
			_ = os.WriteFile(filepath.Join(data, "servers"), body, 0o600)
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/api/v1/admin/system/backups":
			_, _ = w.Write([]byte(`{"id": "vpnhub-manual.vhb"}`))
		case r.URL.Path == "/api/v1/admin/system/backups/vpnhub-manual.vhb/download":
			_, _ = w.Write(closed(plan.Master, words(data, "servers")))
		case r.URL.Path == "/api/v1/admin/system/backups/import":
			file, _, err := r.FormFile("file")
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			text, _ := io.ReadAll(file)
			if inside, ok := opened(text, r.FormValue("key")); ok && inside != "broken" && plan.Master == r.FormValue("key") {
				_ = os.WriteFile(filepath.Join(data, "servers"), []byte(inside), 0o600)
				session = "nobody"
				_, _ = w.Write([]byte(`{"ok": true}`))
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message": "Копия повреждена"}`))
		case r.URL.Path == "/api/v1/fall":
			os.Exit(1)
		default:
			body, _ := io.ReadAll(r.Body)
			_ = json.NewEncoder(w).Encode(map[string]string{"asked": r.Method + " " + r.URL.Path + " " + string(body)})
		}
	}))
	say("step", "ready")
	_, _ = io.Copy(io.Discard, lines)
	return 0
}

// shop is the page where the builds are.
type shop struct {
	sync.Mutex
	key     ed25519.PrivateKey
	files   map[string][]byte
	forgets bool // half of the file
}

func newShop(t *testing.T) *shop {
	t.Helper()
	open, private, _ := ed25519.GenerateKey(rand.Reader)
	s := &shop{key: private, files: map[string][]byte{}}
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Lock()
		defer s.Unlock()
		file, ok := s.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if s.forgets && len(file) > 1000 {
			file = file[:len(file)/2]
		}
		_, _ = w.Write(file)
	}))
	key, from := release.Key, release.From
	release.Key, release.From = base64.StdEncoding.EncodeToString(open), page.URL
	t.Cleanup(func() { page.Close(); release.Key, release.From = key, from })
	return s
}

func (s *shop) offer(t *testing.T, version, behaviour string) {
	t.Helper()
	python := "python/python.exe"
	if runtime.GOOS != "windows" {
		python = "python/bin/python3.15"
	}
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	file := pack(t, []tar.Header{{Name: "VERSION"}, {Name: "behaviour"}, {Name: python, Mode: 0o755}, {Name: "keeper.py"}},
		version+"\n", behaviour, string(self), "")
	sum := sha256.Sum256(file)
	build := release.Build{Version: version, Size: int64(len(file)), SHA256: hex.EncodeToString(sum[:])}
	build.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(s.key, build.Signed(system)))
	list, _ := json.Marshal(map[string]any{"builds": map[string]release.Build{system: build}})
	s.Lock()
	defer s.Unlock()
	s.files["/app.json"], s.files["/vpn-hub-"+system+".tar.zst"] = list, file
}

func pack(t *testing.T, headers []tar.Header, texts ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	packed, _ := zstd.NewWriter(&out, zstd.WithEncoderLevel(zstd.SpeedFastest))
	archive := tar.NewWriter(packed)
	for i, one := range headers {
		if one.Typeflag == 0 {
			one.Typeflag, one.Size = tar.TypeReg, int64(len(texts[i]))
		}
		if err := archive.WriteHeader(&one); err != nil {
			t.Fatal(err)
		}
		if one.Typeflag == tar.TypeReg {
			_, _ = io.WriteString(archive, texts[i])
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	_ = packed.Close()
	return out.Bytes()
}

func newHome(t *testing.T) *Home {
	t.Helper()
	t.Setenv("VPNHUB_SECRET", "of another hub")
	t.Setenv("PGHOST", "of another base")
	h := &Home{Dir: filepath.Join(t.TempDir(), "Юлия", "Hub")}
	ctx, stop := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() { defer close(over); h.Keep(ctx) }()
	t.Cleanup(func() { stop(); <-over })
	return h
}

func (h *Home) until(t *testing.T, what string, good func(State) bool) State {
	t.Helper()
	for over := time.Now().Add(20 * time.Second); time.Now().Before(over); time.Sleep(10 * time.Millisecond) {
		if s := h.State(); good(s) {
			return s
		}
	}
	text, _ := json.Marshal(h.State())
	t.Fatalf("it never came to this: %s, the last is %s", what, text)
	return State{}
}

func (h *Home) asks(t *testing.T, ask map[string]any) (answer map[string]any) {
	t.Helper()
	text, _ := json.Marshal(ask)
	said, err := h.Do(t.Context(), string(text))
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	if err := json.Unmarshal([]byte(said), &answer); err != nil {
		t.Fatal(err)
	}
	return answer
}

func ready(version string) func(State) bool {
	return func(s State) bool { return s.Stage == "ready" && s.Version == version && s.URL != "" && s.Kept }
}

func inTrouble(id string) func(State) bool {
	return func(s State) bool { return s.Trouble != nil && s.Trouble.ID == id }
}

func TestAHubFromTheFirstDayToTheLast(t *testing.T) {
	shop, h := newShop(t), newHome(t)
	shop.offer(t, "1.0.0", "")
	if s := h.State(); s.Stage != "none" {
		t.Fatalf("there is no hub yet: %+v", s)
	}
	if _, err := os.Stat(h.Dir); err == nil {
		t.Fatal("whoever has no hub gets no folder for it")
	}
	h.asks(t, map[string]any{"do": "start"})
	first := h.until(t, "the hub runs", ready("1.0.0"))

	said := h.asks(t, map[string]any{"do": "ask", "method": "POST", "path": "/groups", "body": map[string]string{"name": "Семья"}})
	if asked := said["body"].(map[string]any)["asked"]; said["code"] != 200.0 || asked != `POST /api/v1/groups {"name":"Семья"}` {
		t.Fatalf("the owner is not let in: %v", said)
	}
	h.asks(t, map[string]any{"do": "ask", "path": "/forget"}) // the hub was restored from a copy, for example
	if said = h.asks(t, map[string]any{"do": "ask", "path": "/me"}); said["code"] != 200.0 {
		t.Fatalf("it does not come in again: %v", said)
	}
	link := h.asks(t, map[string]any{"do": "open", "to": "/devices"})["url"].(string)
	if !strings.HasPrefix(link, first.URL+"/api/v1/auth/entry?") || !strings.Contains(link, "to=%2Fdevices") {
		t.Fatalf("a strange link: %s", link)
	}
	if page, err := client.WebPage(link); err != nil || page != link {
		t.Fatalf("the app does not open the panel in a browser: %q, %v", page, err)
	}
	if key := h.asks(t, map[string]any{"do": "key"})["key"].(string); len(key) != 64 {
		t.Fatalf("a strange key: %q", key)
	}
	sealed, _ := os.ReadFile(h.path("settings"))
	if runtime.GOOS == "windows" && bytes.Contains(sealed, []byte("master")) {
		t.Fatal("anybody can read the secrets")
	}

	pid := func() string { return h.asks(t, map[string]any{"do": "state"})["url"].(string) }
	was := pid()
	h.asks(t, map[string]any{"do": "start"}) // it runs already
	_, _ = h.ask(t.Context(), "GET", "/fall", nil, "ru")
	h.until(t, "it comes back after a fall", func(State) bool { // for a moment the state is still of the one that fell
		_, err := h.ask(t.Context(), "GET", "/me", nil, "ru")
		return err == nil && ready("1.0.0")(h.State())
	})
	if pid() != was {
		t.Fatal("another port without a reason")
	}

	h.asks(t, map[string]any{"do": "stop"})
	h.until(t, "it is off", func(s State) bool { return s.Stage == "off" && !s.Kept && s.URL == "" && s.Version == "1.0.0" })
	if said := h.asks(t, map[string]any{"do": "ask", "path": "/me"}); said["trouble"].(map[string]any)["id"] != "off" {
		t.Fatalf("a hub that is off answers: %v", said)
	}
	h.asks(t, map[string]any{"do": "remove"})
	if _, err := os.Stat(h.Dir); err == nil {
		t.Fatal("something is left")
	}
}

func TestANewVersion(t *testing.T) {
	shop, h := newShop(t), newHome(t)
	shop.offer(t, "1.0.0", "")
	_ = h.want(on)
	h.until(t, "the hub runs", ready("1.0.0"))

	checked := checkEvery
	checkEvery = 50 * time.Millisecond
	defer func() { checkEvery = checked }()
	h.asks(t, map[string]any{"do": "stop"})
	h.until(t, "it is off", func(s State) bool { return !s.Kept })
	h.asks(t, map[string]any{"do": "start"})
	h.until(t, "the hub runs", ready("1.0.0"))
	shop.offer(t, "1.1.0", "")
	h.until(t, "it tells about the new version", func(s State) bool { return s.Newer == "1.1.0" && s.Version == "1.0.0" })
	h.asks(t, map[string]any{"do": "update"})
	h.until(t, "the new version runs", func(s State) bool { return ready("1.1.0")(s) && s.Newer == "" })
	h.gone(t, "program-1.0.0")

	// this one falls and spoils the data
	shop.offer(t, "1.2.0", "breaks")
	h.until(t, "it tells about the new version", func(s State) bool { return s.Newer == "1.2.0" })
	h.asks(t, map[string]any{"do": "update"})
	s := h.until(t, "the old version is back", func(s State) bool { return ready("1.1.0")(s) && s.Trouble != nil })
	if s.Trouble.ID != "update" || s.Trouble.Said != "cannot migrate" {
		t.Fatalf("nobody is told why: %+v", s.Trouble)
	}
	if seen, _ := os.ReadFile(h.path("home/data/seen")); strings.TrimSpace(string(seen)) != "1.1.0" {
		t.Fatalf("the data is not that of before: %q", seen)
	}
	h.gone(t, "program-1.2.0")
}

func (h *Home) gone(t *testing.T, name string) {
	t.Helper()
	for over := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(h.path(name)); err != nil {
			return
		}
		if time.Now().After(over) {
			t.Fatalf("%s is still here", name)
		}
	}
}

func TestAPortThatIsTaken(t *testing.T) {
	shop, h := newShop(t), newHome(t)
	shop.offer(t, "1.0.0", "")
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	s, err := h.settings()
	if err != nil {
		t.Fatal(err)
	}
	s.Port = other.Addr().(*net.TCPAddr).Port
	if err := h.save(s); err != nil {
		t.Fatal(err)
	}
	_ = h.want(on)
	if got := h.until(t, "the hub runs", ready("1.0.0")); got.URL == h.url(s) {
		t.Fatal("somebody else is at that port")
	}
}

func TestAFileThatIsNotOurs(t *testing.T) {
	shop, h := newShop(t), newHome(t)
	_, shop.key, _ = ed25519.GenerateKey(rand.Reader)
	shop.offer(t, "1.0.0", "")
	_ = h.want(on)
	h.until(t, "it is refused", inTrouble("file"))

	shop = newShop(t)
	shop.offer(t, "1.0.0", "")
	shop.forgets = true
	h.asks(t, map[string]any{"do": "start"}) // again
	h.until(t, "half of a file is refused", inTrouble("load"))
	if left, _ := filepath.Glob(h.path("program-*")); len(left) > 0 {
		t.Fatalf("it is here: %v", left)
	}
	shop.Lock()
	shop.forgets = false
	shop.Unlock()
	h.asks(t, map[string]any{"do": "start"})
	h.until(t, "the hub runs", ready("1.0.0"))
}

func TestSettingsOfSomebodyElse(t *testing.T) {
	shop, h := newShop(t), newHome(t)
	shop.offer(t, "1.0.0", "")
	if err := h.write("settings", []byte("from another computer")); err != nil {
		t.Fatal(err)
	}
	_ = h.want(on)
	h.until(t, "the person is told", inTrouble("secrets"))
	if text, _ := os.ReadFile(h.path("settings")); string(text) != "from another computer" {
		t.Fatal("the secrets are lost, and the data with them")
	}
}

func TestOnlyOneKeepsTheHub(t *testing.T) {
	h := &Home{Dir: t.TempDir()}
	free, err := h.lock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.lock(); err == nil {
		t.Fatal("two keep it")
	}
	free()
	if free, err = h.lock(); err != nil {
		t.Fatal(err)
	}
	free()
}

func TestNothingGetsOutOfTheFolder(t *testing.T) {
	for name, headers := range map[string][]tar.Header{
		"above":       {{Name: "../out"}},
		"from a root": {{Name: "/out"}},
		"by a link":   {{Name: "way", Typeflag: tar.TypeSymlink, Linkname: ".."}, {Name: "way/out"}},
		"a device":    {{Name: "out", Typeflag: tar.TypeChar}},
	} {
		dir := t.TempDir()
		file := filepath.Join(dir, "file")
		if err := os.WriteFile(file, pack(t, headers, "x", "x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := unpack(t.Context(), file, filepath.Join(dir, "in"), func(int64) {}); err == nil {
			t.Errorf("%s: it was let through", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "out")); err == nil {
			t.Errorf("%s: it is outside", name)
		}
	}
}

func TestAProgramNextToTheHub(t *testing.T) {
	shop, h := newShop(t), newHome(t)
	shop.offer(t, "1.0.0", "")
	_ = h.want(on)
	h.until(t, "the hub runs", ready("1.0.0"))
	var heard []string
	err := h.script(t.Context(), "print(1)", []string{"HUB=127.0.0.1:1"}, strings.NewReader("plan"), func(line string) { heard = append(heard, line) })
	if err != nil || !slices.Equal(heard, []string{"print(1) plan 127.0.0.1:1"}) {
		t.Fatalf("%q, %v", heard, err)
	}
	h.asks(t, map[string]any{"do": "add", "access": setup.Access{Host: "127.0.0.1", Port: 1}})
	for over := time.Now().Add(10 * time.Second); h.added().Trouble == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(over) {
			t.Fatal("nobody tells that the server does not answer")
		}
	}
	if got := h.added(); got.Running || got.Trouble.ID != "no_answer" {
		t.Fatalf("%+v", got)
	}
}

func TestEveryTroubleHasWords(t *testing.T) {
	for id, words := range troubles {
		for _, one := range words {
			if one.Ru == "" || one.En == "" {
				t.Errorf("%s has no words", id)
			}
		}
	}
	keeper, err := os.ReadFile("../../../deploy/computer/keeper.py")
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range strings.Split(string(keeper), `Trouble("`)[1:] {
		if id, _, _ := strings.Cut(one, `"`); troubles[id][0].Ru == "" {
			t.Errorf("the keeper tells of %q, and nobody has words for it", id)
		}
	}
}
