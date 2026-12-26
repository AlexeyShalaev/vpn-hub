package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/tunnelserver"
	"github.com/metacubex/mihomo/component/ca"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
)

// abroad is this computer for whoever comes out of a server: inside a tunnel nobody can talk to 127.0.0.1.
const abroad = "198.51.100.7"

func near(address string) string {
	if host, port, _ := net.SplitHostPort(address); host == abroad || !isAddress(host) {
		return "127.0.0.1:" + port
	}
	return address
}

// far brings the connections of the exit to the servers of the test.
type far struct {
	C.Proxy
	apart func() bool
}

func (f far) DialContext(ctx context.Context, target *C.Metadata) (C.Conn, error) {
	if f.apart() {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return f.Proxy.DialContext(ctx, away(target))
}

func (f far) ListenPacketContext(ctx context.Context, target *C.Metadata) (C.PacketConn, error) {
	conn, err := f.Proxy.ListenPacketContext(ctx, away(target))
	if err != nil {
		return nil, err
	}
	return farPackets{conn}, nil
}

func away(target *C.Metadata) *C.Metadata {
	moved := *target
	moved.DstIP = netip.MustParseAddr(abroad)
	return &moved
}

type farPackets struct{ C.PacketConn }

func (f farPackets) WriteTo(data []byte, to net.Addr) (int, error) {
	return f.PacketConn.WriteTo(data, &net.UDPAddr{IP: net.ParseIP(abroad).To4(), Port: to.(*net.UDPAddr).Port})
}

func (f farPackets) ReadFrom(data []byte) (int, net.Addr, error) {
	n, from, err := f.PacketConn.ReadFrom(data)
	return n, here(from), err
}

func (f farPackets) WaitReadFrom() ([]byte, func(), net.Addr, error) {
	data, put, from, err := f.PacketConn.WaitReadFrom()
	return data, put, here(from), err
}

func here(from net.Addr) net.Addr {
	if address, ok := from.(*net.UDPAddr); ok {
		return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1).To4(), Port: address.Port}
	}
	return from
}

var talks sync.Map // who talks with whom over UDP → net.Conn

func forward(talk, target string, data []byte, answer func([]byte, net.Addr)) {
	if conn, ok := talks.Load(talk); ok {
		_, _ = conn.(net.Conn).Write(data)
		return
	}
	conn, err := net.Dial("udp4", near(target))
	if err != nil {
		return
	}
	talks.Store(talk, conn)
	_, _ = conn.Write(data)
	from, _ := net.ResolveUDPAddr("udp4", target)
	go func() {
		defer conn.Close()
		defer talks.Delete(talk)
		data := make([]byte, 4096)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
			n, err := conn.Read(data)
			if err != nil {
				return
			}
			answer(data[:n], from)
		}
	}()
}

// leadPackets is lead for UDP. A queue longer than a tenth of a second loses packets.
func (n *operator) leadPackets(t *testing.T, listener *net.UDPConn, port int, cut func() bool, up, down *line, flows *atomic.Int32) int {
	t.Helper()
	_ = listener.SetReadBuffer(4 << 20)
	t.Cleanup(func() { listener.Close() })
	carry := func(way *line, read func([]byte) (int, error), write func([]byte)) {
		cut := n.opened(cut)
		parcels := make(chan parcel, 4096)
		defer close(parcels)
		go func() {
			for p := range parcels {
				time.Sleep(time.Until(p.at))
				write(p.data)
			}
		}()
		data := make([]byte, 4096)
		for {
			size, err := read(data)
			if err != nil {
				return
			}
			if cut() || way.late() > 100*time.Millisecond || rand.Float64() < n.loses {
				continue
			}
			select {
			case parcels <- parcel{bytes.Clone(data[:size]), way.arrives(size, n.rate, n.delay)}:
			default:
			}
		}
	}
	go func() {
		clients := map[netip.AddrPort]chan []byte{}
		data := make([]byte, 4096)
		for {
			size, client, err := listener.ReadFromUDPAddrPort(data)
			if err != nil {
				for _, packets := range clients {
					if packets != nil {
						close(packets)
					}
				}
				return
			}
			packets, ok := clients[client]
			if !ok && n.dropsFlow != nil && n.dropsFlow(data[:size]) {
				packets, ok = nil, true
				clients[client] = nil
			}
			if !ok {
				server, err := net.Dial("udp4", fmt.Sprintf("127.0.0.1:%d", port))
				if err != nil {
					return
				}
				_ = server.(*net.UDPConn).SetReadBuffer(4 << 20)
				t.Cleanup(func() { server.Close() })
				if packets = make(chan []byte, 4096); flows != nil {
					flows.Add(1)
				}
				clients[client] = packets
				go carry(up, func(to []byte) (int, error) {
					packet, ok := <-packets
					if !ok {
						return 0, net.ErrClosed
					}
					return copy(to, packet), nil
				}, func(data []byte) { _, _ = server.Write(data) })
				go carry(down, server.Read, func(data []byte) { _, _ = listener.WriteToUDPAddrPort(data, client) })
			}
			up.packets.Add(1)
			select {
			case packets <- bytes.Clone(data[:size]):
			default:
			}
		}
	}()
	return listener.LocalAddr().(*net.UDPAddr).Port
}

