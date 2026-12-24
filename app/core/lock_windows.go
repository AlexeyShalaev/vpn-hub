package core

import (
	"net/netip"
	"strconv"

	tun "github.com/metacubex/sing-tun"
	"golang.org/x/sys/windows"
)

// cardOf gives the number that the rules know a card by, or nothing for one that is not there.
func cardOf(name string) (id string) {
	adapters(func(one *windows.IpAdapterAddresses) {
		if windows.UTF16PtrToString(one.FriendlyName) == name {
			id = strconv.FormatUint(one.Luid, 10)
		}
	})
	return id
}

func closeSystem(now passes) error {
	rules := tun.Passes{Servers: now.Servers, DNS: now.DNS}
	rules.Own, _ = strconv.ParseUint(now.Card, 10, 64)
	for _, card := range now.Cards {
		id, _ := strconv.ParseUint(card, 10, 64)
		rules.Others = append(rules.Others, id)
	}
	for _, network := range append(homeNetworks6, homeNetworks4...) {
		rules.Networks = append(rules.Networks, netip.MustParsePrefix(network))
	}
	return tun.CloseInternet(rules)
}

func openSystem() error { return tun.OpenInternet() }

// systemClosed is not asked: nothing removes the rules of one program for another.
func systemClosed() bool { return true }
