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
	if !serviceRuns("Dnscache") || serviceRuns("WireGuardTunnel$no-such-tunnel") {
		t.Error("cannot tell which service runs")
	}
	if name := programOf(`C:\Program Files\AmneziaVPN\openvpn\openvpn.exe`); name != amneziaVPN {
		t.Error(name)
	}
}
