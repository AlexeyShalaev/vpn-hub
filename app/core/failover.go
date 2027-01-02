package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// The app chooses the connection itself. The core would leave a silent server only after several programs have waited in
// vain, or never, and would come back to an unstable one after every single answer.
const (
	checkEvery   = 2 * time.Minute        // the connections that may be used next, while programs use the VPN
	firstWait    = 5 * time.Second        // between two looks while nothing is loading
	silence      = 3 * time.Second        // programs ask and nothing comes back: time to check
	longSilence  = time.Minute            // the same for programs that only send, after many checks in vain
	headStart    = time.Second            // of the connection in use, before the others are asked too
	lastChance   = 3 * time.Second        // for the connection in use, after another one has answered
	grace        = 500 * time.Millisecond // for a slower one that stands earlier in the order
	longestPause = 30 * time.Second       // between the checks while nothing works
	stable       = time.Hour              // after that much work a connection is trusted again
	spares       = 2                      // that many are kept checked, besides the better ones
	// how often the network is asked why nothing works, see listed.go
	firstExplain   = time.Minute
	longestExplain = 10 * time.Minute
)

// A connection that has failed is left alone for this many times checkEvery, longer after every failure: questions to a
// blocked server are what a filter counts. A change of the network or a new start of the VPN forgets it.
var rests = []time.Duration{1, 5, 15, 30}

// Tests replace both.
var (
	checkURL     = "https://www.gstatic.com/generate_204"
	checkTimeout = 6 * time.Second
)

// keeper keeps the VPN on a connection that works, as early in the order of the person as possible.
type keeper struct {
	*entrance
	proxies  map[string]C.Proxy
	every    time.Duration // checkEvery, tests have no time for it
	network  int32
	up, down int64
	asked    time.Time             // the first question that nothing came back to
	patience time.Duration         // how long it may stay so
	pause    time.Duration         // between the checks while nothing works
	due      time.Time             // the next of them
	swept    time.Time             // when all connections were checked
	since    time.Time             // when the connection in use was chosen
	answers  chan map[string]error // of all connections
	good     map[string]int        // how many checks in a row a better connection has passed
	need     map[string]int        // how many it takes to come back to it
	reasons  map[string]string     // of failures, for the journal
	place    string                // the network and the connection that were last seen
	loaded   context.CancelFunc    // ends their test by loading, nil before it
	resting  map[string]rest       // connections that have failed
	vain     bool                  // nobody has answered last time

	own          *turnstile // for its questions
	explained    time.Time  // when the network may be asked again
	explainEvery time.Duration
	explaining   atomic.Bool
	changed      atomic.Bool // there is something new about the network

	reach  *reach   // for the owner of the hub
	silent []string // the ones that the last look at all of them has found silent

	entry *keeper // of the server that stands first, see chain.go
	lane  *lane   // the own way that it looks after, see ways.go
	hunt  *hunt   // for settings that work here, see pick.go
}

type rest struct {
	failures int
	vain     int // times that nobody has answered, this one among the first to ask again
	until    time.Time
}

func newKeeper(proxies map[string]C.Proxy) *keeper {
	door, ok := proxies[groupTop].(*entrance)
	if !ok {
		door = newEntrance(proxies[groupTop])
	}
	k := &keeper{
		entrance: door, proxies: proxies, every: checkEvery, network: networks.Load(), patience: silence, pause: firstWait,
		answers: make(chan map[string]error, 1), good: map[string]int{}, need: map[string]int{}, reasons: map[string]string{},
		resting: map[string]rest{}, explainEvery: firstExplain, own: &ownTurns, reach: &sights,
	}
	if first := entryOf(proxies); first != nil {
		k.entry = newKeeper(first.way)
	}
	return k
}

// sleep waits for the next look. False means that the VPN goes off.
func (k *keeper) sleep(ctx context.Context, wait time.Duration) bool {
	select {
	case <-ctx.Done():
		k.decide(false, false, 24*time.Hour) // nobody checks any more
		return false
	case <-k.wake:
	case <-time.After(wait):
	}
	return true
}

