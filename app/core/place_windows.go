package core

import (
	"encoding/binary"
	"net"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var sendARP = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("SendARP")

// systemPlace is the router with the number of its network card. Windows knows the number, or asks the router for it.
func systemPlace() string {
	var table *windows.MibIpForwardTable2
	if windows.GetIpForwardTable2(windows.AF_INET, &table) != nil {
		return ""
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	best, router := ^uint32(0), netip.Addr{}
	for _, row := range unsafe.Slice(&table.Table[0], table.NumEntries) {
		next := netip.AddrFrom4((*windows.RawSockaddrInet4)(unsafe.Pointer(&row.NextHop)).Addr)
		if row.DestinationPrefix.PrefixLength == 0 && !next.IsUnspecified() && next.String() != TunDNS() && row.Metric < best {
			best, router = row.Metric, next
		}
	}
	if !router.IsValid() {
		return ""
	}
	var card [8]byte
	size, ip := uint32(len(card)), router.As4()
	failed, _, _ := sendARP.Call(uintptr(binary.LittleEndian.Uint32(ip[:])), 0, uintptr(unsafe.Pointer(&card[0])), uintptr(unsafe.Pointer(&size)))
	number := ""
	if failed == 0 && size <= uint32(len(card)) {
		number = net.HardwareAddr(card[:size]).String()
	}
	return joinPlace(router.String(), number)
}
