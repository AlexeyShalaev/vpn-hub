package tun

import (
	"net"
	"net/netip"

	"github.com/metacubex/sing-tun/internal/winipcfg"
	"github.com/metacubex/sing/common/windnsapi"

	"golang.org/x/sys/windows"
)

// SetDNSAgain is of VPN Hub: Windows sometimes does not notice the DNS servers of a new interface, see core/dns_windows.go.
func SetDNSAgain(name string, servers []netip.Addr) error {
	card, err := net.InterfaceByName(name)
	if err != nil {
		return err
	}
	luid, err := winipcfg.LUIDFromIndex(uint32(card.Index))
	if err != nil {
		return err
	}
	// the same value again is not news for Windows
	if err := luid.SetDNS(windows.AF_INET, nil, nil); err != nil {
		return err
	}
	if err := luid.SetDNS(windows.AF_INET, servers, nil); err != nil {
		return err
	}
	return windnsapi.FlushResolverCache()
}