// look checks the connection in use when there is a reason, and tells when to look again.
func (k *keeper) look(ctx context.Context) time.Duration {
	begins := k.swept.IsZero()
	if begins {
		leaveBlocked(firstOf(k.proxies))
		preferQuiet(firstOf(k.proxies))
	}
	if k.hunt != nil {
		k.hunt.arrive()
	}
	chain, _, health := state(k.proxies)
	name, now := chain[len(chain)-1], time.Now()
	up, down := k.traffic.Total()
	heard, loading := down > k.down, down > k.down || up > k.up
	unanswered := loading && (!heard || k.justOpened())
	k.up, k.down = up, down

	k.mu.Lock()
	if heard {
		k.asked, k.patience, k.calm = time.Time{}, silence, time.Time{}
	}
	if k.asked.IsZero() && (k.opening > 0 || k.failed || unanswered) {
		k.asked = now
	}
	waiting := !k.asked.IsZero()
	check := waiting && (k.failed || health == "down" || now.Sub(k.asked) >= k.patience) && !now.Before(k.calm)
	all := begins || k.used && now.Sub(k.swept) >= k.every
	if all {
		k.used = false
	}
	k.mu.Unlock()

	if network := networks.Load(); network != k.network {
		k.network, check = network, true
		k.forget()
	}
	if k.changed.CompareAndSwap(true, false) {
		if check = !Listed(); check { // the servers can be reached again
			clear(k.resting)
			if k.entry != nil {
				clear(k.entry.resting)
			}
			k.pause = firstWait
		}
	}
	if k.lane != nil && k.lane.anew.CompareAndSwap(true, false) {
		clear(k.resting)
		check, k.pause, k.vain = true, firstWait, false
	}
	if all {
		k.swept = now
		k.checkAll(ctx, name, begins)
	}
	if k.lane != nil && k.lane.away() && health == "ok" { // the usual way has asked
		k.lane.back()
	}
	busy := false
	if k.hunt != nil {
		again := false
		busy, again = k.hunt.seek(ctx)
		check = check || again
	}
	if !busy && (check || all || health == "down" && now.After(k.due)) {
		k.settle(ctx, name)
	}
	select {
	case answers := <-k.answers:
		k.comeBack(answers)
	default:
	}
	if k.entry != nil {
		k.backThrough()
	}
	k.loadHere(ctx)
	if loading || waiting || k.justOpened() { // a program that has said nothing yet is about to
		return time.Second
	}
	if busy {
		return min(max(k.hunt.wait, time.Millisecond), firstWait)
	}
	return firstWait
}

// loadHere tests every new place once, see leaveFrozen. The server may die meanwhile, so nothing waits for the result.
func (k *keeper) loadHere(ctx context.Context) {
	chain, _, health := state(k.proxies)
	if place := fmt.Sprint(networks.Load(), chain, inUse(firstOf(k.proxies))); place != k.place {
		if k.loaded != nil {
			k.loaded()
		}
		k.place, k.loaded = place, nil
	}
	if health == "ok" && k.loaded == nil {
		ctx, k.loaded = context.WithCancel(ctx)
		exit := chain[len(chain)-1]
		go func() { // among the programs that come to this place at the same time
			if k.entry != nil {
				waitUntil(ctx, k.turns.book(comeApart))
				here := networks.Load()
				stuck := leaveFrozen(ctx, k.entry.proxies, inUse(k.entry.proxies), k.hunt != nil, func(from, to string) {
					k.entry.sees().froze(from, here)
					k.entry.sees().heard(to, here, 0, true)
					k.entry.follow(from, to)
					k.bring(exit)
				})
				k.everythingFreezes(stuck, here)
			}
			waitUntil(ctx, k.turns.book(comeApart))
			here := networks.Load()
			stuck := leaveFrozen(ctx, k.proxies, exit, k.hunt != nil && k.entry == nil, func(from, to string) {
				k.sees().froze(from, here)
				k.sees().heard(to, here, 0, true)
				k.follow(from, to)
			})
			if k.entry == nil {
				k.everythingFreezes(stuck, here)
			}
		}()
	}
}

type answer struct {
	name string
	err  error
	took time.Duration
}

// ask waits for its turn first.
func (k *keeper) ask(ctx context.Context, name string, limit time.Duration, answers chan<- answer) {
	waitUntil(ctx, k.own.book(apart))
	k.askNow(ctx, name, limit, answers)
}

func (k *keeper) askNow(ctx context.Context, name string, limit time.Duration, answers chan<- answer) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	asked, here := time.Now(), networks.Load()
	_, err := k.proxies[name].URLTest(ctx, checkURL, nil)
	took := time.Since(asked)
	if err == nil {
		k.sees().heard(name, here, took, false)
		if k.sees() != nil {
			picks.answered.Store(here + 1)
		}
	}
	answers <- answer{name, err, took}
	quit(k.proxies, name)
}

