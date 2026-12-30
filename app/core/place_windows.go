package core

import (
	"encoding/binary"
	"net"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var sendARP = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("SendARP")

// systemPlace is the router with the number of its network card.
func systemPlace() string {
	router := homeRouter()
	if !router.IsValid() {
		return ""
	}
	return joinPlace(router.String(), hardwareOf(router))
}

func homeRouter() (router netip.Addr) {
	var table *windows.MibIpForwardTable2
	if windows.GetIpForwardTable2(windows.AF_INET, &table) != nil {
		return router
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	best := ^uint32(0)
	for _, row := range unsafe.Slice(&table.Table[0], table.NumEntries) {
		next := netip.AddrFrom4((*windows.RawSockaddrInet4)(unsafe.Pointer(&row.NextHop)).Addr)
		if row.DestinationPrefix.PrefixLength == 0 && !next.IsUnspecified() && next.String() != TunDNS() && row.Metric < best {
			best, router = row.Metric, next
		}
	}
	return router
}

// hardwareOf names the network card of another device at home. Windows knows the number, or asks the device for it.
func hardwareOf(of netip.Addr) string {
	if !of.Is4() {
		return ""
	}
	var card [8]byte
	size, ip := uint32(len(card)), of.As4()
	failed, _, _ := sendARP.Call(uintptr(binary.LittleEndian.Uint32(ip[:])), 0, uintptr(unsafe.Pointer(&card[0])), uintptr(unsafe.Pointer(&size)))
	if failed != 0 || size > uint32(len(card)) {
		return ""
	}
	return net.HardwareAddr(card[:size]).String()
}
