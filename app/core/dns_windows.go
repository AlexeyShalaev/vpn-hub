package core

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/netip"
	"time"

	LC "github.com/metacubex/mihomo/listener/config"
	tun "github.com/metacubex/sing-tun"
)

func networkDNS() []string { return nil } // the core finds them itself

const (
	dnsLimit  = 5 * time.Second        // nobody hears "on" before the names work, but not longer than this
	dnsAnswer = 400 * time.Millisecond // the core answers itself, without the internet; every try waits longer
)

// keepDNS waits until Windows asks the VPN for the addresses of sites. The part of Windows that does it sometimes
// misses the DNS server of the new interface and goes on asking the network, which the VPN does not let through:
// no site opened for half a minute after 4 of 100 starts on Windows 11 on ARM.
func keepDNS(ctx context.Context, options LC.Tun) {
	if namesAreTheirs() {
		return // Windows will not ask us, however long we wait
	}
	servers := []netip.Addr{}
	for _, own := range options.Inet4Address {
		servers = append(servers, own.Addr().Next()) // the same one as the core sets
	}
	started := time.Now()
	tries := 0
	repaired := func(limit time.Duration) bool {
		for ; ctx.Err() == nil && time.Since(started) < limit; tries++ {
			if tries > 0 {
				if err := tun.SetDNSAgain(options.Device, servers); err != nil {
					log.Printf("the DNS server of the VPN is not set: %v", err)
				}
			}
			end := time.Now().Add(min(time.Duration(tries+1)*dnsAnswer, 2*time.Second))
			if asksVPN(ctx, end) {
				if tries > 0 {
					log.Printf("Windows asks the VPN for names after %.1f s, try %d", time.Since(started).Seconds(), tries+1)
				}
				return true
			}
			time.Sleep(min(time.Until(end), dnsAnswer)) // it can also say no at once
		}
		return false
	}
	if !repaired(dnsLimit) {
		log.Printf("Windows does not ask the VPN for names yet")
		go repaired(time.Minute)
	}
}

// asksVPN looks up a name that nobody has asked for before: the core answers any name with an address of its own.
func asksVPN(ctx context.Context, end time.Time) bool {
	ctx, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	found, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", fmt.Sprintf("%s%d%s", testStart, time.Now().UnixNano(), testEnd))
	return err == nil && len(found) > 0 && fakeAddresses.Contains(found[0].Unmap())
}

var fakeAddresses = netip.MustParsePrefix("198.18.0.0/16")
