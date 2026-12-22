package core

import (
	"net"
	"net/netip"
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
