//go:build !android

package core

import (
	"net/netip"
	"os"
	"slices"
	"strings"
)

// Where the real DNS servers of the network are written: with systemd-resolved, with a helper of
// NetworkManager, without any helper.
var serverLists = []string{"/run/systemd/resolve/resolv.conf", "/run/NetworkManager/no-stub-resolv.conf", "/etc/resolv.conf"}

// networkDNS gives the DNS servers of the network that this computer is in. While the VPN is on, everybody
// else gets the VPN as the DNS server, the core included.
func networkDNS() []string {
	for _, file := range serverLists {
		text, _ := os.ReadFile(file)
		if servers := listedDNS(string(text)); len(servers) > 0 {
			return servers
		}
	}
	return nil
}

func listedDNS(text string) (servers []string) {
	own := netip.PrefixFrom(netip.MustParseAddr(TunAddress), TunAddressPrefix).Masked()
	for _, line := range strings.Split(text, "\n") {
		words := strings.Fields(line)
		if len(words) < 2 || words[0] != "nameserver" {
			continue
		}
		ip, err := netip.ParseAddr(words[1])
		if err == nil && ip.Is4() && !ip.IsLoopback() && !own.Contains(ip) && !slices.Contains(servers, words[1]) {
			servers = append(servers, words[1])
		}
	}
	return servers
}
