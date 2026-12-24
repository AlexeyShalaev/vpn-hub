package core

import (
	"net"
	"net/netip"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

type latePacket struct{ from net.Addr }

func (p latePacket) Data() []byte                                { return []byte("late") }
func (p latePacket) WriteBack(b []byte, _ net.Addr) (int, error) { return len(b), nil }
func (p latePacket) Drop()                                       {}
func (p latePacket) LocalAddr() net.Addr                         { return p.from }

// The queue of the core still has packets and connections of programs when the VPN goes off.
func TestWhatComesWhileItStopsGoesNowhere(t *testing.T) {
	outside, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer outside.Close()
	site, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer site.Close()
	reached := make(chan string, 2)
	go func() {
		if _, _, err := outside.ReadFrom(make([]byte, 99)); err == nil {
			reached <- "a packet"
		}
	}()
	go func() {
		if _, err := site.Accept(); err == nil {
			reached <- "a connection"
		}
	}()

	forgetProxies()
	defer tunnel.UpdateProxies(nil, nil)
	tunnel.OnRunning()
	defer tunnel.OnSuspend()
	to := func(network C.NetWork, address net.Addr) *C.Metadata {
		place := netip.MustParseAddrPort(address.String())
		return &C.Metadata{
			NetWork: network, Type: C.TUN, SrcIP: netip.MustParseAddr("172.19.0.1"), SrcPort: 5000,
			DstIP: place.Addr(), DstPort: place.Port(),
		}
	}
	from := &net.UDPAddr{IP: net.IPv4(172, 19, 0, 1), Port: 5000}
	tunnel.Tunnel.HandleUDPPacket(latePacket{from}, to(C.UDP, outside.LocalAddr()))
	program, ours := net.Pipe()
	defer program.Close()
	go tunnel.Tunnel.HandleTCPConn(ours, to(C.TCP, site.Addr()))
	select {
	case what := <-reached:
		t.Error(what, "went past the VPN")
	case <-time.After(time.Second):
	}
}
