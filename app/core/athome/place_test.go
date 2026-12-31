package athome

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
	"golang.org/x/crypto/scrypt"
)

func words(folder, name string) string {
	text, _ := os.ReadFile(filepath.Join(folder, name))
	return string(text)
}

// closed is a copy as the hub makes it, with the servers in place of the tables.
func closed(master, servers string) []byte {
	phrase, _ := hkdf.Key(sha256.New, []byte(master), nil, "vpnhub/backup/v1", 32)
	return closedWith(hex.EncodeToString(phrase), servers)
}

func closedWith(phrase, servers string) []byte {
	var packed bytes.Buffer
	zip := gzip.NewWriter(&packed)
	_, _ = io.WriteString(zip, `{"format":2,"app_version":"0.36.0","alembic_revision":"x"}`+"\n"+servers)
	_ = zip.Close()
	head := []byte("VHB1" + strings.Repeat("s", 16) + strings.Repeat("n", 12))
	secret, _ := scrypt.Key([]byte(phrase), head[4:20], 1<<14, 8, 1, 32)
	block, _ := aes.NewCipher(secret)
	box, _ := cipher.NewGCM(block)
	return append(head, box.Seal(nil, head[20:], packed.Bytes(), []byte("VHB1"))...)
}

func opened(data []byte, master string) (string, bool) {
	if _, err := opens(data, master); err != nil {
		return "", false
	}
	phrase, _ := hkdf.Key(sha256.New, []byte(master), nil, "vpnhub/backup/v1", 32)
	text, err := decrypt(data, hex.EncodeToString(phrase))
	if err != nil {
		return "", false
	}
	zip, _ := gzip.NewReader(bytes.NewReader(text))
	all, _ := io.ReadAll(zip)
	_, inside, _ := strings.Cut(string(all), "\n")
	return inside, true
}

func TestTheKeyOfACopy(t *testing.T) {
	file := closed("the key of the hub", "[1]")
	if version, err := opens(file, "the key of the hub"); err != nil || version != "0.36.0" {
		t.Errorf("%q %v", version, err)
	}
	if _, err := opens(closedWith("an old key", ""), "an old key"); err != nil {
		t.Errorf("a copy with a key of its own: %v", err)
	}
	for want, data := range map[string][]byte{"copy_key": file, "copy_file": []byte("PK\x03\x04 something else, and long enough to be one")} {
		if _, err := opens(data, "another key"); known(err, "").ID != want {
			t.Errorf("%s: %v", want, err)
		}
	}
	// made by the hub itself, with tests/integration/services/test_moves.py in mind: see services/backups.py
	if text, err := os.ReadFile("../../../backend/tests/fixtures/copy.vhb"); err == nil {
		if _, err := opens(text, "test-master-key"); err != nil {
			t.Error(err)
		}
	}
}

const master = "0123456789abcdef0123456789abcdef"

// far is a hub on a server that the person has.
type far struct {
	sync.Mutex
	Remote
	servers string
	key     string
	rests   bool
	turn    int
	takers  bool
	drops   bool // the answers of "back"
	mute    bool // and there are no more of them after it
	slow    bool // a proxy answers for it
	gone    bool // nobody answers
	old     bool
	asked   []string
}

