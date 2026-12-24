//go:build !windows

package core

import (
	"net"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

type fakeHost struct {
	Host
	asked string
	known bool
}

func (o *fakeHost) Program(bool, string, int32, string, int32) string { return "" }

func (o *fakeHost) Inside(udp bool, from string, fromPort int32, to string, toPort int32, site string) bool {
	o.asked = from + " " + to + " " + site
	return o.known
}

func TestOnlyAppsOfTheVPNMayUseIt(t *testing.T) {
	from := &net.TCPAddr{IP: net.IPv4(198, 18, 0, 1), Port: 40000}
	to := &net.UDPAddr{IP: net.IPv4(198, 18, 0, 9), Port: 443}
	for _, c := range []struct {
		about         string
		meta          C.Metadata
		known, refuse bool
	}{
		{"an app of the VPN", C.Metadata{Type: C.TUN, Host: "a.example", RawSrcAddr: from, RawDstAddr: to}, true, false},
		{"another one", C.Metadata{Type: C.TUN, Host: "a.example", RawSrcAddr: from, RawDstAddr: to}, false, true},
		{"the check of the core itself", C.Metadata{Type: C.INNER}, false, false},
	} {
		host := &fakeHost{known: c.known}
		if refuse, way := (ownerRule{host}).Match(&c.meta, C.RuleMatchHelper{}); refuse != c.refuse || way != "REJECT" {
			t.Error(c.about, refuse, way)
		}
		if c.meta.Type == C.TUN && host.asked != "198.18.0.1 198.18.0.9 a.example" {
			t.Error(c.about, host.asked)
		}
	}
}