func (l *line) late() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return time.Until(l.free)
}

// city is a server with every protocol that the core can play.
type city struct {
	id    string
	ways  map[string]map[string]any
	lost  atomic.Bool
	flows atomic.Int32 // over UDP
	seen  *strangers   // what programs wanted from it
	up    *line
}

var allWays = []string{"outline", "xray", "xray_xhttp", "hysteria2", "awg"}

func newCity(t *testing.T, n *operator, id string) *city {
	t.Helper()
	n.mu.Lock()
	if n.frozen == nil {
		n.frozen = map[string]time.Time{}
	}
	n.mu.Unlock()
	up, down := &line{}, &line{}
	c := &city{id: id, seen: &strangers{}, up: up}
	c.ways = vlessServer(t, c.seen)
	ports := func(made C.InboundListener, err error) (numbers []int) {
		t.Helper()
		if err == nil {
			err = made.Listen(exit{c.seen})
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { made.Close() })
		for address := range strings.SplitSeq(made.Address(), ",") {
			numbers = append(numbers, int(netip.MustParseAddrPort(address).Port()))
		}
		return numbers
	}
	base := inbound.BaseOption{NameStr: id, Listen: "127.0.0.1", Port: "0"}
	const cipher, password = "chacha20-ietf-poly1305", "x"
	outline := ports(inbound.NewShadowSocks(&inbound.ShadowSocksOption{BaseOption: base, Password: password, Cipher: cipher, UDP: true}))
	c.ways["outline"] = map[string]any{"type": "ss", "server": "127.0.0.1", "cipher": cipher, "password": password, "udp": true, "port": outline[0]}
	cert, key, fingerprint, err := ca.NewRandomTLSKeyPair(ca.KeyPairTypeP256)
	if err != nil {
		t.Fatal(err)
	}
	c.ways["hysteria2"] = map[string]any{
		"type": "hysteria2", "server": "127.0.0.1", "password": password, "sni": benchCover, "fingerprint": fingerprint,
		"obfs": "salamander", "obfs-password": password, "port": ports(inbound.NewHysteria2(&inbound.Hysteria2Option{
			BaseOption: base, Users: map[string]string{"user": password}, Obfs: "salamander", ObfsPassword: password,
			Certificate: cert, PrivateKey: key,
		}))[0],
	}
	c.ways["awg"] = tunnelserver.Open(t, func(conn net.Conn, target string) {
		exit{c.seen}.HandleTCPConn(conn, metadata(target))
	}, func(talk, target string, data []byte, answer func([]byte, net.Addr)) {
		if question := new(D.Msg); strings.HasSuffix(target, ":53") && question.Unpack(data) == nil {
			c.seen.note("name " + question.Question[0].Name)
			reply := new(D.Msg).SetReply(question)
			if question.Question[0].Qtype == D.TypeA {
				reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: question.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP(abroad)}}
			}
			text, _ := reply.Pack()
			answer(text, nil)
			return
		}
		forward(talk, target, data, answer)
	})

	cut := c.lost.Load
	for proto, way := range c.ways {
		switch proto {
		case "hysteria2", "awg":
			way["port"] = n.leadPackets(t, udpPort(t, 0), way["port"].(int), cut, up, down, &c.flows)
		case "outline": // needs the same port for both
			var packets *net.UDPConn
			for packets == nil {
				way["port"] = n.lead(t, id, outline[0], cut, up, down)
				packets = udpPort(t, way["port"].(int))
			}
			n.leadPackets(t, packets, outline[1], cut, up, down, nil)
		default:
			way["port"] = n.lead(t, id, way["port"].(int), cut, up, down)
		}
	}
	return c
}

