//go:build !android

package core

import (
	"context"
	"net"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
)

// This file closes the internet for programs that try to go past the VPN: "No internet without the VPN". The rules live
// in the system itself, see closeSystem of every system. So they hold while the VPN connects again, and also when the
// service crashes or is replaced by a new version. Only OpenInternet takes them away. When to close is decided in
// desktop/lock.go.

// passes are those who get through. Always open are this very program, the computer itself and the home network, but not
// the DNS server of the home network: the provider would learn what a person opens.
type passes struct {
	Card    string       // of our VPN, empty while there is none
	Cards   []string     // of other VPNs that have only their own networks
	Servers []netip.Addr // that hold the connections of other VPNs
	DNS     []netip.Addr // of another VPN, asked by a rule of Windows, see letDNS
	Address netip.Addr   // of our VPN: nothing may leave from it through another card, only for Windows
}

var lock struct {
	sync.Mutex
	closed  bool
	err     error   // why the rules are not there
	set     *passes // the rules that are there
	leave   context.CancelFunc
	servers []netip.Addr // the last ones that programs of other VPNs were connected to
	dns     []netip.Addr
	keep    func(servers []netip.Addr) // for the next start of the service
	kept    []netip.Addr
}

const serversLimit = 64

// homeNetworks6 are the same for IPv6 as privateNetworks.
var homeNetworks6 = []string{"fe80::/10", "fc00::/7", "ff00::/8"}

// homeNetworks4 adds what a computer needs to find others at home.
var homeNetworks4 = append([]string{"255.255.255.255/32"}, privateNetworks...)

// CloseInternet leaves programs no way past the VPN. After an error it goes on trying. servers are those that keep got
// before: until a new service sees the connections of other VPNs, it would cut them.
func CloseInternet(servers []netip.Addr, keep func(servers []netip.Addr)) error {
	for _, ip := range servers {
		rememberServer(ip)
	}
	lock.Lock()
	if lock.keep = keep; !lock.closed {
		var ctx context.Context
		ctx, lock.leave = context.WithCancel(context.Background())
		lock.closed = true
		go keepClosed(ctx)
	}
	lock.Unlock()
	fitLock()
	return LockError()
}

// OpenInternet takes the rules away, also those of a service that has crashed.
func OpenInternet() error {
	lock.Lock()
	defer lock.Unlock()
	if lock.closed {
		lock.leave()
	}
	lock.closed, lock.set, lock.err, lock.kept = false, nil, nil, nil
	return openSystem()
}

// LockError tells why the internet is open although it should be closed.
func LockError() error {
	lock.Lock()
	defer lock.Unlock()
	return lock.err
}

// keepClosed follows the other VPNs, which come and go, and puts the rules back when another program removes them.
func keepClosed(ctx context.Context) {
	for round := 1; ; round++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(lookInterval):
		}
		looking.Lock()
		alone := !watching
		looking.Unlock()
		if alone {
			lookAround(round%5 == 0)
		}
		if round%5 == 0 {
			lock.Lock()
			if lock.closed && lock.set != nil && !systemClosed() {
				note("another program has opened the internet past the VPN, it is closed again")
				lock.set = nil
			}
			lock.Unlock()
		}
		fitLock()
	}
}

// fitLock gives the system the rules for this moment.
func fitLock() {
	lock.Lock()
	defer lock.Unlock()
	if !lock.closed {
		return
	}
	now := passesNow()
	if lock.set != nil && reflect.DeepEqual(*lock.set, now) {
		return
	}
	if lock.kept == nil || !slices.Equal(lock.kept, now.Servers) {
		lock.kept = append([]netip.Addr{}, now.Servers...)
		lock.keep(lock.kept)
	}
	err := closeSystem(now)
	if err != nil && (lock.err == nil || lock.err.Error() != err.Error()) {
		note("the internet past the VPN is not closed: %v", err)
	}
	if lock.err, lock.set = err, nil; err == nil {
		lock.set = &now
	}
}

func passesNow() passes {
	now := passes{Card: cardOf(ownCard), Servers: slices.Clone(lock.servers), DNS: lock.dns, Address: ownAddress()}
	if others := around.Load(); others != nil {
		for _, card := range others.cards {
			if id := cardOf(card.Card); id != "" && !card.whole() {
				now.Cards = append(now.Cards, id)
			}
		}
		for _, peer := range others.peers {
			if isServer(peer.Addr()) {
				now.Servers = append(now.Servers, peer.Addr())
			}
		}
	}
	slices.Sort(now.Cards)
	slices.SortFunc(now.Servers, netip.Addr.Compare)
	now.Servers = slices.Compact(now.Servers)
	return now
}

// rememberServer keeps the way open for the connection of another VPN: when ours is gone, its packets go to the network
// directly.
func rememberServer(ip netip.Addr) {
	if !isServer(ip) {
		return
	}
	lock.Lock()
	defer lock.Unlock()
	if slices.Contains(lock.servers, ip) {
		return
	}
	lock.servers = append(lock.servers, ip)
	if len(lock.servers) > serversLimit {
		lock.servers = lock.servers[1:]
	}
}

// letDNSPastLock opens the DNS servers that Windows asks for the names of another VPN.
func letDNSPastLock(servers []netip.Addr) {
	lock.Lock()
	lock.dns = slices.Clone(servers)
	lock.Unlock()
	fitLock()
}

var madeUp = netip.MustParsePrefix("198.18.0.0/16") // the addresses that the core gives to names

func isServer(ip netip.Addr) bool {
	return ip.Is4() && ip.IsGlobalUnicast() && !ip.IsPrivate() && !madeUp.Contains(ip)
}

// Dial is for the service itself. The part of the system that finds addresses of names gets no internet while it is
// closed, so the service asks the DNS servers of the network.
func Dial(ctx context.Context, network, address string) (net.Conn, error) {
	lock.Lock()
	closed := lock.closed
	lock.Unlock()
	var dialer net.Dialer
	if closed && !Running() {
		dialer.Resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, server string) (net.Conn, error) {
			if strings.HasPrefix(server, "127.") { // a part of Linux again
				if servers := networkDNS(); len(servers) > 0 {
					server = net.JoinHostPort(servers[0], "53")
				}
			}
			return new(net.Dialer).DialContext(ctx, network, server)
		}}
	}
	return dialer.DialContext(ctx, network, address)
}

func joined(list []netip.Addr) string {
	out := []string{}
	for _, ip := range list {
		out = append(out, ip.String())
	}
	return strings.Join(out, ", ")
}
