package core

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	amnezia "github.com/metacubex/amneziawg-go/device"
	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mipstack"
	"github.com/metacubex/wireguard-go/conn"
	wg "github.com/metacubex/wireguard-go/device"
	"github.com/metacubex/wireguard-go/tun"
	D "github.com/miekg/dns"
)

func pair(t *testing.T) (private, public []byte) {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key.Bytes(), key.PublicKey().Bytes()
}

// cluster is a WireGuard server with a small network behind it: a DNS server at 10.66.0.53 and a site at 10.66.0.5.
type cluster struct {
	file  string // what its owner gives to people
	stop  func()
	start func() // again, after stop

	mu    sync.Mutex
	asked []string // names
}

// inner joins the WireGuard device with the network behind it.
type inner struct {
	*mipstack.Stack
	events chan tun.Event
}

func (i inner) File() *os.File           { return nil }
func (i inner) Events() <-chan tun.Event { return i.events }

func (c *cluster) questions() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.asked)
}

func (c *cluster) answerNames(on net.PacketConn) {
	for {
		data := make([]byte, 2048)
		n, from, err := on.ReadFrom(data)
		if err != nil {
			return
		}
		question := new(D.Msg)
		if question.Unpack(data[:n]) != nil {
			continue
		}
		name := question.Question[0].Name
		c.mu.Lock()
		c.asked = append(c.asked, name)
		c.mu.Unlock()
		answer := new(D.Msg).SetReply(question)
		if ip := map[string]string{"node1.cluster.example.": "10.66.0.5", "outside.cluster.example.": "203.0.113.9"}[name]; ip != "" {
			answer.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP(ip)}}
		} else {
			answer.Rcode = D.RcodeNameError
		}
		text, _ := answer.Pack()
		_, _ = on.WriteTo(text, from)
	}
}

// openCluster starts the server. The numbers of AmneziaWG are optional.
func openCluster(t *testing.T, numbers string) *cluster {
	t.Helper()
	return openClusterWith(t, strings.ToLower(strings.ReplaceAll(numbers, " ", "")), numbers)
}

// openClusterWith takes the settings of AmneziaWG as the program of the server has them, and as they stand in the file.
func openClusterWith(t *testing.T, settingsOfServer, numbers string) *cluster {
	t.Helper()
	fail := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c := &cluster{}
	serverKey, serverPublic := pair(t)
	clientKey, clientPublic := pair(t)
	port := nextPort()
	settings := fmt.Sprintf("private_key=%s\nlisten_port=%d\n%spublic_key=%s\nallowed_ip=10.8.0.2/32\n",
		hex.EncodeToString(serverKey), port, settingsOfServer, hex.EncodeToString(clientPublic))
	c.start = func() {
		web, names := netip.MustParseAddr("10.66.0.5"), netip.MustParseAddr("10.66.0.53")
		network, err := mipstack.New(mipstack.Config{LocalAddresses: []netip.Prefix{netip.PrefixFrom(web, 32), netip.PrefixFrom(names, 32)}, MTU: 1408})
		fail(err)
		fail(network.Start())
		site, err := network.ListenTCP(t.Context(), "tcp4", netip.AddrPortFrom(web, 80))
		fail(err)
		go func() {
			_ = http.Serve(site, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "inside "+r.Host) }))
		}()
		dns, err := network.ListenUDP(t.Context(), "udp4", netip.AddrPortFrom(names, 53))
		fail(err)
		go c.answerNames(dns)
		var device interface {
			IpcSet(string) error
			Up() error
			Close()
		}
		quiet := wg.NewLogger(wg.LogLevelSilent, "")
		if inside := (inner{network, make(chan tun.Event, 1)}); numbers == "" {
			device = wg.NewDevice(inside, conn.NewDefaultBind(), quiet, 1)
		} else {
			device = amnezia.NewDevice(inside, conn.NewDefaultBind(), quiet, 1)
		}
		c.stop = sync.OnceFunc(device.Close)
		t.Cleanup(c.stop)
		fail(device.IpcSet(settings))
		fail(device.Up())
	}
	c.start()
	text := base64.StdEncoding.EncodeToString
	c.file = fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 10.8.0.2/24\nDNS = 10.66.0.53, cluster.example\n%sPostUp = touch /tmp/x\n\n"+
		"[Peer]\nPublicKey = %s\nEndpoint = 127.0.0.1:%d\nAllowedIPs = 10.66.0.0/24\nPersistentKeepalive = 25\n",
		text(clientKey), numbers, text(serverPublic), port)
	return c
}

