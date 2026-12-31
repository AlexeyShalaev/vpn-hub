//go:build trial

package setup

import "net/netip"

// The new servers of the trials are virtual machines, and nobody on the internet can reach their addresses.
func init() { public = func(netip.Addr) bool { return true } }
