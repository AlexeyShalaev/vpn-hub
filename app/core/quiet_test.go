package core

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
)

// The bench looks at the app the way a filter of a network does: how many TLS connections it starts and how many of
// them at once. The servers are the ones of the core, or a real Xray when XRAY names its program.

const (
	burst     = 400 * time.Millisecond // more than three greetings within it and the filter stops the server
	burstSize = 3
	frozenFor = 2 * time.Minute
)

// operator carries everything between the device and the servers and counts the greetings (ClientHello) of TLS.
type operator struct {
	delay   time.Duration // one way
	rate    float64       // bytes in a second, for each server
	filters bool
	loses   float64       // this share of the packets of UDP
	unseen  string        // the servers that are asked by another server only
	holds   time.Duration // how long a frozen server stays so, frozenFor when zero
	// other filters: a TLS connection whose greeting looks like that gets no answer, or stops after 16 KB, and so does
	// everything of a flow of UDP that begins with such a packet
	drops, stops func(look string) bool
	dropsFlow    func(first []byte) bool
	network      atomic.Int32 // what was opened in the one before is dead
	bytes        atomic.Int64 // over TCP

	mu     sync.Mutex
	hellos []hello
	frozen map[string]time.Time // servers, until when
}

type hello struct {
	server string
	at     time.Time
	done   time.Time // the server has answered and the device goes on
	size   int
	mlkem  bool
	look   string
}

// lookOf knows the three browsers by what only one of them has in its greeting.
func lookOf(greeting []byte) string {
	switch {
	case bytes.Contains(greeting, []byte{0x00, 0x1c, 0x00, 0x02}): // the limit of a record
		return "firefox"
	case bytes.Contains(greeting, []byte{0x44, 0xcd, 0x00, 0x05}): // the settings of the application
		return "chrome"
	}
	return "safari"
}

// greeted writes one greeting down and tells whether the filter stops it.
func (n *operator) greeted(server string, data []byte) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	if strings.Contains(n.unseen, server) {
		return -1
	}
	now, near := time.Now(), 1
	for _, h := range n.hellos {
		if h.server == server && now.Sub(h.at) < burst {
			near++
		}
	}
	n.hellos = append(n.hellos, hello{server: server, at: now, size: len(data), mlkem: bytes.Contains(data, []byte{0x11, 0xec, 0x04, 0xc0}), look: lookOf(data)})
	if n.filters && near > burstSize && now.After(n.frozen[server]) {
		n.frozen[server] = now.Add(cmp.Or(n.holds, frozenFor))
	}
	return len(n.hellos) - 1
}

// opened adds to the reasons to be silent that the device has left the network.
func (n *operator) opened(cut func() bool) func() bool {
	here := n.network.Load()
	return func() bool { return cut() || n.network.Load() != here }
}

func (n *operator) stopped(server string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return time.Now().Before(n.frozen[server])
}

type count struct{ all, atOnce, inBurst, frozen int }

func (c count) String() string {
	return fmt.Sprintf("%d handshakes, %d at once, %d within 0.4 s, %d servers frozen", c.all, c.atOnce, c.inBurst, c.frozen)
}

// since counts what was greeted after a moment. The burst is the largest one of a single server.
func (n *operator) since(from time.Time) (c count) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for i, h := range n.hellos {
		if h.at.Before(from) {
			continue
		}
		c.all++
		together, near := 0, 0
		for _, other := range n.hellos[:i+1] {
			if other.done.IsZero() || other.done.After(h.at) {
				together++
			}
			if other.server == h.server && h.at.Sub(other.at) < burst {
				near++
			}
		}
		c.atOnce, c.inBurst = max(c.atOnce, together), max(c.inBurst, near)
	}
	for _, until := range n.frozen {
		if until.After(from) {
			c.frozen++
		}
	}
	return c
}

type parcel struct {
	data []byte
	at   time.Time
}

// line is one direction of all connections of a server.
type line struct {
	packets atomic.Int32 // over UDP
	mu      sync.Mutex
	free    time.Time
}

