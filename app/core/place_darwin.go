package core

import (
	"net"
	"net/netip"
	"syscall"

	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

// systemPlace is the router with the number of its network card. An iPhone hides the number, and its mobile internet has no
// router: the DNS servers are told by NetworkIs there.
func systemPlace() string {
	text, err := route.FetchRIB(unix.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return ""
	}
	routes, _ := route.ParseRIB(route.RIBTypeRoute, text)
	for _, message := range routes {
		m, ok := message.(*route.RouteMessage)
		if !ok || !isDefault(m) {
			continue
		}
		card, err := net.InterfaceByIndex(m.Index)
		if err != nil || card.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		if gateway, ok := m.Addrs[syscall.RTAX_GATEWAY].(*route.Inet4Addr); ok {
			ip := netip.AddrFrom4(gateway.IP)
			return joinPlace(ip.String(), cardAt(routes, ip))
		}
	}
	return ""
}

// cardAt finds the number of a network card near this one.
func cardAt(routes []route.Message, ip netip.Addr) string {
	for _, message := range routes {
		m, ok := message.(*route.RouteMessage)
		if !ok || len(m.Addrs) <= syscall.RTAX_GATEWAY {
			continue
		}
		to, ok := m.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
		if link, isLink := m.Addrs[syscall.RTAX_GATEWAY].(*route.LinkAddr); ok && isLink && to.IP == ip.As4() && len(link.Addr) > 0 {
			return net.HardwareAddr(link.Addr).String()
		}
	}
	return ""
}
