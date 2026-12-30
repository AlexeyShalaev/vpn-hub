package move

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
)

// The screens of all systems speak with this package through one function: {"do": "show"} and so on. There is one code and
// one meeting at a time.
var now struct {
	sync.Mutex
	wait  *Wait
	guest *Guest
	leave context.CancelFunc
}

type ask struct {
	Do     string
	Name   string // of this device
	At     []string
	Gives  bool
	Yes    bool
	Code   string
	Bundle json.RawMessage
}

// Listens tells whether a request opens a port, for the firewall.
func Listens(text string) bool {
	var a ask
	_ = json.Unmarshal([]byte(text), &a)
	return a.Do == "show"
}

// Do carries out one of these:
//
//	show   {"name", "at", "gives"}  → {"code"}, or {"failed"} without a home network
//	next   {}                       → {"name", "bundle"}, waits until somebody has read the code, or {"failed": "closed"}
//	answer {"yes", "bundle"}        → {} or {"failed": "lost"}
//	meet   {"code", "name", "bundle"} → {"name", "bundle"}, waits for the person at the other device, or {"failed"}
//	close  {}                       ends all of it
func Do(text string) (string, error) {
	var a ask
	if err := json.Unmarshal([]byte(text), &a); err != nil {
		return "", err
	}
	answer := map[string]any{}
	switch a.Do {
	case "show":
		closeAll()
		if len(a.At) == 0 {
			a.At = Home()
		}
		wait, err := Show(a.Name, a.At, a.Gives)
		if err != nil {
			return failed(err)
		}
		now.Lock()
		now.wait = wait
		now.Unlock()
		answer["code"] = wait.String()
	case "next":
		now.Lock()
		wait := now.wait
		now.Unlock()
		if wait == nil {
			return failed(ErrClosed)
		}
		guest, err := wait.Next(context.Background())
		if err != nil {
			return failed(err)
		}
		now.Lock()
		now.guest = guest
		now.Unlock()
		answer["name"], answer["bundle"] = guest.Name, guest.Bundle
	case "answer":
		now.Lock()
		guest := now.guest
		now.guest = nil
		now.Unlock()
		if guest == nil {
			return failed(ErrLost)
		}
		if err := guest.Answer(a.Yes, a.Bundle); err != nil {
			return failed(err)
		}
	case "meet":
		call, ok := Read(a.Code)
		if !ok {
			return failed(ErrClosed)
		}
		ctx, leave := context.WithCancel(context.Background())
		defer leave()
		closeAll()
		now.Lock()
		now.leave = leave
		now.Unlock()
		name, bundle, err := Meet(ctx, call, a.Name, a.Bundle)
		if err != nil {
			return failed(err)
		}
		answer["name"], answer["bundle"] = name, bundle
	case "close":
		closeAll()
	default:
		return "", errors.New("unknown: " + a.Do)
	}
	out, err := json.Marshal(answer)
	return string(out), err
}

func closeAll() {
	now.Lock()
	defer now.Unlock()
	if now.wait != nil {
		now.wait.Close()
	}
	if now.guest != nil {
		_ = now.guest.line.Close()
	}
	if now.leave != nil {
		now.leave()
	}
	now.wait, now.guest, now.leave = nil, nil, nil
}

func failed(err error) (string, error) {
	for why, one := range map[string]error{"silent": ErrSilent, "refused": ErrRefused, "lost": ErrLost, "closed": ErrClosed} {
		if errors.Is(err, one) {
			return `{"failed":"` + why + `"}`, nil
		}
	}
	return "", err
}
