package move

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func inside(t *testing.T) {
	OneComputer = true
	t.Cleanup(func() { OneComputer = false })
}

func show(t *testing.T, gives bool) *Wait {
	t.Helper()
	w, err := Show("Living room", []string{"127.0.0.1"}, gives)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	return w
}

type outcome struct {
	from, got string
	err       error
}

func meet(ctx context.Context, code, bundle string) <-chan outcome {
	out := make(chan outcome, 1)
	call, _ := Read(code)
	go func() {
		from, got, err := Meet(ctx, call, "Pixel\n8", json.RawMessage(bundle))
		out <- outcome{from, string(got), err}
	}()
	return out
}

func next(t *testing.T, w *Wait) *Guest {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	guest, err := w.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return guest
}

func TestTheOneThatShowsTheCodeGets(t *testing.T) {
	inside(t)
	w := show(t, false)
	came := meet(t.Context(), w.String(), `{"own": 1}`)
	guest := next(t, w)
	if guest.Name != "Pixel 8" || string(guest.Bundle) != `{"own":1}` {
		t.Fatalf("%q brings %s", guest.Name, guest.Bundle)
	}
	if err := guest.Answer(true, nil); err != nil {
		t.Fatal(err)
	}
	if got := <-came; got != (outcome{"Living room", "", nil}) {
		t.Fatal(got)
	}
}

func TestTheOneThatShowsTheCodeGives(t *testing.T) {
	inside(t)
	w, large := show(t, true), `"`+strings.Repeat("k", 1<<20)+`"`
	came := meet(t.Context(), w.String(), "")
	guest := next(t, w)
	if guest.Bundle != nil {
		t.Fatalf("brings %s", guest.Bundle)
	}
	if err := guest.Answer(true, json.RawMessage(large)); err != nil {
		t.Fatal(err)
	}
	if got := <-came; got.err != nil || got.got != large {
		t.Fatal(got.err, len(got.got))
	}
}

func TestNoIsNo(t *testing.T) {
	inside(t)
	w := show(t, true)
	came := meet(t.Context(), w.String(), "")
	if err := next(t, w).Answer(false, json.RawMessage(`"secret"`)); err != nil {
		t.Fatal(err)
	}
	if got := <-came; !errors.Is(got.err, ErrRefused) || got.got != "" {
		t.Fatal(got)
	}
	if got := <-meet(t.Context(), w.String(), ""); !errors.Is(got.err, ErrSilent) {
		t.Fatal("the code works once more:", got)
	}
}

func TestWhoLeavesGetsNothing(t *testing.T) {
	inside(t)
	w := show(t, true)
	ctx, leave := context.WithCancel(t.Context())
	came := meet(ctx, w.String(), "")
	guest := next(t, w)
	leave()
	if got := <-came; !errors.Is(got.err, ErrLost) {
		t.Fatal(got)
	}
	time.Sleep(100 * time.Millisecond)
	if err := guest.Answer(true, json.RawMessage(`"secret"`)); !errors.Is(err, ErrLost) {
		t.Fatal(err)
	}
}

