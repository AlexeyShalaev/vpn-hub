//go:build !android

package core

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
)

// lockTable is also named in linux/setup/prerm and postrm, which remove it without this program.
const lockTable = "inet vpnhub"

// cardOf gives the name that the rules know a card by. They can name one that is not there yet.
func cardOf(name string) string { return name }

func closeSystem(now passes) error {
	group, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return err
	}
	rules, err := lockRules(now, string(group))
	if err != nil {
		return err
	}
	return nft(rules)
}

// ownAddress is not needed: nftables looks at every packet.
func ownAddress() netip.Addr { return netip.Addr{} }

func openSystem() error {
	if _, err := exec.LookPath("nft"); err != nil {
		return nil // nothing could be closed without it
	}
	return nft("table " + lockTable + "\ndelete table " + lockTable + "\n")
}

func systemClosed() bool { return exec.Command("nft", "list", "table", "inet", "vpnhub").Run() == nil }

func nft(text string) error {
	command := exec.Command("nft", "-f", "-")
	command.Stdin = strings.NewReader(text)
	if out, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("nft: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// lockRules replaces the whole table at once. The service is told by its group of processes, which systemd makes for it:
// everything that the service starts and opens belongs to it. Packets of containers and virtual machines pass through
// "forward", they have no program here.
func lockRules(now passes, group string) (string, error) {
	own := ""
	for line := range strings.Lines(group) {
		if path, found := strings.CutPrefix(strings.TrimSpace(line), "0::/"); found {
			own = path
		}
	}
	if own == "" {
		return "", errors.New("this Linux has no groups of processes of the second version")
	}
	cards := []string{`"lo"`}
	for _, card := range append([]string{now.Card}, now.Cards...) {
		cards = append(cards, `"`+card+`"`)
	}
	servers := ""
	if len(now.Servers) > 0 {
		servers = "ip daddr { " + joined(now.Servers) + " } accept"
	}
	return fmt.Sprintf(`table %[1]s
delete table %[1]s
table %[1]s {
	chain past {
		oifname { %[2]s } accept
		%[3]s
		meta l4proto { tcp, udp } th dport 53 goto closed
		ip daddr { %[4]s } accept
		ip6 daddr { %[5]s } accept
		udp sport 68 udp dport 67 accept
		udp sport 546 udp dport 547 accept
		icmpv6 type { nd-router-solicit, nd-neighbor-solicit, nd-neighbor-advert } accept
		goto closed
	}
	chain closed {
		meta l4proto tcp reject with tcp reset
		reject with icmpx type admin-prohibited
	}
	chain output {
		type filter hook output priority 0; policy accept;
		socket cgroupv2 level %[6]d "%[7]s" accept
		jump past
	}
	chain forward {
		type filter hook forward priority 0; policy accept;
		jump past
	}
}
`, lockTable, strings.Join(cards, ", "), servers, strings.Join(homeNetworks4, ", "), strings.Join(homeNetworks6, ", "),
		strings.Count(own, "/")+1, own), nil
}
