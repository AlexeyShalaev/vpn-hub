package athome

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// Tests make them shorter.
var (
	glance     = 2 * time.Second  // how often the wish of the person is looked at
	wait       = 30 * time.Minute // after a failure, before the next try without the person
	checkEvery = 12 * time.Hour   // for a new version
	goodbye    = 90 * time.Second // for the database to put everything on the disk
	steady     = 10 * time.Minute // a hub that has worked for so long gets all its tries back
)

// Keep looks after the hub while the program that calls it runs. Several of them may: one keeps the hub, and when it goes,
// another takes over.
func (h *Home) Keep(ctx context.Context) {
	for ctx.Err() == nil {
		if h.wanted().text != off {
			if free, err := h.lock(); err == nil {
				h.keep(ctx)
				free()
			}
		}
		pause(ctx, glance)
	}
}

// lock is of the one that keeps the hub.
func (h *Home) lock() (free func(), err error) { return h.hold("lock") }

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// changed waits until the person wants something else than was wanted, or the time is over.
func (h *Home) changed(ctx context.Context, was wish, d time.Duration) {
	for over := time.Now().Add(d); ctx.Err() == nil && time.Now().Before(over) && h.wanted() == was; {
		pause(ctx, glance)
	}
}

// keep installs the hub and runs it until the person wants it off.
func (h *Home) keep(ctx context.Context) {
	var last *setup.Trouble // of the new version that did not start, the old one runs with it
	tries := 0
	for ctx.Err() == nil {
		now := h.wanted()
		if now.text == off {
			break
		}
		s, err := h.settings()
		if err != nil {
			last = known(err, "secrets")
			h.tell(State{Stage: "trouble", Trouble: last})
			h.changed(ctx, now, wait)
			continue
		}
		if now.text == update || s.Version == "" {
			err := h.install(ctx, &s)
			if now.text == update && h.wanted() == now {
				_ = h.want(on)
				now = h.wanted()
			}
			last = nil
			if err != nil && ctx.Err() == nil {
				last = known(err, "load")
				if s.Version == "" {
					h.tell(State{Stage: "trouble", Trouble: last})
					h.changed(ctx, now, wait)
					continue
				}
			}
		}
		since := time.Now()
		bad := h.run(ctx, &s, now, last)
		if ctx.Err() != nil || bad == nil { // the person wants something else
			tries, last = 0, nil
			continue
		}
		switch tries++; {
		case time.Since(since) > steady:
			tries = 0
		case bad.ID == "port" && tries < 8:
			if tries < 4 { // most likely our own hub, that is still going
				pause(ctx, glance)
				continue
			}
			s.Port = freshPort()
			_ = h.save(s)
		case s.Before != "" && tries > 1: // the second time in a row: it is not by chance
			if err := h.back(&s); err != nil {
				bad = known(err, "base")
				break
			}
			last, tries = trouble("update", bad.Said), 0
		case tries > 2 || bad.ID == "path":
			tries = 0
			h.tell(State{Stage: "trouble", Version: s.Version, Trouble: bad})
			h.changed(ctx, now, wait)
		}
	}
	state := h.State()
	h.tell(State{Stage: "off", Version: state.Version, Newer: state.Newer})
}

// back returns to the program before the new one, with the data as it was.
func (h *Home) back(s *settings) error {
	data, before, mark := h.path("home/data"), h.path("home/data.before"), h.path("home/data.before.for")
	if version, err := os.ReadFile(mark); err == nil && strings.TrimSpace(string(version)) == s.Version {
		failed := h.path("home/data.failed")
		if err := errors.Join(os.RemoveAll(failed), rename(data, failed), rename(before, data), os.Remove(mark)); err != nil {
			return err
		}
		_ = os.RemoveAll(failed)
	}
	s.Version, s.Before = s.Before, ""
	return h.save(*s)
}

