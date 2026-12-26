// Package tunnelserver is an AmneziaWG server for the tests of the core and for the trials.
package tunnelserver

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	amnezia "github.com/metacubex/amneziawg-go/device"
	amneziaV1 "github.com/metacubex/amneziawg-go/device_v1"
	"github.com/metacubex/gvisor/pkg/buffer"
	"github.com/metacubex/gvisor/pkg/tcpip"
	"github.com/metacubex/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/metacubex/gvisor/pkg/tcpip/header"
	"github.com/metacubex/gvisor/pkg/tcpip/link/channel"
	"github.com/metacubex/gvisor/pkg/tcpip/network/ipv4"
	"github.com/metacubex/gvisor/pkg/tcpip/stack"
	"github.com/metacubex/gvisor/pkg/tcpip/transport/tcp"
	"github.com/metacubex/gvisor/pkg/tcpip/transport/udp"
	"github.com/metacubex/gvisor/pkg/waiter"
	wgConn "github.com/metacubex/wireguard-go/conn"
	wgDevice "github.com/metacubex/wireguard-go/device"
	wgTun "github.com/metacubex/wireguard-go/tun"
)

// Port is the port of the AmneziaWG server. The one of the library stops for good on Windows when a client has gone:
// Windows then reports an error on the port of the server.
type Port struct{ *net.UDPConn }

func (p *Port) Open(port uint16) ([]wgConn.ReceiveFunc, uint16, error) {
	open, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(port)})
	if err != nil {
		return nil, 0, err
	}
	p.UDPConn = open
	receive := func(packets [][]byte, sizes []int, from []wgConn.Endpoint) (int, error) {
		n, address, err := open.ReadFromUDPAddrPort(packets[0])
		for err != nil && !errors.Is(err, net.ErrClosed) {
			n, address, err = open.ReadFromUDPAddrPort(packets[0])
		}
		if err != nil {
			return 0, err
		}
		sizes[0], from[0] = n, &wgConn.StdNetEndpoint{AddrPort: address}
		return 1, nil
	}
	return []wgConn.ReceiveFunc{receive}, uint16(open.LocalAddr().(*net.UDPAddr).Port), nil
}

func (p *Port) Close() error {
	if p.UDPConn == nil { // the library closes it before the first use too
		return nil
	}
	return p.UDPConn.Close()
}

func (p *Port) Send(packets [][]byte, to wgConn.Endpoint) error {
	for _, packet := range packets {
		if _, err := p.WriteToUDPAddrPort(packet, to.(*wgConn.StdNetEndpoint).AddrPort); err != nil {
			return err
		}
	}
	return nil
}

func (p *Port) ParseEndpoint(string) (wgConn.Endpoint, error) { return nil, errors.ErrUnsupported }
func (p *Port) SetMark(uint32) error                          { return nil }
func (p *Port) BatchSize() int                                { return 1 }

// Open starts an AmneziaWG server without a network interface: what arrives in it is answered by a network stack of
// its own, which takes connections to any address. It gives the connection for a profile, with the port on 127.0.0.1.
func Open(t *testing.T, talk func(conn net.Conn, target string), send func(flow, target string, data []byte, answer func([]byte, net.Addr))) map[string]any {
	t.Helper()
	return open(t, talk, send, func(tun wgTun.Device, port wgConn.Bind) device {
		return amnezia.NewDevice(tun, port, logger(), 0)
	})
}

// OpenOld is the same with the code of older servers.
func OpenOld(t *testing.T, talk func(conn net.Conn, target string), send func(flow, target string, data []byte, answer func([]byte, net.Addr))) map[string]any {
	t.Helper()
	return open(t, talk, send, func(tun wgTun.Device, port wgConn.Bind) device {
		return amneziaV1.NewDevice(tun, port, logger(), 0)
	})
}

// logger tells about errors, and why the server has not answered a greeting.
func logger() *wgDevice.Logger {
	out := wgDevice.NewLogger(wgDevice.LogLevelError, "awg ")
	out.Verbosef = func(format string, args ...any) {
		if strings.Contains(format, "ConsumeMessageInitiation") {
			out.Errorf(format, args...)
		}
	}
	return out
}

type device interface {
	IpcSet(settings string) error
	IpcGet() (string, error)
	Up() error
	Close()
}

