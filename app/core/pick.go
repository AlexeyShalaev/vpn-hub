package core

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// When no connection works with its usual settings although the internet is there, the app tries a few others by itself,
// see variants.go. A filter counts what it does not let through, so this is slow on purpose: one try at a time, a pause
// for the address after each of them, and the programs wait at the door meanwhile. It ends with the first settings that load
// something, or rests for hours. They are kept for this network, see picked.go. What works with its usual settings always
// comes first.

// Tests have no time for these.
var (
	tryPause    = 30 * time.Second  // between two tries at one address
	freezePause = 130 * time.Second // the same after a freeze: a filter that has counted holds an address for two minutes
	// what has worked in this network gets so long to come back: a restart of a server and a freeze are shorter
	outage = 3 * time.Minute
	// how long a variant that has not worked is left alone in this network
	variantRests = []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour}
)

const (
	sameVariant = 3               // servers where a variant of a protocol is tried
	atTheDoor   = 5 * time.Second // that long a program waits for the end of the search before it gets an error
)

var errLooking = errors.New("the app is looking for settings that work here")

// hunt is the search. The keeper of the usual way has one.
type hunt struct {
	k     *keeper
	here  int32 // the network, as a number of networks plus one
	place string
	since time.Time     // nobody answers since then
	used  string        // the variant that has been found here
	wait  time.Duration // until the next step
	alive atomic.Int32  // the network where ordinary sites answer, and no server does
	stuck atomic.Int32  // the network that freezes every connection
}

// startHunt gives the keeper of the usual way its search, when there is something to try.
func (k *keeper) startHunt() {
	h := &hunt{k: k}
	for _, proxy := range h.first().proxies {
		if variedOf(proxy) != nil {
			k.hunt = h
		}
	}
	picks.looking.Store(false)
}

// first gives the keeper of the connections that the network here sees.
func (h *hunt) first() *keeper {
	if h.k.entry != nil {
		return h.k.entry
	}
	return h.k
}

// arrive puts on what has worked in this network before, and takes off what was for another one.
func (h *hunt) arrive() {
	here := networks.Load() + 1
	if h.here == here {
		return
	}
	h.here, h.since, h.used, h.place = here, time.Time{}, "", placeNow()
	h.rest()
	for name, proxy := range h.first().proxies {
		if wears(proxy) != "" && strings.Contains(name, "/") {
			variedOf(proxy).usual()
		}
	}
	h.putOn()
}

func (h *hunt) putOn() bool {
	last, fresh := picks.find(h.place)
	first := h.first()
	if !fresh || h.place == "" {
		return false
	}
	now, way := inUse(first.proxies), variedOf(first.proxies[last.Name])
	if way == nil || !slices.Contains(ranking(first.proxies, now), last.Name) { // the person has chosen something else
		return false
	}
	one, ok := way.find(last.Variant)
	if !ok {
		return false
	}
	next, err := way.build(one.Set)
	if err != nil {
		return false
	}
	way.wear(next, one.ID)
	h.used = one.ID
	note("%s: with the settings that have worked in this network, %s", last.Name, one.ID)
	h.bring(now, last.Name)
	return true
}

// bring makes a connection the one in use.
func (h *hunt) bring(from, to string) {
	h.first().use(to)
	h.k.holds.Store(false)
	if h.k.entry != nil {
		h.k.throughAnother(inUse(h.k.proxies))
	} else {
		h.k.follow(from, to)
	}
}

