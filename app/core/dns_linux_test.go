//go:build !android

package core

import (
	"strings"
	"testing"
)

func TestDNSListedByLinux(t *testing.T) {
	for text, want := range map[string]string{
		"# comment\nnameserver 192.168.1.1\nnameserver 172.19.0.2\nnameserver 192.168.1.1\nsearch lan": "192.168.1.1",
		"nameserver 127.0.0.53\noptions edns0":                                                         "",
		"nameserver fe80::1%eth0\nnameserver 9.9.9.9":                                                  "9.9.9.9",
	} {
		if got := strings.Join(listedDNS(text), " "); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

func TestLinkHas(t *testing.T) {
	for answer, want := range map[string]bool{
		"Link 5 (vpnhub): 172.19.0.2 fdfe:dcba:9876::2\n": true,
		"Link 5 (vpnhub): 172.19.0.2\n":                   false,
		"Link 5 (vpnhub):\n":                              false,
		"":                                                false,
	} {
		if got := linkHas(answer, []string{"172.19.0.2", "fdfe:dcba:9876::2"}); got != want {
			t.Errorf("%q: %v", answer, got)
		}
	}
}
