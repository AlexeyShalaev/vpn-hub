//go:build trial && !phone

package trial

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	for _, proto := range []string{"xray", "xray_xhttp"} { // as a key of the person
		conn := connections[proto]
		reality := conn["reality-opts"].(map[string]any)
		link := fmt.Sprintf("vless://%s@127.0.0.1:%v?security=reality&pbk=%s&sid=%s&sni=%s&type=%s", conn["uuid"], conn["port"],
			reality["public-key"], reality["short-id"], conn["servername"], conn["network"])
		if proto == "xray" {
			link += "&flow=" + fmt.Sprint(conn["flow"])
		} else {
			link += "&path=%2Ffiles&mode=auto"
		}
		own, _, err := core.ReadOwn(link)
		must(t, err)
		own.ID = "own-trial"
		text, err := json.Marshal(own)
		must(t, err)
		if got := core.ProbeOwn(string(text)); !strings.Contains(got, "ms") {
			if got = core.ProbeOwn(string(text)); !strings.Contains(got, "ms") { // see below
				t.Error("a vless:// key does not work:", proto, got)
			}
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
