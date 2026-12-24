//go:build !android

package core

import (
	"net/netip"
	"testing"
)

func TestOnlyServersOnTheInternetAreLetThrough(t *testing.T) {
	for text, want := range map[string]bool{
		"203.0.113.7": true, "10.0.0.1": false, "198.18.0.9": false, "127.0.0.1": false, "2001:db8::1": false, "0.0.0.0": false,
	} {
		if got := isServer(netip.MustParseAddr(text)); got != want {
			t.Errorf("%s: %v", text, got)
		}
	}
}

func TestTheLastServersOfAnotherVPNAreRemembered(t *testing.T) {
	t.Cleanup(func() { lock.servers = nil })
	ip := netip.MustParseAddr("203.0.113.0")
	for range serversLimit + 1 {
		ip = ip.Next()
		rememberServer(ip)
		rememberServer(ip)
	}
	if len(lock.servers) != serversLimit || lock.servers[serversLimit-1] != ip {
		t.Error(lock.servers)
	}
}
