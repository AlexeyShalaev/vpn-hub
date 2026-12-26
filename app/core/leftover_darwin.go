package core

import (
	"log"
	"net"
	"net/netip"
	"slices"
	"time"
)

const oldCardLeaves = 20 * time.Second

// AwaitOldCard is for a start that has failed: a Mac refuses our routes while the interface of the service before this one
// is still there. Up to 0.11.0 the installer of an update held it until its own end.
func AwaitOldCard() {
	started := time.Now()
	if !oldCard() {
		return
	}
	for oldCard() && time.Since(started) < oldCardLeaves {
		time.Sleep(100 * time.Millisecond)
	}
	log.Printf("the interface of the service before was there for %.1f s", time.Since(started).Seconds())
}

func oldCard() bool {
	cards, _ := net.Interfaces()
	return slices.ContainsFunc(cards, func(card net.Interface) bool {
		list, _ := card.Addrs()
		return slices.ContainsFunc(list, func(one net.Addr) bool {
			network, err := netip.ParsePrefix(one.String())
			return err == nil && slices.Contains(tunPlaces, network)
		})
	})
}