// strangers are the hub and the way past the VPN. They remember what they were asked for.
type strangers struct {
	C.ProxyAdapter
	mu    sync.Mutex
	asked []string
}

func (s *strangers) DialContext(_ context.Context, to *C.Metadata) (C.Conn, error) {
	s.note(to.RemoteAddress())
	near, far := net.Pipe()
	far.Close()
	return outbound.NewConn(near, s), nil
}

func (s *strangers) note(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, what)
}

func (s *strangers) heard(what string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.asked, func(one string) bool { return strings.Contains(one, what) })
}

// ran is the core at work, without the VPN interface.
type ran struct {
	t      *testing.T
	others *strangers
}

var twoServers = strings.Replace(hubProfile, `"id": "VPN"`, `"id": "s2"`, 1)

func runOwn(t *testing.T, settings map[string]any) ran {
	t.Helper()
	return runOwnIn(t, twoServers, settings)
}

func runOwnIn(t *testing.T, profileJSON string, settings map[string]any) ran {
	t.Helper()
	text, _ := json.Marshal(settings)
	cfg, err := prepare(t.TempDir(), profileJSON, string(text))
	if err != nil {
		t.Fatal(err)
	}
	r := ran{t, &strangers{ProxyAdapter: cfg.Proxies["REJECT"].Adapter()}}
	for _, name := range []string{groupTop, "DIRECT"} {
		if settings["server"] == nil && profileJSON == twoServers || name != groupTop {
			cfg.Proxies[name] = adapter.NewProxy(r.others)
		}
	}
	executor.ApplyConfig(cfg, true)
	t.Cleanup(func() { executor.Shutdown(); closeProxies(forgetProxies()) })
	return r
}

// open loads a page like a program does that comes through the VPN interface.
func (r ran) open(host string, more ...func(*C.Metadata)) string {
	r.t.Helper()
	client := http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(_ context.Context, _, address string) (net.Conn, error) {
		near, far := net.Pipe()
		where, port, _ := net.SplitHostPort(address)
		to := &C.Metadata{NetWork: C.TCP, Type: C.TUN, SrcIP: netip.MustParseAddr(TunAddress()), SrcPort: 40000}
		_, _ = fmt.Sscan(port, &to.DstPort)
		if ip, err := netip.ParseAddr(where); err == nil {
			to.DstIP = ip
		} else {
			to.Host = where
		}
		for _, change := range more {
			change(to)
		}
		go tunnel.Tunnel.HandleTCPConn(far, to)
		return near, nil
	}}}
	answer, err := client.Get("http://" + host + "/")
	if err != nil {
		return "error"
	}
	defer answer.Body.Close()
	page, _ := io.ReadAll(answer.Body)
	return string(page)
}

// ask sends a question to the DNS of the VPN.
func (r ran) ask(name string, kind uint16) string {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(r.t.Context(), 6*time.Second)
	defer cancel()
	answer, err := resolver.ServeMsg(ctx, new(D.Msg).SetQuestion(name+".", kind))
	if err != nil {
		return "error"
	}
	if ips := ipsOf(answer); len(ips) > 0 {
		return ips[0].String()
	}
	return D.RcodeToString[answer.Rcode]
}

func ownOf(t *testing.T, file, id string) Own {
	t.Helper()
	own, _, err := ReadOwn(file)
	if err != nil {
		t.Fatal(err)
	}
	own.ID, own.Name, own.On = id, "Кластер", true
	text, _ := json.Marshal(own) // the way through the settings
	var back Own
	_ = json.Unmarshal(text, &back)
	return back
}