func udpPort(t *testing.T, port int) *net.UDPConn {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		if port == 0 {
			t.Fatal(err)
		}
		return nil // taken by somebody else
	}
	return conn
}

func metadata(address string) *C.Metadata {
	target := &C.Metadata{NetWork: C.TCP}
	_ = target.SetRemoteAddress(address)
	return target
}

// with gives the server the way the hub does.
func (c *city) with(protos ...string) any {
	connections := []any{}
	for _, proto := range protos {
		connections = append(connections, map[string]any{"proto": proto, "state": "ready", "core": c.ways[proto]})
	}
	return map[string]any{"id": c.id, "connections": connections}
}

// echo sends packets back.
func echo(t *testing.T) int {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		data := make([]byte, 4096)
		for {
			n, from, err := conn.ReadFromUDPAddrPort(data)
			if err != nil {
				return
			}
			_, _ = conn.WriteToUDPAddrPort(data[:n], from)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr).Port
}

// packet sends one of this size to the echo and waits for it.
func (p *person) packet(port, size int, limit time.Duration) (time.Duration, error) {
	target := metadata(fmt.Sprintf("%s:%d", abroad, port))
	target.NetWork = C.UDP
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	conn, err := p.proxies[groupTop].ListenPacketContext(ctx, target)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	started := time.Now()
	if _, err = conn.WriteTo(bytes.Repeat([]byte{7}, size), target.UDPAddr()); err != nil {
		return 0, err
	}
	_ = conn.SetReadDeadline(started.Add(limit))
	data := make([]byte, 4096)
	n, _, err := conn.ReadFrom(data)
	if err == nil && n != size {
		err = errors.New("another size")
	}
	return time.Since(started), err
}

func abroadSite(t *testing.T) string {
	site := strings.Replace(benchSite(t), "127.0.0.1", abroad, 1)
	checkURL, probeURLs = site+"/204", []string{site}
	return site
}

func TestWhichServersStandFirst(t *testing.T) {
	servers := []any{}
	for _, id := range []string{"s1", "s2", "s3"} {
		servers = append(servers, map[string]any{"id": id, "connections": []any{map[string]any{"proto": "p", "state": "ready", "core": map[string]any{
			"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x", "dialer-proxy": "s1/p",
		}}}})
	}
	profile, _ := json.Marshal(map[string]any{"servers": servers})
	for settings, want := range map[string][2]string{ // the servers of the exit, and of the entry
		`{"through": ""}`:                                              {"s1 s2 s3", ""},
		`{"through": "auto"}`:                                          {"s1 s2 s3", "s1 s2 s3"}, // see ranking: never the same one
		`{"through": "auto", "server": "s1"}`:                          {"s1", "s2 s3"},
		`{"through": "auto", "server": "s1", "order": ["s3"]}`:         {"s1", "s3 s2"},
		`{"through": "auto", "server": "s1", "skipped": ["s2"]}`:       {"s1", "s3"},
		`{"through": "s1"}`:                                            {"s2 s3", "s1"},
		`{"through": "s1", "skipped": ["s1", "s2"]}`:                   {"s3", "s1"},
		`{"through": "s1", "server": "s2"}`:                            {"s2", "s1"},
		`{"through": "s1", "server": "s1"}`:                            {"s1", "s2 s3"},
		`{"through": "gone"}`:                                          {},
		`{"through": "gone", "server": "s1"}`:                          {},
		`{"through": "auto", "server": "s1", "skipped": ["s2", "s3"]}`: {},
		`{"through": "auto", "skipped": ["s2", "s3"]}`:                 {},
		`{"through": "s1", "skipped": ["s2", "s3"]}`:                   {},
	} {
		cfg, err := prepare(t.TempDir(), string(profile), settings)
		if err != nil {
			if want != [2]string{} {
				t.Error(settings, err)
			}
			continue
		}
		got := [2]string{strings.Join(serversOf(cfg.Proxies), " ")}
		if entry := entryOf(cfg.Proxies); entry != nil {
			got[1] = strings.Join(serversOf(entry.way), " ")
			if serverOf(inUse(entry.way)) == serverOf(inUse(cfg.Proxies)) {
				t.Error(settings, ": one server at both ends")
			}
		}
		if got != want {
			t.Errorf("%s: %q", settings, got)
		}
		closeProxies(cfg.Proxies)
	}
}

