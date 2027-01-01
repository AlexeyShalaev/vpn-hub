//go:build !windows

package core

import (
	"net"

	C "github.com/metacubex/mihomo/constant"
)

// ownerRule refuses whatever comes from an app that must not be in the VPN. Android only leads apps around the interface:
// any of them may still send into it on purpose, see the address of the server and tell it to others. It stands before all
// other rules. DNS never gets here: the core answers it itself, with made-up addresses.
type ownerRule struct{ host Host }

func (ownerRule) RuleType() C.RuleType    { return C.Uid }
func (ownerRule) Adapter() string         { return "REJECT" }
func (ownerRule) Payload() string         { return "an app outside the VPN" }
func (ownerRule) ProviderNames() []string { return nil }
func (ownerRule) ofSystem()               {}

func (r ownerRule) Match(m *C.Metadata, _ C.RuleMatchHelper) (bool, string) {
	from, _ := netAddress(m.RawSrcAddr)
	to, udp := netAddress(m.RawDstAddr) // not DstIP: for a site it is empty here
	if m.Type != C.TUN || from == nil || to == nil {
		return false, "REJECT"
	}
	return !r.host.Inside(udp, from.IP.String(), int32(from.Port), to.IP.String(), int32(to.Port), m.Host), "REJECT"
}

func netAddress(address net.Addr) (where *net.TCPAddr, udp bool) {
	switch a := address.(type) {
	case *net.TCPAddr:
		return a, false
	case *net.UDPAddr:
		return &net.TCPAddr{IP: a.IP, Port: a.Port}, true
	}
	return nil, false
}
