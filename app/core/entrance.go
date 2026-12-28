package core

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// entrance is the group that all rules of the VPN lead to. It sees what programs ask and whether anything comes back:
// some protocols open a connection without a word from the server, so its silence can be noticed only here.
type entrance struct {
	C.Proxy
	traffic *statistic.Manager // only what goes through the VPN, without the checks of the app itself
	wake    chan struct{}      // a program wants something

	mu      sync.Mutex
	opening int             // connections that are being opened now
	failed  bool            // one of them has got no answer
	used    bool            // since the last check of all connections
	calm    time.Time       // the connection in use has just been checked: until then a failure is the fault of the site
	place   context.Context // ends when another connection is chosen
	leave   context.CancelFunc
	decided chan struct{} // closed when it is clear whether to move
	slowly  bool          // every program that moves makes a TLS connection of its own
	turns   turnstile     // for them
	holds   atomic.Bool   // nobody comes in while the app looks for settings that work, see pick.go

	way   map[string]C.Proxy // of the entry, see chain.go: its connections
	exits map[string]C.Proxy // of the entry: what goes through it
	whole map[string]C.Proxy // of an own way, see ways.go: the connections of the whole VPN
}

const longestWait = 12 * time.Second // of a program for that

func newEntrance(group C.Proxy) *entrance {
	e := &entrance{Proxy: group, traffic: &statistic.Manager{}, wake: make(chan struct{}, 1), decided: make(chan struct{})}
	e.place, e.leave = context.WithCancel(context.Background())
	return e
}

func (e *entrance) DialContext(ctx context.Context, target *C.Metadata) (C.Conn, error) {
	return opened(e, ctx, func(ctx context.Context) (C.Conn, error) {
		conn, err := e.Proxy.DialContext(ctx, target)
		if err != nil {
			return nil, err
		}
		return usage.conn(statistic.NewTCPTracker(conn, e.traffic, target, nil, 0, 0, true), false), nil
	})
}

func (e *entrance) ListenPacketContext(ctx context.Context, target *C.Metadata) (C.PacketConn, error) {
	conn, err := opened(e, ctx, func(ctx context.Context) (C.PacketConn, error) {
		conn, err := e.Proxy.ListenPacketContext(ctx, target)
		if err != nil {
			return nil, err
		}
		return usage.packets(statistic.NewUDPTracker(conn, e.traffic, target, nil, 0, 0, true), false), nil
	})
	if err != nil {
		return nil, err
	}
	if e.exits != nil {
		conn = wholePackets{conn}
	}
	return conn, nil
}

// opened opens a connection. When the server does not answer, the program waits a little longer and gets a connection
// through the next server instead of an error. What open gives must be seen in e.traffic already: a look between the two
// would find that nothing is going on.
func opened[T any](e *entrance, ctx context.Context, open func(context.Context) (T, error)) (T, error) {
	if e.holds.Load() {
		if !e.released(ctx) {
			var none T
			return none, errLooking
		}
		later, cancel := context.WithTimeout(context.WithoutCancel(ctx), C.DefaultTCPTimeout)
		defer cancel()
		ctx = later
	}
	e.mu.Lock()
	e.opening++
	e.used = true
	place := e.place
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.opening--
		e.mu.Unlock()
	}()
	e.call()
	before := e.received()

	here, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(place, cancel)()
	conn, err := open(here)
	if err == nil || errors.Is(ctx.Err(), context.Canceled) || e.exits != nil { // programs wait at the exit
		return conn, err
	}
	if e.received() == before {
		e.wait(place)
	}
	if place.Err() == nil {
		return conn, err
	}
	e.mu.Lock()
	slowly := e.slowly
	e.mu.Unlock()
	if slowly {
		waitUntil(context.Background(), e.turns.book(comeApart))
		if errors.Is(ctx.Err(), context.Canceled) { // the program has gone
			return conn, err
		}
	}
	next, cancel := context.WithTimeout(context.WithoutCancel(ctx), C.DefaultTCPTimeout)
	defer cancel()
	return open(next)
}

// wait asks for a check of the connection in use and waits for what it shows.
func (e *entrance) wait(place context.Context) {
	e.mu.Lock()
	calm, decided := time.Now().Before(e.calm), e.decided
	e.failed = e.failed || !calm
	e.mu.Unlock()
	if calm {
		return
	}
	e.call()
	select {
	case <-place.Done():
	case <-decided:
	case <-time.After(longestWait):
	}
}

func (e *entrance) call() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *entrance) received() int64 {
	_, down := e.traffic.Total()
	return down
}

// justOpened tells whether a new connection still has no answer.
func (e *entrance) justOpened() (found bool) {
	e.traffic.Range(func(c statistic.Tracker) bool {
		found = c.Info().DownloadTotal.Load() == 0 && time.Since(c.Info().Start) < 2*time.Second
		return !found
	})
	return found
}

// decide ends the waiting.
func (e *entrance) decide(moved, slowly bool, calm time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if moved {
		e.slowly = slowly
		e.leave()
		e.place, e.leave = context.WithCancel(context.Background())
	}
	close(e.decided)
	e.decided = make(chan struct{})
	e.failed, e.calm = false, time.Now().Add(calm)
}
