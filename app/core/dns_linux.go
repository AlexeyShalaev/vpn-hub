//go:build !android

package core

import (
	"context"
	"log"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	LC "github.com/metacubex/mihomo/listener/config"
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

// keepDNS makes systemd-resolved ask only the VPN for addresses, and does it again when that is lost: the core
// itself sets this once and does not look at the result. Without it the names of all sites go past the VPN.
func keepDNS(ctx context.Context, tun LC.Tun) {
	path, err := exec.LookPath("resolvectl")
	if err != nil {
		return // the requests of such a system are caught on their way
	}
	resolvectl := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, path, args...).Output()
		return string(out), err
	}
	servers := []string{}
	for _, own := range slices.Concat(tun.Inet4Address, tun.Inet6Address) {
		servers = append(servers, own.Addr().Next().String()) // the same ones as the core sets
	}
	wanted := [][]string{{"dns", tun.Device}, {"domain", tun.Device, "~."}, {"default-route", tun.Device, "yes"}}
	wanted[0] = append(wanted[0], servers...)
	repair := func() (lost bool) {
		for _, setting := range wanted {
			now, err := resolvectl(setting[:2]...)
			if err != nil || linkHas(now, setting[2:]) {
				continue // without the service there is nothing to set
			}
			if _, err := resolvectl(setting...); err == nil {
				lost = true
			}
		}
		return lost
	}
	repair() // nobody hears "on" before this
	go func() {
		for pause := time.Second; ; pause = min(2*pause, 30*time.Second) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pause):
			}
			if repair() {
				log.Printf("the DNS server of the VPN was lost; it is put back")
			}
		}
	}()
}

// linkHas reads an answer of resolvectl like "Link 5 (vpnhub): 172.19.0.2 fdfe:dcba:9876::2".
func linkHas(answer string, wanted []string) bool {
	_, values, _ := strings.Cut(answer, "): ")
	return slices.Equal(strings.Fields(values), wanted)
}