func open(t *testing.T, talk func(net.Conn, string), send func(string, string, []byte, func([]byte, net.Addr)), start func(wgTun.Device, wgConn.Bind) device) map[string]any {
	t.Helper()
	const mtu, nic = 1280, 1
	network := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	inside := NewEnd(mtu)
	check := func(err tcpip.Error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// On a busy machine the queue below loses many packets in a row. After that RACK counts them as still on their way and
	// sends two packets every 200 ms, so a big file never ended. A real server has the stack of Linux.
	noGuess := tcpip.TCPRecovery(0)
	check(network.SetTransportProtocolOption(tcp.ProtocolNumber, &noGuess))
	check(network.CreateNIC(nic, inside.Link))
	check(network.SetPromiscuousMode(nic, true))
	check(network.SetSpoofing(nic, true))
	network.AddRoute(tcpip.Route{Destination: header.IPv4EmptySubnet, NIC: nic})
	target := func(id stack.TransportEndpointID) string {
		return net.JoinHostPort(id.LocalAddress.String(), fmt.Sprint(id.LocalPort))
	}
	network.SetTransportProtocolHandler(tcp.ProtocolNumber, tcp.NewForwarder(network, 0, 1024, func(r *tcp.ForwarderRequest) {
		var queue waiter.Queue
		to := target(r.ID())
		end, err := r.CreateEndpoint(&queue)
		r.Complete(err != nil)
		if err == nil {
			conn := gonet.NewTCPConn(&queue, end)
			go talk(conn, to)
		}
	}).HandlePacket)
	network.SetTransportProtocolHandler(udp.ProtocolNumber, udp.NewForwarder(network, func(r *udp.ForwarderRequest) bool {
		var queue waiter.Queue
		end, err := r.CreateEndpoint(&queue)
		if err != nil {
			return true
		}
		conn, to := gonet.NewUDPConn(&queue, end), target(r.ID())
		go func() {
			defer conn.Close()
			buffer := make([]byte, 2048)
			for {
				_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
				n, err := conn.Read(buffer)
				if err != nil {
					return
				}
				send(conn.RemoteAddr().String()+" "+to, to, buffer[:n], func(data []byte, _ net.Addr) { _, _ = conn.Write(data) })
			}
		}()
		return true
	}).HandlePacket)

	serverPrivate, serverPublic := Keys(t)
	clientPrivate, clientPublic := Keys(t)
	shared := make([]byte, 32)
	_, _ = rand.Read(shared)
	// With these numbers a packet of data can be as long as a greeting. A core that takes one for the other loses it.
	options := map[string]any{
		"jc": 4, "jmin": 10, "jmax": 50, "s1": 86, "s2": 25, "s3": 24, "s4": 10,
		"h1": "100000-200000", "h2": "300000-400000", "h3": "500000-600000", "h4": "700000-800000",
	}
	var settings strings.Builder
	fmt.Fprintf(&settings, "private_key=%s\nlisten_port=0\n", hex.EncodeToString(serverPrivate))
	for name, value := range options {
		fmt.Fprintf(&settings, "%s=%v\n", name, value)
	}
	fmt.Fprintf(&settings, "public_key=%s\npreshared_key=%s\nallowed_ip=10.8.1.2/32\n", hex.EncodeToString(clientPublic), hex.EncodeToString(shared))
	device := start(inside, &Port{})
	t.Cleanup(device.Close)
	must(t, device.IpcSet(settings.String()))
	must(t, device.Up())
	state, err := device.IpcGet()
	must(t, err)
	port := 0
	for line := range strings.Lines(state) {
		_, _ = fmt.Sscanf(line, "listen_port=%d", &port)
	}
	text := base64.StdEncoding.EncodeToString
	return map[string]any{
		"type": "wireguard", "server": "127.0.0.1", "port": port, "ip": "10.8.1.2", "private-key": text(clientPrivate),
		"public-key": text(serverPublic), "pre-shared-key": text(shared), "allowed-ips": []string{"0.0.0.0/0"},
		"persistent-keepalive": 25, "mtu": mtu, "udp": true, "remote-dns-resolve": true, "dns": []string{"1.1.1.1", "1.0.0.1"},
		"amnezia-wg-option": options,
	}
}

// End joins the WireGuard device with the network stack.
type End struct {
	Link   *channel.Endpoint
	events chan wgTun.Event
	life   context.Context
	end    context.CancelFunc
}

func NewEnd(mtu uint32) *End {
	life, end := context.WithCancel(context.Background())
	return &End{Link: channel.New(1024, mtu, ""), events: make(chan wgTun.Event, 1), life: life, end: end}
}

func (e *End) Read(packets [][]byte, sizes []int, offset int) (int, error) {
	packet := e.Link.ReadContext(e.life)
	if packet == nil {
		return 0, os.ErrClosed
	}
	defer packet.DecRef()
	view := packet.ToView()
	defer view.Release()
	n, err := io.ReadFull(view, packets[0][offset:offset+view.Size()])
	sizes[0] = n
	return 1, err
}

func (e *End) Write(packets [][]byte, offset int) (int, error) {
	for _, data := range packets {
		packet := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(data[offset:])})
		e.Link.InjectInbound(header.IPv4ProtocolNumber, packet)
		packet.DecRef()
	}
	return len(packets), nil
}

func (e *End) Close() error               { e.end(); return nil }
func (e *End) File() *os.File             { return nil }
func (e *End) MTU() (int, error)          { return int(e.Link.MTU()), nil }
func (e *End) Name() (string, error)      { return "trial", nil }
func (e *End) Events() <-chan wgTun.Event { return e.events }
func (e *End) BatchSize() int             { return 1 }

// Keys makes a pair for WireGuard and Reality.
func Keys(t *testing.T) (private, public []byte) {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	must(t, err)
	return key.Bytes(), key.PublicKey().Bytes()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