func TestOwnFileAtWork(t *testing.T) {
	for kind, numbers := range map[string]string{
		"WireGuard": "", "AmneziaWG": "Jc = 3\nJmin = 10\nJmax = 50\nS1 = 30\nS2 = 40\nH1 = 100\nH2 = 200\nH3 = 300\nH4 = 400\n",
	} {
		t.Run(kind, func(t *testing.T) {
			place := openCluster(t, numbers)
			own := ownOf(t, place.file, "own-abcd")
			r := runOwn(t, map[string]any{"own": []Own{own}, "lan": true, "apps": []string{}})
			health := func() string { return ownHealth(tunnel.Proxies())["own-abcd"] }
			if got := health(); got != "" {
				t.Error("it works without a need:", got)
			}
			if got := r.open("10.66.0.5"); got != "inside 10.66.0.5" {
				t.Fatal("the address inside:", got)
			}
			if got := health(); got != "ok" {
				t.Error("health:", got)
			}
			for name, want := range map[string]string{
				"node1.cluster.example": "10.66.0.5", "outside.cluster.example": "203.0.113.9", "gone.cluster.example": "NXDOMAIN",
			} {
				if got := r.ask(name, D.TypeA); got != want {
					t.Error(name, got)
				}
			}
			if got := r.ask("www.example.org", D.TypeA); !strings.HasPrefix(got, "198.18.") {
				t.Error("a name of the internet:", got)
			}
			// through the proxy, or with an address from before the file was there
			if got := r.open("node1.cluster.example"); got != "inside node1.cluster.example" {
				t.Error("by name:", got)
			}
			if got := r.open("node1.cluster.example", func(m *C.Metadata) { m.SpecialRules = doorRules }); got != "inside node1.cluster.example" {
				t.Error("through the proxy:", got)
			}
			if r.others.heard("10.66.") || r.others.heard("cluster.example") {
				t.Error("strangers have heard of the cluster:", r.others.asked)
			}
			r.open("outside.cluster.example") // its address is not in the file, so it goes the usual way
			r.open("192.168.1.1")
			r.open("www.example.org")
			for _, what := range []string{"outside.cluster.example", "192.168.1.1", "www.example.org"} {
				if !r.others.heard(what) {
					t.Error("not the usual way:", what, r.others.asked)
				}
			}
			if got := place.questions(); slices.Contains(got, "www.example.org.") {
				t.Error("the cluster knows what the person opens:", got)
			}
			if got := ProbeOwn(asText(own)); !strings.Contains(got, "ms") {
				t.Error("the check:", got)
			}
		})
	}
}

func TestSilentServerOfAnOwnFile(t *testing.T) {
	place := openCluster(t, "")
	own := ownOf(t, place.file, "own-abcd")
	text, _ := json.Marshal(own)
	if got := ProbeOwn(string(text)); !strings.Contains(got, "ms") {
		t.Error("the check without the VPN:", got)
	}
	place.stop()
	r := runOwn(t, map[string]any{"own": []Own{own}, "lan": true})
	var all sync.WaitGroup
	for _, host := range []string{"10.66.0.5", "node1.cluster.example", "10.66.0.99"} {
		all.Go(func() {
			if got := r.open(host); got != "error" {
				t.Error(host, got)
			}
		})
	}
	all.Go(func() {
		if got := r.ask("node1.cluster.example", D.TypeA); got != "error" {
			t.Error("a name without its server:", got)
		}
	})
	all.Wait()
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end) && ownHealth(tunnel.Proxies())["own-abcd"] == ""; {
		time.Sleep(100 * time.Millisecond) // the second greeting
	}
	if got := ownHealth(tunnel.Proxies())["own-abcd"]; got != "down" {
		t.Errorf("health: %q", got)
	}
	if r.others.heard("10.66.") || r.others.heard("cluster.example") {
		t.Error("strangers have heard of the cluster:", r.others.asked)
	}
	if got := Status(); !strings.Contains(got, `"own":{"own-abcd":"down"}`) || strings.Contains(got, own.Core["private-key"].(string)) {
		t.Error(got)
	}
	if strings.Contains(Journal(), "Кластер") {
		t.Error("the journal has the name of a file")
	}
}