// sees is nil for what the network here does not see: the second server of two, and the own ways, which only borrow the
// connections of the usual one.
func (k *keeper) sees() *reach {
	if k.entry != nil || k.lane != nil {
		return nil
	}
	return k.reach
}

// askInTurn asks one after another until enough is known.
func (k *keeper) askInTurn(ctx, unsure context.Context, names []string, answers chan<- answer) {
	for _, name := range names {
		if !waitUntil(unsure, k.own.book(apart)) {
			return
		}
		go k.askNow(ctx, name, checkTimeout, answers)
	}
}

// candidates lists what to ask instead of a connection: the ones that have failed lately come last, and while nothing
// works they are not asked until their time comes.
func (k *keeper) candidates(name string) []string {
	if Listed() {
		return nil
	}
	now := time.Now()
	rests := func(other string) bool { return now.Before(k.resting[other].until) }
	fresh, tired := []string{}, []string{}
	for _, other := range alternatives(k.proxies, name) {
		if !rests(other) {
			fresh = append(fresh, other)
		} else if !k.vain {
			tired = append(tired, other)
		}
	}
	return append(fresh, tired...)
}

// settle asks the connection in use, and the others too when it is late, one after another. The app moves only when
// another one has answered, so the network of this device works, and the one in use then fails once more.
func (k *keeper) settle(ctx context.Context, name string) {
	k.silent = nil
	if k.entry != nil && !k.entryWorks(ctx, name) {
		return
	}
	here := networks.Load()
	others, before, usual := k.candidates(name), k.received(), time.Duration(0)
	for _, check := range k.proxies[name].DelayHistory() {
		if check.Delay > 0 { // the last answer; a slow server gets more time
			usual = time.Duration(check.Delay) * time.Millisecond
		}
	}
	mine, theirs := make(chan answer, 1), make(chan answer, len(others))
	first, cancel := context.WithCancel(ctx)
	defer cancel()
	go k.askNow(first, name, checkTimeout, mine)
	k.own.book(apart)
	unsure, enough := context.WithCancel(ctx)
	defer enough()

	silent, told, best, head := false, 0, len(others), time.After(min(max(headStart, 2*usual), silence))
	missing, failed := slices.Clone(others), []string{} // no answer yet, neither good nor bad
	began, took := false, time.Duration(0)
	hear := func(a answer) {
		told++
		at := slices.Index(others, a.name)
		if missing[at] = ""; k.explain(a) {
			best, took = min(best, at), a.took
			enough()
			delete(k.resting, a.name)
		} else {
			failed = append(failed, a.name)
		}
	}
	for best == len(others) && !(silent && told == len(others)) {
		select {
		case <-ctx.Done():
			return
		case a := <-mine:
			if k.explain(a) {
				k.stay()
				return
			}
			silent = true
		case a := <-theirs:
			hear(a)
		case <-head:
		}
		if !began {
			began = true
			go k.askInTurn(ctx, unsure, others, theirs)
		}
	}
	if k.received() > before {
		k.stay()
		return
	}
	renew(k.proxies[name])
	if best == len(others) {
		k.silent = append(failed, name)
		if k.entry == nil || !k.otherEntry(ctx, name) {
			k.nobody(ctx, failed)
		}
		return
	}
	k.vain = false

	again := make(chan answer, 1)
	go k.ask(ctx, name, min(max(lastChance, 3*usual, 3*took), checkTimeout), again)
	lost, order := false, time.After(grace)
	for !lost || order != nil {
		select {
		case <-ctx.Done():
			return
		case a := <-mine: // a slow server may still answer the first question
			if silent = true; k.explain(a) {
				k.stay()
				return
			}
		case a := <-again:
			if a.err == nil {
				if !silent { // the end of the first question is written down as a failure, so the last word is a new one
					cancel()
					go func() {
						<-mine
						k.ask(ctx, name, checkTimeout, make(chan answer, 1))
					}()
				}
				k.stay()
				return
			}
			lost = true
		case a := <-theirs:
			hear(a)
		case <-order:
			order = nil
		}
		if !slices.ContainsFunc(missing[:best], func(other string) bool { return other != "" }) {
			order = nil
		}
	}
	if k.received() > before {
		k.stay()
		return
	}
	for _, other := range append(failed, name) { // the network works, so it is their fault
		k.leaveAlone(other)
		k.sees().quiet(other, here, other == name)
	}
	k.move(name, others[best])
}

