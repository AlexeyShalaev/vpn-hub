package athome

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

type ask struct {
	Do                     string
	To                     string
	Method, Path, Language string
	Body                   json.RawMessage
	Access                 setup.Access
	Wish                   setup.Wish
}

// Do carries out one of these for the window and for the command line:
//
//	state  {}             → State
//	start  {}             → {} the hub is to run from now on, whenever the app is open
//	stop   {}             → {}
//	update {}             → {} to the version in State.Newer
//	open   {"to"}         → {"url"} opens a page of the panel, once and within a minute
//	ask    {"method", "path", "body", "language"} → Answer, a request to the hub in the name of its owner
//	key    {}             → {"key"} opens the copies of the hub anywhere else
//	add    {"access", "wish"} → {} gets a server ready and puts a VPN there, see setup.Add
//	added  {}             → setup.State, how far that is
//	remove {}             → {} the hub with all its data
//
// What the person can do something about comes as {"trouble": setup.Trouble}.
func Do(ctx context.Context, text string) (string, error) {
	h, err := Of()
	if err != nil {
		return "", err
	}
	return h.Do(ctx, text)
}

func (h *Home) Do(ctx context.Context, text string) (string, error) {
	var a ask
	if err := json.Unmarshal([]byte(text), &a); err != nil {
		return "", errors.New("not JSON") // the text of the error could show a part of a password
	}
	answer, err := h.do(ctx, a)
	if known := (*setup.Trouble)(nil); errors.As(err, &known) {
		answer, err = map[string]any{"trouble": known}, nil
	}
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(answer)
	return string(out), err
}

func (h *Home) do(ctx context.Context, a ask) (any, error) {
	nothing := map[string]any{}
	switch a.Do {
	case "state":
		return h.State(), nil
	case "start":
		if state := h.State(); h.wanted().text == on && state.Kept && state.Stage != "trouble" {
			return nothing, nil // it runs or is on the way, a new wish would begin from the start
		}
		return nothing, h.want(on)
	case "stop":
		return nothing, h.want(off)
	case "update":
		return nothing, h.want(update)
	case "remove":
		return nothing, h.remove()
	case "open":
		link, err := h.link(a.To)
		return map[string]string{"url": link}, err
	case "ask":
		return h.ask(ctx, cmp.Or(a.Method, "GET"), a.Path, a.Body, a.Language)
	case "key":
		s, err := h.settings()
		if err != nil {
			return nil, known(err, "secrets")
		}
		return map[string]string{"key": s.Master}, nil
	case "add":
		return nothing, h.add(a.Access, a.Wish)
	case "added":
		return h.added(), nil
	}
	return nil, errors.New("unknown: " + a.Do)
}

// clear deletes a file or a folder. Windows keeps programs a little longer than they run.
func (h *Home) clear(name string) error {
	err := os.RemoveAll(h.path(name))
	for left := 100; err != nil && left > 0 && runtime.GOOS == "windows"; left-- {
		time.Sleep(100 * time.Millisecond)
		err = os.RemoveAll(h.path(name))
	}
	return err
}

// remove leaves nothing of the hub. The one that keeps it has to let it go first.
func (h *Home) remove() error {
	if err := h.want(off); err != nil {
		return err
	}
	for over := time.Now().Add(goodbye + glance); ; time.Sleep(glance / 4) {
		free, err := h.lock()
		if err != nil {
			if time.Now().After(over) {
				return err
			}
			continue
		}
		all, err := os.ReadDir(h.Dir)
		for _, one := range all {
			if one.Name() != "lock" {
				err = errors.Join(err, h.clear(one.Name()))
			}
		}
		free()
		return errors.Join(err, h.clear(""))
	}
}

func (h *Home) add(access setup.Access, wish setup.Wish) error {
	ctx, stop := context.WithTimeout(context.Background(), time.Hour)
	place, cookie, err := h.enter(ctx, true, wish.Language)
	if err != nil {
		stop()
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.adding != nil && h.adding.Running {
		stop()
		return nil // it goes on
	}
	h.adding = &setup.State{Running: true}
	tell := func(state setup.State) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.adding = &state
	}
	hub := setup.Hub{Address: strings.TrimPrefix(place, "http://"), Cookie: cookie, Run: h.script}
	go func() {
		defer stop()
		err := setup.Add(ctx, hub, access, wish, tell)
		h.mu.Lock()
		defer h.mu.Unlock()
		h.adding.Running = false
		if err != nil {
			h.adding.Trouble = known(err, "hub")
		}
	}()
	return nil
}

func (h *Home) added() setup.State {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.adding == nil {
		return setup.State{}
	}
	return *h.adding
}

// script runs a Python program next to the hub.
func (h *Home) script(ctx context.Context, program string, environment []string, in io.Reader, line func(string)) error {
	s, err := h.settings()
	if err != nil {
		return err
	}
	command, err := h.python(s.Version, "-c", program)
	if err != nil {
		return err
	}
	command.Env = append(command.Env, environment...)
	command.Stdin = in
	out, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return err
	}
	over := context.AfterFunc(ctx, func() { _ = command.Process.Kill() })
	defer over()
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		line(lines.Text())
	}
	return command.Wait()
}
