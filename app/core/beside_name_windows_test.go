package core

import (
	"testing"
	"unsafe"
)

func TestWindowsListsItsOwnVPNs(t *testing.T) {
	if size := unsafe.Sizeof(dialledConnection{}); size != 1388 {
		t.Error("Windows would not take the list: ", size)
	}
	if found, err := systemVPNs(); err != nil || len(found) != 0 {
		t.Error(found, err)
	}
}

func TestServicesOfWindows(t *testing.T) {
	if !tunnelRuns("Dnscache", "svchost.exe") || tunnelRuns("Dnscache", "wireguard.exe") || tunnelRuns("WireGuardTunnel$no-such-tunnel", "wireguard.exe") {
		t.Error("cannot tell which service runs")
	}
	if !runsProgram(`"C:\Program Files\WireGuard\wireguard.exe" /tunnelservice "C:\Program Files\WireGuard\Data\Configurations\office.conf.dpapi"`, "wireguard.exe") ||
		runsProgram(`"C:\Program Files\Some VPN\wireguard.exe.exe" /tunnelservice`, "wireguard.exe") || runsProgram("", "wireguard.exe") {
		t.Error("cannot tell whose service it is")
	}
	if name := programOf(`C:\Program Files\AmneziaVPN\openvpn\openvpn.exe`); name != amneziaVPN {
		t.Error(name)
	}
}
