// Package setup puts a hub on a server that the person has: it looks at the server, repairs what it can, installs the hub
// with the same script that people run by hand (deploy/scripts/install.sh) and a VPN next to it.
package setup

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

type ask struct {
	Do     string
	Access Access
	Wish   Wish
	Text   string
	Fresh  string // password
	Home   bool   // the hub is on the computer of the person, and the server gets only a VPN
}

// Look is what the check has found.
type Look struct {
	Fingerprint string    `json:"fingerprint"` // of the server, comes back with every next request
	Findings    []Finding `json:"findings"`
	Ready       bool      `json:"ready"`             // nothing of the level "stop" is among them
	Country     *Words    `json:"country,omitempty"` // where the server is
	Hub         string    `json:"hub,omitempty"`     // is here already, and works
	Begun       bool      `json:"begun"`             // an installation is here whose end nobody has seen yet: ask for the state
	Sent        string    `json:"sent,omitempty"`    // which copy it is of, see Copy
	Started     bool      `json:"started"`
}

// Do carries out one of these. Passwords stay in the memory: they are not written down here and not told to any log.
//
//	hosters {}               → {"hosters", "countries", "payments"}: where a server can be rented, see hosters.go
//	letter {"text"}          → what the letter of a hosting company tells: {"host", "port", "user", "password"}
//	look   {"access"}        → Look, changes nothing. With "home" it is for a server that gets only a VPN, see home.go
//	renew  {"access", "fresh"} → {} sets a new password where the server wants one at once
//	start  {"access", "wish"}  → Look with "started", the work goes on there by itself. Again goes on from the same place
//	again  {"access"}        → {} goes on from the same place with what was wished the last time
//	state  {"access"}        → State
//	close  {}                  forgets the server
//
// What the person can do something about comes as {"trouble": Trouble}.
func Do(ctx context.Context, text string) (string, error) {
	var a ask
	if err := json.Unmarshal([]byte(text), &a); err != nil {
		return "", errors.New("not JSON") // the text of the error could show a part of a password
	}
	answer, err := do(ctx, a)
	if known := (*Trouble)(nil); errors.As(err, &known) {
		answer, err = map[string]any{"trouble": known}, nil
	}
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(answer)
	return string(out), err
}

func do(ctx context.Context, a ask) (any, error) {
	switch a.Do {
	case "hosters":
		return map[string]any{"hosters": json.RawMessage(hosters), "countries": Countries, "payments": Payments}, nil
	case "letter":
		return Letter(a.Text), nil
	case "close":
		held.drop()
		return map[string]any{}, nil
	case "renew":
		return map[string]any{}, renew(ctx, a.Access, a.Fresh)
	case "look", "start", "again", "state":
	default:
		return nil, errors.New("unknown: " + a.Do)
	}
	ctx, done := context.WithTimeout(ctx, 2*time.Minute)
	defer done()
	if a.Do == "start" {
		if err := a.Wish.check(); err != nil {
			return nil, err
		}
	}
	l, err := held.take(ctx, a.Access)
	if err != nil {
		return nil, err
	}
	switch a.Do {
	case "state":
		return l.state(ctx)
	case "again":
		return map[string]any{}, l.again(ctx)
	}
	out, f, agreed, err := l.look(ctx, a.Home, a.Wish.Agreed)
	if err != nil {
		return nil, err
	}
	if a.Do == "start" && !a.Home && out.Ready && agreed {
		if err := l.start(ctx, f, a.Wish, nil); err != nil {
			return nil, err
		}
		out.Started = true
	}
	return out, nil
}

func (l *line) look(ctx context.Context, home bool, yes []string) (out Look, f facts, agreed bool, err error) {
	said, err := l.script(ctx, unix(lookScript))
	if err != nil {
		return out, nil, false, err
	}
	if f = factsOf(said); f["end"] == "" {
		return out, nil, false, trouble("lost", "")
	}
	out = Look{Fingerprint: l.fingerprint, Ready: true}
	out.Findings, out.Begun, out.Sent = f.findings(!public(l.at), home), !home && f.unfinished(), f["sent"]
	if country, ok := Countries[f["country"]]; ok {
		out.Country = &country
	}
	if f["works"] != "" && !out.Begun && strings.HasPrefix(f["hub"], "https://") {
		out.Hub = f["hub"]
	}
	agreed = true
	for _, one := range out.Findings {
		out.Ready = out.Ready && one.Level != halt
		agreed = agreed && (one.Level != want || slices.Contains(yes, one.Agree))
	}
	return out, f, agreed, nil
}

func renew(ctx context.Context, a Access, fresh string) error {
	if !strongPassword.MatchString(fresh) || fresh == a.Password {
		return trouble("password_refused", "")
	}
	held.drop()
	l, err := open(ctx, a)
	if err != nil {
		return err
	}
	if _, err := l.raw(ctx, "true", nil); err == nil {
		l.close()
		return nil // it wants nothing any more
	}
	err = l.renew(ctx, fresh)
	l.close()
	if err != nil {
		return err
	}
	a.Password = fresh
	for range 3 { // some servers want a rest between two visits
		if err = comes(ctx, a); err == nil {
			return nil
		}
		if known := (*Trouble)(nil); errors.As(err, &known) && slices.Contains([]string{"wrong_password", "password_expired", "stranger"}, known.ID) {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(rest):
		}
	}
	switch known := (*Trouble)(nil); {
	case errors.As(err, &known) && known.ID == "stranger":
		return err
	case errors.As(err, &known) && (known.ID == "wrong_password" || known.ID == "password_expired"):
		return trouble("password_refused", "")
	}
	return trouble("password_unsure", "")
}

var rest = 5 * time.Second

func comes(ctx context.Context, a Access) error {
	l, err := open(ctx, a)
	if err != nil {
		return err
	}
	defer l.close()
	_, err = l.raw(ctx, "true", nil)
	return err
}

// held is the connection to the server between two requests: some servers let in only a few times a minute.
var held holder

type holder struct {
	sync.Mutex
	line *line
	used time.Time
	over *time.Timer
}

const idle = 4 * time.Minute // longer than any request

func (h *holder) take(ctx context.Context, a Access) (*line, error) {
	a = a.usual()
	h.Lock()
	defer h.Unlock()
	if h.line != nil && h.line.access == a {
		if h.line.alive() {
			h.used = time.Now()
			return h.line, nil
		}
	}
	h.forget()
	l, err := open(ctx, a)
	if err != nil {
		return nil, err
	}
	if err := l.rise(ctx); err != nil {
		l.close()
		if known := (*Trouble)(nil); errors.As(err, &known) {
			known.Fingerprint = l.fingerprint // the new password must go to the same server
		}
		return nil, err
	}
	l.access.Fingerprint = l.fingerprint // the next request has it
	h.line, h.used, h.over = l, time.Now(), time.AfterFunc(idle, h.tire)
	return l, nil
}

func (h *holder) tire() {
	h.Lock()
	defer h.Unlock()
	if h.line == nil {
		return
	}
	if left := idle - time.Since(h.used); left > 0 {
		h.over.Reset(left)
		return
	}
	h.forget()
}

func (h *holder) drop() {
	h.Lock()
	defer h.Unlock()
	h.forget()
}

func (h *holder) forget() {
	if h.line != nil {
		h.over.Stop()
		h.line.close()
		h.line = nil
	}
}
