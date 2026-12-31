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

	Hub           Remote
	Password, Key string // of the panel, and what opens the copy
	Copy          string // a file
	Name          string // of this computer
	URL           string
	Sent          string // see Place
	Sure          bool   // the person has been asked
}

// Do carries out one of these for the window and for the command line:
//
//	state  {}             → State
//	start  {}             → {} the hub is to run from now on, whenever the app is open. One that has moved wants "sure"
//	stop   {}             → {}
//	update {}             → {} to the version in State.Newer
//	open   {"to"}         → {"url"} opens a page of the panel, once and within a minute
//	ask    {"method", "path", "body", "language"} → Answer, a request to the hub in the name of its owner
//	key    {}             → {"key"} opens the copies of the hub anywhere else
//	add    {"access", "wish"} → {} gets a server ready and puts a VPN there, see setup.Add
//	added  {}             → setup.State, how far that is
//	remove {}             → {} the hub with all its data
//
// and of these, that move a hub and keep its copies:
//
//	here   {"hub", "password", "key", "name"} → {} the hub of that server works on this computer from now on
//	here   {"copy", "key"}  → {} the same with a copy. "sure" takes the place of the hub that is here
//	back   {"hub", "password"} → {} returns it to the server that it came from, "hub" has its key
//	moving {}               → setup.State, how far one of these is, and the new address in the end
//	away   {"access", "wish"} → setup.Look with "started", puts this hub on a server. The rest is seen with setup.Do
//	away   {"access", "wish", "copy", "key"} → the same with a copy
//	gone   {"url", "sent"}  → {} that has come to its end, "sent" is from setup.State or setup.Look
//	stay   {"access", "hub"} → {} calls a move off, also one that was cut off. "sure" does not ask the server
//	copies {}               → Copies
//	allow  {"hub", "password"} → {} a copy every day from now on, the first one at once
//	forbid {"hub"}          → {}
//	take   {"hub"}          → {} a copy now
//	opens  {"copy", "key"}  → {"version", "sent"} whether the key fits, the version of the hub that has made the copy, and
//	                          how a server calls that copy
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
		return nothing, h.start(a.Sure)
	case "stop":
		return nothing, h.want(off)
	case "update":
		return nothing, h.renew()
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
	case "here":
		return nothing, h.here(a)
	case "back":
		return nothing, h.goBack(a)
	case "moving":
		return h.moves(), nil
	case "away":
		return h.away(ctx, a)
	case "gone":
		return nothing, h.arrived(a.URL, a.Sent)
	case "stay":
		return nothing, h.stay(ctx, a)
	case "copies":
		return Copies{Folder: h.copies(), Hubs: h.kept(), Files: h.files("*")}, nil
	case "allow":
		return nothing, h.allow(ctx, a.Hub, a.Password, a.Language)
	case "forbid":
		return nothing, h.forbid(ctx, a.Hub, a.Language)
	case "opens":
		data, err := os.ReadFile(a.Copy)
		if err != nil {
			return nil, trouble("copy_file", "")
		}
		key := strings.TrimSpace(a.Key)
		version, err := opens(data, key)
		return map[string]string{"version": version, "sent": setup.Copy{Data: data, Master: key}.Name()}, err
	case "take":
		return nothing, h.take(ctx, a.Hub, a.Language)
	}
	return nil, errors.New("unknown: " + a.Do)
}

// start turns the hub on. One that has moved starts here again only when the person is sure that the other one is gone.
func (h *Home) start(sure bool) error {
	free, err := h.mine()
	if err != nil {
		return err
	}
	defer free()
	p, err := h.where()
	switch {
	case err != nil:
		return err
	case p.Host != "" || p.Comes:
		return trouble("leaving", "")
	case p.To != "" && !sure:
		return trouble("moved", "")
	case p.To != "":
		if err := h.settle(Place{From: p.To}); err != nil {
			return err
		}
	}
	if state := h.State(); h.wanted().text == on && state.Kept && state.Stage != "trouble" {
		return nil // it runs or is on the way, a new wish would begin from the start
	}
	return h.want(on)
}

// renew gets the newest version.
func (h *Home) renew() error {
	free, err := h.mine()
	if err != nil {
		return err
	}
	defer free()
	switch p, err := h.where(); {
	case err != nil:
		return err
	case p.Host != "" || p.Comes:
		return trouble("leaving", "")
	case p.To != "":
		return trouble("moved", "")
	}
	return h.want(update)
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
	done, err := h.mine()
	if err != nil {
		return err
	}
	defer done()
	if p, err := h.where(); err == nil && (p.Host != "" || p.Comes) {
		return trouble("leaving", "") // what is here may be all there is
	}
	free, err := h.letGo()
	if err != nil {
		return err
	}
	all, err := os.ReadDir(h.Dir)
	for _, one := range all {
		if one.Name() != "lock" && one.Name() != "moving" {
			err = errors.Join(err, h.clear(one.Name()))
		}
	}
	free()
	done()
	return errors.Join(err, h.clear(""))
}

// letGo turns the hub off and takes the place of the one that keeps it.
func (h *Home) letGo() (free func(), err error) {
	if err := h.want(off); err != nil {
		return nil, err
	}
	for over := time.Now().Add(goodbye + glance); ; time.Sleep(glance / 4) {
		if free, err = h.lock(); err == nil || time.Now().After(over) {
			return free, err
		}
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
