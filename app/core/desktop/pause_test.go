package desktop

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

// clocks are those of a computer: the one that people set, and the one that runs since the start.
type clocks struct{ wall, up time.Duration }

func (c *clocks) pass(d time.Duration) { c.wall, c.up = c.wall+d, c.up+d }

func setClocks(t *testing.T) *clocks {
	c, begin := &clocks{up: time.Hour}, time.Now()
	wallClock, uptime = func() time.Time { return begin.Add(c.wall) }, func() time.Duration { return c.up }
	t.Cleanup(func() { wallClock, uptime = time.Now, sinceStart })
	return c
}

func TestNobodyMakesAPauseLonger(t *testing.T) {
	for name, one := range map[string]struct {
		happens func(c *clocks)
		want    time.Duration
	}{
		"nothing":               {func(c *clocks) { c.pass(5 * time.Minute) }, 10 * time.Minute},
		"the end":               {func(c *clocks) { c.pass(15 * time.Minute) }, 0},
		"slept through the end": {func(c *clocks) { c.pass(9 * time.Hour) }, 0},
		"the clock is set back": {func(c *clocks) { c.pass(5 * time.Minute); c.wall -= 3 * time.Hour }, 10 * time.Minute},
		"the clock is set on":   {func(c *clocks) { c.wall += 3 * time.Hour }, 0},
		"a restart":             {func(c *clocks) { c.wall += 5 * time.Minute; c.up = time.Minute }, 10 * time.Minute},
		"a restart, much later": {func(c *clocks) { c.wall += 9 * time.Hour; c.up = time.Minute }, 0},
		"a restart, and the clock has gone wrong": {func(c *clocks) { c.wall -= 3 * time.Hour; c.up = time.Minute }, 0},
	} {
		c := setClocks(t)
		p := newPause(15 * time.Minute)
		one.happens(c)
		if left := max(0, p.left()); left != one.want {
			t.Errorf("%s: %s left, not %s", name, left, one.want)
		}
		if shown := time.UnixMilli(p.until()).Sub(wallClock()); one.want > 0 && (shown-one.want).Abs() > 2*time.Second {
			t.Errorf("%s: the person reads that it ends in %s", name, shown)
		}
	}
}