func TestOnlyTheKeyOpens(t *testing.T) {
	inside(t)
	w := show(t, true)
	call, _ := Read(w.String())
	call.key = []byte("another key 1234")
	if _, _, err := Meet(t.Context(), call, "Stranger", nil); !errors.Is(err, ErrSilent) {
		t.Fatal(err)
	}
	// nor without any certificate
	conn, err := tls.Dial("tcp4", call.at[0], &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // that is the test
	if err == nil {
		_ = newLine(conn).say(message{Name: "Stranger"})
		if said, err := newLine(conn).hear(time.Second); err == nil {
			t.Fatal("the stranger hears", said)
		}
	}
	// and who says nothing does not stand in the way
	quiet, err := net.Dial("tcp4", call.at[0])
	if err != nil {
		t.Fatal(err)
	}
	defer quiet.Close()
	came := meet(t.Context(), w.String(), "")
	if err := next(t, w).Answer(true, json.RawMessage(`"keys"`)); err != nil {
		t.Fatal(err)
	}
	if got := <-came; got.got != `"keys"` {
		t.Fatal(got)
	}
}

// Two devices that both give, or both wait, have nothing to say to each other.
func TestTheSameWishOnBothSides(t *testing.T) {
	inside(t)
	w := show(t, false)
	if got := <-meet(t.Context(), w.String(), ""); !errors.Is(got.err, ErrLost) {
		t.Fatal(got)
	}
	came := meet(t.Context(), w.String(), `{}`)
	_ = next(t, w).Answer(true, nil)
	if got := <-came; got.err != nil {
		t.Fatal("the code is spent:", got.err)
	}
}

func TestACodeIsReadBack(t *testing.T) {
	code := Call{Name: "Телевизор & кухня", Gives: true, at: []string{"192.168.1.5:40000", "10.0.0.2:40000"}, key: []byte("0123456789abcdef")}
	for _, text := range []string{code.String(), " " + strings.Replace(code.String(), Page+"#", link, 1) + "\n"} {
		if got, ok := Read(text); !ok || got.String() != code.String() || got.Name != code.Name || !got.Gives {
			t.Errorf("%s: %+v", text, got)
		}
	}
	good := code.String()
	for what, text := range map[string]string{
		"another page":    strings.Replace(good, "move/", "tv/", 1),
		"the internet":    strings.NewReplacer("192.168.1.5", "8.8.8.8", "10.0.0.2", "1.1.1.1").Replace(good),
		"a name":          strings.NewReplacer("192.168.1.5", "router.lan", "10.0.0.2", "router.lan").Replace(good),
		"a system's port": strings.ReplaceAll(good, "40000", "22"),
		"a short key":     Page + "#a=192.168.1.5%3A40000&k=MDEy",
		"no key":          Page + "#a=192.168.1.5%3A40000",
		"nothing":         "",
	} {
		if _, ok := Read(text); ok {
			t.Error(what, "is taken:", text)
		}
	}
	if got, _ := Read(Page + "#k=MDEyMzQ1Njc4OWFiY2RlZg&a=192.168.1.5%3A40000&n=" + strings.Repeat("я%00", 60)); got.Name != strings.Repeat("я", longestName) {
		t.Errorf("a long name: %q", got.Name)
	}
}

func TestThroughOneFunction(t *testing.T) {
	inside(t)
	do := func(ask string) (answer struct {
		Code, Name, Failed string
	}) {
		t.Helper()
		text, err := Do(ask)
		if err != nil {
			t.Error(ask, err)
		}
		_ = json.Unmarshal([]byte(text), &answer)
		return answer
	}
	if got := do(`{"do": "show", "at": ["8.8.8.8"]}`); got.Failed != "silent" {
		t.Fatal("no home network:", got)
	}
	shown := do(`{"do": "show", "name": "Computer", "at": ["127.0.0.1"], "gives": true}`)
	// the other device is another program
	came := meet(t.Context(), shown.Code, "")
	if got := do(`{"do": "next"}`); got.Name != "Pixel 8" {
		t.Fatal(got)
	}
	if got := do(`{"do": "answer", "yes": true, "bundle": {"own": []}}`); got.Failed != "" {
		t.Fatal(got)
	}
	if got := <-came; got.got != `{"own":[]}` {
		t.Fatal(got)
	}

	do(`{"do": "show", "at": ["127.0.0.1"]}`)
	waits := make(chan string)
	go func() { waits <- do(`{"do": "next"}`).Failed }()
	do(`{"do": "close"}`)
	if got := <-waits; got != "closed" {
		t.Fatal(got)
	}

	w := show(t, false)
	code, _ := json.Marshal(w.String())
	met := make(chan string)
	go func() {
		met <- do(`{"do": "meet", "name": "Computer", "code": ` + string(code) + `, "bundle": {}}`).Failed
	}()
	next(t, w)
	do(`{"do": "close"}`)
	if got := <-met; got != "lost" {
		t.Fatal(got)
	}
	if _, err := Do(`{"do": "dance"}`); err == nil {
		t.Fatal("an unknown one")
	}
}
