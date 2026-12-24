package core

import (
	"net/netip"
	"slices"
	"testing"
)

func TestDNSOfAnotherVPNOnAMac(t *testing.T) {
	const report = `DNS configuration

resolver #1
  nameserver[0] : 172.19.0.2
  if_index : 25 (utun8)
  flags    : Supplemental, Request A records
  order    : 100

resolver #2
  domain   : corp.example
  nameserver[0] : 10.77.0.53
  nameserver[1] : 10.77.0.54
  flags    : Supplemental, Request A records
  order    : 101200

resolver #3
  domain   : local
  options  : mdns
  timeout  : 5

DNS configuration (for scoped queries)

resolver #1
  search domain[0] : home.example
  nameserver[0] : 192.168.1.1
  if_index : 15 (en0)
  flags    : Scoped, Request A records

resolver #2
  search domain[0] : lab.example
  nameserver[0] : 10.99.0.1
  if_index : 26 (utun9)
  flags    : Scoped, Request A records

resolver #3
  nameserver[0] : 10.77.0.55
  if_index : 15 (en0)
  flags    : Scoped, Request A records
`
	cards := []neighbour{{Card: "utun9", Networks: []netip.Prefix{network("10.77.0.0/16")}}}
	readDNS(report, cards)
	if got := cards[0]; len(got.DNS) != 4 || !slices.Equal(got.Zones, []string{"corp.example", "lab.example"}) {
		t.Error(got)
	}
}