// loop connects a socket with itself first, as the system does by chance when the server of a file is on this computer and
// has stopped.
type loop struct {
	C.Dialer
	made atomic.Int32
}

func (l *loop) DialContext(_ context.Context, _, address string) (net.Conn, error) {
	to, _ := net.ResolveUDPAddr("udp4", address)
	var from *net.UDPAddr
	if l.made.Add(1) == 1 {
		from = to
	}
	return net.DialUDP("udp4", from, to)
}

func TestOwnFileDoesNotHearItself(t *testing.T) {
	place := openCluster(t, "")
	own := ownOf(t, place.file, "own-abcd")
	place.stop()
	settings, _ := own.connection()
	settings["name"] = own.ID
	out := &loop{}
	way, err := newOwnWay(settings, out)
	if err != nil {
		t.Fatal(err)
	}
	defer way.Close()
	open := func() error {
		ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
		defer cancel()
		conn, err := way.DialContext(ctx, &C.Metadata{NetWork: C.TCP, DstIP: netip.MustParseAddr("10.66.0.5"), DstPort: 80})
		if err == nil {
			conn.Close()
		}
		return err
	}
	if open() == nil {
		t.Fatal("open without its server")
	}
	for end := time.Now().Add(6 * time.Second); way.road.health() == "" && time.Now().Before(end); {
		time.Sleep(100 * time.Millisecond) // the second greeting
	}
	if got := way.road.health(); got != "down" || out.made.Load() < 2 {
		t.Errorf("health: %q after %d sockets", got, out.made.Load())
	}
	place.start() // its port is free
	for end := time.Now().Add(15 * time.Second); way.road.health() != "ok" && time.Now().Before(end); {
		_ = open()
	}
	if err := open(); err != nil || way.road.health() != "ok" {
		t.Errorf("the server is back: %v, %q", err, way.road.health())
	}
}

func TestOwnFileAsTheCity(t *testing.T) {
	place := openCluster(t, "")
	own := ownOf(t, strings.Replace(place.file, "10.66.0.0/24", "0.0.0.0/0, ::/0", 1), "own-abcd")
	if !own.Whole() || len(own.inner()) != 0 {
		t.Fatal(own.Networks)
	}
	groups, rules := built(t, asText(map[string]any{"own": []Own{own}}))
	if slices.Contains(groups["auto"], "own-abcd") || groups["own-abcd"] != nil || strings.Contains(strings.Join(rules, " "), "own-") {
		t.Error("the automatic choice takes it:", groups, rules)
	}
	groups, _ = built(t, asText(map[string]any{"own": []Own{own}, "server": "own-abcd"}))
	if !reflect.DeepEqual(groups["VPN"], []string{"own-abcd"}) || !reflect.DeepEqual(groups["own-abcd"], []string{"own-abcd/wireguard"}) {
		t.Error("not the city:", groups)
	}
	r := runOwn(t, map[string]any{"own": []Own{own}, "server": "own-abcd"})
	if got := r.open("10.66.0.5"); got != "inside 10.66.0.5" {
		t.Error(got)
	}
	if got := r.ask("node1.cluster.example", D.TypeA); got != "10.66.0.5" {
		t.Error(got)
	}
	own.On = false
	if _, err := Build(twoServers, asText(map[string]any{"own": []Own{own}, "server": "own-abcd"})); err == nil {
		t.Error("a city that is off")
	}
}