func (l *line) arrives(size int, rate float64, delay time.Duration) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); l.free.Before(now) {
		l.free = now
	}
	if rate > 0 {
		l.free = l.free.Add(time.Duration(float64(size) / rate * float64(time.Second)))
	}
	return l.free.Add(delay)
}

// lead opens a way to one port of a server and gives the port on this side. Cut stops everything on it.
func (n *operator) lead(t *testing.T, server string, port int, cut func() bool, up, down *line) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	carry := func(to, from net.Conn, way *line, first time.Duration, look func([]byte), left *atomic.Int64) {
		cut := n.opened(cut)
		parcels := make(chan parcel, 4096)
		go func() {
			defer close(parcels)
			for {
				data := make([]byte, 16<<10)
				size, err := from.Read(data)
				if size > 0 {
					n.bytes.Add(int64(size))
					if look != nil {
						look(data[:size])
					}
					parcels <- parcel{data[:size], way.arrives(size, n.rate, n.delay+first)}
					first = 0
				}
				if err != nil {
					return
				}
			}
		}()
		for p := range parcels {
			time.Sleep(time.Until(p.at))
			for cut() || n.stopped(server) {
				time.Sleep(50 * time.Millisecond)
			}
			if over := -left.Add(-int64(len(p.data))); over > 0 { // the filter does not say so
				p.data = p.data[:max(0, int64(len(p.data))-over)]
			}
			if _, err := to.Write(p.data); err != nil {
				break
			}
		}
		for left.Load() <= 0 && !cut() && t.Context().Err() == nil { // and the end does not come through either
			time.Sleep(50 * time.Millisecond)
		}
		to.Close()
		from.Close()
		for range parcels {
		}
	}
	go func() {
		for {
			near, err := listener.Accept()
			if err != nil {
				return
			}
			far, err := net.Dial("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				near.Close()
				continue
			}
			number, answered := -1, make(chan struct{})
			var there, back atomic.Int64
			there.Store(1 << 60)
			back.Store(1 << 60)
			var once sync.Once
			go carry(far, near, up, 2*n.delay, func(data []byte) { // the first word also waits for the greeting of TCP
				if number < 0 && len(data) > 5 && data[0] == 22 && data[5] == 1 {
					n.mu.Lock()
					if n.drops != nil && n.drops(lookOf(data)) {
						there.Store(0)
					} else if n.stops != nil && n.stops(lookOf(data)) {
						back.Store(16 << 10)
					}
					n.mu.Unlock()
					number = n.greeted(server, data)
					return
				}
				select {
				case <-answered:
					n.mu.Lock()
					if number >= 0 && n.hellos[number].done.IsZero() {
						n.hellos[number].done = time.Now()
					}
					n.mu.Unlock()
				default:
				}
			}, &there)
			go carry(near, far, down, 0, func([]byte) { once.Do(func() { close(answered) }) }, &back)
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port
}

const benchUUID, benchCover, benchShortID = "6a2f4d0e-6d3b-4f0e-9c51-0d3f3a1f6c11", "www.python.org", "10f897e26c4b9478"

// vlessServer opens Vision and XHTTP behind Reality like the hub does, and gives both connections with the real ports.
func vlessServer(t *testing.T, seen *strangers) map[string]map[string]any {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	text := base64.RawURLEncoding.EncodeToString
	site := httptest.NewUnstartedServer(http.NotFoundHandler())
	site.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	site.EnableHTTP2 = true
	site.Config.ErrorLog = log.New(io.Discard, "", 0) // the servers hang up on it
	site.StartTLS()
	t.Cleanup(site.Close)
	cover := site.Listener.Addr().String()

	out := map[string]map[string]any{}
	for proto, network := range map[string]string{"xray": "tcp", "xray_xhttp": "xhttp"} {
		out[proto] = map[string]any{
			"type": "vless", "server": "127.0.0.1", "uuid": benchUUID, "udp": true, "tls": true, "servername": benchCover,
			"client-fingerprint": "firefox", "network": network,
			"reality-opts": map[string]any{
				"public-key": text(key.PublicKey().Bytes()), "short-id": benchShortID, "support-x25519mlkem768": true,
			},
		}
	}
	out["xray"]["flow"] = "xtls-rprx-vision"
	out["xray_xhttp"]["xhttp-opts"] = map[string]any{"path": "/files", "mode": "auto"}

	if program := os.Getenv("XRAY"); program != "" {
		inbounds := []any{}
		for proto, connection := range out {
			free, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			port := free.Addr().(*net.TCPAddr).Port
			free.Close()
			connection["port"] = port
			client := map[string]any{"id": benchUUID}
			stream := map[string]any{"network": connection["network"], "security": "reality", "realitySettings": map[string]any{
				"dest": cover, "serverNames": []string{benchCover}, "privateKey": text(key.Bytes()), "shortIds": []string{benchShortID},
			}}
			if proto == "xray" {
				client["flow"] = "xtls-rprx-vision"
			} else {
				stream["xhttpSettings"] = map[string]any{"path": "/files", "mode": "auto"}
			}
			inbounds = append(inbounds, map[string]any{
				"listen": "127.0.0.1", "port": port, "protocol": "vless", "streamSettings": stream,
				"settings": map[string]any{"clients": []any{client}, "decryption": "none"},
			})
		}
		config, _ := json.Marshal(map[string]any{
			"log": map[string]any{"loglevel": "warning"}, "inbounds": inbounds,
			"outbounds": []any{map[string]any{"protocol": "freedom", "settings": map[string]any{ // newer ones keep out of the network at home
				"finalRules": []any{map[string]any{"action": "allow"}},
			}}},
		})
		file := filepath.Join(t.TempDir(), "server.json")
		if err := os.WriteFile(file, config, 0o600); err != nil {
			t.Fatal(err)
		}
		var said bytes.Buffer
		run := exec.Command(program, "run", "-config", file)
		run.Stdout, run.Stderr = &said, &said
		if err := run.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = run.Process.Kill()
			_ = run.Wait()
			if t.Failed() || os.Getenv("LOUD") != "" {
				t.Log(said.String()[:min(said.Len(), 3000)])
			}
		})
		for _, connection := range out {
			for try := 0; ; try++ {
				if conn, err := net.Dial("tcp4", fmt.Sprint("127.0.0.1:", connection["port"])); err == nil {
					conn.Close()
					break
				} else if try == 100 {
					t.Fatal("Xray does not start")
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
		return out
	}

	reality := inbound.RealityConfig{Dest: cover, PrivateKey: text(key.Bytes()), ShortID: []string{benchShortID}, ServerNames: []string{benchCover}}
	for proto, connection := range out {
		option := &inbound.VlessOption{
			BaseOption: inbound.BaseOption{NameStr: proto, Listen: "127.0.0.1", Port: "0"}, RealityConfig: reality,
			Users: []inbound.VlessUser{{UUID: benchUUID}},
		}
		if proto == "xray" {
			option.Users[0].Flow = "xtls-rprx-vision"
		} else {
			option.XHTTPConfig = inbound.XHTTPConfig{Path: "/files", Mode: "auto"}
		}
		made, err := inbound.NewVless(option)
		if err == nil {
			err = made.Listen(exit{seen})
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { made.Close() })
		_, port, _ := net.SplitHostPort(made.Address())
		connection["port"], _ = net.LookupPort("tcp", port)
	}
	return out
}

// home is a device with several servers in one network.
type home struct {
	person
	op   *operator
	cut  []*sync.Map // by protocol
	list []any
}

func newHome(t *testing.T, n *operator, servers int, protos ...string) *home {
	t.Helper()
	n.frozen = map[string]time.Time{}
	h := &home{op: n}
	for i := range servers {
		connections, cut, up, down := vlessServer(t, nil), &sync.Map{}, &line{}, &line{}
		ways := []any{}
		for _, proto := range protos {
			c := connections[proto]
			c["port"] = n.lead(t, fmt.Sprint("s", i+1), c["port"].(int), func() bool { _, lost := cut.Load("all"); return lost }, up, down)
			ways = append(ways, map[string]any{"proto": proto, "state": "ready", "core": c})
		}
		h.cut = append(h.cut, cut)
		h.list = append(h.list, map[string]any{"id": fmt.Sprint("s", i+1), "connections": ways})
	}
	return h
}

func (h *home) connection(server int, proto string) map[string]any {
	for _, way := range h.list[server].(map[string]any)["connections"].([]any) {
		if way := way.(map[string]any); way["proto"] == proto {
			return way["core"].(map[string]any)
		}
	}
	return nil
}

// get loads a file like a program does.
func (h *home) get(url string, limit time.Duration) (int64, error) {
	client := through(func(ctx context.Context, target *C.Metadata) (C.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, C.DefaultTCPTimeout)
		defer cancel()
		return h.proxies[groupTop].DialContext(ctx, target)
	})
	client.Timeout = limit
	answer, err := client.Get(url)
	if err != nil {
		return 0, err
	}
	defer answer.Body.Close()
	return io.Copy(io.Discard, answer.Body)
}

// page loads many files at once and tells how long it took and how many have failed.
func (h *home) page(files int, url string) (time.Duration, int) {
	started, lost := time.Now(), make(chan bool, files)
	for range files {
		go func() { _, err := h.get(url, 15*time.Second); lost <- err != nil }()
	}
	failed := 0
	for range files {
		if <-lost {
			failed++
		}
	}
	return time.Since(started), failed
}

func benchSite(t *testing.T) string {
	page := make([]byte, probeSize)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/204":
			w.WriteHeader(http.StatusNoContent)
		case "/some", "/big":
			for range map[string]int{"/some": 100, "/big": 480}[r.URL.Path] {
				_, _ = w.Write(page)
			}
		case "/long": // stays open like the messages of a messenger
			_, _ = w.Write(page[:100])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			_, _ = w.Write(page)
		}
	}))
	oldURL, oldURLs := checkURL, probeURLs
	checkURL, probeURLs = site.URL+"/204", []string{site.URL}
	t.Cleanup(func() { site.CloseClientConnections(); site.Close(); checkURL, probeURLs = oldURL, oldURLs })
	return site.URL
}

