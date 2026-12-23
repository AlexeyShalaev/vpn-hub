//go:build !android

package core

import (
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// ownCard is the interface of this VPN. A Mac gives it a name of its own, there it is told by its address.
var ownCard string

var programs struct {
	sync.Mutex
	seen  time.Time
	found bool
}

func inLine(networks []netip.Prefix) []netip.Prefix {
	slices.SortFunc(networks, func(a, b netip.Prefix) int {
		if order := a.Addr().Compare(b.Addr()); order != 0 {
			return order
		}
		return a.Bits() - b.Bits()
	})
	return slices.Compact(networks)
}

func addressesOf(list []string) (out []netip.Addr) {
	for _, text := range list {
		if ip, err := netip.ParseAddr(text); err == nil && ip.Is4() {
			out = append(out, ip)
		}
	}
	return out
}

// listedPeers reads the answer of "wg show all endpoints": a card, a key and an address in every line.
func listedPeers(answer string) (peers []netip.AddrPort) {
	for line := range strings.Lines(answer) {
		if peer, err := netip.ParseAddrPort(strings.TrimSpace(line[strings.LastIndexByte(line, '\t')+1:])); err == nil {
			peers = append(peers, peer)
		}
	}
	slices.SortFunc(peers, netip.AddrPort.Compare)
	return slices.Compact(peers)
}
