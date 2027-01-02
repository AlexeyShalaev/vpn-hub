package core

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Own ways: some sites and programs have a server of their own, at the same time as everything else uses the usual way.
// Connections are the same ones that the usual way has, because a server answers only one of two with the same keys. A
// way that nobody uses has nothing open and asks nothing. When a server of the hub is silent, its sites go the usual way;
// a file of the person never lets its sites go anywhere else.

// Way is one line of the person's list: what goes where.
type Way struct {
	Sites  []string `json:"sites"`
	App    string   `json:"app"`    // a program, like those of Settings.Apps
	Set    string   `json:"set"`    // a ready set, see lists/sets.txt
	Server string   `json:"server"` // of the hub, or the id of a file for the whole internet
	Proto  string   `json:"proto"`  // empty for the automatic choice
}

const (
	waysPart = "ways" // of the config: where the ways lead, in the order of their groups
	groupWay = "way:"
)

// target is how the status calls the way.
func (w Way) target() string {
	if w.Proto == "" || ownID.MatchString(w.Server) {
		return w.Server
	}
	return w.Server + "/" + w.Proto
}

func (set Settings) wants(server string) bool {
	return slices.ContainsFunc(set.Ways, func(way Way) bool { return way.Server == server })
}

//go:embed lists/sets.txt
var setsText string

// readySet gives the rules of a set, without where they lead.
func readySet(id string) (rules []string) {
	_, text, found := strings.Cut(comment.ReplaceAllString(setsText, ""), "["+id+"]")
	if !found || id == "" {
		return nil
	}
	text, _, _ = strings.Cut(text, "[")
	for _, one := range strings.Fields(text) {
		if strings.Contains(one, "/") {
			rules = append(rules, "IP-CIDR,"+one+",no-resolve")
		} else {
			rules = append(rules, "DOMAIN-SUFFIX,"+one)
		}
	}
	return rules
}

// wayParts is what the ways add to the config.
type wayParts struct {
	sites, programs []string // rules
	sets            map[string]any
	groups          []any
	targets         []string // of the groups
}

