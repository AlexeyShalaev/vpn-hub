package core

import (
	"net/netip"
	"strings"

	C "github.com/metacubex/mihomo/constant"
)

// What needs the VPN. The person decides it for whole services of the catalogue, or for a site that is in none: some go
// through the VPN and some past it, whatever the lists say. A service goes one way as a whole, or its sign-in and its videos
// would come from two addresses. Like the lists of the guard, a new choice takes its place at once: what is open stays open,
// and the next connection goes the new way.

// The two ways of Settings.Services. Others come from a newer app, and then the site goes the usual way.
const (
	needsVPN    = "vpn"
	needsNoVPN  = "direct"
	throughRule = "needs-" + needsVPN // names of the rule providers
	pastRule    = "needs-" + needsNoVPN
)

// needs leaves out what nobody can send another way: networks that carry sites of everybody, and what is not a site.
func (set Settings) needs() map[string]string {
	needs := map[string]string{}
	for what, way := range set.Services {
		if way != needsVPN && way != needsNoVPN {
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

// needOf gives the way that the person has chosen for a name, or for an address without one. It is empty for the rest.
func (g *guard) needOf(host string, ip netip.Addr) string {
	if g == nil || len(g.needs) == 0 {
		return ""
	}
	if host == "" || isAddress(host) {
		return g.needs[serviceAtAddress(ip)]
	}
	for zone, inner := host, true; inner; _, zone, inner = strings.Cut(zone, ".") {
		if way := g.needs[zone]; way != "" && strings.Contains(zone, ".") {
			return way
		}
	}
	return g.needs[serviceOf(host)]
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
