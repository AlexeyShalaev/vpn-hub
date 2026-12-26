package core

import (
	"net/netip"
	"runtime"
	"testing"
)

func TestTheProgramOfAnotherVPN(t *testing.T) {
	files := map[string]string{
		"/opt/AmneziaVPN/bin/tun2socks":             amneziaVPN,
		"/usr/sbin/openvpn":                         "OpenVPN",
		"/var/lib/somebody/openvpn":                 "",
		"/usr/bin/qemu-system-x86_64":               "",
		"/opt/cisco/secureclient/bin/vpnagentd":     "Cisco",
		"/opt/homebrew/Cellar/x/1/bin/wireguard-go": "WireGuard",
		"": "",
	}
	if runtime.GOOS == "darwin" {
		files["/Applications/WireGuard.app/Contents/PlugIns/WireGuardNetworkExtension.appex/Contents/MacOS/WireGuardNetworkExtension"] = "WireGuard"
		files["/Applications/OpenVPN Connect.app/Contents/Resources/openvpn"] = "OpenVPN Connect"
	}
	if runtime.GOOS == "windows" {
		files[`C:\Program Files\AmneziaVPN\openvpn\openvpn.exe`] = amneziaVPN
		files[`C:\Program Files\OpenVPN\bin\openvpn.exe`] = "OpenVPN"
		files[`C:\Program Files\Somebody\openvpn.exe`] = ""
	}
	for file, want := range files {
		if got := programOf(file); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
}

func TestWhatIsShownOfAnotherVPN(t *testing.T) {
	all, some := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, one := range []struct {
		card neighbour
		want OtherVPN
	}{
		{neighbour{Card: "utun5", Networks: all, Who: identity{Name: "WireGuard", Tunnel: "home", off: "service x"}},
			OtherVPN{ID: "WireGuard/home", Card: "utun5", Name: "WireGuard", Tunnel: "home", Clash: true, Stops: true, Moves: true}},
		{neighbour{Card: "Office", Networks: all, Who: identity{Tunnel: "Office", System: true, off: "dialled"}},
			OtherVPN{ID: "system/Office", Card: "Office", Tunnel: "Office", System: true, Clash: true, Stops: true}},
		{neighbour{Card: "Ethernet 5", Networks: some, Who: identity{Name: "Cisco"}},
			OtherVPN{ID: "Cisco/", Card: "Ethernet 5", Name: "Cisco", Work: true}},
		{neighbour{Card: "utun9", Networks: all, Who: identity{Owner: "/opt/some/vpn"}},
			OtherVPN{ID: "/opt/some/vpn", Card: "utun9", Clash: true, Moves: true}},
		{neighbour{Card: "tun3", Networks: some}, OtherVPN{ID: "tun3", Card: "tun3", Moves: true}},
	} {
		if got := one.card.shown(one.card.whole()); got != one.want {
			t.Errorf("%+v\nwant %+v", got, one.want)
		}
	}
}

func TestOnlyAVPNThatIsFoundHereIsTurnedOff(t *testing.T) {
	defer around.Store(around.Load())
	for _, card := range []string{"", "Dnscache", "no-such-card", "../../etc"} {
		if TurnOffOther(card) == nil {
			t.Error("turned off: ", card)
		}
	}
}
