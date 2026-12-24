package core

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/adapter"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Filters of Russian networks stop a server for two minutes when more than three TLS connections to it start within
// about 0.4 seconds. So the app starts few of them: XHTTP carries all programs over one, the app's own checks go one
// after another, and what programs had open at a dead server comes to the next one little by little.

const (
	apart      = 300 * time.Millisecond // between two questions of the app itself
	comeApart  = 250 * time.Millisecond // between programs that move to another server
	sweepApart = time.Second            // between spare connections: nobody waits for them
)

// turnstile lets one after another through.
type turnstile struct {
	mu   sync.Mutex
	next time.Time
}

func (t *turnstile) book(apart time.Duration) time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	at := time.Now()
	if t.next.After(at) {
		at = t.next
	}
	t.next = at.Add(apart)
	return at
}

func waitUntil(ctx context.Context, at time.Time) bool {
	left := time.Until(at)
	if left <= 0 {
		return ctx.Err() == nil
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(left):
		return true
	}
}

// ownTurns is for the checks of the app: servers often have the same name inside TLS, and filters count by it.
var ownTurns turnstile

// loud tells whether every connection of a program starts a TLS connection of its own to the server.
func loud(proxy C.Proxy) bool {
	return proxy != nil && proxy.Type() == C.Vless && sharedOf(proxy) == nil
}

// onMobile: programs of a phone open many connections, and its networks are the strictest.
var onMobile atomic.Bool

// OnMobile tells whether the phone uses mobile internet. It is called before NetworkChanged.
func OnMobile(yes bool) { onMobile.Store(yes) }

// quietFirst puts XHTTP before Vision of the same server on mobile internet.
func quietFirst(proxies map[string]C.Proxy, names []string) []string {
	if onMobile.Load() {
		if i := slices.IndexFunc(names, func(name string) bool { return loud(proxies[name]) }); i >= 0 {
			if j := slices.IndexFunc(names, func(name string) bool { return sharedOf(proxies[name]) != nil }); j > i {
				quiet := names[j]
				names = slices.Insert(slices.Delete(slices.Clone(names), j, j+1), i, quiet)
			}
		}
	}
	return names
}

// preferQuiet changes to it at once: in a new network nothing is known about any connection, and nothing is open yet.
func preferQuiet(proxies map[string]C.Proxy) {
	chain, _, _ := state(proxies)
	now := chain[len(chain)-1]
	if !onMobile.Load() || !loud(proxies[now]) {
		return
	}
	server, _, _ := strings.Cut(now, "/")
	for _, name := range members(proxies, server) {
		if sharedOf(proxies[name]) != nil {
			use(proxies, name)
			return
		}
	}
}

// breakOff closes connections that lead nowhere any more: programs would wait for them. The newest come first, and
// with turns they are closed one after another, because programs open them again at once.
func breakOff(all *statistic.Manager, turns *turnstile, dead func(statistic.Tracker) bool) {
	found := []statistic.Tracker{}
	all.Range(func(c statistic.Tracker) bool {
		if dead(c) {
			found = append(found, c)
		}
		return true
	})
	if turns == nil {
		for _, c := range found {
			_ = c.Close()
		}
		return
	}
	slices.SortFunc(found, func(a, b statistic.Tracker) int {
		return cmp.Compare(b.Info().Start.UnixNano(), a.Info().Start.UnixNano())
	})
	go func() {
		for _, c := range found {
			waitUntil(context.Background(), turns.book(comeApart))
			_ = c.Close()
		}
	}()
}

// shared is a connection of XHTTP. The core opens one TLS connection for all programs only when one is there already:
// at the start and after a break every program would open its own. So programs come in one after another here; when the
// connection is there, that takes no time.
type shared struct {
	C.ProxyAdapter
	open func() (C.ProxyAdapter, error)

	mu     sync.Mutex
	now    *pool
	old    C.ProxyAdapter // the one before, programs may still have something open in it
	closed bool
}

type pool struct {
	C.ProxyAdapter
	turn    chan struct{}
	refused time.Time // guarded by turn
	why     error
}

func newPool(way C.ProxyAdapter) *pool { return &pool{ProxyAdapter: way, turn: make(chan struct{}, 1)} }

// share makes the connection out of its settings a shared one.
func share(proxy C.Proxy, settings map[string]any) {
	if whole, ok := proxy.(*adapter.Proxy); ok {
		way := whole.ProxyAdapter
		whole.ProxyAdapter = &shared{ProxyAdapter: way, now: newPool(way), open: func() (C.ProxyAdapter, error) {
			next, err := adapter.ParseProxy(settings)
			if err != nil {
				return nil, err
			}
			return next.Adapter(), nil
		}}
	}
}

func sharedOf(proxy C.Proxy) *shared {
	if proxy == nil {
		return nil
	}
	found, _ := proxy.Adapter().(*shared)
	return found
}

func (s *shared) DialContext(ctx context.Context, target *C.Metadata) (C.Conn, error) {
	return inTurn(s, ctx, func(way C.ProxyAdapter) (C.Conn, error) { return way.DialContext(ctx, target) })
}

func (s *shared) ListenPacketContext(ctx context.Context, target *C.Metadata) (C.PacketConn, error) {
	return inTurn(s, ctx, func(way C.ProxyAdapter) (C.PacketConn, error) { return way.ListenPacketContext(ctx, target) })
}

func inTurn[T any](s *shared, ctx context.Context, open func(C.ProxyAdapter) (T, error)) (none T, err error) {
	s.mu.Lock()
	p := s.now
	s.mu.Unlock()
	asked := time.Now()
	select {
	case p.turn <- struct{}{}:
		defer func() { <-p.turn }()
	case <-ctx.Done():
		return none, ctx.Err()
	}
	if p.refused.After(asked) { // the one before has tried for all who waited
		return none, p.why
	}
	conn, err := open(p.ProxyAdapter)
	if err != nil && ctx.Err() == nil {
		p.refused, p.why = time.Now(), err
	}
	return conn, err
}

// renew makes the next program open a new connection to the server. A dead one would be used for up to a minute.
func (s *shared) renew() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	next, err := s.open()
	if err != nil {
		return
	}
	if s.old != nil {
		_ = s.old.Close()
	}
	s.old, s.now = s.now.ProxyAdapter, newPool(next)
}

func (s *shared) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.old != nil {
		_ = s.old.Close()
	}
	return s.now.Close()
}
