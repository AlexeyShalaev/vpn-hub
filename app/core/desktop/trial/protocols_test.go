//go:build trial && !phone

package trial

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/tunnelserver"
	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/nat"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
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
	private, public := tunnelserver.Keys(t)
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
	return map[string]map[string]any{"xray": xray, "xray_xhttp": xhttp, "hysteria2": hysteria, "awg": tunnelserver.Open(t, func(conn net.Conn, target string) { s.forward(conn, conn, target) }, s.sendUDP)}
}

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
