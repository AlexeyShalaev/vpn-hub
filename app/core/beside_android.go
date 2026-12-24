package core

import (
	"net/netip"

	C "github.com/metacubex/mihomo/constant"
)

// A phone has one VPN at a time.
func otherCards() ([]neighbour, bool)           { return nil, true }
func otherDNS([]neighbour) ([]netip.Addr, bool) { return nil, false }
func systemPeers() []netip.AddrPort             { return nil }
func letDNS([]netip.Addr)                       {}
func worthAsking() bool                         { return false }
func reallyHas(*C.Metadata) bool                { return true }
func rememberServer(netip.Addr)                 {}
