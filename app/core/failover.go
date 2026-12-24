package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// The app chooses the connection itself. The core would leave a silent server only after several programs have waited in
// vain, or never, and would come back to an unstable one after every single answer.
const (
	checkTimeout = 6 * time.Second
	checkEvery   = 2 * time.Minute        // all connections, while programs use the VPN
	firstWait    = 5 * time.Second        // between two looks while nothing is loading
	silence      = 3 * time.Second        // programs ask and nothing comes back: time to check
	longSilence  = time.Minute            // the same for programs that only send, after many checks in vain
	headStart    = time.Second            // of the connection in use, before the others are asked too
	lastChance   = 3 * time.Second        // for the connection in use, after another one has answered
	grace        = 500 * time.Millisecond // for a slower one that stands earlier in the order
	longestPause = 30 * time.Second       // between the checks while nothing works
	stable       = time.Hour              // after that much work a connection is trusted again
)

// Tests replace it.
var checkURL = "https://www.gstatic.com/generate_204"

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
}

func newKeeper(proxies map[string]C.Proxy) *keeper {
	door, ok := proxies[groupTop].(*entrance)
	if !ok {
		door = newEntrance(proxies[groupTop])
	}
	return &keeper{
		entrance: door, proxies: proxies, every: checkEvery, network: networks.Load(), patience: silence, pause: firstWait,
		answers: make(chan map[string]error, 1), good: map[string]int{}, need: map[string]int{}, reasons: map[string]string{},
	}
}

// sleep waits for the next look. False means that the VPN goes off.
func (k *keeper) sleep(ctx context.Context, wait time.Duration) bool {
	select {
	case <-ctx.Done():
		k.decide(false, 24*time.Hour) // nobody checks any more
		return false
	case <-k.wake:
	case <-time.After(wait):
	}
	return true
}

// look checks the connection in use when there is a reason, and tells when to look again.
func (k *keeper) look(ctx context.Context) time.Duration {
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
	all := k.swept.IsZero() || k.used && now.Sub(k.swept) >= k.every
	if all {
		k.used = false
	}
	k.mu.Unlock()

	if network := networks.Load(); network != k.network {
		k.network, check = network, true
		clear(k.good)
		clear(k.need)
		renew(k.proxies[name])
	}
	if all {
		k.swept = now
		go k.sweep(ctx, alternatives(k.proxies, name), k.almost(name))
	}
	if check || all || health == "down" && now.After(k.due) {
		k.settle(ctx, name)
	}
	select {
	case answers := <-k.answers:
		k.comeBack(answers)
	default:
	}
	k.loadHere(ctx)
	if loading || waiting {
		return time.Second
	}
	return firstWait
}

// loadHere tests every new place once, see leaveFrozen. The server may die meanwhile, so nothing waits for the result.
func (k *keeper) loadHere(ctx context.Context) {
	chain, _, health := state(k.proxies)
	if place := fmt.Sprint(networks.Load(), chain); place != k.place {
		if k.loaded != nil {
			k.loaded()
		}
		k.place, k.loaded = place, nil
	}
	if health == "ok" && k.loaded == nil {
		ctx, k.loaded = context.WithCancel(ctx)
		go leaveFrozen(ctx, k.proxies, chain[len(chain)-1])
	}
}

type answer struct {
	name string
	err  error
}

func (k *keeper) ask(ctx context.Context, name string, limit time.Duration, answers chan<- answer) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	_, err := k.proxies[name].URLTest(ctx, checkURL, nil)
	answers <- answer{name, err}
}

// settle asks the connection in use, and the others too when it is late. The app moves only when another one has
// answered, so the network of this device works, and the one in use then fails once more.
func (k *keeper) settle(ctx context.Context, name string) {
	others, before, usual := alternatives(k.proxies, name), k.received(), time.Duration(0)
	for _, check := range k.proxies[name].DelayHistory() {
		if check.Delay > 0 { // the last answer; a slow server gets more time
			usual = time.Duration(check.Delay) * time.Millisecond
		}
	}
	mine, theirs := make(chan answer, 1), make(chan answer, len(others))
	first, cancel := context.WithCancel(ctx)
	defer cancel()
	go k.ask(first, name, checkTimeout, mine)

	silent, told, best, head := false, 0, len(others), time.After(min(max(headStart, 2*usual), silence))
	missing := slices.Clone(others) // no answer yet, neither good nor bad
	var asked time.Time
	hear := func(a answer) {
		told++
		at := slices.Index(others, a.name)
		if missing[at] = ""; k.explain(a) {
			best = min(best, at)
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
		if asked.IsZero() {
			asked = time.Now()
			for _, other := range others {
				go k.ask(ctx, other, checkTimeout, theirs)
			}
		}
	}
	if k.received() > before {
		k.stay()
		return
	}
	renew(k.proxies[name])
	if best == len(others) {
		k.due, k.pause = time.Now().Add(k.pause), min(2*k.pause, longestPause) // spares the battery
		k.asked = time.Time{}
		k.decide(false, firstWait)
		return
	}

	again := make(chan answer, 1)
	go k.ask(ctx, name, min(max(lastChance, 3*usual, 3*time.Since(asked)), checkTimeout), again)
	failed, order := false, time.After(grace)
	for !failed || order != nil {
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
			failed = true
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
	k.move(name, others[best])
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
	k.asked, k.pause = time.Time{}, firstWait
	k.decide(false, k.patience)
}

func (k *keeper) move(from, to string) {
	if time.Since(k.since) > stable {
		delete(k.need, from)
	}
	k.need[from] = min(2*max(k.need[from], 1), 32)
	k.use(to)
	note("%s: chosen instead", to)
	k.asked, k.patience, k.pause = time.Time{}, silence, firstWait
	k.decide(true, 0)
	k.traffic.Range(func(c statistic.Tracker) bool { // programs would wait for them
		if slices.Contains(c.Chains(), from) {
			_ = c.Close()
		}
		return true
	})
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

// sweep checks connections, and those that may be used next also by loading: the network may freeze them.
func (k *keeper) sweep(ctx context.Context, names, almost []string) {
	answers, all := make(chan answer, len(names)), map[string]error{}
	for _, name := range names {
		go k.ask(ctx, name, checkTimeout, answers)
	}
	for range names {
		a := <-answers
		if a.err == nil && slices.Contains(almost, a.name) && frozen(ctx, k.proxies, a.name) {
			a.err = errFrozen
		}
		all[a.name] = a.err
	}
	select {
	case k.answers <- all:
	default:
	}
}

// comeBack returns to a connection that stands earlier in the order when it has worked for some time, and for a longer
// time after every new failure. What programs have open stays where it is.
func (k *keeper) comeBack(answers map[string]error) {
	chain, _, _ := state(k.proxies)
	now := chain[len(chain)-1]
	for _, name := range ranking(k.proxies, now) {
		if name == now {
			return
		}
		err, known := answers[name]
		if !known {
			continue
		}
		if k.good[name]++; !k.explain(answer{name, err}) {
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

// renew forgets a session of Hysteria2: the core would use a dead one for half a minute.
func renew(proxy C.Proxy) {
	if proxy != nil && proxy.Type() == C.Hysteria2 {
		_ = proxy.Close()
	}
}