func newFar(t *testing.T) *far {
	t.Helper()
	f := &far{servers: `[{"id": "s1"}]`, key: master}
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.Lock()
		defer f.Unlock()
		what := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v1/client/")
		f.asked = append(f.asked, what)
		no := func(code int, words string) {
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": words})
		}
		var ask struct{ Password, To string }
		if r.Header.Get("Content-Type") == "application/json" {
			_ = json.NewDecoder(r.Body).Decode(&ask)
		} else {
			ask.Password = r.FormValue("password")
		}
		switch {
		case f.gone:
			line, _, _ := w.(http.Hijacker).Hijack()
			_ = line.Close()
		case r.Header.Get("Authorization") != "Bearer token":
			no(401, "")
		case f.old && what != "GET profile":
			no(404, "")
		case what == "GET profile":
			moved := "null"
			if f.rests {
				moved = fmt.Sprintf(`{"to": "Мой компьютер", "turn": %d}`, f.turn)
			}
			_, _ = io.WriteString(w, `{"manage": {"copies": false, "moved": `+moved+`}}`)
		case what == "DELETE move":
			f.rests = false
		case what == "DELETE move/back":
			if f.rests {
				f.turn++
			}
			_, _ = fmt.Fprintf(w, `{"rests": %v}`, f.rests)
		case what == "DELETE copies":
			f.takers = false
		case what == "GET copies" && !f.takers:
			no(403, "Копии для этого устройства выключены")
		case what == "GET copies":
			_, _ = w.Write(closed(f.key, f.servers))
		case ask.Password != "right":
			no(400, "Неверный пароль от панели")
		case what == "PUT copies":
			f.takers = true
		case what == "POST move" && !f.rests && ask.To == "Мой компьютер":
			f.rests = true
			_, _ = w.Write(closed(f.key, f.servers))
		case what == "POST move/back" && f.slow:
			w.WriteHeader(504)
		case what == "POST move/back" && f.rests && r.FormValue("turn") == strconv.Itoa(f.turn):
			file, _, _ := r.FormFile("file")
			text, _ := io.ReadAll(file)
			inside, ok := opened(text, f.key)
			if !ok {
				no(400, "Чужая копия")
				return
			}
			f.servers, f.rests, f.gone = inside, false, f.mute
			if f.drops {
				line, _, _ := w.(http.Hijacker).Hijack()
				_ = line.Close()
			}
		default:
			no(400, "Не сейчас")
		}
	}))
	t.Cleanup(page.Close)
	f.Remote = Remote{ID: "far", Name: "Семейный", URL: strings.Replace(page.URL, "127.0.0.1", "localhost", 1), Token: "token"}
	return f
}

func (h *Home) place() Place {
	p, _ := h.where()
	return p
}

func (f *far) resting() bool {
	f.Lock()
	defer f.Unlock()
	return f.rests
}

func (h *Home) waits(t *testing.T) setup.State {
	t.Helper()
	for over := time.Now().Add(30 * time.Second); time.Now().Before(over); time.Sleep(10 * time.Millisecond) {
		if s := h.moves(); !s.Running {
			return s
		}
	}
	t.Fatalf("it never ends: %+v", h.moves())
	return setup.State{}
}

func (h *Home) has(t *testing.T) string {
	t.Helper()
	answer, err := h.ask(t.Context(), "GET", "/servers", nil, "ru")
	if err != nil {
		t.Fatal(err)
	}
	return string(bytes.TrimSpace(answer.Body))
}

func (h *Home) puts(t *testing.T, servers []int) {
	t.Helper()
	if said := h.asks(t, map[string]any{"do": "ask", "method": "POST", "path": "/put", "body": servers}); said["code"] != 200.0 {
		t.Fatal(said)
	}
}

func (h *Home) refuses(t *testing.T, id string, ask map[string]any) {
	t.Helper()
	said := h.asks(t, ask)
	if one, _ := said["trouble"].(map[string]any); one["id"] != id {
		t.Errorf("%v: %v and not %s", ask["do"], said, id)
	}
}