// forget is for another network: nothing is known about the servers there.
func (k *keeper) forget() {
	clear(k.good)
	clear(k.need)
	clear(k.resting)
	k.vain, k.explained, k.explainEvery = false, time.Time{}, firstExplain
	if k.entry != nil {
		k.entry.forget()
	}
}

// checkAll goes on aside, the entry after the exit.
func (k *keeper) checkAll(ctx context.Context, name string, begins bool) {
	names, almost := k.next(name, begins && k.entry == nil && k.lane == nil), k.almost(name)
	first, better := []string{}, []string{}
	if k.entry != nil {
		now := inUse(k.entry.proxies)
		first, better = k.entry.next(now, false), k.entry.almost(now)
	}
	go func() {
		k.sweep(ctx, names, almost)
		if len(first) > 0 {
			k.entry.sweep(ctx, first, better)
		}
	}()
}

func (k *keeper) leaveAlone(name string) {
	failures := k.resting[name].failures + 1
	k.resting[name] = rest{failures: failures, until: time.Now().Add(k.every * rests[min(failures, len(rests))-1])}
}

// nobody has answered. Whether the network or the servers are to blame is not known, so the others are asked again after
// the shortest rest, and the one in use before that. A few of them come back sooner at first: the network may have
// stumbled just when the server in use has died.
func (k *keeper) nobody(ctx context.Context, failed []string) {
	soon := k.firstOfServers(failed)
	for _, name := range failed {
		old, wait := k.resting[name], k.every
		if slices.Contains(soon, name) {
			wait = min(wait, firstWait<<min(old.vain, 10))
			old.vain++
		}
		k.resting[name] = rest{old.failures, old.vain, time.Now().Add(wait)}
	}
	pause := k.pause
	if Listed() {
		pause = listedPause
	}
	if k.hunt != nil {
		pause = k.hunt.nobody(pause)
	}
	if k.lane != nil { // nobody waits for it
		k.lane.lend()
		pause *= lanePause
	}
	k.due, k.pause, k.vain = time.Now().Add(pause), min(2*k.pause, longestPause), true // spares the battery
	k.asked = time.Time{}
	k.decide(false, false, pause)
	if k.exits == nil && k.lane == nil { // or it is asked twice
		k.lookAtNetwork(ctx)
	}
}

// firstOfServers picks the best connections of a few servers, one of each: the ways to one server often fail together.
func (k *keeper) firstOfServers(names []string) (out []string) {
	if k.lane != nil { // nobody waits for it
		return nil
	}
	seen := map[string]bool{}
	for _, name := range alternatives(k.proxies, inUse(k.proxies)) {
		if server := serverOf(name); slices.Contains(names, name) && !seen[server] && len(out) <= spares {
			seen[server] = true
			out = append(out, name)
		}
	}
	return out
}

// explain writes a failure into the journal, once.
func (k *keeper) explain(a answer) bool {
	if a.err == nil {
		delete(k.reasons, a.name)
	} else if reason := fmt.Sprint(a.err); k.reasons[a.name] != reason {
		note("%s: %v", a.name, a.err)
		k.reasons[a.name] = reason
	}
	return a.err == nil
}

func (k *keeper) stay() {
	if !k.asked.IsZero() { // the silence is the fault of a site or a program
		k.patience = min(2*k.patience, longSilence)
	}
	k.asked, k.pause, k.vain = time.Time{}, firstWait, false
	k.explained, k.explainEvery = time.Time{}, firstExplain
	if k.lane != nil {
		k.lane.back()
	}
	k.decide(false, false, k.patience)
}

func (k *keeper) move(from, to string) {
	k.sees().heard(to, networks.Load(), 0, true) // it has just answered
	if time.Since(k.since) > stable {
		delete(k.need, from)
	}
	k.need[from] = min(2*max(k.need[from], 1), 32)
	k.use(to)
	note("%s: chosen instead", to)
	k.asked, k.patience, k.pause = time.Time{}, silence, firstWait
	if k.lane != nil {
		k.lane.back()
	}
	k.follow(from, to)
}

