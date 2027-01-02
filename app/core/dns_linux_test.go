//go:build !android

package core

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	LC "github.com/metacubex/mihomo/listener/config"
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

// resolved puts a resolvectl of its own first in the PATH. The interface is not known to it at first, and then has no
// address, as right after the start of the VPN.
func resolved(t *testing.T, script string) (dir string) {
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "resolvectl"), []byte("#!/bin/sh\ncd "+dir+"\necho >> calls\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	kept := netifLinks
	netifLinks = filepath.Join(dir, "none")
	defer func() { netifLinks = kept }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	keepDNS(ctx, LC.Tun{Device: "vpnhub", Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/30")}})
	return dir
}

func TestDNSIsSetBeforeTheVPNIsOn(t *testing.T) {
	dir := resolved(t, `calls=$(wc -l < calls)
[ $# -gt 1 ] || exit 0
[ $calls -gt 12 ] || { echo "Link 7 not known" >&2; exit 1; }
verb=$1; shift 2
if [ $verb = status ]; then
  echo "Link 7 (vpnhub)"
  [ $calls -gt 24 ] && echo "    Current Scopes: DNS" || echo "    Current Scopes: none"
elif [ $# -gt 0 ]; then echo "$*" > $verb
else echo "Link 7 (vpnhub): $(cat $verb 2>/dev/null)"
fi
`)
	for name, want := range map[string]string{"dns": "172.19.0.2", "domain": "~.", "default-route": "yes"} {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); strings.TrimSpace(string(got)) != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	if calls, _ := os.ReadFile(filepath.Join(dir, "calls")); len(calls) <= 24 {
		t.Error("on before the names are looked up through the VPN, after calls: " + strconv.Itoa(len(calls)))
	}
}

func TestNoWaitWithoutTheDNSService(t *testing.T) {
	started := time.Now()
	resolved(t, "exit 1\n")
	if time.Since(started) > dnsLimit/2 {
		t.Error("the VPN waits for a service that does not run")
	}
}

func TestSettled(t *testing.T) {
	for state, want := range map[string]bool{
		"# This is private data. Do not parse.\nADMIN_STATE=unmanaged\nOPER_STATE=routable\n": true,
		"ADMIN_STATE=pending\n": false, "ADMIN_STATE=initialized\n": false, "": false,
	} {
		if got := settled(state); got != want {
			t.Errorf("%q: %v", state, got)
		}
	}
	if !linkSettled(filepath.Join(t.TempDir(), "none"), "vpnhub") {
		t.Error("waits for a service that does not run")
	}
}

func TestAsksLink(t *testing.T) {
	for status, want := range map[string]bool{
		"Link 7 (vpnhub)\n    Current Scopes: DNS LLMNR/IPv4\n": true, "Link 7 (vpnhub)\nCurrent Scopes: none\n": false,
		"Link 7 (vpnhub)\nCurrent Scopes: mDNS/IPv4\n": false, "": true,
	} {
		if got := asksLink(status); got != want {
			t.Errorf("%q: %v", status, got)
		}
	}
}

func TestALostDNSServerIsSeenAtOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "netif")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	moved := watchLinks(t.Context(), dir)
	time.Sleep(200 * time.Millisecond)
	file := filepath.Join(dir, "7")
	sees := func(what string) {
		t.Helper()
		select {
		case <-moved:
		case <-time.After(2 * time.Second):
			t.Error("nobody has noticed:", what)
		}
		time.Sleep(200 * time.Millisecond)
		select { // one change may be several events
		case <-moved:
		default:
		}
	}
	if err := os.WriteFile(file, []byte("SERVERS=172.19.0.2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sees("written")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	sees("removed")
}
