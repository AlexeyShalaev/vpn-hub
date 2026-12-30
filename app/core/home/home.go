// Package home knows the network around this computer: move and the guests of the core come in through it.
package home

import (
	"net"
	"net/netip"
	"slices"
	"strings"
)

// Is tells whether an address belongs to a home network.
func Is(address netip.Addr) bool {
	return address.Is4() && (address.IsPrivate() || address.IsLinkLocalUnicast())
}

// Addresses are those of this computer in the home network, the likely ones first. Android shows them only to Java.
func Addresses() (at []string) {
	each(func(card net.Interface, network netip.Prefix) {
		if !virtual(card.Name) && Is(network.Addr()) {
			at = append(at, network.Addr().String())
		}
	})
	slices.SortStableFunc(at, func(a, b string) int { return likely(a) - likely(b) })
	return at
}

// Beside is the address of this computer, with its network, on the card that reaches another device at home directly. It is
// not valid for a device behind a router or a VPN.
func Beside(other netip.Addr) (mine netip.Prefix) {
	each(func(_ net.Interface, network netip.Prefix) {
		if !mine.IsValid() && Is(network.Addr()) && network.Contains(other) && network.Addr() != other {
			mine = network
		}
	})
	return mine
}

// each leaves out VPNs: they have no number of a network card.
func each(take func(card net.Interface, network netip.Prefix)) {
	cards, _ := net.Interfaces()
	for _, card := range cards {
		if card.Flags&net.FlagUp == 0 || card.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 || len(card.HardwareAddr) != 6 {
			continue
		}
		addresses, _ := card.Addrs()
		for _, one := range addresses {
			if network, err := netip.ParsePrefix(one.String()); err == nil {
				take(card, network)
			}
		}
	}
}

// virtual are networks inside the computer.
func virtual(card string) bool {
	card = strings.ToLower(card)
	return slices.ContainsFunc([]string{"docker", "br-", "veth", "virbr", "vmnet", "vboxnet", "vmware", "virtualbox", "wg", "tun", "utun",
		"vethernet (default switch)", "vethernet (wsl"},
		func(start string) bool { return strings.HasPrefix(card, start) })
}

func likely(address string) int {
	return slices.IndexFunc([]string{"192.168.", "10.", "172.", ""}, func(start string) bool { return strings.HasPrefix(address, start) })
}