// seek does one step. Busy tells that the usual checks have to wait, again that they are due at once.
func (h *hunt) seek(ctx context.Context) (busy, again bool) {
	first := h.first()
	now, name := time.Now(), inUse(first.proxies)
	_, _, health := state(first.proxies)
	stuck := h.stuck.Load() == h.here
	if health == "ok" && !stuck {
		if picks.answered.Store(h.here); h.used != "" && wears(first.proxies[name]) == "" {
			h.used = "" // the usual settings of something work here
			picks.forget(h.place)
		}
		h.since = time.Time{}
		h.alive.Store(0)
	}
	silent := health == "down" && first.vain && h.alive.Load() == h.here
	if !silent && !stuck || Listed() || picks.stopped.Load() {
		h.rest()
		return false, false
	}
	if h.since.IsZero() {
		h.since = now
		if place := placeNow(); place != h.place { // a computer may move without a word
			if h.place = place; h.putOn() {
				h.stuck.Store(0)
				return false, true
			}
		}
	}
	if !stuck && picks.answered.Load() == h.here && now.Sub(h.since) < outage {
		return false, false
	}
	if id := wears(first.proxies[name]); id != "" { // what has been found here is of no use any more
		picks.fails(h.place, name, id)
		variedOf(first.proxies[name]).usual()
		h.used, h.k.place = "", ""
		h.stuck.Store(0)
		return false, true
	}
	one, wait, left := h.next(stuck)
	if !left {
		if picks.looking.Load() {
			note("no other settings help in this network")
		}
		h.rest()
		return false, false
	}
	if !picks.looking.Load() {
		note("looking for settings that work in this network")
		if !stuck && loud(first.proxies[name]) { // so many programs have knocked there
			picks.leave(first.proxies[name], freezePause)
			one, wait, _ = h.next(stuck)
		}
		picks.looking.Store(true)
		h.k.due = now.Add(h.round() + time.Second) // after the first try
		tellListener()
	}
	h.k.holds.Store(!stuck)
	h.wait = wait
	if !stuck && now.After(h.k.due) { // a server may be back
		return false, false
	}
	if wait <= 0 {
		h.try(ctx, one)
	}
	return !stuck, false // what still works a little needs the usual checks
}

// rest ends the search for now.
func (h *hunt) rest() {
	if !picks.looking.Swap(false) {
		return
	}
	h.k.mu.Lock()
	h.k.slowly = loudWay(h.k.proxies, inUse(h.k.proxies)) // all who wait go on at once
	h.k.mu.Unlock()
	h.k.holds.Store(false)
	h.k.decide(false, false, 0)
	tellListener()
}

// round is how long the usual settings wait for their next turn during the search. A server may be back.
func (h *hunt) round() time.Duration {
	picks.mu.Lock()
	defer picks.mu.Unlock()
	longest := h.k.every
	for _, proxy := range h.first().proxies {
		if variedOf(proxy) != nil {
			longest = max(longest, time.Until(picks.turns[hostOf(proxy)]))
		}
	}
	return longest
}

// nobody is called when the usual settings have failed once more.
func (h *hunt) nobody(pause time.Duration) time.Duration {
	if !picks.looking.Load() {
		return pause
	}
	for _, proxy := range h.first().proxies {
		if variedOf(proxy) != nil {
			picks.leave(proxy, tryPause)
		}
	}
	return h.round()
}

func hostOf(proxy C.ProxyAdapter) string {
	host, _, err := net.SplitHostPort(proxy.Addr())
	if err != nil {
		return proxy.Addr()
	}
	return host
}

type choice struct {
	name string
	way  *varied
	variant
}

// next chooses what to try: first what has worked here before, then what has worked for others of the hub in such a
// network, at this server or another. After that every variant at another server, those of XHTTP before Vision, because all
// programs share one connection there. Left tells whether there is anything.
func (h *hunt) next(stuck bool) (best choice, wait time.Duration, left bool) {
	first, now := h.first(), time.Now()
	last, _ := picks.find(h.place)
	offered := sights.offered()
	picks.mu.Lock()
	defer picks.mu.Unlock()
	same := map[string]int{}
	resting := func(key string) bool { return now.Before(picks.tried[h.place][key].until) }
	kindOf := func(name, id string) string { _, proto, _ := strings.Cut(name, "/"); return proto + " " + id }
	for key := range picks.tried[h.place] {
		if name, id, _ := strings.Cut(key, " "); resting(key) {
			same[kindOf(name, id)]++
		}
	}
	type order [7]int
	var bestOrder order
	for i, name := range ranking(first.proxies, inUse(first.proxies)) {
		way := variedOf(first.proxies[name])
		if way == nil || way.alone() && laneNeeds(first.proxies, name) {
			continue
		}
		for j, one := range way.variants {
			tries := same[kindOf(name, one.ID)]
			if one.Frozen && !stuck || resting(name+" "+one.ID) || tries >= sameVariant {
				continue
			}
			ready := max(0, picks.turns[hostOf(way)].Sub(now))
			before := 1
			if last.Name == name && last.Variant == one.ID {
				before = 0
			}
			later := 2 * j
			if loud(first.proxies[name]) {
				later++
			}
			here, elsewhere := offered[name+" "+one.ID], offered[kindOf(name, one.ID)]
			if tries > 0 { // it is of no use in this network
				here, elsewhere = 0, 0
			}
			place := order{int(ready.Milliseconds()), before, -here, -elsewhere, tries, later, i}
			if !left || slices.Compare(place[:], bestOrder[:]) < 0 {
				best, wait, left, bestOrder = choice{name, way, one}, ready, true, place
			}
		}
	}
	return best, wait, left
}

