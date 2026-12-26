//go:build !android

package core

import (
	"encoding/binary"
	"encoding/hex"
	"net/netip"
	"os"
	"strings"
)

// systemPlace is the router with the number of its network card, and the DNS servers.
func systemPlace() string {
	routes, _ := os.ReadFile("/proc/net/route")
	near, _ := os.ReadFile("/proc/net/arp")
	return placeIn(string(routes), string(near), networkDNS())
}

func placeIn(routes, near string, servers []string) string {
	router := ""
	for line := range strings.Lines(routes) { // Iface Destination Gateway Flags …
		words := strings.Fields(line)
		if len(words) < 8 || words[1] != "00000000" || words[7] != "00000000" || words[2] == "00000000" || words[0] == ownCard {
			continue
		}
		if raw, err := hex.DecodeString(words[2]); err == nil && len(raw) == 4 {
			ip := netip.AddrFrom4([4]byte(binary.NativeEndian.AppendUint32(nil, binary.BigEndian.Uint32(raw))))
			router = ip.String()
			break
		}
	}
	for line := range strings.Lines(near) { // address, type, flags, number of the card …
		if words := strings.Fields(line); router != "" && len(words) > 3 && words[0] == router {
			router += " " + words[3]
			break
		}
	}
	return joinPlace(router, strings.Join(servers, " "))
}