// follow brings the programs to another connection: those that wait, and those that have something open at the old one.
func (k *keeper) follow(from, to string) {
	if k.exits != nil { // the exit brings its programs along itself, but not what it keeps open for all of them
		k.decide(true, false, 0)
		if !oneEach(k.exits[inUse(k.exits)]) {
			k.cut(from)
		}
		return
	}
	slowly := loudWay(k.proxies, to)
	var turns *turnstile
	if slowly {
		turns = &k.turns
	}
	broken := tracked(k.traffic, func(c statistic.Tracker) bool { return slices.Contains(c.Chains(), from) })
	k.decide(true, slowly, 0)
	closeAll(broken, turns)
}

func (k *keeper) use(name string) {
	use(k.proxies, name)
	k.since = time.Now()
}

// almost lists the better connections that one more good check would bring back.
func (k *keeper) almost(now string) (names []string) {
	for _, name := range ranking(k.proxies, now) {
		if name == now {
			break
		}
		if k.good[name]+1 >= max(k.need[name], 2) {
			names = append(names, name)
		}
	}
	return names
}

// next lists the connections to check now: the better ones and a few spares, but not those that rest. At the start all
// are checked, because the list of servers shows how fast they are.
func (k *keeper) next(now string, all bool) (names []string) {
	better := slices.Index(ranking(k.proxies, now), now)
	left := spares
	if otherEnd(k.proxies) != nil { // as many for both ends together
		left = spares / 2
	}
	if k.lane != nil {
		left = 0
	}
	for _, name := range alternatives(k.proxies, now) {
		if time.Now().Before(k.resting[name].until) {
			continue
		}
		if !all && slices.Index(ranking(k.proxies, now), name) > better {
			if left == 0 {
				continue
			}
			left--
		}
		names = append(names, name)
	}
	return names
}

// sweep checks connections one after another, and those that may be used next also by loading: the network may freeze
// them. It gives way when the one in use is in trouble.
func (k *keeper) sweep(ctx context.Context, names, almost []string) {
	answers, all, asked, here := make(chan answer, len(names)), map[string]error{}, 0, networks.Load()
	for _, name := range names {
		if !waitUntil(ctx, time.Now().Add(min(sweepApart, k.every/4))) {
			return
		}
		if _, _, health := state(k.proxies); health == "down" {
			break
		}
		asked++
		go k.ask(ctx, name, checkTimeout, answers)
	}
	for range asked {
		a := <-answers
		if a.err == nil && slices.Contains(almost, a.name) && frozen(ctx, k.proxies, a.name, 0) {
			a.err = errFrozen
			k.sees().froze(a.name, here)
		} else if a.err == nil && slices.Contains(almost, a.name) {
			k.sees().heard(a.name, here, 0, true)
		}
		if all[a.name] = a.err; a.err != nil && k.sees().lately() { // or the network was lost
			k.sees().quiet(a.name, here, false)
		}
	}
	select {
	case k.answers <- all:
	default:
	}
}

// comeBack returns to a connection that stands earlier in the order when it has worked for some time, and for a longer
// time after every new failure. What programs have open stays where it is.
func (k *keeper) comeBack(answers map[string]error) {
	chain, _, health := state(k.proxies)
	now := chain[len(chain)-1]
	for name, err := range answers {
		if err == nil {
			delete(k.resting, name)
		} else if health == "ok" { // the network works
			k.leaveAlone(name)
		}
	}
	for _, name := range ranking(k.proxies, now) {
		if name == now {
			return
		}
		err, known := answers[name]
		if !known {
			continue
		}
		if k.good[name]++; !k.explain(answer{name: name, err: err}) {
			k.good[name] = 0
		}
		if errors.Is(err, errFrozen) {
			k.need[name] = min(2*max(k.need[name], 2), 32)
		}
		if k.good[name] < max(k.need[name], 2) {
			continue
		}
		k.good[name] = 0
		note("%s: works again", name)
		k.use(name)
		return
	}
}

// renew forgets a session of Hysteria2 or XHTTP: the core would use a dead one for half a minute or longer.
func renew(proxy C.Proxy) { renewed(adapterOf(proxy)) }

func renewed(way C.ProxyAdapter) {
	if xhttp, ok := way.(*shared); ok {
		xhttp.renew()
	} else if way != nil && way.Type() == C.Hysteria2 {
		_ = way.Close()
	}
}
