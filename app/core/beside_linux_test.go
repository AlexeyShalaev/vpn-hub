//go:build !android

package core

import (
	"net"
	"net/netip"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestTheProgramOfAConnection(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	from := func(address string) net.Dialer { return net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(address)}} }
	dialer := from("127.0.0.2")
	conn, err := dialer.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	everywhere, err := net.ListenUDP("udp4", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer everywhere.Close()
	port := uint16(conn.LocalAddr().(*net.TCPAddr).Port)
	for name, one := range map[string]struct {
		network C.NetWork
		address string
		port    uint16
		want    bool
	}{
		"its own connection":                    {C.TCP, "127.0.0.2", port, true},
		"the same port at another address":      {C.TCP, "127.0.0.3", port, false},
		"a UDP port that takes every address":   {C.UDP, "127.0.0.3", uint16(everywhere.LocalAddr().(*net.UDPAddr).Port), true},
		"the port of TCP is not the one of UDP": {C.UDP, "127.0.0.2", port, false},
	} {
		if got := reallyHas(&C.Metadata{NetWork: one.network, SrcIP: netip.MustParseAddr(one.address), SrcPort: one.port}); got != one.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