// run is one life of the hub. It tells why it ended when nobody wanted that.
func (h *Home) run(ctx context.Context, s *settings, was wish, last *setup.Trouble) *setup.Trouble {
	state := State{Stage: "starting", Version: s.Version, Newer: h.State().Newer, Trouble: last}
	if s.Before != "" {
		state.Newer = ""
	}
	h.tell(state)
	plan, _ := json.Marshal(map[string]any{
		"home": h.path("home"), "database": s.Database, "master": s.Master, "entry": s.Entry, "port": s.Port,
	})
	command, err := h.python(s.Version, filepath.Join(h.program(s.Version), "keeper.py"))
	if err != nil {
		return trouble("hub", err.Error())
	}
	in, err := command.StdinPipe()
	if err != nil {
		return trouble("hub", err.Error())
	}
	out, err := command.StdoutPipe()
	if err != nil {
		return trouble("hub", err.Error())
	}
	if err := command.Start(); err != nil {
		return trouble("hub", err.Error())
	}
	_, _ = in.Write(append(plan, '\n'))

	said := make(chan map[string]string)
	go func() {
		defer close(said)
		lines := bufio.NewScanner(out)
		for lines.Scan() {
			var one map[string]string
			if json.Unmarshal(lines.Bytes(), &one) == nil {
				said <- one
			}
		}
		_, _ = io.Copy(io.Discard, out)
	}()
	defer func() {
		_ = in.Close()
		slow := time.AfterFunc(goodbye, func() { _ = command.Process.Kill() })
		defer slow.Stop()
		for range said { // it says nothing more, and the end of its output is its end
		}
		_ = command.Wait()
	}()

	look, check, found := time.NewTicker(glance), time.NewTimer(checkEvery), make(chan string, 1)
	defer look.Stop()
	defer check.Stop()
	version := s.Version
	search := func() {
		build, err := newest(ctx, version)
		switch {
		case err == nil && build != nil:
			found <- build.Version
		case err == nil:
			found <- ""
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-look.C:
			if h.wanted() != was {
				return nil
			}
		case <-check.C:
			check.Reset(checkEvery)
			go search()
		case state.Newer = <-found:
			h.tell(state)
		case one, ok := <-said:
			switch {
			case !ok:
				return trouble("hub", h.tail("home/hub.log"))
			case one["trouble"] != "":
				return trouble(one["trouble"], readable(one["words"]))
			case one["step"] == "ready":
				state.Stage, state.Step, state.URL = "ready", "", h.url(*s)
				if s.Before != "" { // it works, there is no way back any more
					s.Before = ""
					if err := h.save(*s); err != nil {
						return known(err, "hub")
					}
				}
				h.tell(state)
				go h.tidy(*s)
				go search()
			default:
				state.Step = one["step"]
				h.tell(state)
			}
		}
	}
}

func (h *Home) tail(name string) string {
	text, _ := os.ReadFile(h.path(name))
	return readable(string(text[max(0, len(text)-1500):]))
}

// python is a command of the Python that came with a hub. It sees nothing of what this program has got from the system about
// other databases and hubs.
func (h *Home) python(version string, args ...string) (*exec.Cmd, error) {
	program := filepath.Join(h.program(version), "python", "python.exe")
	if runtime.GOOS != "windows" {
		found, _ := filepath.Glob(filepath.Join(h.program(version), "python", "bin", "python3.*"))
		if len(found) == 0 {
			return nil, errors.New("the hub is not whole")
		}
		program = found[0]
	}
	command := exec.Command(program, append([]string{"-I", "-X", "utf8"}, args...)...)
	command.Dir = h.program(version)
	command.Env = slices.DeleteFunc(os.Environ(), func(one string) bool {
		name, _, _ := strings.Cut(strings.ToUpper(one), "=")
		return strings.HasPrefix(name, "VPNHUB_") || strings.HasPrefix(name, "PG") || strings.HasPrefix(name, "PYTHON") ||
			name == "DATABASE_URL" || name == "PORT"
	})
	alone(command)
	return command, nil
}
