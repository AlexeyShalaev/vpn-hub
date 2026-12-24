package core

import (
	"net/netip"
	"strings"
	"testing"
)

func TestRulesOfTheMac(t *testing.T) {
	rules := lockRules(passes{Card: "utun7", Cards: []string{"utun3"}, Servers: []netip.Addr{netip.MustParseAddr("203.0.113.7")}})
	last := -1
	for _, line := range []string{ // the first that fits decides
		"pass out quick on lo0", "pass out quick on utun7", "pass out quick on utun3", "group 63917", "{ 203.0.113.7 }",
		"port 53\n", "192.168.0.0/16", "fe80::/10", "block return out quick all\n",
	} {
		at := strings.Index(rules, line)
		if at <= last {
			t.Errorf("%q is not in its place:\n%s", line, rules)
		}
		last = at
	}
	if rules := lockRules(passes{}); strings.Contains(rules, "on  all") || strings.Contains(rules, "{  }") {
		t.Error(rules)
	}
}