func TestAHubMovesToTheComputerAndBack(t *testing.T) {
	shop, h, f := newShop(t), newHome(t), newFar(t)
	shop.offer(t, "1.0.0", "")
	here := map[string]any{"do": "here", "hub": f.Remote, "password": "right", "key": " " + master + "\n", "name": "Мой компьютер", "language": "ru"}
	h.asks(t, here)
	done := h.waits(t)
	if !done.Done || done.Trouble != nil || done.URL != h.State().URL {
		t.Fatalf("%+v %v", done, done.Trouble)
	}
	for _, one := range done.Steps {
		if one.State != "ok" {
			t.Errorf("%s: %s", one.ID, one.State)
		}
	}
	if got := h.has(t); got != f.servers || !f.resting() {
		t.Errorf("here is %s", got)
	}
	if s := h.State(); s.Stage != "ready" || s.Place == nil || s.Place.From != f.URL || s.Place.Comes {
		t.Errorf("%+v", s)
	}
	if key := h.asks(t, map[string]any{"do": "key"})["key"]; key != master {
		t.Error("the copies that the hub has made before do not open with its new key")
	}
	if kept := h.files("*"); len(kept) != 1 || !strings.HasPrefix(kept[0].Hub, "localhost_") {
		t.Errorf("%+v", kept)
	}

	// something changes here, and it goes back
	h.puts(t, []int{1, 2})
	back := map[string]any{"do": "back", "hub": map[string]string{"token": "token"}, "password": "wrong", "language": "ru"}
	h.asks(t, back)
	if got := h.waits(t); got.Done || got.Trouble.ID != "refused" || got.Trouble.Text.Ru != "Неверный пароль от панели" || !f.resting() {
		t.Fatalf("%+v %v", got, got.Trouble)
	}
	h.until(t, "it goes on here", ready("1.0.0"))
	if p := h.place(); p.From != f.URL || p.away() {
		t.Errorf("%+v", p)
	}
	f.drops = true // the answer does not come
	back["password"] = "right"
	h.asks(t, back)
	if got := h.waits(t); !got.Done || got.URL != f.URL || f.resting() || f.servers != "[1,2]" {
		t.Fatalf("%+v %v, there is %s", got, got.Trouble, f.servers)
	}
	h.until(t, "it is off here", func(s State) bool { return s.Stage == "off" && !s.Kept && s.Place != nil && s.Place.To == f.URL })
	h.refuses(t, "moved", map[string]any{"do": "start"})
	h.refuses(t, "nowhere", back)

	// and here once more: what is left from the last time is in nobody's way
	h.asks(t, here)
	if got := h.waits(t); !got.Done {
		t.Fatalf("%+v %v", got, got.Trouble)
	}
	if got := h.has(t); got != "[1,2]" || h.there("home.before") || h.there("settings.before") {
		t.Errorf("here is %s", got)
	}
}

func TestAMoveThatFails(t *testing.T) {
	shop, h, f := newShop(t), newHome(t), newFar(t)
	shop.offer(t, "1.0.0", "")
	here := map[string]any{"do": "here", "hub": f.Remote, "password": "right", "key": "another key", "name": "Мой компьютер", "language": "ru"}
	fails := func(id string) {
		t.Helper()
		h.asks(t, here)
		if got := h.waits(t); got.Done || got.Trouble == nil || got.Trouble.ID != id {
			t.Fatalf("%+v %v and not %s", got, got.Trouble, id)
		}
		if f.resting() {
			t.Errorf("%s: the hub there does not work any more", id)
		}
	}
	fails("copy_key")
	if s := h.State(); s.Stage != "none" || s.Place != nil {
		t.Errorf("there was no hub here: %+v", s)
	}
	here["key"], here["password"] = master, "wrong"
	fails("refused")
	here["password"], f.old = "right", true
	fails("old_hub")
	f.old, f.servers = false, "broken"
	fails("refused")
	if got := h.moves().Trouble.Text.Ru; got != "Копия повреждена" {
		t.Error(got)
	}
	h.refuses(t, "copy_key", map[string]any{"do": "here", "hub": f.Remote, "password": "right"})

	// a hub that is here stays what it was
	h.asks(t, map[string]any{"do": "start"})
	h.until(t, "the hub runs", ready("1.0.0"))
	h.puts(t, []int{7})
	key := h.asks(t, map[string]any{"do": "key"})["key"]
	h.refuses(t, "taken", here)
	here["sure"] = true
	shop.offer(t, "1.1.0", "") // the one that comes gets the newest version, and the old one does not find its own any more
	fails("refused")
	h.until(t, "the hub runs again", ready("1.1.0"))
	if got := h.has(t); got != "[7]" || h.asks(t, map[string]any{"do": "key"})["key"] != key {
		t.Errorf("it was %s", got)
	}

	// the app is closed in the middle
	if err := h.aside(master, f.URL); err != nil {
		t.Fatal(err)
	}
	p := h.place()
	p.Asked, f.rests = true, true
	_ = errors.Join(h.settle(p), h.want(on))
	h.until(t, "an empty hub", func(s State) bool { return ready("1.1.0")(s) && s.Place.Comes })
	h.asks(t, map[string]any{"do": "stay", "hub": f.Remote})
	h.until(t, "the hub runs again", ready("1.1.0"))
	if got := h.has(t); got != "[7]" || f.resting() || h.State().Place != nil {
		t.Errorf("it was %s", got)
	}
}

