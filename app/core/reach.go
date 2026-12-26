package core

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// The owner of a hub cannot see that a server is blocked: it works, and only the network of somebody in the family does
// not let them there. So the app tells its hub which of the servers of that hub answer it, and nothing else: no sites, no
// names of networks, no places. It is a header of the usual question for the profile, see hub/client.go and HubApi.kt.
//
// When a server answers only with other settings, see pick.go, the hub hears their id too, and the other devices of the
// family try them first.
//
// Nothing is checked only for that. What counts is what the keeper has found out anyway, see failover.go, and a silence
// counts only while this network works: when another server or an ordinary site has just answered.

const (
	reachHeader   = 3500             // bytes, proxies in front of a hub refuse longer ones
	reachSettled  = 10 * time.Minute // a restart of a server is shorter, and the hub waits for as long
	reachApart    = 4 * time.Minute  // between two questions only because of news
	reachCalm     = 30 * time.Second // a change may be over soon
	doubtful      = 30 * time.Minute // a second failure proves a silence only that soon after the first one
	heardLately   = 20 * time.Second
	mobileNetwork = "mobile"
	otherNetwork  = "other"
)

type sight struct {
	silent bool
	frozen bool // short checks pass there and mean nothing
	took   time.Duration
	since  time.Time
	at     time.Time
	doubt  time.Time // the first failure, one alone may be an accident
}

// reach is what this device has seen in the network where it is.
type reach struct {
	mu      sync.Mutex
	network int32 // as a number of networks plus one
	kind    string
	seen    map[string]*sight // connection → what is known
	heardAt time.Time         // when any of them answered

	revision string              // of the profile that the core runs
	servers  map[string]bool     // of that profile
	blocked  map[string][]string // server → kinds of networks where the hub takes it for blocked
	helped   map[string]offers   // kind of network → what has worked for others there
	sent     []string            // the silent ones of the header on its way
	talks    bool                // there is one
	told     map[string][]string // kind of network → the silent ones that the hub knows about
	asked    time.Time           // when there was news last
}

var sights = reach{told: map[string][]string{}}

// clock goes on while the device sleeps. Tests replace it.
var clock = func() time.Time { return time.Now().Round(0) }

func kindNow() string {
	if onMobile.Load() {
		return mobileNetwork
	}
	return otherNetwork
}

// of gives the connection in this network, nil for an answer that belongs to the network before.
func (r *reach) of(name string, network int32) *sight {
	if network != networks.Load() {
		return nil
	}
	if r.network != network+1 {
		r.network, r.kind, r.seen, r.heardAt, r.talks = network+1, kindNow(), map[string]*sight{}, time.Time{}, false
	}
	if r.seen[name] == nil {
		r.seen[name] = &sight{}
	}
	return r.seen[name]
}

// heard writes an answer down. A connection that the network freezes answers short checks, so only a page loaded
// through it, or the move there, says that it works.
func (r *reach) heard(name string, network int32, took time.Duration, loaded bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.of(name, network)
	if s == nil {
		return
	}
	now := clock()
	if r.heardAt = now; took > 0 {
		s.took = took
	}
	if s.frozen && !loaded {
		return
	}
	if s.silent || s.at.IsZero() {
		s.since = now
	}
	s.silent, s.frozen, s.doubt, s.at = false, false, time.Time{}, now
}

// quiet writes a failure down. The caller knows that the network works, and is sure when it has asked more than once.
func (r *reach) quiet(name string, network int32, sure bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.of(name, network)
	if s == nil {
		return
	}
	now := clock()
	if s.silent {
		s.at = now
		return
	}
	if now.Sub(s.doubt) > doubtful {
		if s.doubt = now; !sure {
			return
		}
	}
	s.silent, s.since, s.at = true, s.doubt, now
}

func (r *reach) froze(name string, network int32) {
	if r == nil {
		return
	}
	r.quiet(name, network, true)
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := r.of(name, network); s != nil {
		s.frozen = true
	}
}

