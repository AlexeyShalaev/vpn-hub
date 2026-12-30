package core

import (
	"context"
	"net/netip"
	"slices"
	"strings"

	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
)

// Where the guests of guests.go may go.

// forGuests closes the names and the addresses of this computer, of the home network and of other private ones. A server of
// the VPN has such a network of its own too.
func forGuests(m *C.Metadata) bool {
	if m.Host == "" {
		return isOutside(m.DstIP)
	}
	host := strings.TrimSuffix(strings.ToLower(m.Host), ".")
	zone := host[strings.LastIndex(host, ".")+1:]
	return zone != host && !slices.Contains([]string{"localhost", "local", "internal", "lan", "home", "arpa"}, zone) && !isAddress(host)
}

var notOutside = places(append([]string{"0.0.0.0/8", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4"}, privateNetworks...)...)

func isOutside(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.Is4() && !slices.ContainsFunc(notOutside, func(network netip.Prefix) bool { return network.Contains(ip) })
}

// guestRule looks where a name leads before a guest goes past the VPN: it may be this computer or the home network.
type guestRule struct{ C.Rule }

var leadsTo = func(ctx context.Context, name string) (netip.Addr, error) {
	return resolver.ResolveIPWithResolver(ctx, name, resolver.DirectHostResolver)
}

func wary(rules []C.Rule) {
	for i, rule := range rules {
		rules[i] = guestRule{rule}
	}
}

func (r guestRule) Match(m *C.Metadata, helper C.RuleMatchHelper) (bool, string) {
	yes, way := r.Rule.Match(m, helper)
	if !yes || way != "DIRECT" {
		return yes, way
	}
	if m.Host != "" {
		ctx, cancel := context.WithTimeout(context.Background(), C.DefaultTCPTimeout)
		defer cancel()
		ip, err := leadsTo(ctx, m.Host)
		if err != nil {
			return true, "REJECT"
		}
		if m.SniffHost == "" {
			m.SniffHost = m.Host
		}
		m.Host, m.DstIP = "", ip // the core would ask once more, and could get another answer
	}
	if !isOutside(m.DstIP) {
		return true, "REJECT"
	}
	return true, way
}