// The answer of the server is lost, and nobody here knows whether the hub works there.
func TestAReturnWithoutAnAnswer(t *testing.T) {
	was := patience
	patience = 50 * time.Millisecond
	t.Cleanup(func() { patience = was })
	shop, h, f := newShop(t), newHome(t), newFar(t)
	shop.offer(t, "1.0.0", "")
	here := map[string]any{"do": "here", "hub": f.Remote, "password": "right", "key": master, "name": "Мой компьютер", "language": "ru"}
	back := map[string]any{"do": "back", "hub": map[string]string{"token": "token"}, "password": "right", "language": "ru"}
	stay := map[string]any{"do": "stay", "hub": map[string]string{"token": "token"}, "language": "ru"}
	comes := func() {
		t.Helper()
		h.asks(t, here)
		if got := h.waits(t); !got.Done {
			t.Fatalf("%+v %v", got, got.Trouble)
		}
	}
	comes()
	h.puts(t, []int{4})

	// a proxy gives up, the copy has not come and will not be taken any more
	f.slow = true
	h.asks(t, back)
	if got := h.waits(t); got.Done || got.Trouble.ID != "silent" || f.turn != 1 {
		t.Fatalf("%+v %v", got, got.Trouble)
	}
	h.until(t, "it goes on here", ready("1.0.0"))
	if got := h.has(t); got != "[4]" || !f.resting() {
		t.Errorf("here is %s", got)
	}
	f.slow = false

	// nobody answers any more
	f.drops, f.mute = true, true
	h.asks(t, back)
	got := h.waits(t)
	if p := h.place(); got.Done || got.Trouble.ID != "silent" || !p.Back || h.wanted().text != off {
		t.Fatalf("two hubs may work now: %+v %v", p, got.Trouble)
	}
	h.refuses(t, "silent", stay)
	if h.wanted().text != off {
		t.Error("two hubs may work now")
	}
	f.gone = false
	h.asks(t, stay)
	if p := h.place(); p.To != f.URL || h.wanted().text != off {
		t.Errorf("it works there: %+v", p)
	}
}

// What was here before comes back from every point where a move may be cut off.
func TestAMoveThatIsCutOff(t *testing.T) {
	shop, h, f := newShop(t), newHome(t), newFar(t)
	shop.offer(t, "1.0.0", "")
	stay := map[string]any{"do": "stay", "hub": f.Remote, "language": "ru"}
	h.asks(t, map[string]any{"do": "start"})
	h.until(t, "the hub runs", ready("1.0.0"))
	h.puts(t, []int{7})
	key := h.asks(t, map[string]any{"do": "key"})["key"]
	same := func(when string) {
		t.Helper()
		h.until(t, when, func(s State) bool { return ready("1.0.0")(s) && s.Place == nil })
		if got := h.has(t); got != "[7]" || h.asks(t, map[string]any{"do": "key"})["key"] != key || h.there("home.before") || h.there("settings.before") {
			t.Fatalf("%s: it was %s", when, got)
		}
	}
	_ = os.MkdirAll(h.path("home.before/data"), 0o700) // of a move that was over, and nobody has deleted it
	for _, when := range []string{"only the mark", "the settings", "all of it", "a try more"} {
		if when == "only the mark" || when == "the settings" {
			_ = h.settle(Place{Comes: true, From: f.URL, Asked: true, Was: &Place{}, Wish: on, Held: true})
			free, err := h.letGo()
			if err != nil {
				t.Fatal(err)
			}
			_ = h.forget()
			if when == "the settings" {
				_ = rename(h.path("settings"), h.path("settings.before"))
			}
			free()
		} else if err := h.aside(master, f.URL); err != nil {
			t.Fatal(err)
		}
		if when == "a try more" {
			if err := h.aside(master, f.URL); err != nil {
				t.Fatal(err)
			}
		}
		p := h.place()
		p.Asked = true
		_ = h.settle(p)
		f.rests, f.gone = true, true
		h.refuses(t, "leaving", map[string]any{"do": "start"})
		h.refuses(t, "leaving", map[string]any{"do": "back", "hub": f.Remote, "password": "right"}) // an empty hub
		h.refuses(t, "silent", stay)
		if p := h.place(); !p.Comes || h.State().Place == nil || h.wanted().text != off {
			t.Fatalf("%s: nobody wakes the hub there: %+v", when, p)
		}
		f.gone = false
		h.asks(t, stay)
		if f.resting() {
			t.Errorf("%s: the hub there does not work", when)
		}
		same(when)
	}

	// it has moved to a server, and that is so when another move is called off
	_ = h.settle(Place{To: "https://hub.example.com"})
	h.until(t, "it is off", func(s State) bool { return !s.Kept })
	if err := h.aside(master, f.URL); err != nil {
		t.Fatal(err)
	}
	h.asks(t, stay)
	if p := h.place(); p.To != "https://hub.example.com" || h.wanted().text != off {
		t.Errorf("two hubs may work now: %+v", p)
	}

	// another program is at it
	free, err := h.mine()
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range []string{"here", "away", "back", "stay", "start", "update", "remove", "gone"} {
		h.refuses(t, "leaving", map[string]any{"do": one, "key": master, "url": "https://hub.example.com", "sure": true})
	}
	free()

	// a mark that does not open is not a hub that is here
	_ = os.WriteFile(h.path("place"), nil, 0o600)
	_ = h.want(on)
	h.refuses(t, "place", map[string]any{"do": "start", "sure": true})
	if s := h.State(); h.wanted().text != off || s.Trouble == nil || s.Trouble.ID != "place" {
		t.Errorf("%+v", s)
	}
	_ = os.Remove(h.path("place"))
	_ = h.want("")
	if h.wanted().text != off {
		t.Error("a wish that nobody has written")
	}
}