// lately tells whether the network here has just let an answer through.
func (r *reach) lately() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.network == networks.Load()+1 && clock().Sub(r.heardAt) < heardLately
}

// forget is for the end of the VPN: the device may move without a word then.
func (r *reach) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.network, r.seen, r.talks = 0, nil, false
}

type reachProfile struct {
	Revision string        `json:"revision"`
	Servers  []reachServer `json:"servers"`
}

type reachServer struct {
	ID        string   `json:"id"`
	BlockedOn []string `json:"blockedOn"`
	Helped    map[string][]struct {
		Proto   string `json:"proto"`
		Variant string `json:"variant"`
		Devices int    `json:"devices"`
	} `json:"helped"`
}

// offers holds for how many devices a variant has worked: under the name of the connection and its id, as in
// "s1/awg quic", and under the protocol alone, for the other servers.
type offers map[string]int

// runs is for the profile that the core starts with. Another revision may have other addresses, so what is known about
// the old ones means nothing.
func (r *reach) runs(profileJSON string) {
	var profile reachProfile
	_ = json.Unmarshal([]byte(profileJSON), &profile)
	r.mu.Lock()
	if profile.Revision != r.revision || r.servers == nil {
		r.servers = map[string]bool{}
		r.revision, r.network, r.seen, r.talks, r.told = profile.Revision, 0, nil, false, map[string][]string{}
	}
	for _, server := range profile.Servers { // an iPhone runs a part of them at a time
		r.servers[server.ID] = true
	}
	r.mu.Unlock()
	r.hint(profileJSON)
}

// ReachHint takes from a fresh answer of the hub which servers it takes for blocked, and where. The automatic choice tries
// them last there, see ranking. Nothing is connected anew because of it.
func ReachHint(profileJSON string) { sights.hint(profileJSON) }

func (r *reach) hint(profileJSON string) {
	var profile reachProfile
	if json.Unmarshal([]byte(profileJSON), &profile) != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if profile.Revision != r.revision { // of another hub, or not in use yet
		return
	}
	r.blocked, r.helped = map[string][]string{}, map[string]offers{}
	for _, server := range profile.Servers {
		for kind, all := range server.Helped {
			if r.helped[kind] == nil {
				r.helped[kind] = offers{}
			}
			for _, one := range all {
				what := one.Proto + " " + one.Variant
				r.helped[kind][server.ID+"/"+what] += one.Devices
				r.helped[kind][what] += one.Devices
			}
		}
		if len(server.BlockedOn) > 0 {
			r.blocked[server.ID] = server.BlockedOn
		}
	}
}

// offered gives what has worked for others in this kind of network.
func (r *reach) offered() offers {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.helped[kindNow()] // hint never changes an old one
}

// avoids tells whether to try a server last: the hub takes it for blocked in this kind of network, and it has not answered
// this very device here.
func (r *reach) avoids(server string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !slices.Contains(r.blocked[server], kindNow()) {
		return false
	}
	if r.network == networks.Load()+1 {
		for name, s := range r.seen {
			if serverOf(name) == server && !s.at.IsZero() && !s.silent {
				return false
			}
		}
	}
	return true
}

func blockedLast(servers []string) []string {
	first, last := []string{}, []string{}
	for _, id := range servers {
		if sights.avoids(id) {
			last = append(last, id)
		} else {
			first = append(first, id)
		}
	}
	return append(first, last...)
}

