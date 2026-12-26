package core

import (
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
)

// The VPN interface takes the first of these networks that no other interface has a part of. Windows refuses an address
// that is there already, and it gives such ones by itself: Hyper-V, WSL and Docker take a random part of 172.16.0.0/12.
var (
	tunPlaces  = places("172.19.0.1/30", "10.219.0.1/30", "192.168.219.1/30")
	tunPlaces6 = places("fdfe:dcba:9876::1/126", "fdfe:dcba:9877::1/126")

	tunPlace, tunPlace6 atomic.Pointer[netip.Prefix]
)

func init() { settle(nil) }

func places(texts ...string) (out []netip.Prefix) {
	for _, text := range texts {
		out = append(out, netip.MustParsePrefix(text))
	}
	return out
}

// TunAddress, TunDNS and TunAddress6 are what the VPN interface must be created with.
func TunAddress() string { return tunPlace.Load().Addr().String() }

func TunDNS() string { return tunPlace.Load().Addr().Next().String() }

func TunAddress6() string { return tunPlace6.Load().Addr().String() }

// ChooseAddress is called before the VPN interface is made. A running one keeps its address. The networks of the other
// interfaces, like "192.168.1.5/24 fd00::5/64", come from an Android phone: Go may not list them there.
func ChooseAddress(networks string) {
	mu.Lock()
	defer mu.Unlock()
	if running {
		return
	}
	taken := []netip.Prefix{}
	for _, text := range strings.Fields(networks) {
		if network, err := netip.ParsePrefix(text); err == nil {
			taken = append(taken, network)
		}
	}
	settle(taken)
}

// chooseAddress is ChooseAddress for a computer and an iPhone. The caller holds mu.
func chooseAddress() {
	if running {
		return
	}
	taken := []netip.Prefix{}
	list, _ := net.InterfaceAddrs()
	for _, one := range list {
		if network, err := netip.ParsePrefix(one.String()); err == nil {
			taken = append(taken, network)
		}
	}
	settle(taken)
}

func settle(taken []netip.Prefix) {
	now, now6 := freePlace(tunPlaces, taken), freePlace(tunPlaces6, taken)
	tunPlace.Store(&now)
	tunPlace6.Store(&now6)
	if now != tunPlaces[0] || now6 != tunPlaces6[0] {
		note("another network has the usual address of the VPN interface")
	}
}

// freePlace gives the usual one when everything is taken: most systems can live with that.
func freePlace(places, taken []netip.Prefix) netip.Prefix {
	for _, place := range places {
		if !slices.ContainsFunc(taken, place.Overlaps) {
			return place
		}
	}
	return places[0]
}
