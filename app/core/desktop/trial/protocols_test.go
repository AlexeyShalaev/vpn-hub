//go:build trial && !phone

package trial

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	amnezia "github.com/metacubex/amneziawg-go/device"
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
	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/nat"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
	wgConn "github.com/metacubex/wireguard-go/conn"
	wgDevice "github.com/metacubex/wireguard-go/device"
	wgTun "github.com/metacubex/wireguard-go/tun"
)

// The way out of the servers that the core itself can play.

func (s *vpnServer) HandleTCPConn(conn net.Conn, metadata *C.Metadata) {
	s.forward(conn, conn, metadata.RemoteAddress())
}

func (s *vpnServer) HandleUDPPacket(packet C.UDPPacket, metadata *C.Metadata) {
	defer packet.Drop()
	target := metadata.RemoteAddress()
	s.sendUDP(packet.LocalAddr().String()+" "+target, target, packet.Data(), func(data []byte, from net.Addr) {
		_, _ = packet.WriteBack(data, from)
	})
}

func (s *vpnServer) NatTable() C.NatTable { return nat.New() }

var flows sync.Map // who talks with whom over UDP → net.Conn

// sendUDP sends one packet from the network card and gives every answer back.
func (s *vpnServer) sendUDP(flow, target string, data []byte, answer func([]byte, net.Addr)) {
	s.note("udp " + target)
	if strings.HasSuffix(target, ":53") { // the VPN takes the usual DNS from every program here, this server included
		question := bytes.Clone(data)
		go func() {
			if reply, err := s.ask(question); err == nil {
				to, _ := net.ResolveUDPAddr("udp4", target)
				answer(reply, to)
			}
		}()
		return
	}
	if conn, ok := flows.Load(flow); ok {
		_, _ = conn.(net.Conn).Write(data)
		return
	}
	dialer := net.Dialer{Control: s.pastTheVPN}
	conn, err := dialer.Dial("udp4", target)
	if err != nil {
		return
	}
	flows.Store(flow, conn)
	_, _ = conn.Write(data)
	go func() {
		defer conn.Close()
		defer flows.Delete(flow)
		buffer := make([]byte, 2048)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
			n, err := conn.Read(buffer)
			if err != nil {
				return
			}
			answer(buffer[:n], conn.RemoteAddr())
		}
	}()
}

// ask sends a question of DNS over https.
func (s *vpnServer) ask(question []byte) ([]byte, error) {
	dialer := net.Dialer{Timeout: 10 * time.Second, Control: s.pastTheVPN}
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true}}
	reply, err := client.Post("https://1.1.1.1/dns-query", "application/dns-message", bytes.NewReader(question))
	if err != nil {
		return nil, err
	}
	defer reply.Body.Close()
	return io.ReadAll(reply.Body)
}

