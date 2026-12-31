//go:build !android

package core

import (
	"bytes"
	"log"
	"slices"
	"sync"
	"syscall"
	"time"

	tun "github.com/metacubex/sing-tun"
	"github.com/sagernet/netlink/nl"
	"golang.org/x/sys/unix"
)

// entry is a routing rule or a route the way the kernel describes it.
type entry struct {
	add  int
	data []byte
}

// same leaves out what the kernel notes about a rule at the moment, like a goto whose target is not there.
func (e entry) same(other entry) bool {
	if e.add != other.add || e.add != unix.RTM_NEWRULE {
		return e.add == other.add && bytes.Equal(e.data, other.data)
	}
	const flags = 8 // the place in the header, the last field of it
	mine, its := nl.NativeEndian().Uint32(e.data[flags:]), nl.NativeEndian().Uint32(other.data[flags:])
	return mine&invert == its&invert && bytes.Equal(e.data[:flags], other.data[:flags]) &&
		bytes.Equal(e.data[flags+4:], other.data[flags+4:])
}

const invert = 2 // FIB_RULE_INVERT

// keepRoutes puts the routing of the VPN back when another program removes it: systemd-networkd does so with
// everything it does not know, each time it sets up a network card. All traffic would go past the VPN then.
// The core may touch the routing only after stop.
func keepRoutes() (stop func()) {
	wanted, err := ownRoutes()
	if err != nil {
		log.Printf("cannot read the routing: %v", err)
		return func() {}
	}
	changes, err := routeChanges()
	if err != nil { // looking every second is still something
		log.Printf("cannot watch the routing: %v", err)
	}
	quit := make(chan struct{})
	var ended sync.WaitGroup
	ended.Go(func() {
		buffer := make([]byte, 1<<16)
		var told time.Time
		for {
			if changes < 0 {
				time.Sleep(time.Second)
			} else {
				_, _, _ = unix.Recvfrom(changes, buffer, 0) // returns after a second without changes, too
			}
			select {
			case <-quit:
				return
			default:
			}
			if !putBack(wanted) {
				continue
			}
			refused.forget() // the connections of that moment did not come to us, so their programs refuse nothing
			if time.Since(told) > time.Minute {
				told = time.Now()
				log.Printf("another program removed the routing of the VPN; it is put back")
			}
		}
	})
	return func() {
		close(quit)
		ended.Wait()
		if changes >= 0 {
			_ = unix.Close(changes)
		}
	}
}

func routeChanges() (int, error) {
	socket, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.NETLINK_ROUTE)
	if err != nil {
		return -1, err
	}
	var groups uint32
	for _, group := range []int{unix.RTNLGRP_IPV4_RULE, unix.RTNLGRP_IPV6_RULE, unix.RTNLGRP_IPV4_ROUTE, unix.RTNLGRP_IPV6_ROUTE} {
		groups |= 1 << (group - 1)
	}
	err = unix.Bind(socket, &unix.SockaddrNetlink{Family: unix.AF_NETLINK, Groups: groups})
	if err == nil {
		err = unix.SetsockoptTimeval(socket, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Sec: 1})
	}
	if err != nil {
		_ = unix.Close(socket)
		return -1, err
	}
	return socket, nil
}

// ownRoutes reads the routes and the rules that the core has made for the VPN.
func ownRoutes() (found []entry, err error) {
	for _, family := range []int{unix.AF_INET, unix.AF_INET6} {
		// the routes go first, so that a rule never leads nowhere
		for _, kind := range []struct{ get, add int }{{unix.RTM_GETROUTE, unix.RTM_NEWROUTE}, {unix.RTM_GETRULE, unix.RTM_NEWRULE}} {
			ask := nl.NewNetlinkRequest(kind.get, unix.NLM_F_DUMP)
			ask.AddData(nl.NewIfInfomsg(family)) // only the family is read from it
			list, err := ask.Execute(unix.NETLINK_ROUTE, uint16(kind.add))
			if err == unix.EAFNOSUPPORT || err == unix.EOPNOTSUPP { // IPv6 is switched off completely
				continue
			}
			if err != nil {
				return nil, err
			}
			for _, data := range list {
				if isOwn(kind.add, data) {
					found = append(found, entry{kind.add, data})
				}
			}
		}
	}
	return found, nil
}

func isOwn(kind int, data []byte) bool {
	if len(data) < unix.SizeofRtMsg { // the header of a rule has the same size
		return false
	}
	list, err := nl.ParseRouteAttr(data[unix.SizeofRtMsg:])
	if err != nil {
		return false
	}
	for _, one := range list {
		if len(one.Value) != 4 {
			continue
		}
		number := int(nl.NativeEndian().Uint32(one.Value))
		if kind == unix.RTM_NEWROUTE && one.Attr.Type == unix.RTA_TABLE {
			return number == tun.DefaultIPRoute2TableIndex
		}
		if kind == unix.RTM_NEWRULE && one.Attr.Type == nl.FRA_PRIORITY {
			return number >= tun.DefaultIPRoute2RuleIndex && number <= tun.DefaultIPRoute2RuleIndex+10
		}
	}
	return false
}

func putBack(wanted []entry) (missing bool) {
	now, err := ownRoutes()
	if err != nil {
		log.Printf("cannot read the routing: %v", err)
		return false
	}
	for _, one := range wanted {
		if slices.ContainsFunc(now, func(other entry) bool { return other.same(one) }) {
			continue
		}
		ask := nl.NewNetlinkRequest(one.add, unix.NLM_F_CREATE|unix.NLM_F_ACK) // with NLM_F_EXCL a similar rule would do
		ask.AddRawData(one.data)
		if _, err := ask.Execute(unix.NETLINK_ROUTE, 0); err == nil {
			missing = true
		} else if err != syscall.EEXIST {
			log.Printf("cannot put the routing back: %v", err)
		}
	}
	return missing
}