func TestAPauseOpensTheInternetOnlyForItsTime(t *testing.T) {
	closed, c := watchLock(t), setClocks(t)
	v := opened(t, "https://hub.example.com")
	refused, starts := error(nil), 0
	startDesktop = func(string, string, string) error { starts++; return refused }
	startPauses = nil
	t.Cleanup(func() { startDesktop = core.StartDesktop })
	for name, text := range map[string]string{"state": lockedState, "profile-h1": `{"profile": ` + profile + `}`} { // autoStart is false there
		if err := v.store.Write(name, text); err != nil {
			t.Fatal(err)
		}
	}
	pause := func() {
		t.Helper()
		if _, err := v.Handle("pause", []byte("900")); err != nil {
			t.Fatal(err)
		}
	}
	is := func(what, state string, closedNow, paused bool) {
		t.Helper()
		for started := time.Now(); ; time.Sleep(20 * time.Millisecond) { // the service looks at the clock now and then
			now, _ := v.now()
			if now == state && *closed == closedNow && (v.pausedNow() != nil) == paused && strings.Contains(v.status(), `"pause"`) == paused {
				return
			}
			if time.Since(started) > 5*time.Second {
				t.Fatalf("%s: closed is %v, %s", what, *closed, v.status())
			}
		}
	}
	// next is the service after a restart. The one before has crashed when it was not closed.
	next := func(what string, wantClosed bool) {
		t.Helper()
		v.mu.Lock()
		v.paused, v.wanted = nil, true // the one before does nothing any more
		v.mu.Unlock()
		var err error
		if v, err = Open(dirOf(v), "1.2.3"); err != nil {
			t.Fatal(err)
		}
		if *closed != wantClosed {
			t.Errorf("%s: at the start closed is %v", what, *closed)
		}
		v.Resume()
	}

	if _, err := v.Handle("pause", []byte("900")); err == nil {
		t.Error("a pause of a VPN that is off")
	}
	v.start()
	is("on", on, true, false)
	pause()
	is("a pause", off, false, true)
	c.pass(14 * time.Minute)
	time.Sleep(2 * pauseTick)
	is("nearly over", off, false, true)
	c.pass(time.Minute)
	is("over", on, true, false)
	if savedPause(&v.store) != nil {
		t.Error("the pause is not forgotten")
	}

	pause()
	pause() // once more: another end, one return
	before := starts
	c.pass(time.Hour)
	is("over, the clock has jumped", on, true, false)
	if time.Sleep(2 * pauseTick); starts != before+1 {
		t.Error("connected so many times:", starts-before)
	}

	pause()
	v.start()
	is("the person does not wait", on, true, false)
	pause()
	v.stop()
	is("the person does not want it back", off, false, false)
	c.pass(time.Hour)
	next("after the switch", false)
	is("still off", off, false, false)

	v.start()
	pause()
	next("a crash", false)
	is("the pause goes on", off, false, true)
	c.pass(time.Hour)
	is("over after a crash", on, true, false)
	pause()
	c.pass(time.Hour)
	next("a crash through the end", true)
	is("on again", on, true, false)

	pause()
	v.Close()
	if !*closed {
		t.Error("nobody would close the internet at the end of the pause")
	}
	next("a restart of the service", false)
	is("the pause goes on", off, false, true)

	*closed = false // the power was cut, and the computer starts
	if err := LockAtStart(dirOf(v)); err != nil || *closed {
		t.Error("closed while the pause lasts", err)
	}
	c.wall, c.up = c.wall+time.Hour, time.Second
	v.mu.Lock()
	v.paused = nil
	v.mu.Unlock()
	if err := LockAtStart(dirOf(v)); err != nil || !*closed {
		t.Error("open after the end of the pause", err)
	}
	next("and the service", true)
	is("on after the start", on, true, false)

	pause()
	refused = errors.New("no network yet")
	c.pass(time.Hour)
	is("not at once", off, true, false)
	if !v.isBroken() {
		t.Error("it does not try again")
	}
	refused = nil
	time.Sleep(6 * time.Second) // see keepFresh
	is("then", on, true, false)

	pause()
	if err := OpenInternet(dirOf(v)); err != nil || savedPause(&v.store) != nil {
		t.Error("the way out leaves the pause", err)
	}
}

func TestAPauseFromATerminal(t *testing.T) {
	pc := newComputer(t)
	pc.expect(pc.run(1, "pause", "15m"), "off already")
	pc.run(0, "on")
	for _, wrong := range []string{"soon", "15", "5s", "25h", "-1h"} {
		pc.run(2, "pause", wrong)
	}
	at := time.Now().Add(time.Hour).Format("15:04")
	pc.expect(pc.run(0, "pause", "1h"), "paused until "+at, "vpnhub on")
	got := pc.json(3)
	until, _ := got["pausedUntil"].(string)
	if end, err := time.Parse(time.RFC3339, until); err != nil || time.Until(end) < 59*time.Minute || got["state"] != "off" || got["working"] != false || got["problem"] != nil {
		t.Error(got, err)
	}
	pc.expect(pc.run(0, "pause"), "paused until ") // a shorter one
	pc.io.Language = "ru"
	pc.expect(pc.run(3), "VPN на паузе до ")
	pc.io.Language = ""
	pc.expect(pc.run(0, "on"), "Амстердам")
	if got := pc.json(0); got["pausedUntil"] != nil {
		t.Error(got)
	}
	pc.run(0, "pause")
	if got := pc.json(0, "off"); got["pausedUntil"] != nil {
		t.Error(got)
	}
	pc.expect(pc.run(0, "__complete", "pause", ""), "15m\n1h\n")
}
