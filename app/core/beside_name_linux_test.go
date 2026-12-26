//go:build !android

package core

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/sagernet/netlink"
)

func TestVPNsOfNetworkManager(t *testing.T) {
	got := managedIn("11111111-2222:802-3-ethernet:eth0:Wired connection 1\n" +
		"21111111-2222:vpn:eth0:Office\\: Moscow\n31111111-2222:wireguard:wg0:home\n41111111-2222:tun:tun0:tun0\n")
	if len(got) != 2 || got[0] != (managedVPN{id: "21111111-2222", name: "Office: Moscow"}) || got[1] != (managedVPN{id: "31111111-2222", name: "home", card: "wg0"}) {
		t.Error(got)
	}
	if (managedVPN{address: "127.0.0.1"}).has("lo") != true || (managedVPN{address: "127.0.0.2"}).has("lo") || (managedVPN{}).has("lo") {
		t.Error("a VPN is found by the address inside")
	}
}

func TestCardOfAProgram(t *testing.T) {
	if got := cardIn("pos:\t0\nflags:\t0104002\nmnt_id:\t27\niff:\ttun0\n"); got != "tun0" {
		t.Error(got)
	}
	for name, want := range map[string]bool{"corp0": true, "wg-home": true, "-x": false, "..": false, "a/b": false, "": false} {
		if plainCard.MatchString(name) != want {
			t.Error(name)
		}
	}
}

func TestRoutingWithoutAnotherVPNAfterTheButton(t *testing.T) {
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
	ip("link add home0 type dummy")
	ip("address add 192.0.2.2/24 dev home0")
	ip("link set home0 up")
	ip("route add default via 192.0.2.1")
	defer ip("link del home0")
	ip("link add corp0 type wireguard")
	defer ip("link del corp0")
	ip("address add 10.77.0.2/32 dev corp0")
	ip("link set corp0 up")
	ip("route add 10.78.0.0/24 dev corp0")
	ip("link add wt0 type wireguard")
	defer ip("link del wt0")
	ip("link set wt0 up")
	ip("route add 10.80.0.0/24 dev wt0")
	held := &netlink.Tuntap{LinkAttrs: netlink.LinkAttrs{Name: "held0"}, Mode: netlink.TUNTAP_MODE_TUN, Queues: 1}
	if err := netlink.LinkAdd(held); err != nil {
		t.Fatal(err)
	}
	defer ip("link del held0")
	ip("link set held0 up")
	ip("route add 10.79.0.0/24 dev held0")

	defer around.Store(around.Load())
	look := func() map[string]OtherVPN {
		lookAround(true)
		found := map[string]OtherVPN{}
		for _, one := range others() {
			found[one.Card] = one
		}
		t.Logf("%+v", found)
		return found
	}
	now := look()
	if one := now["corp0"]; one.Name != "WireGuard" || one.Tunnel != "corp0" || one.Clash || !one.Stops {
		t.Errorf("%+v", one)
	}
	if one := now["wt0"]; one.Name != "NetBird" || one.Stops {
		t.Errorf("%+v", one)
	}
	if one, me := now["held0"], os.Args[0]; one.Name != "" || !strings.HasSuffix(one.ID, me[strings.LastIndexByte(me, '/')+1:]) || one.Stops {
		t.Errorf("%+v", one)
	}
	if TurnOffOther("corp0") == nil {
		t.Error("a VPN with networks of its own is not in the way")
	}
	ip("route add 0.0.0.0/0 dev corp0 table 51820")
	ip("rule add not fwmark 51820 table 51820")
	if !look()["corp0"].Clash {
		t.Error("it wants everything")
	}
	if !strings.Contains(ip("route get 198.51.100.1"), "corp0") {
		t.Fatal("not everything goes there")
	}
	if TurnOffOther("held0") == nil || TurnOffOther("home0") == nil {
		t.Error("only a VPN that is ours to turn off")
	}
	if err := TurnOffOther("corp0"); err != nil {
		t.Fatal(err)
	}
	if _, still := look()["corp0"]; still || !strings.Contains(ip("route get 198.51.100.1"), "home0") {
		t.Error("the internet did not come back")
	}
}