func median(all []time.Duration) time.Duration {
	slices.Sort(all)
	return all[len(all)/2]
}

// quietly fails when more greetings than the filter allows were sent to one server.
func (h *home) quietly(t *testing.T, from time.Time, all int) {
	t.Helper()
	c := h.op.since(from)
	if t.Log(c); c.inBurst > burstSize || c.all > all {
		t.Errorf("too loud, at most %d are fine", all)
	}
}

func TestXHTTPIsQuiet(t *testing.T) {
	site := benchSite(t)
	h := newHome(t, &operator{delay: 10 * time.Millisecond}, 1, "xray_xhttp")
	started := time.Now()
	h.start(t, h.list, checkEvery)
	for range 2 {
		if _, failed := h.page(40, site); failed > 0 {
			t.Error("files are missing: ", failed)
		}
	}
	h.quietly(t, started, 1)

	// the old connection is dead in a new network, also when nobody has said so
	h.cut[0].Store("all", true)
	started = time.Now()
	for _, proxy := range h.proxies {
		renew(proxy)
	}
	h.cut[0].Delete("all")
	if _, failed := h.page(40, site); failed > 0 {
		t.Error("files are missing: ", failed)
	}
	h.quietly(t, started, 1)
}

func TestProgramsShareAFailure(t *testing.T) {
	closed, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h := newHome(t, &operator{}, 1, "xray_xhttp")
	h.connection(0, "xray_xhttp")["port"] = closed.Addr().(*net.TCPAddr).Port
	profile, _ := json.Marshal(map[string]any{"servers": h.list})
	proxy, done, err := probed(t.TempDir(), string(profile), "{}", "s1/xray_xhttp")
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	var tries atomic.Int32
	go func() {
		for { // takes a moment and hangs up
			conn, err := closed.Accept()
			if err != nil {
				return
			}
			tries.Add(1)
			time.Sleep(200 * time.Millisecond)
			conn.Close()
		}
	}()
	defer closed.Close()
	target := &C.Metadata{NetWork: C.TCP, Host: "example.com", DstPort: 443}
	errs := make(chan error, 10)
	started := time.Now()
	for range 10 {
		go func() { _, err := proxy.DialContext(t.Context(), target); errs <- err }()
	}
	for range 10 {
		if <-errs == nil {
			t.Error("connected to nobody")
		}
	}
	if took := time.Since(started); took > time.Second || tries.Load() > 2 {
		t.Errorf("every program has tried for itself: %v, %d tries", took, tries.Load())
	}
}