func TestTheOwnerInACopy(t *testing.T) {
	for want, rows := range map[bool]string{
		true: `{"table":"settings","rows":[{"key":"a","id":7}]}
{"table":"users","rows":[{"id":"u1","phone":"+12025550123"},{"id":"u2","phone":""}]}
{"table":"admins","rows":[{"user_id":"u2"}]}`,
		false: `{"table":"users","rows":[{"id":"u1","phone":"+12025550123"},{"id":"u2","phone":""}]}
{"table":"admins","rows":[{"user_id":"u1"}]}`,
	} {
		if nameless(closed(master, rows+"\n"), master) != want {
			t.Errorf("%v: %s", want, rows)
		}
	}
	if nameless(closed(master, "[9]"), master) || nameless(nil, master) {
		t.Error("nobody is known there")
	}
}

func TestAHubMovesToAServer(t *testing.T) {
	shop, h := newShop(t), newHome(t)
	shop.offer(t, "1.0.0", "")
	h.asks(t, map[string]any{"do": "start"})
	h.until(t, "the hub runs", ready("1.0.0"))
	h.puts(t, []int{3})
	key := h.asks(t, map[string]any{"do": "key"})["key"].(string)

	var got setup.Copy
	var answer setup.Look
	bad := error(trouble("off", ""))
	wasMove, wasDrop := move, drop
	t.Cleanup(func() { move, drop = wasMove, wasDrop })
	move = func(_ context.Context, a setup.Access, w setup.Wish, c setup.Copy) (setup.Look, error) {
		if c.Master != master && h.State().Kept {
			t.Error("two hubs at the same time")
		}
		if a.Host != "203.0.113.7" || (w.Phone == "") != (c.Master == master) { // the owner in that copy has a login
			t.Errorf("%+v %+v", a, w)
		}
		got = c
		return answer, bad
	}
	dropped := errors.New("nobody has asked")
	drop = func(_ context.Context, a setup.Access, master string) error {
		if a.Host != "203.0.113.7" || master != key {
			t.Errorf("%+v is asked to take away %s", a, master)
		}
		return dropped
	}

	away := map[string]any{"do": "away", "access": map[string]string{"host": "203.0.113.7"}}
	h.refuses(t, "login", away)
	if h.State().Place != nil {
		t.Error("nothing has begun yet")
	}
	away["wish"] = map[string]string{"phone": "+12025550123", "password": "p4ss word"}
	h.refuses(t, "off", away)
	h.until(t, "it goes on here", func(s State) bool { return ready("1.0.0")(s) && s.Place == nil })
	answer.Started, bad = true, trouble("lost", "") // the server may have begun
	h.refuses(t, "lost", away)
	if p := h.place(); p.Host == "" || h.wanted().text != off {
		t.Errorf("two hubs may work now: %+v", p)
	}
	dropped = nil
	stay := map[string]any{"do": "stay", "access": away["access"]}
	h.asks(t, stay)
	h.until(t, "it goes on here", func(s State) bool { return ready("1.0.0")(s) && s.Place == nil })
	answer.Started, bad = false, nil
	if said := h.asks(t, away); said["started"] == true { // nobody has agreed to something
		t.Error(said)
	}
	h.until(t, "it goes on here", func(s State) bool { return ready("1.0.0")(s) && s.Place == nil })
	answer.Started = true
	h.asks(t, away)
	if inside, ok := opened(got.Data, key); !ok || inside != "[3]" || got.Master != key {
		t.Errorf("the server gets %q", inside)
	}
	h.until(t, "it is off", func(s State) bool { return !s.Kept && s.Place != nil && s.Place.Host == "203.0.113.7" })
	for _, one := range []string{"start", "update", "remove", "back"} {
		h.refuses(t, "leaving", map[string]any{"do": one, "sure": true})
	}
	h.refuses(t, "leaving", map[string]any{"do": "here", "hub": Remote{URL: "https://hub.example.com"}, "key": master, "sure": true})
	_ = h.want(on) // whatever writes it
	if h.wanted().text != off {
		t.Error("two hubs may work now")
	}
	got = setup.Copy{}
	other := map[string]string{"host": "203.0.113.8"} // while the first one may be at work
	h.refuses(t, "elsewhere", map[string]any{"do": "away", "access": other, "wish": away["wish"]})
	h.refuses(t, "elsewhere", map[string]any{"do": "stay", "access": other})
	if got.Data != nil {
		t.Error("the copy went to two servers")
	}
	bad = trouble("off", "") // a failure of the second try does not wake the hub here: the server may be at work
	h.refuses(t, "off", away)
	if inside, _ := opened(got.Data, key); inside != "[3]" || h.wanted().text != off || h.place().Host == "" {
		t.Errorf("the second time the server gets %q", inside)
	}

	dropped = trouble("moved", "")
	h.refuses(t, "moved", stay)
	h.asks(t, map[string]any{"do": "stay", "sure": true}) // that server is gone
	h.until(t, "it goes on here", func(s State) bool { return ready("1.0.0")(s) && s.Place == nil })
	bad = nil
	h.asks(t, away)
	dropped = nil
	h.asks(t, stay)
	h.until(t, "it goes on here", func(s State) bool { return ready("1.0.0")(s) && s.Place == nil })

	bad = nil
	h.asks(t, away)
	h.refuses(t, "other", map[string]any{"do": "gone", "url": "https://203.0.113.7:8443", "sent": "of the first try"})
	gone := map[string]any{"do": "gone", "url": "https://203.0.113.7:8443", "sent": got.Name()}
	h.asks(t, gone)
	h.asks(t, gone)
	h.until(t, "it is there", func(s State) bool { return !s.Kept && s.Place != nil && s.Place.To == "https://203.0.113.7:8443" })
	if h.there(leaves) {
		t.Error("the copy for the server is still here")
	}
	h.refuses(t, "moved", away)
	h.refuses(t, "moved", map[string]any{"do": "update"})
	h.asks(t, map[string]any{"do": "start", "sure": true}) // that server is lost
	h.until(t, "it goes on here", func(s State) bool {
		return ready("1.0.0")(s) && s.Place != nil && s.Place.From == "https://203.0.113.7:8443"
	})

	// a copy of another hub goes to a server, and this hub does not notice
	file := filepath.Join(t.TempDir(), "one.vhb")
	_ = os.WriteFile(file, closed(master, "[9]"), 0o600)
	away["copy"], away["key"] = file, "wrong key"
	h.refuses(t, "copy_key", away)
	away["key"] = master
	h.asks(t, away)
	h.refuses(t, "other", gone)
	if inside, _ := opened(got.Data, master); inside != "[9]" || h.State().Stage != "ready" {
		t.Errorf("the server gets %q, here it is %s", inside, h.State().Stage)
	}
	_ = os.WriteFile(file, closed(key, "[9]"), 0o600) // of the hub that works here
	away["key"] = key
	h.refuses(t, "lives_here", away)
}