func serversOf(proxies map[string]C.Proxy) []string {
	if servers := members(proxies, groupAuto); len(servers) > 0 {
		return servers
	}
	return members(proxies, groupTop)
}

func TestEveryPairOfProtocolsWorks(t *testing.T) {
	site, port := abroadSite(t), echo(t)
	for _, entry := range allWays {
		t.Run(entry, func(t *testing.T) {
			t.Parallel()
			n := &operator{}
			first, last := newCity(t, n, "s1"), newCity(t, n, "s2")
			for _, exit := range allWays {
				t.Run(exit, func(t *testing.T) { // the one before has gone: AmneziaWG does not take the same keys twice
					h := &home{person: person{choices: `{"server": "s2", "through": "s1"}`}}
					h.start(t, []any{first.with(entry), last.with(exit)}, checkEvery)
					if n, err := h.get(site, 10*time.Second); err != nil || n != probeSize {
						t.Fatalf("%d bytes, %v\n%s", n, err, Journal())
					}
					size, err := h.get(site+"/some", 20*time.Second)
					if err != nil && (entry == "xray" || exit == "xray") { // Vision itself breaks one of several hundred
						size, err = h.get(site+"/some", 20*time.Second)
					}
					if err != nil {
						t.Errorf("a big file ends after %d bytes: %v", size, err)
					}
					line := ""
					for _, size := range []int{100, 1200, 1252, 1400, 1472} {
						// The question is whether the size passes: one packet may be lost on a busy machine.
						tries := 1
						took, err := h.packet(port, size, time.Second)
						for ; err != nil && tries < 3; tries++ {
							took, err = h.packet(port, size, time.Second)
						}
						if err != nil {
							if line += fmt.Sprintf(" %d: lost %d times (%v)", size, tries, err); size <= 1252 {
								t.Errorf("%d bytes over UDP, %d tries: %v", size, tries, err)
							}
						} else if line += fmt.Sprintf(" %d: %v", size, took.Round(time.Millisecond)); tries > 1 {
							line += fmt.Sprintf(" (try %d)", tries)
						}
					}
					t.Log(line)
					if chain := chainOf(h.proxies); chain[len(chain)-1] != "s2/"+exit || inUse(h.entry.proxies) != "s1/"+entry {
						t.Error(chain, inUse(h.entry.proxies))
					}
					first.lost.Store(true) // nothing goes to the exit past the entry
					if _, err := h.get(site, 300*time.Millisecond); err == nil {
						t.Error(exit, " answers without the entry")
					}
					first.lost.Store(false)
				})
			}
		})
	}
}

func TestOneOfTwoServersDies(t *testing.T) {
	site := abroadSite(t)
	const auto = `{"server": "s3", "through": "auto"}`
	try := func(name, choices string, entry, exit []string, dies int, wantEntry, wantExit string) {
		t.Run(fmt.Sprint(name, " ", entry, " ", exit), func(t *testing.T) {
			t.Parallel()
			n, cities, list := &operator{}, []*city{}, []any{}
			for i := range 3 {
				c := newCity(t, n, fmt.Sprint("s", i+1))
				cities = append(cities, c)
				if i == 0 || strings.Contains(choices, "s3") && i == 1 {
					list = append(list, c.with(entry...))
				} else {
					list = append(list, c.with(exit...))
				}
			}
			h := &home{person: person{choices: choices}}
			h.start(t, list, checkEvery)
			if _, err := h.get(site, 10*time.Second); err != nil {
				t.Fatal(err)
			}
			h.visits(time.Second)
			cities[dies].lost.Store(true)
			took := h.visits(11 * time.Second)
			if t.Logf("%.1f s without the internet", took.Seconds()); took > 9*time.Second {
				t.Error("too long")
			}
			if got := serverOf(inUse(h.entry.proxies)) + " " + serverOf(h.uses()); got != wantEntry+" "+wantExit {
				t.Errorf("%s, want %s %s\n%s", got, wantEntry, wantExit, Journal())
			}
		})
	}
	for i, one := range allWays {
		other := allWays[(i+2)%len(allWays)]
		try("entry", auto, []string{one}, []string{other}, 0, "s2", "s3")
		try("exit", `{"through": "s1"}`, []string{other}, []string{one}, 1, "s1", "s3")
	}
	for _, ways := range [][]string{allWays, {"awg"}} {
		try("both by itself, entry", `{"through": "auto"}`, ways, ways, 1, "s3", "s1")
		try("both by itself, exit", `{"through": "auto"}`, ways, ways, 0, "s2", "s3")
	}
}