func TestTheVPNStopsWhileTheSharedConnectionOpens(t *testing.T) {
	silent, err := net.Listen("tcp4", "127.0.0.1:0") // takes connections and says nothing
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	h := newHome(t, &operator{}, 1, "xray_xhttp")
	h.connection(0, "xray_xhttp")["port"] = silent.Addr().(*net.TCPAddr).Port
	profile, _ := json.Marshal(map[string]any{"servers": h.list})
	proxy, done, err := probed(t.TempDir(), string(profile), "{}", "s1/xray_xhttp")
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	program := func(errs chan<- error) {
		_, err := proxy.DialContext(t.Context(), &C.Metadata{NetWork: C.TCP, Host: "example.com", DstPort: 443})
		errs <- err
	}
	errs := make(chan error, 6)
	for range 5 {
		go program(errs)
	}
	if _, err := silent.Accept(); err != nil {
		t.Fatal(err)
	}
	closeProxies(map[string]C.Proxy{"s1/xray_xhttp": proxy})
	renew(proxy) // a check that was on its way
	go program(errs)
	late := time.After(3 * time.Second)
	for range 6 {
		select {
		case err := <-errs:
			if err == nil {
				t.Error("connected after the end")
			}
		case <-late:
			t.Fatal("programs still wait")
		}
	}
}

