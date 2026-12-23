package core

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// dnsServers turns the comma separated addresses Android reports into what the core expects, with a port.
func dnsServers(text string) []string {
	out := []string{}
	for _, part := range strings.Split(text, ",") {
		if addr, err := netip.ParseAddr(strings.TrimSpace(part)); err == nil {
			out = append(out, net.JoinHostPort(addr.String(), "53"))
		}
	}
	return out
}

// directDNS are the servers that know the sites which go past the VPN.
var directDNS = []string{"system"}

var addressesSeen string

// findDirectDNS is called before every start. The caller holds mu.
func findDirectDNS() {
	if servers := notTheirs(networkDNS()); len(servers) > 0 {
		directDNS = servers
	}
}

// DNSMoved tells that the computer has come to a network with other DNS servers, so the VPN must be started
// again.
func DNSMoved() bool {
	list, _ := net.InterfaceAddrs()
	mu.Lock()
	defer mu.Unlock()
	if fmt.Sprint(list) == addressesSeen {
		return false
	}
	lookAround(true)
	servers := notTheirs(networkDNS())
	if len(servers) == 0 {
		return false // no network at the moment
	}
	addressesSeen = fmt.Sprint(list)
	return !slices.Equal(servers, directDNS)
}

var dnsServer = regexp.MustCompile(`nameserver\[\d+\] : (\S+)`)

// scopedDNS reads the report of `scutil --dns`: the servers that belong to one network card.
func scopedDNS(report, card string) (servers []string) {
	_, scoped, _ := strings.Cut(report, "for scoped queries")
	for _, part := range strings.Split(scoped, "resolver #") {
		if !strings.Contains(part, "("+card+")") {
			continue
		}
		for _, found := range dnsServer.FindAllStringSubmatch(part, -1) {
			if ip, err := netip.ParseAddr(found[1]); err == nil && ip.Is4() && !slices.Contains(servers, found[1]) {
				servers = append(servers, found[1])
			}
		}
	}
	return servers
}