// The networks of a file are nobody's business: neither the first server hears of them nor do they need it.
func TestOwnFileBesideTwoServers(t *testing.T) {
	place := openCluster(t, "")
	own := ownOf(t, place.file, "own-abcd")
	r := runOwn(t, map[string]any{"own": []Own{own}, "through": "auto"})
	entry := entryOf(tunnel.Proxies())
	first := &strangers{ProxyAdapter: entry.Proxy.Adapter()} // it leads nowhere
	entry.Proxy = adapter.NewProxy(first)
	for _, host := range []string{"10.66.0.5", "node1.cluster.example"} {
		if got := r.open(host); got != "inside "+host {
			t.Error(host, got)
		}
	}
	if len(first.asked) > 0 || r.others.heard("10.66.") || r.others.heard("cluster.example") {
		t.Error("strangers have heard of the cluster:", first.asked, r.others.asked)
	}
	if len(ownWays(entry.way)) > 0 {
		t.Error("a file stands first")
	}
	if got := ownHealth(tunnel.Proxies())["own-abcd"]; got != "ok" {
		t.Errorf("health: %q", got)
	}
}

func TestWhatStandsBeforeAnOwnCity(t *testing.T) {
	own := ownOf(t, strings.NewReplacer("10.66.0.0/24", "0.0.0.0/0", "127.0.0.1", "VPN.example.com").Replace(openCluster(t, "").file), "own-abcd")
	for through, want := range map[string]string{"auto": "s1 s2", "s2": "s2", "own-abcd": "s1 s2", "gone": ""} {
		cfg, err := prepare(t.TempDir(), twoServers, asText(map[string]any{"own": []Own{own}, "server": "own-abcd", "through": through}))
		if want == "" {
			if err == nil {
				t.Error("without the chosen one")
			}
			continue
		}
		if err != nil {
			t.Fatal(through, err)
		}
		if got := strings.Join(serversOf(entryOf(cfg.Proxies).way), " "); got != want || serverOf(inUse(cfg.Proxies)) != "own-abcd" {
			t.Errorf("%s: %q, then %q", through, got, inUse(cfg.Proxies))
		}
		closeProxies(cfg.Proxies)
	}
	if _, err := Build(`{"servers": []}`, asText(map[string]any{"own": []Own{own}, "server": "own-abcd", "through": "auto"})); err == nil {
		t.Error("nobody stands first")
	}

	runOwn(t, map[string]any{"own": []Own{own}, "server": "own-abcd", "through": "auto"})
	entry := entryOf(tunnel.Proxies())
	first := &strangers{ProxyAdapter: entry.Proxy.Adapter()}
	entry.Proxy = adapter.NewProxy(first)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, _ = tunnel.Proxies()["own-abcd/wireguard"].DialContext(ctx, metadata("192.0.2.1:80"))
	if !first.heard("1.1.1.1") {
		t.Error("the name of the second server is asked past the first one")
	}
}

func TestOwnCityThroughAnotherServer(t *testing.T) {
	site := abroadSite(t)
	n, cities, list := &operator{}, []*city{}, []any{}
	for i := range 3 {
		cities = append(cities, newCity(t, n, fmt.Sprint("s", i+1)))
		list = append(list, cities[i].with([]string{"xray", "awg", ""}[i]))
	}
	own := Own{ID: "own-abcd", On: true, Networks: []string{everything}, Core: cities[2].ways["awg"]}
	h := &home{person: person{choices: asText(map[string]any{"own": []Own{own}, "server": own.ID, "through": "auto"})}}
	h.start(t, list[:2], checkEvery)
	works := func(first string) {
		t.Helper()
		if n, err := h.get(site, 10*time.Second); err != nil || n != probeSize {
			t.Fatalf("%d bytes, %v\n%s", n, err, Journal())
		}
		if got := inUse(h.entry.proxies); got != first || h.uses() != "own-abcd/wireguard" {
			t.Error(got, h.uses())
		}
		if got := ownHealth(h.proxies)[own.ID]; got != "ok" {
			t.Errorf("health: %q", got)
		}
	}
	h.visits(time.Second)
	works("s1/xray")
	cities[0].lost.Store(true)
	if took := h.visits(11 * time.Second); took > 9*time.Second {
		t.Errorf("%.1f s without the internet", took.Seconds())
	}
	works("s2/awg")
	cities[1].lost.Store(true) // the server of the file is well, but nobody stands before it
	for end := time.Now().Add(9 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if n, _ := h.get(site, 3*time.Second); n == probeSize {
			t.Fatal("it goes past the first server")
		}
	}
	if _, _, health := state(h.proxies); health != "down" {
		t.Error("the health is ", health)
	}
	if got := ownHealth(h.proxies)[own.ID]; got == "down" {
		t.Error("the server of the file takes the blame")
	}
}

