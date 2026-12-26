package core

import (
	"context"
	"errors"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/component/proxydialer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"gopkg.in/yaml.v3"
)

// Through another server: programs reach the city that the person has chosen, the exit, through one more server, the
// entry. The network here sees only the entry, and the entry sees only an encrypted connection to the exit. Any
// protocol fits into any other: the app puts the two together, the servers know nothing about it.
//
// Both are chosen the same way: each has its own groups and its own keeper, and connections of the exit are the
// programs of the entry. The exit is what everything else in the app knows about.

const (
	groupEntry  = "entry"
	throughAuto = "auto"
)

// entries lists the servers that may stand first. They follow the order of the person.
func (set Settings) entries(servers []string) ([]string, error) {
	if set.Through == "" {
		return nil, nil
	}
	if set.Through != throughAuto && set.Through != set.Server { // the exit may have been chosen after the entry
		if !slices.Contains(servers, set.Through) {
			return nil, errors.New("the chosen first server is not ready")
		}
		return []string{set.Through}, nil
	}
	list := slices.DeleteFunc(inOrder(servers, set.Order, set.Skipped), func(id string) bool { return id == set.Server })
	if len(list) == 0 || set.Server == "" && len(list) == 1 {
		return nil, errors.New("no other server is ready to stand first") // going without it would undo the choice
	}
	return list, nil
}

// groupsOf makes the groups of one end. Connections are known by the server.
func groupsOf(servers, all []string, connections map[string][]string, automatic bool) []any {
	top := servers
	if automatic {
		top = append([]string{groupAuto}, servers...)
	}
	groups := []any{group(groupTop, top)}
	for _, id := range all {
		groups = append(groups, group(id, connections[id]))
	}
	if automatic {
		groups = append(groups, group(groupAuto, servers))
	}
	return groups
}

// openEntry makes the entry out of its part of the config.
func openEntry(settings any) (*entrance, error) {
	text, err := yaml.Marshal(settings)
	if err != nil {
		return nil, err
	}
	cfg, err := executor.ParseWithBytes(text)
	if err != nil {
		return nil, err
	}
	part, _ := settings.(map[string]any)
	if err := finish(cfg.Proxies, part["proxies"], true, nil); err != nil {
		return nil, err
	}
	door := newEntrance(cfg.Proxies[groupTop])
	door.way = cfg.Proxies
	door.way[groupTop] = door
	return door, nil
}

// put brings the connections of the exit into the entry.
func (e *entrance) put(exits map[string]C.Proxy, list any) error {
	if err := finish(exits, list, true, proxydialer.New(e, false)); err != nil {
		return err
	}
	exits[groupEntry], e.exits = e, exits
	if order := ranking(e.way, ""); len(order) > 0 { // not the server of the exit
		use(e.way, order[0])
	}
	return nil
}

// alone are the protocols that cannot be connected twice with the same keys: the server answers the last one only.
var alone = []C.AdapterType{C.WireGuard, C.OpenVPN}

// insideMTU is the largest packet of an exit of these. With 1280, the usual one, every full packet would take two of an
// AmneziaWG or Hysteria2 that stands first, and one lost would cost both.
const insideMTU = 1180

func fitInside(connection map[string]any) {
	if mtu, ok := connection["mtu"].(int); !ok || mtu > insideMTU {
		connection["mtu"] = insideMTU
	}
}

