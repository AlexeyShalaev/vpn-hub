//go:build !android

package core

import (
	"net/netip"
	"strings"
	"testing"
)

func TestRulesOfLinux(t *testing.T) {
	now := passes{Card: "vpnhub", Cards: []string{"wg0"}, Servers: []netip.Addr{netip.MustParseAddr("203.0.113.7")}}
	rules, err := lockRules(now, "1:name=systemd:/x\n0::/system.slice/vpn-hub.service\n")
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, line := range []string{ // the first that fits decides
		`{ "lo", "vpnhub", "wg0" } accept`, "{ 203.0.113.7 } accept", "dport 53 goto closed", "192.168.0.0/16", "fe80::/10",
		`level 2 "system.slice/vpn-hub.service" accept`,
	} {
		at := strings.Index(rules, line)
		if at <= last {
			t.Errorf("%q is not in its place:\n%s", line, rules)
		}
		last = at
	}
	if _, err := lockRules(passes{}, "1:name=systemd:/x\n"); err == nil {
		t.Error("rules without a way for the service itself")
	}
}