// openOthers starts a server of every protocol that people get from a hub, except OpenVPN, and gives the
// connections for the profile. The options are the ones that the hub writes, see core_config.py.
func (s *vpnServer) openOthers(t *testing.T) map[string]map[string]any {
	t.Helper()
	base := func(name string) inbound.BaseOption {
		return inbound.BaseOption{NameStr: name, Listen: "127.0.0.1", Port: "0"}
	}
	port := func(made C.InboundListener, err error) int {
		t.Helper()
		must(t, err)
		must(t, made.Listen(s))
		t.Cleanup(func() { made.Close() })
		_, text, err := net.SplitHostPort(made.Address())
		must(t, err)
		number, err := net.LookupPort("tcp", text)
		must(t, err)
		return number
	}

	const uuid, cover, shortID, path = "6a2f4d0e-6d3b-4f0e-9c51-0d3f3a1f6c11", "www.python.org", "10f897e26c4b9478", "/files"
	private, public := keys(t)
	site := httptest.NewUnstartedServer(http.NotFoundHandler()) // the servers ask it at every start
	site.EnableHTTP2 = true
	site.StartTLS()
	t.Cleanup(site.Close)
	reality := inbound.RealityConfig{
		Dest: site.Listener.Addr().String(), PrivateKey: base64.RawURLEncoding.EncodeToString(private),
		ShortID: []string{shortID}, ServerNames: []string{cover},
	}
	vless := func(network string) map[string]any {
		return map[string]any{
			"type": "vless", "server": "127.0.0.1", "uuid": uuid, "udp": true, "tls": true, "servername": cover,
			"client-fingerprint": "firefox", "network": network,
			"reality-opts": map[string]any{
				"public-key": base64.RawURLEncoding.EncodeToString(public), "short-id": shortID, "support-x25519mlkem768": true,
			},
		}
	}
	const flow = "xtls-rprx-vision"
	xray := vless("tcp")
	xray["flow"] = flow
	xray["port"] = port(inbound.NewVless(&inbound.VlessOption{
		BaseOption: base("xray"), Users: []inbound.VlessUser{{UUID: uuid, Flow: flow}}, RealityConfig: reality,
	}))
	xhttp := vless("xhttp")
	xhttp["xhttp-opts"] = map[string]any{"path": path, "mode": "auto", "reuse-settings": map[string]any{"max-connections": "1"}}
	xhttp["port"] = port(inbound.NewVless(&inbound.VlessOption{
		BaseOption: base("xhttp"), Users: []inbound.VlessUser{{UUID: uuid}}, RealityConfig: reality,
		XHTTPConfig: inbound.XHTTPConfig{Path: path, Mode: "auto"},
	}))

	cert, key, fingerprint, err := ca.NewRandomTLSKeyPair(ca.KeyPairTypeP256)
	must(t, err)
	hysteria := map[string]any{
		"type": "hysteria2", "server": "127.0.0.1", "password": password, "sni": cover, "fingerprint": fingerprint,
		"obfs": "salamander", "obfs-password": password,
	}
	hysteria["port"] = port(inbound.NewHysteria2(&inbound.Hysteria2Option{
		BaseOption: base("hysteria2"), Users: map[string]string{"user": password}, Obfs: "salamander", ObfsPassword: password,
		Certificate: cert, PrivateKey: key,
	}))
	return map[string]map[string]any{"xray": xray, "xray_xhttp": xhttp, "hysteria2": hysteria, "awg": s.openAmnezia(t)}
}

func keys(t *testing.T) (private, public []byte) {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	must(t, err)
	return key.Bytes(), key.PublicKey().Bytes()
}

// wgPort is the port of the AmneziaWG server. The one of the library stops for good on Windows when a client has gone:
// Windows then reports an error on the port of the server.
type wgPort struct{ *net.UDPConn }

func (p *wgPort) Open(port uint16) ([]wgConn.ReceiveFunc, uint16, error) {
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

func (p *wgPort) Close() error {
	if p.UDPConn == nil { // the library closes it before the first use too
		return nil
	}
	return p.UDPConn.Close()
}

func (p *wgPort) Send(packets [][]byte, to wgConn.Endpoint) error {
	for _, packet := range packets {
		if _, err := p.WriteToUDPAddrPort(packet, to.(*wgConn.StdNetEndpoint).AddrPort); err != nil {
			return err
		}
	}
	return nil
}

func (p *wgPort) ParseEndpoint(string) (wgConn.Endpoint, error) { return nil, errors.ErrUnsupported }
func (p *wgPort) SetMark(uint32) error                          { return nil }
func (p *wgPort) BatchSize() int                                { return 1 }

// openAmnezia is an AmneziaWG server without a network interface: what arrives in it is answered by a network
// stack of its own, which takes connections to any address.
func (s *vpnServer) openAmnezia(t *testing.T) map[string]any {
	t.Helper()
	const mtu, nic = 1280, 1
	network := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	inside := &tunnelEnd{link: channel.New(1024, mtu, ""), events: make(chan wgTun.Event, 1)}
	inside.life, inside.end = context.WithCancel(context.Background())
	check := func(err tcpip.Error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(network.CreateNIC(nic, inside.link))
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
			go s.forward(conn, conn, to)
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
				s.sendUDP(conn.RemoteAddr().String()+" "+to, to, buffer[:n], func(data []byte, _ net.Addr) { _, _ = conn.Write(data) })
			}
		}()
		return true
	}).HandlePacket)

	serverPrivate, serverPublic := keys(t)
	clientPrivate, clientPublic := keys(t)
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
	device := amnezia.NewDevice(inside, &wgPort{}, wgDevice.NewLogger(wgDevice.LogLevelError, "awg "), 0)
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