// finish adds to the connections of the core what it cannot do itself. Pair is for a way through two servers.
func finish(proxies map[string]C.Proxy, list any, pair bool, through C.Dialer) error {
	options := []adapter.ProxyOption{}
	if through != nil {
		options = append(options, adapter.WithDialerForAPI(through))
	}
	settings, _ := list.([]any)
	for _, one := range settings {
		connection, _ := one.(map[string]any)
		name, _ := connection["name"].(string)
		whole, ok := proxies[name].(*adapter.Proxy)
		if !ok {
			continue
		}
		if connection["names"] != nil {
			if err := watchOwn(whole, connection, through); err != nil {
				return err
			}
			continue
		}
		if through != nil && slices.Contains(alone, whole.Type()) {
			fitInside(connection)
		}
		opener := func(over map[string]any) func() (C.ProxyAdapter, error) {
			settings := maps.Clone(connection)
			maps.Copy(settings, over)
			return func() (C.ProxyAdapter, error) {
				next, err := adapter.ParseProxy(settings, options...)
				if err != nil {
					return nil, err
				}
				return next.Adapter(), nil
			}
		}
		wrap := func(way C.ProxyAdapter, open func() (C.ProxyAdapter, error)) C.ProxyAdapter {
			switch {
			case connection["network"] == "xhttp":
				return share(way, open)
			case pair && slices.Contains(alone, whole.Type()):
				return &single{ProxyAdapter: way, now: way, open: open}
			}
			return way
		}
		if through != nil {
			next, err := opener(nil)()
			if err != nil {
				return err
			}
			_ = whole.Close()
			whole.ProxyAdapter = next
		}
		whole.ProxyAdapter = wrap(whole.ProxyAdapter, opener(nil))
		if variants := variantsOf(connection); len(variants) > 0 && through == nil { // the network here does not see an exit
			whole.ProxyAdapter = &varied{
				ProxyAdapter: whole.ProxyAdapter, now: whole.ProxyAdapter, variants: variants,
				build: func(over map[string]any) (C.ProxyAdapter, error) {
					open := opener(over)
					way, err := open()
					if err != nil {
						return nil, err
					}
					return wrap(way, open), nil
				},
			}
		}
	}
	return nil
}

// wholePackets are the packets of an exit out of the entry. Shadowsocks reads them together with its own bytes into the
// buffer that it is given. The one of QUIC has no room for these, and a cut packet ends the whole session.
type wholePackets struct{ C.PacketConn }

func (w wholePackets) ReadFrom(into []byte) (int, net.Addr, error) {
	data, put, from, err := w.WaitReadFrom()
	n := copy(into, data)
	if put != nil {
		put()
	}
	return n, from, err
}

// single is a connection that the same server must not see from two places: as the exit and, later, as the entry.
type single struct {
	C.ProxyAdapter
	open func() (C.ProxyAdapter, error)

	mu     sync.Mutex
	now    C.ProxyAdapter
	used   bool
	closed bool
}

func (s *single) use() C.ProxyAdapter {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.used = true
	return s.now
}

func (s *single) DialContext(ctx context.Context, target *C.Metadata) (C.Conn, error) {
	return s.use().DialContext(ctx, target)
}

func (s *single) ListenPacketContext(ctx context.Context, target *C.Metadata) (C.PacketConn, error) {
	return s.use().ListenPacketContext(ctx, target)
}

// drop ends it. The next program connects anew.
func (s *single) drop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.used {
		return
	}
	if next, err := s.open(); err == nil {
		_ = s.now.Close()
		s.now, s.used = next, false
	}
}

func (s *single) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	return s.now.Close()
}

// keepsOne tells that what programs have open at an exit outlives another entry.
func keepsOne(proxy C.Proxy) bool { return proxy != nil && slices.Contains(alone, proxy.Type()) }

func singleOf(proxy C.Proxy) *single {
	found, _ := adapterOf(proxy).(*single)
	return found
}

func entryOf(proxies map[string]C.Proxy) *entrance {
	door, _ := proxies[groupEntry].(*entrance)
	return door
}

// otherEnd gives the connections of the entry for those of the exit, and the other way round.
func otherEnd(proxies map[string]C.Proxy) map[string]C.Proxy {
	if door := entryOf(proxies); door != nil {
		return door.way
	}
	if door, _ := proxies[groupTop].(*entrance); door != nil {
		return door.exits
	}
	return nil
}