// leave gives the address of a connection a pause.
func (b *pickBook) leave(proxy C.ProxyAdapter, pause time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if until, address := time.Now().Add(pause), hostOf(proxy); until.After(b.turns[address]) {
		b.turns[address] = until
	}
}

func (h *hunt) try(ctx context.Context, one choice) {
	note("%s: trying other settings, %s", one.name, one.ID)
	ctx, cancel := inThisNetwork(ctx)
	defer cancel()
	usual, err := one.way.try(ctx, one.variant)
	if ctx.Err() != nil {
		return
	}
	stuck := h.stuck.Load() == h.here
	if err != nil {
		if direct := h.k.proxies["DIRECT"]; !stuck && direct != nil && answers(ctx, direct.DialContext, farSites[0]) == 0 {
			h.alive.Store(0) // the internet has gone, this says nothing about the settings
			h.k.explained, h.k.explainEvery = time.Time{}, firstExplain
			return
		}
		pause := tryPause
		if stuck || errors.Is(err, errFrozen) {
			pause = freezePause
		}
		picks.leave(one.way, pause)
		if turn := time.Now().Add(pause); !stuck && turn.After(h.k.due) { // they knock there too
			h.k.due = turn
		}
		picks.failed(h.place, one.name, one.ID)
		picks.fails(h.place, one.name, one.ID)
		return
	}
	if usual {
		note("%s: works again with its usual settings", one.name)
	} else {
		note("%s: works in this network with %s", one.name, one.ID)
		h.used = one.ID
		picks.found(h.place, one.name, one.ID)
	}
	h.stuck.Store(0)
	h.since = time.Time{}
	first := h.first()
	first.vain = false
	delete(first.resting, one.name)
	waitUntil(ctx, time.Now().Add(sweepApart))
	first.ask(ctx, one.name, checkTimeout, make(chan answer, 1)) // for the state
	first.sees().heard(one.name, h.here-1, 0, true)
	picks.looking.Store(false)
	h.k.asked, h.k.patience, h.k.pause = time.Time{}, silence, firstWait
	h.bring(inUse(first.proxies), one.name)
	tellListener()
}

// failed leaves a variant alone in this network, longer after every failure.
func (b *pickBook) failed(place, name, id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.tried[place] == nil {
		b.tried[place] = map[string]attempt{}
	}
	key := name + " " + id
	failures := b.tried[place][key].failures + 1
	b.tried[place][key] = attempt{failures, time.Now().Add(variantRests[min(failures, len(variantRests))-1])}
}

// inThisNetwork ends when the device moves.
func inThisNetwork(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	here := networks.Load()
	go func() {
		for waitUntil(ctx, time.Now().Add(300*time.Millisecond)) {
			if networks.Load() != here {
				cancel()
			}
		}
	}()
	return ctx, cancel
}

// released waits for the end of the search. Every connection of a program with its usual settings would be one more that the
// filter counts.
func (e *entrance) released(ctx context.Context) bool {
	late := time.After(atTheDoor)
	for e.holds.Load() {
		e.mu.Lock()
		decided := e.decided
		e.mu.Unlock()
		if !e.holds.Load() {
			break
		}
		select {
		case <-decided:
		case <-late:
			return false
		case <-ctx.Done():
			return false
		}
	}
	e.mu.Lock()
	slowly := e.slowly
	e.mu.Unlock()
	if slowly {
		waitUntil(ctx, e.turns.book(comeApart))
	}
	return !errors.Is(ctx.Err(), context.Canceled)
}

// everythingFreezes is for the test by loading, see leaveFrozen: the connections open, and their data stops.
func (k *keeper) everythingFreezes(so bool, here int32) {
	if k.hunt == nil || k.lane != nil {
		return
	}
	if !so {
		k.hunt.stuck.Store(0)
		return
	}
	first := k.hunt.first()
	for _, proxy := range first.proxies {
		if variedOf(proxy) != nil {
			picks.leave(proxy, freezePause)
		}
	}
	k.hunt.stuck.Store(here + 1)
	k.call()
}