// tunnelEnd joins the WireGuard device with the network stack.
type tunnelEnd struct {
	link   *channel.Endpoint
	events chan wgTun.Event
	life   context.Context
	end    context.CancelFunc
}

func (e *tunnelEnd) Read(packets [][]byte, sizes []int, offset int) (int, error) {
	packet := e.link.ReadContext(e.life)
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

func (e *tunnelEnd) Write(packets [][]byte, offset int) (int, error) {
	for _, data := range packets {
		packet := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(data[offset:])})
		e.link.InjectInbound(header.IPv4ProtocolNumber, packet)
		packet.DecRef()
	}
	return len(packets), nil
}

func (e *tunnelEnd) Close() error               { e.end(); return nil }
func (e *tunnelEnd) File() *os.File             { return nil }
func (e *tunnelEnd) MTU() (int, error)          { return int(e.link.MTU()), nil }
func (e *tunnelEnd) Name() (string, error)      { return "trial", nil }
func (e *tunnelEnd) Events() <-chan wgTun.Event { return e.events }
func (e *tunnelEnd) BatchSize() int             { return 1 }

// secondServer is the text that the hub adds to the profile.
func secondServer(t *testing.T, connections map[string]map[string]any) string {
	t.Helper()
	list := []any{}
	for proto, core := range connections {
		list = append(list, map[string]any{"proto": proto, "state": "ready", "core": core})
	}
	text, err := json.Marshal(map[string]any{
		"id": "s2", "name": "Лондон", "location": "Великобритания", "state": "ready",
		"usage": map[string]any{"used": 0, "limit": nil}, "connections": list,
	})
	must(t, err)
	return "," + string(text)
}

// TestServersOfTheTrial needs no VPN: the core talks to the servers like the check of a connection does.
func TestServersOfTheTrial(t *testing.T) {
	server := &vpnServer{}
	if conn, err := server.dial("www.gstatic.com:80"); err != nil {
		t.Fatal("the servers have no internet: ", err)
	} else {
		conn.Close()
	}
	connections := server.openOthers(t)
	profile := `{"servers": [` + secondServer(t, connections)[1:] + `]}`
	tunings := map[string][]string{
		"awg": {`{}`, `{"mtu": 1240}`, `{"mtu": 1200}`, `{"mtu": 1100}`, `{"mtu": 1000}`}, "hysteria2": {`{}`, `{"up": 20, "down": 100}`},
		"xray": {`{}`}, "xray_xhttp": {`{}`},
	}
	for _, browser := range []string{"firefox", "safari", "ios", "edge", "random"} {
		for _, proto := range []string{"xray", "xray_xhttp"} {
			tunings[proto] = append(tunings[proto], `{"browser": "`+browser+`"}`)
		}
	}
	for proto := range connections {
		for _, tuning := range tunings[proto] {
			for last := range 3 { // the internet of the computers of GitHub loses a question to the DNS now and then
				before := server.countAll()
				got := core.Probe(t.TempDir(), profile, tuning, "s2/"+proto)
				t.Log(proto, tuning, got)
				if strings.Contains(got, "ms") && server.countAll() > before {
					break
				}
				if t.Log(core.Journal()); last == 2 {
					t.Error("does not work:", proto, tuning)
				}
			}
		}
	}
}