func asText(value any) string {
	text, _ := json.Marshal(value)
	return string(text)
}

func TestBrokenOwnFileClosesItsNetworks(t *testing.T) {
	own := ownOf(t, openCluster(t, "").file, "own-abcd")
	own.Core["private-key"] = "x"
	_, rules := built(t, asText(map[string]any{"own": []Own{own}, "lan": true}))
	if rules[0] != "IP-CIDR,10.66.0.0/24,REJECT,no-resolve" {
		t.Error(rules)
	}
	own.On = false
	if _, rules = built(t, asText(map[string]any{"own": []Own{own}, "lan": true})); strings.Contains(strings.Join(rules, " "), "10.66.") {
		t.Error("it is off:", rules)
	}
}

func TestReadOwn(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	good := "\ufeff# a comment\r\n[interface]\r\nprivatekey=" + key + "\r\nAddress = 10.8.0.2/24, fd00::2/64\r\nDNS = 10.10.0.53, 9.9.9.9, cluster.example, lan, com\r\n" +
		"MTU = 1380\r\nTable = off\r\nPostUp = rm -rf / # no\r\npostup = x\r\nColour = red\r\nListenPort = 1\r\n[Peer]\r\nPublicKey = " + key + "\r\nPresharedKey = \r\nEndpoint = [2001:db8::1]:51820\r\n" +
		"AllowedIPs = 10.10.0.7/16, 172.20.0.5\r\nAllowedIPs = fd00::/64, 203.0.113.0/24\r\n"
	own, ignored, err := ReadOwn(good)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(own.Networks, []string{"10.10.0.0/16", "172.20.0.5/32", "203.0.113.0/24"}) || own.Whole() ||
		!reflect.DeepEqual(own.DNS, []string{"10.10.0.53"}) || !reflect.DeepEqual(own.Names, []string{"cluster.example", "lan"}) {
		t.Errorf("%+v", own)
	}
	if !reflect.DeepEqual(ignored, []string{"PostUp", "Colour", "IPv6", "DNS 9.9.9.9", "DNS com"}) {
		t.Error(ignored)
	}
	if own.Core["server"] != "2001:db8::1" || own.Core["ip"] != "10.8.0.2" || own.Core["mtu"] != 1380.0 || strings.Contains(OwnFile(good), "rm -rf") {
		t.Error(own.Core)
	}
	// "the whole internet except for the network at home", as calculators on the internet write it
	holes := strings.Replace(good, "10.10.0.7/16", "0.0.0.0/5, 8.0.0.0/7, 11.0.0.0/8, 12.0.0.0/6, 16.0.0.0/4, 32.0.0.0/3, 64.0.0.0/2, 128.0.0.0/2, 192.0.0.0/9, 193.0.0.0/8, 194.0.0.0/7, 196.0.0.0/6, 200.0.0.0/5", 1)
	if own, _, err := ReadOwn(holes); err != nil || !reflect.DeepEqual(own.Networks, []string{everything, "172.20.0.5/32"}) {
		t.Error(own.Networks, err)
	}
	for what, change := range map[string][2]string{
		"[Peer]":       {"[Peer]", "[Peer]\nPublicKey = x\n[Peer]"},
		"PrivateKey":   {"privatekey=" + key, "privatekey=short"},
		"PublicKey":    {"PublicKey = " + key, ""},
		"PresharedKey": {"PresharedKey = ", "PresharedKey = x"},
		"Endpoint":     {"[2001:db8::1]:51820", "vpn.example.com"},
		"Address":      {"10.8.0.2/24, ", ""},
		"AllowedIPs":   {"10.10.0.7/16", "10.10.0/16"},
		"MTU":          {"MTU = 1380", "MTU = 100"},
	} {
		_, _, err := ReadOwn(strings.Replace(good, change[0], change[1], 1))
		var texts wrongFile
		if !errors.As(err, &texts) || !strings.Contains(texts[0], what) || !strings.Contains(texts[1], what) {
			t.Error(what, err)
		}
	}
	for _, text := range []string{"", "hello", "vpn://abc", "{}", "[Interface]\nPrivateKey = " + key} {
		if got := OwnFile(text); !strings.Contains(got, `"error":{"en":`) || strings.Contains(got, key) {
			t.Error(text, got)
		}
	}
}