func TestWithoutTheFirstServerNothingGoesToTheCity(t *testing.T) {
	site := abroadSite(t)
	for _, choices := range []string{`{"server": "s3", "through": "s1"}`, `{"server": "s3", "through": "auto"}`} {
		t.Run(choices, func(t *testing.T) {
			t.Parallel()
			n, cities, list := &operator{}, []*city{}, []any{}
			for i := range 3 {
				cities = append(cities, newCity(t, n, fmt.Sprint("s", i+1)))
				list = append(list, cities[i].with(allWays...))
			}
			h := &home{person: person{choices: choices}}
			h.start(t, list, checkEvery)
			if _, err := h.get(site, 10*time.Second); err != nil {
				t.Fatal(err)
			}
			h.visits(time.Second)
			cities[0].lost.Store(true)
			cities[1].lost.Store(choices != `{"server": "s3", "through": "s1"}`)
			for end := time.Now().Add(12 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
				if n, _ := h.get(site, 3*time.Second); n == probeSize {
					t.Fatal("it goes somewhere: ", inUse(h.entry.proxies), h.uses())
				}
			}
			if _, _, health := state(h.proxies); health != "down" {
				t.Error("the health is ", health)
			}
			if _, _, health := state(h.entry.proxies); health != "down" || serverOf(h.uses()) != "s3" {
				t.Error("the first one is ", health, ", uses ", h.uses(), "\n", Journal())
			}
			cities[0].lost.Store(false)
			if took := h.visits(33 * time.Second); took > 31*time.Second {
				t.Errorf("%.1f s after it has come back", took.Seconds())
			}
			if err := h.visit(); err != nil {
				t.Error(err, "\n", Journal())
			}
		})
	}
}

func TestTheFirstServerDoesNotReachTheCity(t *testing.T) {
	abroadSite(t)
	n, list := &operator{}, []any{}
	for i := range 3 {
		list = append(list, newCity(t, n, fmt.Sprint("s", i+1)).with("xray_xhttp"))
	}
	h := &home{person: person{choices: `{"server": "s3", "through": "auto"}`}}
	h.start(t, list, checkEvery)
	h.visits(time.Second)
	apart := "s1/xray_xhttp"
	h.apart.Store(&apart)
	renew(h.proxies["s3/xray_xhttp"]) // what is open there breaks too
	took := h.visits(18 * time.Second)
	if t.Logf("%.1f s without the internet", took.Seconds()); took > 13*time.Second || inUse(h.entry.proxies) != "s2/xray_xhttp" {
		t.Error(inUse(h.entry.proxies), "\n", Journal())
	}
}

func TestTwoServersInAnotherNetwork(t *testing.T) {
	abroadSite(t)
	for entry, exit := range map[string]string{"outline": "awg", "xray": "hysteria2", "xray_xhttp": "outline", "hysteria2": "xray_xhttp"} {
		t.Run(entry+" "+exit, func(t *testing.T) {
			here := &operator{}
			h := &home{person: person{choices: `{"server": "s2", "through": "s1"}`}}
			h.start(t, []any{newCity(t, here, "s1").with(entry), newCity(t, &operator{}, "s2").with(exit)}, checkEvery)
			h.visits(time.Second)
			tunnel.UpdateProxies(h.proxies, nil)
			mu.Lock()
			running = true
			mu.Unlock()
			defer func() { mu.Lock(); running = false; mu.Unlock(); tunnel.UpdateProxies(nil, nil) }()
			here.network.Add(1)
			NetworkChanged("")
			took := h.visits(3 * time.Second)
			if t.Logf("%.1f s without the internet", took.Seconds()); took > 2500*time.Millisecond {
				t.Error("too long\n", Journal())
			}
			var status struct{ Entry string }
			_ = json.Unmarshal([]byte(Status()), &status)
			if status.Entry != "s1/"+entry || h.uses() != "s2/"+exit {
				t.Error(status.Entry, h.uses())
			}
		})
	}
}
