//go:build trial

package trial

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/metacubex/mipstack"
	wgConn "github.com/metacubex/wireguard-go/conn"
	wgDevice "github.com/metacubex/wireguard-go/device"
	wgTun "github.com/metacubex/wireguard-go/tun"
	"github.com/miekg/dns"
)

const insideSite, insideDNS = "10.66.0.5", "10.66.0.53"

// cluster is a WireGuard server of somebody with a small network behind it: a site, and a DNS server that knows its name.
type cluster struct {
	*mipstack.Stack
	events chan wgTun.Event
	port   int
	client string // the key
	public string
	stop   func()

	mu    sync.Mutex
	asked []string
}

func (c *cluster) File() *os.File             { return nil }
func (c *cluster) Events() <-chan wgTun.Event { return c.events }

func openCluster(t *testing.T) *cluster {
	t.Helper()
	site, names := netip.MustParseAddr(insideSite), netip.MustParseAddr(insideDNS)
	network, err := mipstack.New(mipstack.Config{LocalAddresses: []netip.Prefix{netip.PrefixFrom(site, 32), netip.PrefixFrom(names, 32)}, MTU: 1408})
	must(t, err)
	must(t, network.Start())
	c := &cluster{Stack: network, events: make(chan wgTun.Event, 1)}
	web, err := network.ListenTCP(t.Context(), "tcp4", netip.AddrPortFrom(site, 80))
	must(t, err)
	go func() {
		_ = http.Serve(web, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "inside") }))
	}()
	answers, err := network.ListenUDP(t.Context(), "udp4", netip.AddrPortFrom(names, 53))
	must(t, err)
	go c.answer(answers)

	pair := func() (*ecdh.PrivateKey, string) {
		key, err := ecdh.X25519().GenerateKey(rand.Reader)
		must(t, err)
		return key, hex.EncodeToString(key.PublicKey().Bytes())
	}
	mine, _ := pair()
	theirs, public := pair()
	socket := &wgPort{}
	device := wgDevice.NewDevice(c, socket, wgDevice.NewLogger(wgDevice.LogLevelSilent, ""), 1)
	c.stop = sync.OnceFunc(device.Close)
	t.Cleanup(c.stop)
	must(t, device.IpcSet(fmt.Sprintf("private_key=%x\nlisten_port=0\npublic_key=%s\nallowed_ip=10.8.0.2/32\n", mine.Bytes(), public)))
	must(t, device.Up())
	c.port = socket.LocalAddr().(*net.UDPAddr).Port
	c.client = base64.StdEncoding.EncodeToString(theirs.Bytes())
	c.public = base64.StdEncoding.EncodeToString(mine.PublicKey().Bytes())
	return c
}

// file is what the owner of the cluster gives to a person. host is this computer.
func (c *cluster) file(host string) string {
	return fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.8.0.2/24\nDNS = %s, cluster.example, trial.local\nPostUp = touch /tmp/own-file-was-here\n\n"+
		"[Peer]\nPublicKey = %s\nEndpoint = %s:%d\nAllowedIPs = 10.66.0.0/24\nPersistentKeepalive = 25\n", c.client, insideDNS, c.public, host, c.port)
}

func (c *cluster) answer(on net.PacketConn) {
	for {
		data := make([]byte, 2048)
		n, from, err := on.ReadFrom(data)
		if err != nil {
			return
		}
		question := new(dns.Msg)
		if question.Unpack(data[:n]) != nil || len(question.Question) != 1 {
			continue
		}
		one := question.Question[0]
		name := strings.ToLower(one.Name)
		c.mu.Lock()
		c.asked = append(c.asked, name)
		c.mu.Unlock()
		reply := new(dns.Msg).SetReply(question)
		if known := name == "node1.cluster.example." || name == "node1.trial.local."; !known {
			reply.Rcode = dns.RcodeNameError
		} else if one.Qtype == dns.TypeA {
			reply.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: one.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}, A: net.ParseIP(insideSite)}}
		}
		text, _ := reply.Pack()
		_, _ = on.WriteTo(text, from)
	}
}

// strange are the names that were none of its business.
func (c *cluster) strange() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(c.asked), func(name string) bool {
		return strings.HasSuffix(name, "cluster.example.") || strings.HasSuffix(name, "trial.local.")
	})
}

// heardOf tells what a server of the hub has got to know about the cluster.
func (s *vpnServer) heardOf() (out []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for what := range s.seen {
		if strings.Contains(what, "10.66.") || strings.Contains(what, "cluster.example") || strings.Contains(what, "trial.local") {
			out = append(out, what)
		}
	}
	return out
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