func TestAHubFromACopy(t *testing.T) {
	shop, h := newShop(t), newHome(t)
	shop.offer(t, "1.0.0", "")
	file := filepath.Join(t.TempDir(), "one.vhb")
	_ = os.WriteFile(file, closed(master, "[9]"), 0o600)
	h.refuses(t, "copy_file", map[string]any{"do": "here", "copy": file + ".no", "key": master})
	h.refuses(t, "copy_key", map[string]any{"do": "here", "copy": file, "key": "wrong key"})
	h.asks(t, map[string]any{"do": "here", "copy": file, "key": master})
	if got := h.waits(t); !got.Done || h.has(t) != "[9]" || h.State().Place != nil {
		t.Fatalf("%+v %v", got, got.Trouble)
	}
}

func TestCopiesOfEveryDay(t *testing.T) {
	h, f := &Home{Dir: filepath.Join(t.TempDir(), "Hub")}, newFar(t)
	list := func() (c Copies) {
		text, _ := h.Do(t.Context(), `{"do": "copies"}`)
		_ = json.Unmarshal([]byte(text), &c)
		return c
	}
	if c := list(); len(c.Hubs)+len(c.Files) != 0 || c.Hubs == nil || c.Files == nil {
		t.Errorf("%+v", c)
	}
	h.refuses(t, "refused", map[string]any{"do": "allow", "hub": f.Remote, "password": "wrong"})
	if len(list().Hubs) != 0 {
		t.Error("the hub does not allow it")
	}
	h.asks(t, map[string]any{"do": "allow", "hub": f.Remote, "password": "right", "language": "ru"})
	c := list()
	if one := c.Hubs["far"]; len(c.Files) != 1 || time.Since(time.Unix(one.At, 0)) > time.Minute || one.Name != "Семейный" || one.Trouble != nil {
		t.Fatalf("%+v", c)
	}
	if data, _ := os.ReadFile(c.Files[0].Path); !bytes.HasPrefix(data, []byte("VHB1")) || c.Files[0].Size != int64(len(data)) {
		t.Error("this is no copy")
	}

	asked, tried := 0, map[string]time.Time{}
	hubs := func() []Remote { asked++; return []Remote{f.Remote} }
	day := func() { // later
		_ = h.keeps(func(list map[string]Kept) {
			one := list["far"]
			one.At -= int64((copyEvery + time.Hour).Seconds())
			list["far"] = one
		})
	}
	h.daily(t.Context(), hubs, tried)
	if asked != 0 {
		t.Error("it was today already")
	}
	day()
	for i := range 20 { // of earlier days
		name := filepath.Join(filepath.Dir(c.Files[0].Path), time.Now().AddDate(0, 0, -1-i).Format(time.DateOnly)+".vhb")
		_ = os.WriteFile(name, []byte("VHB1"), 0o600)
		_ = os.Chtimes(name, time.Now(), time.Now().AddDate(0, 0, -1-i))
	}
	h.daily(t.Context(), hubs, tried)
	if c = list(); len(c.Files) != keepCopies || c.Files[0].Size < 40 || time.Since(time.Unix(c.Hubs["far"].At, 0)) > time.Minute {
		t.Errorf("%+v", c)
	}

	day()
	f.takers = false // the administrator has turned it off in the panel
	h.daily(t.Context(), hubs, map[string]time.Time{"far": time.Now()})
	if list().Hubs["far"].Trouble != nil {
		t.Error("it asks again and again")
	}
	h.daily(t.Context(), hubs, map[string]time.Time{})
	if one := list().Hubs["far"]; one.Trouble == nil || one.Trouble.Text.Ru != "Копии для этого устройства выключены" || one.At == 0 {
		t.Errorf("%+v", one)
	}
	h.asks(t, map[string]any{"do": "forbid", "hub": f.Remote})
	if c = list(); len(c.Hubs) != 0 || len(c.Files) != keepCopies {
		t.Errorf("%+v", c)
	}
	h.refuses(t, "refused", map[string]any{"do": "take", "hub": f.Remote})
	if name := (Remote{URL: "https://[2001:db8::1]:8443/hub"}).folder(); name != "2001_db8__1_8443" {
		t.Error(name)
	}
}