// firstOf gives the connections that the network here sees.
func firstOf(proxies map[string]C.Proxy) map[string]C.Proxy {
	if door := entryOf(proxies); door != nil {
		return door.way
	}
	return proxies
}

func inUse(proxies map[string]C.Proxy) string {
	chain := chainOf(proxies)
	return chain[len(chain)-1]
}

func serverOf(name string) string {
	server, _, _ := strings.Cut(name, "/")
	return server
}

// oneEach tells whether every connection of a program is one to the server too.
func oneEach(proxy C.Proxy) bool {
	return proxy != nil && (proxy.Type() == C.Shadowsocks || loud(proxy))
}

// loudWay is loud for the whole way.
func loudWay(proxies map[string]C.Proxy, name string) bool {
	if door := entryOf(proxies); door != nil {
		return loud(door.way[inUse(door.way)]) && oneEach(proxies[name])
	}
	return loud(proxies[name])
}

// cut ends the connections between the two servers. Protocols that keep one for all programs open it again.
func (e *entrance) cut(from string) {
	breakOff(e.traffic, nil, func(c statistic.Tracker) bool { return from == "" || slices.Contains(c.Chains(), from) })
}

// Close is for the entry: nobody else knows its connections.
func (e *entrance) Close() error {
	for name, proxy := range e.way {
		if name != groupTop {
			_ = proxy.Close()
		}
	}
	return e.Proxy.Close()
}

// entryWorks checks the entry, because without it no exit can answer. When another entry is chosen, the exit stays.
func (k *keeper) entryWorks(ctx context.Context, exit string) bool {
	e := k.entry
	was := inUse(e.proxies)
	e.settle(ctx, was)
	if ctx.Err() != nil {
		return false
	}
	if inUse(e.proxies) != was {
		k.throughAnother(exit)
		return false
	}
	if e.vain {
		k.nobody(ctx, nil)
	}
	return !e.vain
}

// throughAnother is for an entry that has just been chosen.
func (k *keeper) throughAnother(exit string) {
	k.asked, k.patience, k.pause, k.due = time.Time{}, silence, firstWait, time.Now()
	k.bring(exit)
}

// bring takes the programs to the exit through the entry in use.
func (k *keeper) bring(exit string) {
	if keepsOne(k.proxies[exit]) { // the exit follows, and what programs have open goes on
		k.decide(true, false, 0)
		return
	}
	renew(k.proxies[exit])
	k.follow(exit, exit)
}

// otherEntry is for an entry that works and does not reach the exit.
func (k *keeper) otherEntry(ctx context.Context, exit string) bool {
	e := k.entry
	now := inUse(e.proxies)
	for _, name := range e.candidates(now) {
		if time.Now().Before(e.resting[name].until) {
			continue
		}
		answers := make(chan answer, 1)
		if e.ask(ctx, name, checkTimeout, answers); ctx.Err() != nil {
			return true
		}
		if !e.explain(<-answers) {
			e.leaveAlone(name)
			continue
		}
		e.leaveAlone(now)
		e.move(now, name)
		k.throughAnother(exit)
		return true
	}
	return false
}

// backThrough looks whether a better entry works again, and brings along what the exit keeps open for all programs.
func (k *keeper) backThrough() {
	select {
	case answers := <-k.entry.answers:
		was := inUse(k.entry.proxies)
		k.entry.comeBack(answers)
		if exit := k.proxies[inUse(k.proxies)]; inUse(k.entry.proxies) != was && !oneEach(exit) {
			renew(exit)
			if keepsOne(exit) {
				k.entry.cut(was)
			}
		}
	default:
	}
}

// quit ends the check of a connection that must not stay open on its own.
func quit(proxies map[string]C.Proxy, name string) {
	way := singleOf(proxies[name])
	door, _ := proxies[groupTop].(*entrance)
	if way == nil || door == nil || inUse(proxies) == name || carries(door.traffic, name) || laneNeeds(proxies, name) {
		return
	}
	way.drop()
}
