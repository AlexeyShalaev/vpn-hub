//go:build !android

package core

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
)

func TestRoutingOfTheVPNComesBack(t *testing.T) {
	if os.Geteuid() != 0 || os.Getenv("OWN_NETWORK") == "" {
		t.Skip("needs the rights of an administrator and a network of its own")
	}
	ip := func(words string) string {
		out, err := exec.Command("ip", strings.Fields(words)...).CombinedOutput()
		if err != nil {
			t.Fatalf("ip %s: %v %s", words, err, out)
		}
		return string(out)
	}
	ip("link add vpnhub type dummy")
	defer ip("link del vpnhub")
	ip("link set vpnhub up")
	ip("route add default dev vpnhub table 2022")
	ip("rule add to 198.18.0.0/30 lookup 2022 pref 9000")
	ip("rule add from all iif lo ipproto icmp goto 9010 pref 9001")
	ip("rule add not from all dport 53 lookup main suppress_prefixlength 0 pref 9001")
	ip("rule add from all unreachable pref 9002")
	ip("rule add from all nop pref 9010")
	before := ip("rule") + ip("route show table 2022")
	t.Log(before)
	stop := keepRoutes()
	defer refused.forget()
	for range 3 {
		refused.asked("shop.example", time.Now().Add(-time.Second)) // and its connection goes nowhere
		for _, pref := range []string{"9000", "9001", "9001", "9002", "9010"} {
			ip("rule del pref " + pref)
		}
		ip("route del default table 2022")
		time.Sleep(300 * time.Millisecond)
		if after := ip("rule") + ip("route show table 2022"); after != before {
			t.Fatal("not the same:", after, "instead of", before)
		}
		if refused.asked("shop.example", time.Now()) {
			t.Error("the routing was away, the program has refused nothing")
		}
		refused.forget()
	}
	stop()
	ip("rule del pref 9000")
	time.Sleep(1500 * time.Millisecond)
	if strings.Contains(ip("rule"), "9000:") {
		t.Error("still watched after stop")
	}
}

func TestTheRunningVPNKeepsItsRouting(t *testing.T) {
	if os.Geteuid() != 0 || os.Getenv("OWN_NETWORK") == "" {
		t.Skip("needs the rights of an administrator and a network of its own")
	}
	rules := func() string {
		four, _ := exec.Command("ip", "rule").Output()
		six, _ := exec.Command("ip", "-6", "rule").Output()
		lines := append(strings.Split(string(four), "\n"), strings.Split(string(six), "\n")...)
		slices.Sort(lines) // those with the same number may change places
		return strings.Join(lines, "\n")
	}
	const profile = `{"servers": [{"id": "s1", "name": "One", "state": "ready", "connections": [{"proto": "outline", "state": "ready",
		"core": {"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x"}}]}]}`
	home := t.TempDir()
	if err := StartDesktop(home, profile, `{}`); err != nil {
		t.Fatal(err)
	}
	defer Stop()
	before := rules()
	if !strings.Contains(before, "lookup 2022") {
		t.Fatal(before)
	}
	lose := func() {
		for _, line := range strings.Split(before, "\n") {
			if pref, _, _ := strings.Cut(line, ":"); strings.HasPrefix(pref, "90") && !strings.Contains(line, "goto") {
				_ = exec.Command("ip", "rule", "del", "pref", pref).Run()
				_ = exec.Command("ip", "-6", "rule", "del", "pref", pref).Run()
			}
		}
	}
	for _, settings := range []string{`{}`, `{"sites": ["shop.example"]}`} { // the core keeps its interface
		lose()
		if err := StartDesktop(home, profile, settings); err != nil {
			t.Fatal(err)
		}
		if now, ok := resolver.DefaultService.(besideDNS); !ok {
			t.Error("names of another VPN are not found after a change of the settings")
		} else if _, twice := now.usual.(besideDNS); twice {
			t.Error("it stands before itself")
		}
		time.Sleep(300 * time.Millisecond)
		if after := rules(); after != before {
			t.Fatal("not the same:", after, "instead of", before)
		}
	}
	Stop()
	if after := rules(); strings.Contains(after, "2022") {
		t.Error("left behind:", after)
	}
}