func TestKeyOfAmneziaVPN(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	file := "[Interface]\nAddress = 10.8.1.2/32\nDNS = $PRIMARY_DNS, $SECONDARY_DNS\nPrivateKey = " + key + "\nJc = 4\nS1 = 30\nH1 = 5\n\n[Peer]\nPublicKey = " + key +
		"\nAllowedIPs = 0.0.0.0/0, ::/0\nEndpoint = 203.0.113.7:4500\nPersistentKeepalive = 25\n"
	settings := func(last map[string]any) map[string]any {
		text, _ := json.Marshal(last)
		return map[string]any{"port": "4500", "last_config": string(text)}
	}
	awg := map[string]any{"container": "amnezia-awg2", "awg": settings(map[string]any{"config": file})}
	plain := map[string]any{"container": "amnezia-wireguard", "wireguard": settings(map[string]any{"config": strings.Replace(file, "4500", "51820", 1)})}
	xray := map[string]any{"container": "amnezia-xray", "xray": settings(map[string]any{"outbounds": []any{}})}
	reality := map[string]any{"container": "amnezia-xray", "xray": settings(map[string]any{"outbounds": []any{map[string]any{
		"protocol": "vless",
		"settings": map[string]any{"vnext": []any{map[string]any{"address": "203.0.113.7", "port": 443, "users": []any{map[string]any{"id": someone, "flow": vision, "encryption": "none"}}}}},
		"streamSettings": map[string]any{"network": "tcp", "security": "reality", "realitySettings": map[string]any{
			"publicKey": realityKey, "shortId": "10f8", "serverName": "www.example.com", "fingerprint": "chrome", "spiderX": "",
		}},
	}}})}
	about := func(more map[string]any) map[string]any {
		all := map[string]any{"description": "Дом", "hostName": "203.0.113.7", "dns1": "1.1.1.1", "dns2": "1.0.0.1"}
		maps.Copy(all, more)
		return all
	}
	pack := func(value any) string {
		text, _ := json.Marshal(value)
		out := bytes.NewBuffer(binary.BigEndian.AppendUint32(nil, uint32(len(text))))
		writer := zlib.NewWriter(out)
		_, _ = writer.Write(text)
		_ = writer.Close()
		return "vpn://" + base64.RawURLEncoding.EncodeToString(out.Bytes())
	}
	for _, one := range []struct {
		main string
		port float64
	}{{"amnezia-awg2", 4500}, {"amnezia-wireguard", 51820}, {"amnezia-xray", 51820}} {
		text := pack(about(map[string]any{"containers": []any{xray, plain, awg}, "defaultContainer": one.main, "password": "the password"}))
		own, ignored, err := ReadOwn("\n" + text[:40] + "\n" + text[40:] + " ")
		if err != nil {
			t.Fatal(one.main, err)
		}
		if own.Name != "Дом" || !own.Whole() || own.Core["server"] != "203.0.113.7" || own.Core["port"] != one.port ||
			!reflect.DeepEqual(own.DNS, []string{"1.1.1.1", "1.0.0.1"}) || !reflect.DeepEqual(ignored, []string{"IPv6"}) {
			t.Errorf("%s: %+v, ignored %v", one.main, own, ignored)
		}
		if _, ok := own.connection(); !ok {
			t.Error("this connection cannot be used:", own.Core)
		}
		if strings.Contains(OwnFile(text), "the password") {
			t.Error("the password of the server is kept")
		}
	}
	if own, _, err := ReadOwn("vpn://" + base64.URLEncoding.EncodeToString([]byte(`{"containers":[{"awg":{"last_config":"{\"config\":\"[Interface]\"}"}}]}`))); err == nil || own.Core != nil {
		t.Error("a key without packing was not read as a file:", err)
	}
	for word, text := range map[string]string{
		"протоколы":       pack(about(map[string]any{"containers": []any{xray}})),
		"доступом":        pack(about(map[string]any{"containers": []any{map[string]any{"container": "amnezia-awg2", "awg": map[string]any{"port": "1"}}}, "userName": "root", "password": "x"})),
		"подписки":        pack(map[string]any{"api_config": map[string]any{"user_country_code": "nl"}, "auth_data": map[string]any{}}),
		"нет подключения": pack(about(nil)),
		"испорчен":        pack(about(nil))[:60],
	} {
		_, _, err := ReadOwn(text)
		var texts wrongFile
		if !errors.As(err, &texts) || !strings.Contains(texts[0], word) {
			t.Error(word, err)
		}
	}
	own, _, err := ReadOwn(pack(about(map[string]any{"containers": []any{awg, reality}, "defaultContainer": "amnezia-xray"})))
	if err != nil || own.Name != "Дом" || own.Core["type"] != "vless" || own.Core["servername"] != "www.example.com" || own.Core["flow"] != vision {
		t.Error("Xray in a key of AmneziaVPN:", own, err)
	}
	if _, _, err := ReadOwn(pack(strings.Repeat("a", longestKey))); err == nil {
		t.Error("a key that unpacks into too much was taken")
	}
}

