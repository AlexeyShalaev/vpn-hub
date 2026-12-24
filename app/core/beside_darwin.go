package core

import (
	"net"
	"net/netip"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"

	C "github.com/metacubex/mihomo/constant"
	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

func worthAsking() bool { return true } // finding the program of a connection is quick here

func reallyHas(*C.Metadata) bool { return true } // the core takes no other program here

// otherCards are those that may belong to another VPN. ordinary tells that a usual card has a default route.
func otherCards() (cards []neighbour, ordinary bool) {
	list, _ := net.Interfaces()
	text, err := route.FetchRIB(unix.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return nil, true
	}
	routes, _ := route.ParseRIB(route.RIBTypeRoute, text)
	for _, one := range list {
		virtual := one.Flags&net.FlagPointToPoint != 0 || strings.HasPrefix(one.Name, "feth") || strings.HasPrefix(one.Name, "tap")
		if one.Flags&net.FlagUp == 0 || isOwn4(one) {
			continue
		}
		if !virtual {
			ordinary = ordinary || slices.ContainsFunc(routes, func(message route.Message) bool {
				m, ok := message.(*route.RouteMessage)
				return ok && m.Index == one.Index && isDefault(m)
			})
			continue
		}
		card := neighbour{Card: one.Name, Dialled: strings.HasPrefix(one.Name, "ppp")}
		for _, message := range routes {
			if m, ok := message.(*route.RouteMessage); ok && m.Index == one.Index {
				if network, ok := networkOf(m); ok {
					card.Networks = append(card.Networks, network)
				}
			}
		}
		if len(card.Networks) > 0 {
			card.Networks = inLine(card.Networks)
			cards = append(cards, card)
		}
	}
	return cards, ordinary
}

// isDefault also takes the route that only programs bound to the card use: a usual card keeps that one when a VPN of the
// system takes the default route.
func isDefault(m *route.RouteMessage) bool {
	if m.Flags&unix.RTF_UP == 0 || m.Flags&unix.RTF_GATEWAY == 0 || len(m.Addrs) <= syscall.RTAX_NETMASK {
		return false
	}
	to, ok := m.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
	if !ok || to.IP != [4]byte{} || m.Flags&unix.RTF_HOST != 0 {
		return false
	}
	mask, ok := m.Addrs[syscall.RTAX_NETMASK].(*route.Inet4Addr)
	return !ok || mask.IP == [4]byte{}
}

func isOwn4(card net.Interface) bool {
	list, _ := card.Addrs()
	for _, one := range list {
		if network, ok := one.(*net.IPNet); ok && network.IP.String() == TunAddress {
			return true
		}
	}
	return false
}

// networkOf leaves out the routes that only programs bound to the card use, and those of the system itself.
func networkOf(m *route.RouteMessage) (netip.Prefix, bool) {
	const local, broadcast, multicast = 0x200000, 0x400000, 0x800000
	if m.Flags&(unix.RTF_IFSCOPE|local|broadcast|multicast) != 0 || m.Flags&unix.RTF_UP == 0 || len(m.Addrs) <= syscall.RTAX_NETMASK {
		return netip.Prefix{}, false
	}
	to, ok := m.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
	if !ok {
		return netip.Prefix{}, false
	}
	size := 32
	if m.Flags&unix.RTF_HOST == 0 {
		size = 0
		if mask, ok := m.Addrs[syscall.RTAX_NETMASK].(*route.Inet4Addr); ok {
			size, _ = net.IPMask(mask.IP[:]).Size()
		}
	}
	network := netip.PrefixFrom(netip.AddrFrom4(to.IP), size).Masked()
	return network, !network.Addr().IsMulticast() && !network.Addr().IsLinkLocalUnicast()
}

func otherDNS(cards []neighbour) ([]netip.Addr, bool) {
	if len(cards) == 0 {
		return nil, false
	}
	report, _ := exec.Command("/usr/sbin/scutil", "--dns").Output()
	readDNS(string(report), cards)
	return nil, false
}

var (
	dnsZone = regexp.MustCompile(`(?m)^\s*(?:domain|search domain\[\d+\])\s*: (\S+)`)
	dnsCard = regexp.MustCompile(`if_index : \d+ \((\S+)\)`)
)

// readDNS reads the report of `scutil --dns`. A part without a card belongs to the VPN that has the network of the
// server.
func readDNS(report string, cards []neighbour) {
	for _, part := range strings.Split(report, "resolver #")[1:] {
		servers, zones, card := []string{}, []string{}, ""
		for _, found := range dnsServer.FindAllStringSubmatch(part, -1) {
			servers = append(servers, found[1])
		}
		for _, found := range dnsZone.FindAllStringSubmatch(part, -1) {
			zones = append(zones, found[1])
		}
		if found := dnsCard.FindStringSubmatch(part); found != nil {
			card = found[1]
		}
		if !slices.ContainsFunc(cards, func(one neighbour) bool { return one.Card == card }) {
			card = "" // wg-quick gives its server to the usual card
		}
		giveDNS(cards, card, addressesOf(servers), zones)
	}
}

func letDNS([]netip.Addr) {} // the system reaches them itself

func systemPeers() []netip.AddrPort { return nil } // every VPN is a program on a Mac
