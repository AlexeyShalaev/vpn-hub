package core

import (
	"context"
	"os/exec"
	"regexp"

	LC "github.com/metacubex/mihomo/listener/config"
)

var defaultCard = regexp.MustCompile(`interface: (\S+)`)

// networkDNS gives the DNS servers of the network that this Mac is in. While the VPN is on, everybody else
// gets the VPN as the DNS server, the core included.
func networkDNS() []string {
	way, err := exec.Command("/sbin/route", "-n", "get", "default").Output()
	card := defaultCard.FindSubmatch(way)
	if err != nil || card == nil {
		return nil
	}
	report, _ := exec.Command("/usr/sbin/scutil", "--dns").Output()
	return scopedDNS(string(report), string(card[1]))
}

func keepDNS(context.Context, LC.Tun) {} // Linux and Windows forget it