func TestOwnNames(t *testing.T) {
	for text, want := range map[string]string{
		"*.Cluster.Local": "cluster.local", "~lan": "lan", "https://git.study.example/x": "git.study.example", "кластер.рф": "xn--80akne1aeh.xn--p1ai",
		"com": "", "co.uk": "", "ru": "", "10.0.0.1": "", "10.0.0.0/8": "", "": "", "a b": "",
	} {
		if got, err := NormalizeOwnName(text); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q %v", text, got, err)
		}
	}
}

func TestClashOfOwnFiles(t *testing.T) {
	a := Own{Networks: []string{"10.10.0.0/16", "10.20.0.0/24"}, Names: []string{"cluster.example"}}
	for _, one := range []struct {
		other Own
		want  []string
	}{
		{Own{Networks: []string{"10.30.0.0/16"}, Names: []string{"other.example"}}, nil},
		{Own{Networks: []string{"10.10.5.0/24"}}, []string{"10.10.5.0/24"}},
		{Own{Networks: []string{"10.0.0.0/8"}, Names: []string{"a.cluster.example"}}, []string{"10.10.0.0/16", "10.20.0.0/24", "a.cluster.example"}},
		{Own{Networks: []string{everything}}, nil},
	} {
		if got := a.Clash(one.other); !slices.Equal(got, one.want) {
			t.Error(one.other, got)
		}
	}
}

func TestWhatIsInTheWayOfAnOwnFile(t *testing.T) {
	file := func(id, network string, on bool) Own { return Own{ID: id, On: on, Networks: []string{network}} }
	got := LookOwn(asText(map[string]any{"id": "a", "home": []string{"192.168.1.5/24"}, "own": []Own{
		file("a", "192.168.0.0/16", false), file("b", "192.168.7.0/24", true), file("c", "192.168.8.0/24", false), file("d", "10.0.0.0/8", true),
	}}))
	if got != `{"clash":[{"id":"b","what":["192.168.7.0/24"]}],"home":["192.168.1.0/24"]}` {
		t.Error(got)
	}
	if got := LookOwn("{}"); got != `{"clash":[],"home":[]}` {
		t.Error(got)
	}
}