var plainName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}/[a-z0-9_]{1,24}$`)

// ours tells a connection of the hub from a file of the person, about which the hub hears nothing.
func (r *reach) ours(name string) bool {
	return r.servers[serverOf(name)] && plainName.MatchString(name)
}

func (r *reach) hasOther(than []string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range r.servers {
		if !slices.Contains(than, id) {
			return true
		}
	}
	return false
}

// settled lists the connections that have been silent for long enough to talk about it.
func (r *reach) settled() (names []string) {
	for name, s := range r.seen {
		if r.ours(name) && s.silent && s.at.Sub(s.since) >= reachSettled {
			names = append(names, name)
		}
	}
	return names
}

// ReachNews tells that the hub should hear something before the usual time: a server has been silent for a while, or one
// that the hub knows as silent answers. It is asked when the app is awake anyway, and says yes once in a few minutes.
func ReachNews() bool { return sights.news() }

func (r *reach) news() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := clock()
	if r.network != networks.Load()+1 || Listed() || now.Sub(r.asked) < reachApart {
		return false
	}
	told := r.told[r.kind]
	news := slices.ContainsFunc(r.settled(), func(name string) bool { return !slices.Contains(told, name) })
	for _, name := range told {
		s := r.seen[name]
		news = news || s != nil && !s.silent && !s.at.IsZero() && now.Sub(s.since) >= reachCalm
	}
	if news {
		r.asked = now
	}
	return news
}

// ReachTold is called when the hub has answered a question with the header.
func ReachTold() { sights.wereTold() }

func (r *reach) wereTold() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.talks {
		return
	}
	told := slices.DeleteFunc(slices.Clone(r.told[r.kind]), func(name string) bool {
		s := r.seen[name]
		return s != nil && !s.at.IsZero() && !s.silent
	})
	for _, name := range r.sent {
		if !slices.Contains(told, name) {
			told = append(told, name)
		}
	}
	r.told[r.kind], r.talks = told, false
}

// Reach is the header for the hub whose saved profile this is. Empty when there is nothing to say: the core runs something
// else, or the network lets only permitted sites through, and then the silence of the servers says nothing about them.
// The numbers of a connection: milliseconds of its answer, 0 for silence; for how many seconds that is so; how many
// seconds ago it was seen last. Clocks of phones are wrong, so there is no time in it. After them the ids of the settings
// for the connections that answer only with other ones.
func Reach(profileJSON string) string { return sights.words(profileJSON, firstOf(tunnel.Proxies())) }

func (r *reach) words(profileJSON string, proxies map[string]C.Proxy) string {
	var profile reachProfile
	if json.Unmarshal([]byte(profileJSON), &profile) != nil {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.network != networks.Load()+1 || profile.Revision == "" || profile.Revision != r.revision || Listed() {
		return ""
	}
	names := []string{}
	for _, silent := range []bool{true, false} { // silence is worth more when there is no room for all
		for _, name := range slices.Sorted(maps.Keys(r.seen)) {
			if s := r.seen[name]; r.ours(name) && s.silent == silent && !s.at.IsZero() {
				names = append(names, name)
			}
		}
	}
	now, seen, size := clock(), map[string]map[string][3]int64{}, 100+len(r.revision)
	with := map[string]string{}
	for _, name := range names {
		if size += len(name) + 40; size > reachHeader {
			break
		}
		s := r.seen[name]
		word := [3]int64{0, seconds(now.Sub(s.since)), seconds(now.Sub(s.at))}
		if !s.silent {
			word[0] = min(max(s.took.Milliseconds(), 1), 60_000)
			if id := wears(proxies[name]); id != "" {
				with[name] = id
				size += len(name) + len(id) + 6
			}
		}
		server, proto, _ := strings.Cut(name, "/")
		if seen[server] == nil {
			seen[server] = map[string][3]int64{}
		}
		seen[server][proto] = word
	}
	if len(seen) == 0 {
		return ""
	}
	r.sent = r.settled()
	r.talks = true
	words := map[string]any{"v": 1, "net": r.kind, "rev": r.revision, "seen": seen}
	if len(with) > 0 {
		words["with"] = with
	}
	text, _ := json.Marshal(words)
	return string(text)
}

func seconds(d time.Duration) int64 { return min(max(int64(d/time.Second), 0), 86_400) }
