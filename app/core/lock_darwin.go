package core

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// The rules of Apple call everything under com.apple, so nothing of the system has to be changed, and a new version of
// macOS cannot lose it. Programs of macOS itself have a way past pf; the system takes it from them a moment after it sees
// an anchor that is not its own.
const lockAnchor = "com.apple/vpnhub"

// OwnGroup is the group of processes that the rules know this service by. It has no name in the system: nobody else is
// in it.
const OwnGroup = 63917

// cardOf gives the name that the rules know a card by. Our own has another one after every start.
func cardOf(name string) string {
	if name != ownCard {
		return name
	}
	cards, _ := net.Interfaces()
	for _, card := range cards {
		if isOwn4(card) {
			return card.Name
		}
	}
	return ""
}

func closeSystem(now passes) error {
	if !anchorIsCalled() {
		return errors.New("another program has replaced the rules of the system")
	}
	if _, err := pf(lockRules(now), "-a", lockAnchor, "-f", "-"); err != nil {
		return err
	}
	if _, err := os.Stat(tokenFile); err == nil && isEnabled() {
		return nil
	}
	out, err := pf("", "-E")
	if err != nil {
		return err
	}
	if token := tokenOfPF.FindStringSubmatch(out); token != nil {
		return os.WriteFile(tokenFile, []byte(token[1]), 0o600)
	}
	return nil
}

// pf stays on as long as somebody needs it. The token says that this service does, the next one gives it back.
const tokenFile = "/var/run/vpnhub.pf"

var tokenOfPF = regexp.MustCompile(`Token : (\d+)`)

func isEnabled() bool {
	info, err := pf("", "-s", "info")
	return err == nil && strings.Contains(info, "Status: Enabled")
}

func anchorIsCalled() bool {
	rules, err := pf("", "-s", "rules")
	return err == nil && strings.Contains(rules, `anchor "com.apple/*"`)
}

// ownAddress is not needed: pf looks at every packet.
func ownAddress() netip.Addr { return netip.Addr{} }

func openSystem() error {
	_, err := pf("", "-a", lockAnchor, "-F", "rules")
	if token, e := os.ReadFile(tokenFile); e == nil && err == nil {
		_, _ = pf("", "-X", string(token))
		err = os.Remove(tokenFile)
	}
	return err
}

func systemClosed() bool {
	rules, err := pf("", "-a", lockAnchor, "-s", "rules")
	return err == nil && strings.Contains(rules, "block") && isEnabled() && anchorIsCalled()
}

func pf(rules string, args ...string) (string, error) {
	command := exec.Command("/sbin/pfctl", args...)
	command.Stdin = strings.NewReader(rules)
	out, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("pfctl %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func lockRules(now passes) string {
	rules := []string{"pass out quick on lo0 all no state"}
	for _, card := range append([]string{now.Card}, now.Cards...) {
		if card != "" {
			rules = append(rules, "pass out quick on "+card+" all no state")
		}
	}
	rules = append(rules, fmt.Sprintf("pass out quick proto { tcp, udp } all group %d flags any no state", OwnGroup))
	if len(now.Servers) > 0 {
		rules = append(rules, "pass out quick inet from any to { "+joined(now.Servers)+" } no state")
	}
	return strings.Join(append(rules,
		"block return out quick proto { tcp, udp } from any to any port 53",
		"pass out quick inet from any to { "+strings.Join(homeNetworks4, ", ")+" } no state",
		"pass out quick inet6 from any to { "+strings.Join(homeNetworks6, ", ")+" } no state",
		"pass out quick inet proto udp from any port 68 to any port 67 no state",
		"pass out quick inet6 proto udp from any port 546 to any port 547 no state",
		"pass out quick inet6 proto ipv6-icmp all icmp6-type { routersol, neighbrsol, neighbradv } no state",
		"block return out quick all", ""), "\n")
}
