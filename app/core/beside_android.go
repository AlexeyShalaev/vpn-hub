package core

import "net/netip"

// A phone has one VPN at a time.
func otherCards() ([]neighbour, bool)           { return nil, true }
func otherDNS([]neighbour) ([]netip.Addr, bool) { return nil, false }
func systemPeers() []netip.AddrPort             { return nil }
func letDNS([]netip.Addr)                       {}
func worthAsking() bool                         { return false }
func rememberServer(netip.Addr)                 {}