func TestMovingIsQuiet(t *testing.T) {
	site := benchSite(t)
	h := newHome(t, &operator{delay: 10 * time.Millisecond, filters: true}, 4, "xray")
	h.start(t, h.list, checkEvery)
	time.Sleep(5 * time.Second) // the checks at the start
	for range 8 {
		go func() {
			for t.Context().Err() == nil {
				_, _ = h.get(site+"/long", time.Minute)
				time.Sleep(10 * time.Millisecond)
			}
		}()
		time.Sleep(200 * time.Millisecond)
	}
	h.cut[0].Store("all", true)
	started := time.Now()
	if _, err := h.get(site, 20*time.Second); err != nil {
		t.Error(err)
	}
	if took := time.Since(started); took > 9*time.Second || h.uses() != "s2/xray" {
		t.Errorf("%v, uses %s\n%s", took, h.uses(), Journal())
	}
	time.Sleep(3 * time.Second)
	if c := h.op.since(started); c.frozen > 0 {
		t.Error("the filter has noticed: ", c)
	}
}

func TestMobileInternetPrefersTheQuietWay(t *testing.T) {
	benchSite(t)
	h := newHome(t, &operator{}, 2, "xray", "xray_xhttp")
	defer OnMobile(false)
	for mobile, want := range map[bool][]string{
		false: {"s1/xray", "s1/xray_xhttp", "s2/xray", "s2/xray_xhttp"},
		true:  {"s1/xray_xhttp", "s1/xray", "s2/xray_xhttp", "s2/xray"},
	} {
		OnMobile(mobile)
		one := &person{}
		one.start(t, h.list, checkEvery)
		time.Sleep(300 * time.Millisecond)
		if got := ranking(one.proxies, one.uses()); !slices.Equal(got, want) || one.uses() != want[0] {
			t.Errorf("mobile %v: %v, uses %s", mobile, got, one.uses())
		}
	}
}

func TestAFailedConnectionRestsLonger(t *testing.T) {
	p := newPerson(t, 2, checkEvery)
	for _, minutes := range []time.Duration{2, 10, 30, 60, 60} {
		p.leaveAlone("s2/p")
		if left := time.Until(p.resting["s2/p"].until); left > minutes*time.Minute || left < minutes*time.Minute-time.Second {
			t.Errorf("rests for %v, want %d minutes", left, minutes)
		}
	}
	if names := p.next("s1/p", true); len(names) > 0 {
		t.Error("asked while it rests: ", names)
	}
	if names := p.candidates("s1/p"); !slices.Equal(names, []string{"s2/p"}) {
		t.Error("the last hope is not asked: ", names)
	}
}

