package core

import (
	"context"
	"encoding/json"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// What needs the VPN. The person decides it for whole services of the catalogue, or for a site that is in none: some go
// through the VPN and some past it, whatever the lists say. A service goes one way as a whole, or its sign-in and its videos
// would come from two addresses. Like the lists of the guard, a new choice takes its place at once: what is open stays open,
// and the next connection goes the new way.

// The ways of Settings.Services. "auto" is past the VPN in the networks where the service opens without it, and through the
// VPN in all others: that is why nobody needs a list for each country. Others come from a newer app, and then the site goes the usual way.
const (
	needsVPN    = "vpn"
	needsNoVPN  = "direct"
	needsCheck  = "auto"
	throughRule = "needs-" + needsVPN // names of the rule providers
	pastRule    = "needs-" + needsNoVPN
)

// needs leaves out what nobody can send another way: networks that carry sites of everybody, and what is not a site.
func (set Settings) needs() map[string]string {
	needs := map[string]string{}
	for what, way := range set.Services {
		if way != needsVPN && way != needsNoVPN && way != needsCheck {
			continue
		}
		if one, ok := services()[what]; ok {
			if one.Kind != sharedKind {
				needs[what] = way
			}
		} else if site, err := NormalizeSite(what); err == nil && !strings.Contains(site, "/") {
			needs[site] = way
		}
	}
	return needs
}

// needRulesOf stand behind the choices about programs and before all lists. A service has whole zones, so the names of
// advertising are closed first.
func needRulesOf() (rules []string) {
	for _, one := range [][2]string{{pastRule, "DIRECT"}, {throughRule, groupTop}} {
		rules = append(rules, "AND,((RULE-SET,"+one[0]+"),(RULE-SET,"+adNames+")),REJECT")
		rules = append(rules, orNothing("RULE-SET,"+one[0], one[1], "")...)
	}
	return rules
}

// needOf gives the way of a name, or of an address without one: through the VPN or past it. It is empty for what the person
// has chosen nothing about.
func (g *guard) needOf(host string, ip netip.Addr) string {
	if g == nil || len(g.needs) == 0 {
		return ""
	}
	what, way := g.needAt(host, ip)
	if way == needsCheck {
		if way = needsVPN; (*opensHere.Load())[what] {
			way = needsNoVPN
		}
	}
	return way
}

func (g *guard) needAt(host string, ip netip.Addr) (what, way string) {
	if host == "" || isAddress(host) {
		what = serviceAtAddress(ip)
		return what, g.needs[what]
	}
	for zone, inner := host, true; inner; _, zone, inner = strings.Cut(zone, ".") {
		if way := g.needs[zone]; way != "" && strings.Contains(zone, ".") {
			return zone, way
		}
	}
	what = serviceOf(host)
	return what, g.needs[what]
}

// needRule asks for the choices of this moment, like guardRule.
type needRule struct {
	guardRule
	way string
}

var needRules = []needRule{{guardRule{pastRule}, needsNoVPN}, {guardRule{throughRule}, needsVPN}}

func (r needRule) Match(m *C.Metadata, _ C.RuleMatchHelper) bool {
	return guarding.Load().needOf(strings.TrimSuffix(strings.ToLower(m.RuleHost()), "."), m.DstIP) == r.way
}

// --- "auto" ---

const (
	needsAgain = 24 * time.Hour  // an answer is old then; it is used until there is another one
	needsRetry = 5 * time.Minute // after a doubt, twice as long after every next one
	needsRests = 6 * time.Hour
	needsLook  = 10 * time.Minute // a computer may move to another network without a word
)

var (
	opensHere = func() *atomic.Pointer[map[string]bool] { // what "auto" sends past the VPN in this network
		p := &atomic.Pointer[map[string]bool]{}
		p.Store(&map[string]bool{})
		return p
	}()
	needsNews = make(chan struct{}, 1)
	askPast   = OpensPast // tests replace it
)

// lookAgain is called when there may be something else to check: another choice, another network, a new answer.
func lookAgain() {
	select {
	case needsNews <- struct{}{}:
	default:
	}
}

// watchNeeds finds out for every service with the way "auto" whether it opens here without the VPN. It asks about one at a
// time. The provider sees their names: the person has agreed to that with the choice, and nothing else is asked about.
func watchNeeds(ctx context.Context) {
	place, tried := "", map[string]int{}
	due := map[string]time.Time{}
	for ctx.Err() == nil {
		guardWork.Lock()
		home := guardWork.home
		guardWork.Unlock()
		asks := []string{}
		if g := guarding.Load(); g != nil {
			for what, way := range g.needs {
				if way == needsCheck {
					asks = append(asks, what)
				}
			}
		}
		slices.Sort(asks)
		wait := needsLook
		if len(asks) == 0 {
			opensHere.Store(&map[string]bool{})
			wait = 24 * time.Hour
		} else {
			if now := placeNow(); now != place {
				place = now
				clear(tried)
				clear(due)
			}
			if next := lookHere(home, place, asks, due); next != "" {
				var one passedOne
				_ = json.Unmarshal([]byte(askPast(home, next)), &one)
				if tried[next]++; one.Result != pastUnsure {
					tried[next] = 0
				}
				due[next] = time.Now().Add(min(needsRetry<<min(tried[next], 10), needsRests))
				continue
			}
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-needsNews:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// lookHere takes what is known about this network and gives the next one to ask about. Nothing is remembered about a network
// that cannot be told from others, so nobody is asked there and everything goes through the VPN.
func lookHere(home, place string, asks []string, due map[string]time.Time) (next string) {
	open := map[string]bool{}
	if place != "" {
		known := passed.known(home, place)
		for _, what := range asks {
			one, ok := known[what]
			if ok && one.Result == pastOpens {
				open[what] = true
			}
			if next == "" && (!ok || clock().Sub(one.At) >= needsAgain) && !time.Now().Before(due[what]) {
				next = what
			}
		}
	}
	if !maps.Equal(open, *opensHere.Load()) {
		opensHere.Store(&open)
	}
	return next
}
