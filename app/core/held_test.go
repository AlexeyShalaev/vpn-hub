//go:build with_gvisor

package core

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/gvisor/pkg/tcpip"
	"github.com/metacubex/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/metacubex/gvisor/pkg/tcpip/link/channel"
	"github.com/metacubex/gvisor/pkg/tcpip/network/ipv4"
	"github.com/metacubex/gvisor/pkg/tcpip/stack"
	tun "github.com/metacubex/sing-tun"
	"github.com/metacubex/sing/common/buf"
	"github.com/metacubex/sing/common/logger"
	M "github.com/metacubex/sing/common/metadata"
	N "github.com/metacubex/sing/common/network"
)

// TestNothingIsSentTwice loads something through a card that loses nothing. On Windows, where the clock moves in steps, two
// of three packets went again, and the stack gave up connections after that, see third_party/sing-tun/README.md.
func TestNothingIsSentTwice(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	card, person := &memoryCard{channel.New(4096, TunMTU, "")}, channel.New(4096, TunMTU, "")
	options := tun.Options{MTU: TunMTU, Inet4Address: []netip.Prefix{netip.MustParsePrefix("10.1.0.1/30")}}
	ours, err := tun.NewGVisor(tun.StackOptions{Context: ctx, Tun: card, TunOptions: options, UDPTimeout: time.Minute, Handler: bigSite{}, Logger: logger.NOP()})
	if err == nil {
		err = ours.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer ours.Close()
	system, err := tun.NewGVisorStack(person)
	if err != nil {
		t.Fatal(err)
	}
	defer system.Close()
	address := tcpip.AddrFrom4([4]byte{10, 1, 0, 1})
	if err := system.AddProtocolAddress(tun.DefaultNIC, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: address.WithPrefix()}, stack.AddressProperties{}); err != nil {
		t.Fatal(err)
	}
	carry := func(from, to *channel.Endpoint) {
		for pkt := from.ReadContext(ctx); pkt != nil; pkt = from.ReadContext(ctx) {
			next := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: pkt.ToBuffer()})
			to.InjectInbound(ipv4.ProtocolNumber, next)
			next.DecRef()
			pkt.DecRef()
		}
	}
	go carry(card.Endpoint, person)
	go carry(person, card.Endpoint)

	conn, err := gonet.DialContextTCP(ctx, system, tcpip.FullAddress{Addr: tcpip.AddrFrom4([4]byte{10, 2, 0, 1}), Port: 80}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(time.Minute))
	started := time.Now()
	got, err := io.Copy(io.Discard, conn)
	came := int64(system.Stats().TCP.ValidSegmentsReceived.Value())
	t.Logf("%d MB in %v, %d packets", got>>20, time.Since(started), came)
	if err != nil || got != bigSize {
		t.Error("not everything has come:", got, err)
	}
	if most := bigSize / 4000; came > int64(most) { // a write of 20 KB makes three packets
		t.Errorf("%d packets instead of %d at most: the same data goes again and again", came, most)
	}
}

const bigSize = 64 << 20

type memoryCard struct{ *channel.Endpoint }

func (c *memoryCard) Read([]byte) (int, error)                         { return 0, io.EOF }
func (c *memoryCard) Write(p []byte) (int, error)                      { return len(p), nil }
func (c *memoryCard) Close() error                                     { return nil }
func (c *memoryCard) WritePacket(pkt *stack.PacketBuffer) (int, error) { return pkt.Size(), nil }
func (c *memoryCard) NewEndpoint() (stack.LinkEndpoint, stack.NICOptions, error) {
	return c.Endpoint, stack.NICOptions{}, nil
}

// bigSite answers every connection with bigSize bytes.
type bigSite struct{}

func (bigSite) NewConnection(_ context.Context, conn net.Conn, _ M.Metadata) error {
	defer conn.Close()
	part := bytes.Repeat([]byte{7}, 256<<10)
	for range bigSize / len(part) {
		if _, err := conn.Write(part); err != nil {
			return err
		}
	}
	return nil
}

func (bigSite) PrepareConnection(string, M.Socksaddr, M.Socksaddr, tun.DirectRouteContext, time.Duration) (tun.DirectRouteDestination, error) {
	return nil, nil
}

func (bigSite) NewPacket(context.Context, netip.AddrPort, *buf.Buffer, M.Metadata, func(N.PacketConn) N.PacketWriter) {
}
func (bigSite) NewError(context.Context, error) {}