func (set Settings) wayParts(usable map[string][]string, own map[string]string) wayParts {
	parts := wayParts{sets: map[string]any{}, targets: []string{}}
	leads := func(way Way) string {
		if ownID.MatchString(way.Server) {
			if name := own[way.Server]; name != "" {
				return name
			}
			return "REJECT" // rather nothing than another way
		}
		protos := []string{way.Proto}
		if way.Proto == "" {
			protos = protos[:0]
			for _, name := range usable[way.Server] {
				protos = append(protos, strings.TrimPrefix(name, way.Server+"/"))
			}
			protos = set.automatic(way.Server, protos)
		}
		names := []string{}
		for _, proto := range protos {
			if name := way.Server + "/" + proto; slices.Contains(usable[way.Server], name) {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			return groupTop
		}
		i := slices.Index(parts.targets, way.target())
		if i < 0 {
			i = len(parts.targets)
			parts.targets = append(parts.targets, way.target())
			parts.groups = append(parts.groups, group(fmt.Sprint(groupWay, i), names))
		}
		return fmt.Sprint(groupWay, i)
	}
	type line struct{ site, to string }
	sites, sets := []line{}, []string{}
	for _, way := range set.Ways {
		if way.Server == "" {
			continue
		}
		to := leads(way)
		for _, text := range way.Sites {
			if site, err := NormalizeSite(text); err == nil {
				sites = append(sites, line{site, to})
			}
		}
		if rules := readySet(way.Set); len(rules) > 0 && parts.sets["set-"+way.Set] == nil {
			parts.sets["set-"+way.Set] = map[string]any{"type": "inline", "behavior": "classical", "payload": rules}
			// a set has whole zones
			sets = append(sets, "AND,((RULE-SET,set-"+way.Set+"),(RULE-SET,"+adNames+")),REJECT")
			sets = append(sets, orNothing("RULE-SET,set-"+way.Set, to, ",no-resolve")...)
		}
		if way.App != "" {
			for _, program := range programRules([]string{way.App}) {
				parts.programs = append(parts.programs, orNothing(program, to, "")...)
			}
		}
	}
	// a part of a site before the whole site
	slices.SortStableFunc(sites, func(a, b line) int { return cmp.Compare(len(b.site), len(a.site)) })
	for _, one := range sites {
		parts.sites = append(parts.sites, siteRule(one.site, one.to)...)
	}
	parts.sites = append(parts.sites, sets...)
	return parts
}

// ledTo tells where the own ways lead a site, empty when nowhere. The site is what NormalizeSite gives.
func ledTo(site string, ways []Way) string {
	target, _, _ := led(site, ways)
	return target
}

// led also gives the line that takes the site there: one of the person, or a set.
func led(site string, ways []Way) (target, line string, set bool) {
	for _, way := range ways {
		for _, text := range way.Sites {
			if one, err := NormalizeSite(text); err == nil && way.Server != "" && takesIn(one, site) && len(one) > len(line) {
				target, line = way.target(), one
			}
		}
	}
	if target != "" {
		return target, line, false
	}
	for _, way := range ways {
		for _, rule := range readySet(way.Set) {
			if way.Server != "" && takesIn(strings.Split(rule, ",")[1], site) {
				return way.target(), way.Set, true
			}
		}
	}
	return "", "", false
}

// LedSites tells the interface where the own ways lead sites: it gets {"sites": […], "ways": […]} and gives {"site": where},
// without the sites that go nowhere special.
func LedSites(text string) string {
	var ask struct {
		Sites []string
		Ways  []Way
	}
	out := map[string]string{}
	_ = json.Unmarshal([]byte(text), &ask)
	for _, one := range ask.Sites {
		if site, err := NormalizeSite(one); err == nil {
			if target := ledTo(site, ask.Ways); target != "" {
				out[one] = target
			}
		}
	}
	answer, _ := json.Marshal(out)
	return string(answer)
}

// askInside makes a tunnel find the addresses of its sites itself: otherwise the usual way would hear their names. The
// other protocols send the name to the server.
func askInside(connection map[string]any, servers []string) {
	if kind := connection["type"]; kind == "wireguard" || kind == "openvpn" {
		connection["remote-dns-resolve"], connection["dns"] = true, servers
	}
}

// --- a way at work ---

const (
	laneEvery = 10 * time.Minute // between its questions while programs use it
	laneRests = time.Minute      // after the last program its tunnel is closed
	lanePause = 6                // times longer than the usual way it waits before it asks a silent server again
)

// lane is a way to a server of the hub. It has a keeper of its own, which wakes up with the first program.
type lane struct {
	*entrance
	target string
	all    map[string]C.Proxy // of the whole VPN
	ways   map[string]C.Proxy // what its keeper chooses from
	silent atomic.Int32       // the network, as a number of networks plus one, where the server does not answer
	lent   *statistic.Manager // what goes the usual way meanwhile
	awake  atomic.Bool
	anew   atomic.Bool // the person has just chosen it, so the server is asked at once
}

// openLanes puts them in the places of their groups.
func openLanes(all map[string]C.Proxy, targets any) {
	list, _ := targets.([]any)
	straight := firstOf(all)
	for i, target := range list {
		name := fmt.Sprint(groupWay, i)
		group, ok := straight[name]
		if !ok {
			continue
		}
		l := &lane{entrance: newEntrance(group), target: fmt.Sprint(target), all: all, lent: &statistic.Manager{}}
		l.whole, l.ways = all, map[string]C.Proxy{groupTop: l.entrance}
		for _, member := range members(straight, name) {
			l.ways[member], l.ways[serverOf(member)] = straight[member], group
		}
		all[name] = l
	}
}

func lanesOf(proxies map[string]C.Proxy) (lanes []*lane) {
	if door, _ := proxies[groupTop].(*entrance); door != nil && door.exits != nil {
		proxies = door.exits
	} else if door != nil && door.whole != nil {
		proxies = door.whole
	}
	for _, proxy := range proxies {
		if l, ok := proxy.(*lane); ok {
			lanes = append(lanes, l)
		}
	}
	return lanes
}

func (l *lane) DialContext(ctx context.Context, target *C.Metadata) (C.Conn, error) {
	conn, usual, err := byLane(l, ctx, func(ctx context.Context, by C.Proxy) (C.Conn, error) { return by.DialContext(ctx, target) })
	if err == nil && usual {
		conn = statistic.NewTCPTracker(conn, l.lent, target, nil, 0, 0, true)
	}
	return conn, err
}

func (l *lane) ListenPacketContext(ctx context.Context, target *C.Metadata) (C.PacketConn, error) {
	conn, usual, err := byLane(l, ctx, func(ctx context.Context, by C.Proxy) (C.PacketConn, error) {
		return by.ListenPacketContext(ctx, target)
	})
	if err == nil && usual {
		conn = statistic.NewUDPTracker(conn, l.lent, target, nil, 0, 0, true)
	}
	return conn, err
}

func (l *lane) SupportUDP() bool {
	if l.away() || l.shares() {
		return l.all[groupTop].SupportUDP()
	}
	return l.entrance.SupportUDP()
}

func byLane[T any](l *lane, ctx context.Context, open func(context.Context, C.Proxy) (T, error)) (conn T, usual bool, err error) {
	if l.shares() {
		conn, err = open(ctx, l.all[groupTop])
		return conn, false, err
	}
	l.awake.Store(true)
	if !l.away() {
		if conn, err = open(ctx, l.entrance); err == nil || !l.away() || errors.Is(ctx.Err(), context.Canceled) {
			return conn, false, err
		}
		next, cancel := context.WithTimeout(context.WithoutCancel(ctx), C.DefaultTCPTimeout)
		defer cancel()
		ctx = next
	}
	l.call() // the server may be back
	conn, err = open(ctx, l.all[groupTop])
	return conn, true, err
}

// away tells that the server is silent and its sites go the usual way.
func (l *lane) away() bool { return l.silent.Load() == networks.Load()+1 }

// lend sends the programs the usual way, also those that have something open.
func (l *lane) lend() {
	if l.away() {
		return
	}
	l.silent.Store(networks.Load() + 1)
	note("%s: silent, its sites go the usual way", l.target)
	var turns *turnstile
	if door, _ := l.all[groupTop].(*entrance); door != nil && loudWay(l.all, inUse(l.all)) {
		turns = &door.turns
	}
	closeAll(tracked(l.traffic, func(statistic.Tracker) bool { return true }), turns)
}

func (l *lane) back() {
	if l.away() {
		l.silent.Store(0)
		note("%s: answers again", l.target)
	}
}

// chosen is for a new line of the person: whoever sends something to a silent server wants to know whether it works now. Its
// programs wait for the answer, like after a new start.
func (l *lane) chosen() {
	if !l.away() {
		return
	}
	l.silent.Store(0)
	note("%s: asked again, it has just been chosen", l.target)
	l.mu.Lock()
	l.calm = time.Time{}
	l.mu.Unlock()
	l.anew.Store(true)
	l.call()
}

// shares tells that the usual way, which goes through another server, holds the very tunnel that the way wants. The server
// answers one of two with the same keys, so the way takes another protocol, or goes along.
func (l *lane) shares() bool {
	exit := inUse(l.all)
	if entryOf(l.all) == nil || !keepsOne(l.all[exit]) || inUse(l.ways) != exit {
		return false
	}
	for _, name := range ranking(l.ways, exit) {
		if name != exit {
			use(l.ways, name)
			return false
		}
	}
	return true
}

// needs tells whether the way needs a connection.
func (l *lane) needs(name string) bool {
	if l.ways[name] == nil || !l.awake.Load() {
		return false
	}
	return inUse(l.ways) == name && !l.shares() || carries(l.traffic, name)
}

func carries(traffic *statistic.Manager, name string) bool {
	return len(tracked(traffic, func(c statistic.Tracker) bool { return slices.Contains(c.Chains(), name) })) > 0
}

func laneNeeds(proxies map[string]C.Proxy, name string) bool {
	return slices.ContainsFunc(lanesOf(proxies), func(l *lane) bool { return l.needs(name) })
}

// state is "ok", "away" when the sites go the usual way, or empty while nobody uses the way.
func (l *lane) state() string {
	if l.away() {
		return "away"
	}
	if !l.awake.Load() {
		return ""
	}
	proxies := l.ways
	if l.shares() {
		proxies = l.all
	}
	if _, _, health := state(proxies); health == "ok" {
		return health
	}
	return ""
}

// waysHealth tells about every way to a server of the hub. Files of the person are in ownHealth.
func waysHealth(proxies map[string]C.Proxy) map[string]string {
	out := map[string]string{}
	for _, l := range lanesOf(proxies) {
		out[l.target] = l.state()
	}
	return out
}

func (l *lane) watch(ctx context.Context) {
	k := newKeeper(l.ways)
	k.lane, k.every = l, laneEvery
	l.keep(ctx, k, laneRests)
}

// keep looks after the way only while programs use it.
func (l *lane) keep(ctx context.Context, k *keeper, rests time.Duration) {
	for k.sleep(ctx, 24*time.Hour) {
		l.awake.Store(true)
		for last := time.Now(); time.Since(last) < rests; {
			if !k.sleep(ctx, k.look(ctx)) {
				return
			}
			if l.busy() {
				last = time.Now()
			}
		}
		if l.awake.Store(false); !l.busy() {
			l.rest()
		}
	}
}

func (l *lane) busy() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	any := func(statistic.Tracker) bool { return true }
	return l.opening > 0 || len(tracked(l.traffic, any)) > 0 || len(tracked(l.lent, any)) > 0
}

// rest closes the tunnels that would greet their server for as long as they live.
func (l *lane) rest() {
	usual := []map[string]C.Proxy{l.all, firstOf(l.all)}
	for name, proxy := range l.ways {
		if !strings.Contains(name, "/") || laneNeeds(l.all, name) || slices.ContainsFunc(usual, func(proxies map[string]C.Proxy) bool {
			door, _ := proxies[groupTop].(*entrance)
			return proxies[name] == proxy && (inUse(proxies) == name || door != nil && carries(door.traffic, name))
		}) {
			continue
		}
		if way := singleOf(proxy); way != nil {
			way.drop()
		} else if proxy.Type() == C.Hysteria2 {
			renew(proxy)
		}
	}
}
