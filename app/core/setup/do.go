// Package setup puts a hub on a server that the person has: it looks at the server, repairs what it can, installs the hub
// with the same script that people run by hand (deploy/scripts/install.sh) and a VPN next to it.
package setup

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"
)

type ask struct {
	Do     string
	Access Access
	Wish   Wish
	Text   string
	Fresh  string // password
}

// Look is what the check has found.
type Look struct {
	Fingerprint string    `json:"fingerprint"` // of the server, comes back with every next request
	Findings    []Finding `json:"findings"`
	Ready       bool      `json:"ready"`             // nothing of the level "stop" is among them
	Country     *Words    `json:"country,omitempty"` // where the server is
	Hub         string    `json:"hub,omitempty"`     // is here already, and works
	Started     bool      `json:"started"`
}

// Do carries out one of these. Passwords stay in the memory: they are not written down here and not told to any log.
//
//	hosters {}               → {"hosters", "countries", "payments"}: where a server can be rented, see hosters.go
//	letter {"text"}          → what the letter of a hosting company tells: {"host", "port", "user", "password"}
//	look   {"access"}        → Look, changes nothing
//	renew  {"access", "fresh"} → {} sets a new password where the server wants one at once
//	start  {"access", "wish"}  → Look with "started", the work goes on there by itself. Again goes on from the same place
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
	case "look", "start", "state":
	default:
		return nil, errors.New("unknown: " + a.Do)
	}
	if a.Do == "start" {
		if err := a.Wish.check(); err != nil {
			return nil, err
		}
	}
	l, err := held.take(ctx, a.Access)
	if err != nil {
		return nil, err
	}
	if a.Do == "state" {
		return l.state(ctx)
	}
	said, err := l.script(ctx, unix(lookScript))
	if err != nil {
		return nil, err
	}
	f := factsOf(said)
	if f["end"] == "" {
		return nil, trouble("lost", "")
	}
	out := Look{Fingerprint: l.fingerprint, Findings: f.findings(!public(l.at)), Ready: true}
	if country, ok := Countries[f["country"]]; ok {
		out.Country = &country
	}
	if f["works"] != "" {
		out.Hub = f["hub"]
	}
	agreed := true
	for _, one := range out.Findings {
		out.Ready = out.Ready && one.Level != halt
		agreed = agreed && (one.Level != want || slices.Contains(a.Wish.Agreed, one.ID))
	}
	if a.Do == "start" && out.Ready && agreed {
		if err := l.start(ctx, f, a.Wish); err != nil {
			return nil, err
		}
		out.Started = true
	}
	return out, nil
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
	if l, err = open(ctx, a); err != nil {
		return trouble("password_refused", "")
	}
	defer l.close()
	if _, err := l.raw(ctx, "true", nil); err != nil {
		return trouble("password_refused", "")
	}
	return nil
}

// held is the connection to the server between two requests: some servers let in only a few times a minute.
var held holder

type holder struct {
	sync.Mutex
	line *line
	over *time.Timer
}

const idle = 2 * time.Minute

func (h *holder) take(ctx context.Context, a Access) (*line, error) {
	a = a.usual()
	h.Lock()
	defer h.Unlock()
	if h.line != nil && h.line.access == a {
		if _, _, err := h.line.client.SendRequest("keepalive@openssh.com", true, nil); err == nil {
			h.over.Reset(idle)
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
		return nil, err
	}
	l.access.Fingerprint = l.fingerprint // the next request has it
	h.line, h.over = l, time.AfterFunc(idle, h.drop)
	return l, nil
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