// TestBench prints the numbers. It takes minutes, so it runs only when it is asked: BENCH=page,on,failover,idle,pick,speed
func TestBench(t *testing.T) {
	asked := os.Getenv("BENCH")
	if asked == "" {
		t.Skip("BENCH is not set")
	}
	site := benchSite(t)
	part := func(name string, run func(t *testing.T)) {
		if strings.Contains(asked, strings.Split(name, " ")[0]) {
			t.Run(name, run)
		}
	}
	const delay, rate = 30 * time.Millisecond, 100e6 / 8
	for _, proto := range []string{"xray", "xray_xhttp"} {
		part("page "+proto, func(t *testing.T) {
			h := newHome(t, &operator{delay: delay, rate: rate}, 1, proto)
			h.start(t, h.list, checkEvery)
			time.Sleep(3 * time.Second) // the checks at the start
			started := time.Now()
			took, failed := h.page(40, site)
			t.Logf("first page: %v, %d failed, %v", took.Round(time.Millisecond), failed, h.op.since(started))
			times := []time.Duration{}
			for range 20 {
				started = time.Now()
				took, failed := h.page(40, site)
				times = append(times, took)
				if failed > 0 {
					t.Log("failed: ", failed)
				}
			}
			t.Logf("next pages: %v, the last one: %v", median(times).Round(time.Millisecond), h.op.since(started))
		})
		part("filter "+proto, func(t *testing.T) {
			h := newHome(t, &operator{delay: delay, rate: rate, filters: true}, 1, proto)
			h.start(t, h.list, checkEvery)
			time.Sleep(3 * time.Second)
			started := time.Now()
			took, failed := h.page(40, site)
			t.Logf("a page: %v, %d of 40 failed, %v", took.Round(time.Millisecond), failed, h.op.since(started))
		})
	}
	part("browser", func(t *testing.T) { // which programs the connections can look like, and what the server says to it
		for _, name := range strings.Fields("chrome firefox safari ios edge 360 qq android chrome120 firefox120 safari16 random") {
			for _, whole := range []bool{false, true} {
				h := newHome(t, &operator{}, 1, "xray", "xray_xhttp")
				line := ""
				for _, proto := range []string{"xray", "xray_xhttp"} {
					core := h.connection(0, proto)
					core["client-fingerprint"] = name
					core["reality-opts"].(map[string]any)["support-x25519mlkem768"] = whole
					profile, _ := json.Marshal(map[string]any{"servers": h.list})
					proxy, done, err := probed(t.TempDir(), string(profile), "{}", "s1/"+proto)
					if err != nil {
						t.Fatal(err)
					}
					worked := 0
					for range 20 {
						ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
						if _, err = loadFrom(ctx, proxy.DialContext, site); err == nil {
							worked++
						}
						cancel()
						if worked == 0 {
							line += " (" + err.Error() + ")"
							break
						}
					}
					done()
					line += fmt.Sprintf(" %s %d of 20", proto, worked)
				}
				h.op.mu.Lock()
				first := hello{}
				if len(h.op.hellos) > 0 {
					first = h.op.hellos[0]
				}
				h.op.mu.Unlock()
				t.Logf("%-10s ML-KEM %-5v greeting %4d bytes, has it %-5v:%s", name, whole, first.size, first.mlkem, line)
			}
		}
	})
	for name, one := range map[string]struct {
		drops, stops string
		protos       []string
	}{
		"one look":     {"firefox safari", "", []string{"xray", "xray_xhttp"}},
		"all of it":    {"firefox", "", []string{"xray", "xray_xhttp", "hysteria2", "awg", "outline"}},
		"two servers":  {"firefox safari", "", []string{"xray", "xray_xhttp"}},
		"16 KB":        {"", "firefox", []string{"xray", "xray_xhttp"}},
		"nothing":      {"firefox safari chrome", "", []string{"xray", "xray_xhttp"}},
		"nothing at 5": {"firefox safari chrome", "", []string{"xray", "xray_xhttp", "hysteria2", "awg", "outline"}},
	} {
		part("pick "+name, func(t *testing.T) { // the search with its real pauses
			site := abroadSite(t)
			n := &operator{delay: delay, rate: rate, filters: true, drops: anyOf(one.drops), stops: anyOf(one.stops), dropsFlow: func([]byte) bool { return true }}
			h := &home{op: n}
			h.person.home = []*country{openCountry(t)}
			forgetPicks()
			NetworkIs(t.Name())
			c := newCity(t, n, "s1")
			c.ways["outline"]["port"] = 9 // nobody is there
			list := []any{c.with(one.protos...)}
			if name == "two servers" {
				other := newCity(t, n, "s2")
				for _, way := range other.ways {
					way["server"] = "localhost" // another address
				}
				list = append(list, other.with(one.protos...))
			}
			h.start(t, list, checkEvery)
			h.programs(t, site+map[bool]string{true: "/204"}[one.stops != ""], 1)
			begins := eventually(t, "the search does not begin", 10*time.Minute, Picking)
			before, bytes := time.Now(), n.bytes.Load()
			took := eventually(t, "the search does not end", 30*time.Minute, func() bool { return !Picking() })
			t.Logf("begins after %.0f s, ends after %.0f s more with %q, %v, %d KB", begins.Seconds(), took.Seconds(), h.wears(), n.since(before), (n.bytes.Load()-bytes)>>10)
			from := time.Now()
			time.Sleep(3 * time.Minute)
			t.Logf("and in the next three minutes: %v\n%s", n.since(from), Journal())
		})
	}
	part("speed", func(t *testing.T) { // whether a speed of its own helps Hysteria2 where packets get lost
		abroadSite(t)
		for _, loses := range []float64{0, 0.1, 0.3, 0.5} {
			for _, speed := range []int{0, 5, 20, 100} {
				n := &operator{delay: delay, rate: 20e6 / 8, loses: loses}
				c := newCity(t, n, "s1")
				profile, _ := json.Marshal(map[string]any{"servers": []any{c.with("hysteria2")}})
				proxy, done, err := probed(t.TempDir(), string(profile), fmt.Sprintf(`{"up": %d, "down": %d}`, speed, speed), "s1/hysteria2")
				if err != nil {
					t.Fatal(err)
				}
				worked, times := 0, []time.Duration{}
				for range 10 {
					started := time.Now()
					if _, err := load(t.Context(), proxy.DialContext); err == nil {
						worked++
						times = append(times, time.Since(started))
					}
					_ = proxy.Close() // everyone begins anew
				}
				done()
				if len(times) == 0 {
					times = append(times, 0)
				}
				t.Logf("%2.0f%% lost, speed %3d Mbit/s: %2d of 10 loads, %v", loses*100, speed, worked, median(times).Round(time.Millisecond))
			}
		}
	})
	part("on", func(t *testing.T) {
		h := newHome(t, &operator{delay: delay, rate: rate}, 4, "xray", "xray_xhttp")
		started := time.Now()
		h.start(t, h.list, checkEvery)
		_, err := h.get(site, 15*time.Second)
		t.Logf("the first file: %v, %v, in 15 s: ", time.Since(started).Round(time.Millisecond), err)
		time.Sleep(15 * time.Second)
		t.Log(h.op.since(started))
	})
	for _, way := range []struct {
		name, choices, unseen string
		dies                  int
	}{{"alone", "", "", 0}, {"entry", `{"server": "s4", "through": "auto"}`, "s4", 0}, {"exit", `{"through": "s1"}`, "s2 s3 s4", 1}} {
		for _, protos := range [][]string{{"xray"}, {"xray_xhttp"}, {"xray", "xray_xhttp"}} {
			for _, filters := range []bool{false, true} {
				part(fmt.Sprint("failover ", way.name, " ", protos, " with a filter: ", filters), func(t *testing.T) {
					h := newHome(t, &operator{delay: delay, rate: rate, unseen: way.unseen}, 4, protos...)
					h.choices = way.choices
					h.start(t, h.list, checkEvery)
					time.Sleep(3 * time.Second)
					for range 25 { // programs that keep something open, and come again when it is broken
						go func() {
							for t.Context().Err() == nil {
								_, _ = h.get(site+"/long", time.Minute)
								time.Sleep(10 * time.Millisecond)
							}
						}()
						time.Sleep(200 * time.Millisecond)
					}
					time.Sleep(time.Second)
					h.op.mu.Lock()
					h.op.filters = filters
					h.op.mu.Unlock()
					h.cut[way.dies].Store("all", true)
					started := time.Now()
					back := make(chan time.Duration, 15)
					for range 15 { // and those that want something now
						go func() {
							for {
								if _, err := h.get(site, 20*time.Second); err == nil {
									back <- time.Since(started)
									return
								} else if time.Since(started) > time.Minute {
									back <- time.Hour
									return
								}
							}
						}()
					}
					times := []time.Duration{}
					for range 15 {
						times = append(times, <-back)
					}
					slices.Sort(times)
					if os.Getenv("LINES") != "" {
						h.op.mu.Lock()
						line := ""
						for _, g := range h.op.hellos {
							if g.at.After(started) && g.at.Sub(started) < 15*time.Second {
								line += fmt.Sprintf(" %s@%.2f", g.server, g.at.Sub(started).Seconds())
							}
						}
						h.op.mu.Unlock()
						t.Log(line, "\n", Journal())
					}
					t.Logf("the first file after %.1f s, all 15 after %.1f s, %v, uses %s", times[0].Seconds(), times[14].Seconds(), h.op.since(started), h.uses())
				})
			}
		}
	}
	loses, _ := strconv.ParseFloat(os.Getenv("LOSES"), 64)
	for _, exit := range allWays { // as far with the entry as without it
		for _, entry := range append([]string{""}, allWays...) {
			part("pair "+entry+" "+exit, func(t *testing.T) {
				far := abroadSite(t)
				near, further := &operator{delay: 10 * time.Millisecond, rate: rate, loses: loses}, &operator{delay: 20 * time.Millisecond, rate: rate, loses: loses}
				h, first := &home{}, newCity(t, near, "s1")
				list := []any{first.with(allWays...)}
				if entry == "" {
					further.delay = delay
				} else {
					h.choices, list = `{"server": "s2", "through": "s1"}`, []any{first.with(entry)}
				}
				h.start(t, append(list, newCity(t, further, "s2").with(exit)), checkEvery)
				if entry == "" {
					use(h.proxies, "s2/"+exit)
				}
				time.Sleep(5 * time.Second)
				started, files := time.Now(), []time.Duration{}
				_, _ = h.get(far, 15*time.Second)
				begin := time.Since(started)
				for range 10 {
					started = time.Now()
					_, _ = h.get(far+"/204", 15*time.Second)
					files = append(files, time.Since(started))
				}
				pages, failed := []time.Duration{}, 0
				for range 5 {
					started = time.Now()
					took, lost := h.page(40, far)
					pages, failed = append(pages, took), failed+lost
				}
				seen, then := near.since(started), further.since(started)
				started = time.Now()
				size, err := h.get(far+"/big", time.Minute)
				speed := float64(size) * 8 / 1e6 / time.Since(started).Seconds()
				t.Logf("| %s | %s | first %d | answer %d | page %d (%d lost) | %.0f Mbit/s %v | TLS seen %d, at the exit %d", entry, exit,
					begin.Milliseconds(), median(files).Milliseconds(), median(pages).Milliseconds(), failed, speed, err, seen.all, then.all)
			})
		}
	}
	part("idle", func(t *testing.T) {
		h := newHome(t, &operator{delay: delay, rate: rate}, 4, "xray", "xray_xhttp")
		h.start(t, h.list, checkEvery)
		time.Sleep(20 * time.Second)
		started := time.Now()
		time.Sleep(5 * time.Minute)
		t.Log("five minutes without programs: ", h.op.since(started))
		started = time.Now()
		for time.Since(started) < 10*time.Minute {
			_, _ = h.get(checkURL, 15*time.Second)
			time.Sleep(30 * time.Second)
		}
		t.Log("ten minutes, a program asks twice a minute (20 handshakes of its own at most): ", h.op.since(started))
	})
}
