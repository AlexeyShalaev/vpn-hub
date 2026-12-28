package core

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/nat"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
)

const (
	works   = iota
	silent  // everything on the way is lost
	refuses // the computer is there, the server is not
)

// wire stands between the device and a server.
type wire struct {
	to    string // the server
	state atomic.Int32
	slow  atomic.Int64 // how long an answer takes
	port  int

	mu    sync.Mutex
	close []io.Closer
}

func (w *wire) keep(c io.Closer) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.close = append(w.close, c)
}

func (w *wire) set(t *testing.T, state int32) {
	t.Helper()
	if old := w.state.Swap(state); old == refuses && state != refuses {
		w.open(t)
	}
	if state == refuses {
		w.mu.Lock()
		defer w.mu.Unlock()
		for _, c := range w.close {
			c.Close()
		}
		w.close = nil
	}
}

var ports atomic.Int32

// nextPort is a port that the system gives to nobody by itself, so a test can close it and have it back.
func nextPort() int { return 20000 + (os.Getpid()*100+int(ports.Add(1)))%10000 }

func (w *wire) open(t *testing.T) {
	t.Helper()
	first := w.port == 0
	if first {
		w.port = nextPort()
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", w.port))
	for tries := 0; first && err != nil && tries < 100; tries++ { // a program of this computer has it
		w.port = nextPort()
		listener, err = net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", w.port))
	}
	if err != nil {
		t.Fatal(err)
	}
	w.keep(listener)
	go func() {
		for {
			near, err := listener.Accept()
			if err != nil {
				return
			}
			w.keep(near)
			far, err := net.Dial("tcp4", w.to)
			if err != nil {
				near.Close()
				continue
			}
			w.keep(far)
			go w.carry(far, near, false)
			go w.carry(near, far, true)
		}
	}()
}

func (w *wire) carry(to, from net.Conn, answer bool) {
	defer to.Close()
	data, last := make([]byte, 32<<10), time.Time{}
	for {
		n, err := from.Read(data)
		if slow := time.Duration(w.slow.Load()); answer && time.Since(last) > slow { // the rest comes together with it
			time.Sleep(slow)
			last = time.Now()
		}
		for w.state.Load() == silent { // TCP sends it again
			time.Sleep(50 * time.Millisecond)
		}
		if n > 0 {
			_, _ = to.Write(data[:n])
		}
		if err != nil {
			return
		}
	}
}

// person uses servers over Shadowsocks, all in one place of the network.
type person struct {
	*keeper
	wires   []*wire
	home    []*country
	choices string                 // the settings, "{}" when empty
	sees    *reach                 // what is known about the servers, the common one when nil
	apart   atomic.Pointer[string] // the first server that does not reach the city
}

// newPerson gives somebody with servers, and with a country when the way past the VPN matters.
func newPerson(t *testing.T, servers int, every time.Duration, home ...*country) *person {
	t.Helper()
	p, list := &person{home: home}, []any{}
	for i := range servers {
		w := &wire{to: fmt.Sprintf("127.0.0.1:%d", shadowsocks(t, 0))}
		w.open(t)
		t.Cleanup(func() { w.set(t, refuses) })
		p.wires = append(p.wires, w)
		list = append(list, server(i, ways(w)))
	}
	p.start(t, list, every)
	if err := p.visit(); err != nil {
		t.Fatal(err)
	}
	return p
}

func server(i int, connection map[string]any) any {
	return map[string]any{"id": fmt.Sprint("s", i+1), "connections": []any{map[string]any{"proto": "p", "state": "ready", "core": connection}}}
}

func (p *person) start(t *testing.T, servers []any, every time.Duration) {
	t.Helper()
	profile, _ := json.Marshal(map[string]any{"servers": servers})
	mu.Lock()
	cfg, err := prepare(t.TempDir(), string(profile), cmp.Or(p.choices, `{}`))
	mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Proxies[groupTop] = newEntrance(cfg.Proxies[groupTop])
	if entry := entryOf(cfg.Proxies); entry != nil {
		entry.Proxy = far{entry.Proxy, func() bool { closed := p.apart.Load(); return closed != nil && inUse(entry.way) == *closed }}
	}
	for _, c := range p.home {
		cfg.Proxies["DIRECT"] = roundabout{cfg.Proxies["DIRECT"], c}
	}
	p.keeper = newKeeper(cfg.Proxies)
	p.every, p.own = every, &turnstile{}
	if p.sees != nil {
		p.reach = p.sees
	}
	if p.entry != nil {
		p.entry.every, p.entry.own = every, p.own
	}
	p.startHunt()
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan bool)
	go func() {
		defer close(ended)
		for wait := time.Duration(0); p.sleep(ctx, wait); {
			wait = p.look(ctx)
		}
	}()
	t.Cleanup(func() { stop(); <-ended; closeProxies(cfg.Proxies) })
}

// visit opens a page like a program does: the core gives a connection five seconds.
func (p *person) visit() error {
	client := through(func(ctx context.Context, target *C.Metadata) (C.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, C.DefaultTCPTimeout)
		defer cancel()
		return p.proxies[groupTop].DialContext(ctx, target)
	})
	client.Timeout = 20 * time.Second
	answer, err := client.Get(checkURL)
	if err == nil {
		_, err = io.Copy(io.Discard, answer.Body)
		answer.Body.Close()
	}
	return err
}

// visits opens pages for some time and gives the longest time without one.
func (p *person) visits(long time.Duration) (longest time.Duration) {
	last := time.Now()
	for end := last.Add(long); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if p.visit() == nil {
			longest, last = max(longest, time.Since(last)), time.Now()
		}
	}
	return max(longest, time.Since(last))
}

func (p *person) uses() string {
	chain, _, _ := state(p.proxies)
	return chain[len(chain)-1]
}

func TestTheConnectionInUseDies(t *testing.T) {
	page := make([]byte, probeSize)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/load" { // still going on when the server dies
			_, _ = w.Write(page[:1000])
			w.(http.Flusher).Flush()
			time.Sleep(500 * time.Millisecond)
		}
		_, _ = w.Write(page)
	}))
	oldURL, oldURLs := checkURL, probeURLs
	checkURL, probeURLs = site.URL, []string{site.URL + "/load"}
	t.Cleanup(func() { site.Close(); checkURL, probeURLs = oldURL, oldURLs })

	part := func(name string, run func(t *testing.T)) {
		t.Run(name, func(t *testing.T) { t.Parallel(); run(t) })
	}
	want := func(t *testing.T, p *person, name string) {
		t.Helper()
		if now := p.uses(); now != name {
			t.Errorf("%s is in use, want %s\n%s", now, name, Journal())
		}
	}
	within := func(t *testing.T, limit, took time.Duration) {
		t.Helper()
		if t.Logf("%.1f s without the internet", took.Seconds()); took > limit {
			t.Error("too long")
		}
	}

	part("a silent server", func(t *testing.T) {
		p := newPerson(t, 3, checkEvery)
		p.wires[0].set(t, silent)
		within(t, 9*time.Second, p.visits(12*time.Second))
		want(t, p, "s2/p")
	})

	part("a refusing server", func(t *testing.T) {
		p := newPerson(t, 3, checkEvery)
		p.wires[0].set(t, refuses)
		within(t, 2*time.Second, p.visits(4*time.Second))
		want(t, p, "s2/p")
	})

	part("the next server is dead too", func(t *testing.T) {
		p := newPerson(t, 3, checkEvery)
		p.wires[0].set(t, silent)
		p.wires[1].set(t, silent)
		within(t, 9*time.Second, p.visits(12*time.Second))
		want(t, p, "s3/p")
	})

	part("dead from the beginning", func(t *testing.T) {
		p := newPerson(t, 2, checkEvery)
		p.wires[0].set(t, silent)
		other := &person{wires: p.wires}
		other.start(t, []any{server(0, ways(p.wires[0])), server(1, ways(p.wires[1]))}, checkEvery)
		within(t, 7*time.Second, other.visits(8*time.Second))
		want(t, other, "s2/p")
	})

	part("no network at all", func(t *testing.T) {
		for _, how := range []int32{silent, refuses} {
			p := newPerson(t, 3, checkEvery)
			for _, w := range p.wires {
				w.set(t, how)
			}
			p.visits(9 * time.Second)
			want(t, p, "s1/p")
			for _, w := range p.wires {
				w.set(t, works)
			}
			within(t, 7*time.Second, p.visits(8*time.Second))
			want(t, p, "s1/p")
		}
	})

	part("the network stumbles when the server dies", func(t *testing.T) {
		p := newPerson(t, 3, checkEvery)
		p.wires[0].set(t, refuses)
		p.wires[1].set(t, silent)
		p.wires[2].set(t, silent)
		p.visits(checkTimeout + 2*time.Second)
		want(t, p, "s1/p")
		p.wires[1].set(t, works)
		p.wires[2].set(t, works)
		within(t, 25*time.Second, p.visits(26*time.Second))
		if now := p.uses(); now == "s1/p" {
			t.Errorf("still on the dead server\n%s", Journal())
		}
	})

	part("the network is lost while it is being tested", func(t *testing.T) {
		p := newPerson(t, 3, checkEvery)
		time.Sleep(200 * time.Millisecond) // the test takes half a second
		for _, w := range p.wires {
			w.set(t, silent)
		}
		time.Sleep(probeTimeout + time.Second/2)
		for _, w := range p.wires {
			w.set(t, works)
		}
		p.visits(4 * time.Second)
		want(t, p, "s1/p")
	})

	part("a short break of the network", func(t *testing.T) {
		p := newPerson(t, 3, checkEvery)
		for _, lost := range []time.Duration{1, 3, 4, 5} {
			for _, w := range p.wires {
				w.set(t, silent)
			}
			go func() {
				time.Sleep(lost * time.Second)
				for _, w := range p.wires {
					w.set(t, works)
				}
			}()
			p.visits((lost + 3) * time.Second)
			want(t, p, "s1/p")
		}
	})

	part("a slow server", func(t *testing.T) {
		p := newPerson(t, 2, 5*time.Second)
		for _, slow := range []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond, 3 * time.Second} {
			p.wires[0].slow.Store(int64(slow))
			p.visits(8 * time.Second)
			want(t, p, "s1/p")
		}
	})

	part("a site that does not answer", func(t *testing.T) {
		dead, err := net.Listen("tcp4", "127.0.0.1:0") // takes connections and says nothing
		if err != nil {
			t.Fatal(err)
		}
		defer dead.Close()
		p := newPerson(t, 2, checkEvery)
		client := through(p.proxies[groupTop].DialContext)
		client.Timeout = 12 * time.Second
		_, _ = client.Get("http://" + dead.Addr().String())
		want(t, p, "s1/p")
		if p.patience < 2*silence {
			t.Error("checked for nothing all the time:", p.patience)
		}
	})

	part("back without jumping", func(t *testing.T) {
		p := newPerson(t, 2, time.Second)
		moves := 0
		away := func() (long time.Duration) { // from the first server
			p.wires[0].set(t, refuses)
			p.visits(time.Second)
			want(t, p, "s2/p")
			p.wires[0].set(t, works)
			for started := time.Now(); p.uses() != "s1/p"; {
				if p.visits(300*time.Millisecond) > 2*time.Second {
					t.Error("the way back is a break")
				}
				if long = time.Since(started); long > 30*time.Second {
					t.Fatal("never back")
				}
			}
			moves++
			return long
		}
		first, second := away(), away()
		if t.Log(first, second); first < time.Second || second < 2300*time.Millisecond { // two good checks and four; a slow computer brings them closer
			t.Error("an unstable server is trusted too soon")
		}
	})

	part("nothing is asked while nothing loads", func(t *testing.T) {
		p := newPerson(t, 2, time.Second)
		p.visits(2 * time.Second)
		time.Sleep(3 * time.Second)
		p.mu.Lock()
		used := p.used
		p.mu.Unlock()
		p.wires[0].set(t, silent)
		time.Sleep(7 * time.Second)
		if want(t, p, "s1/p"); used {
			t.Error("still in use")
		}
		within(t, 9*time.Second, p.visits(12*time.Second))
		want(t, p, "s2/p")
	})

	part("a silent server of Hysteria2", func(t *testing.T) {
		p, list, silence := &person{}, []any{}, []*atomic.Bool{}
		for i := range 2 {
			connection, lost := hysteria(t)
			list, silence = append(list, server(i, connection)), append(silence, lost)
		}
		p.start(t, list, checkEvery)
		p.visits(time.Second)
		silence[0].Store(true)
		within(t, 9*time.Second, p.visits(12*time.Second))
		want(t, p, "s2/p")
	})
}

func ways(w *wire) map[string]any {
	return map[string]any{"type": "ss", "server": "127.0.0.1", "port": w.port, "cipher": "chacha20-ietf-poly1305", "password": "x"}
}

// exit is where the programs come out of a server. Seen remembers what they wanted.
type exit struct{ seen *strangers }

func (e exit) HandleTCPConn(conn net.Conn, target *C.Metadata) {
	defer conn.Close()
	if e.seen != nil {
		e.seen.note(target.RemoteAddress())
	}
	if out, err := net.Dial("tcp4", near(target.RemoteAddress())); err == nil {
		defer out.Close()
		go func() { _, _ = io.Copy(out, conn) }()
		_, _ = io.Copy(conn, out)
	}
}

func (exit) HandleUDPPacket(packet C.UDPPacket, target *C.Metadata) {
	defer packet.Drop()
	to := target.RemoteAddress()
	forward(packet.LocalAddr().String()+" "+to, to, packet.Data(), func(data []byte, from net.Addr) { _, _ = packet.WriteBack(data, from) })
}

func (exit) NatTable() C.NatTable { return nat.New() }

// hysteria is a server whose packets can be lost in both directions.
func hysteria(t *testing.T) (map[string]any, *atomic.Bool) {
	t.Helper()
	cert, key, fingerprint, err := ca.NewRandomTLSKeyPair(ca.KeyPairTypeP256)
	if err != nil {
		t.Fatal(err)
	}
	made, err := inbound.NewHysteria2(&inbound.Hysteria2Option{
		BaseOption: inbound.BaseOption{NameStr: "hysteria2", Listen: "127.0.0.1", Port: "0"},
		Users:      map[string]string{"user": "x"}, Certificate: cert, PrivateKey: key,
	})
	if err == nil {
		err = made.Listen(exit{})
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { made.Close() })
	near, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { near.Close() })
	lost := &atomic.Bool{}
	go func() {
		data, clients := make([]byte, 2048), map[string]net.Conn{}
		for {
			n, client, err := near.ReadFrom(data)
			if err != nil {
				return
			}
			far, ok := clients[client.String()]
			if !ok {
				if far, err = net.Dial("udp4", strings.Split(made.Address(), ",")[0]); err != nil {
					return
				}
				t.Cleanup(func() { far.Close() })
				clients[client.String()] = far
				go func() {
					data := make([]byte, 2048)
					for {
						n, err := far.Read(data)
						if err != nil {
							return
						}
						if !lost.Load() {
							_, _ = near.WriteTo(data[:n], client)
						}
					}
				}()
			}
			if !lost.Load() {
				_, _ = far.Write(data[:n])
			}
		}
	}()
	return map[string]any{"type": "hysteria2", "server": "127.0.0.1", "port": near.LocalAddr().(*net.UDPAddr).Port,
		"password": "x", "sni": "example.com", "fingerprint": fingerprint}, lost
}

// A program opens a connection and says its first word a moment later. A look that falls between the two must not take
// this for silence and rest for five seconds: with a dead server the program would wait that much longer.
func TestALookBetweenOpeningAndTheFirstWord(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	oldURL, oldURLs := checkURL, probeURLs
	checkURL, probeURLs = site.URL, []string{site.URL}
	t.Cleanup(func() { site.Close(); checkURL, probeURLs = oldURL, oldURLs })
	target := &C.Metadata{NetWork: C.TCP}
	if err := target.SetRemoteAddress(site.Listener.Addr().String()); err != nil {
		t.Fatal(err)
	}

	p := newPerson(t, 2, time.Hour)
	k := newKeeper(p.proxies) // looks only when told to
	k.entrance = newEntrance(p.proxies[groupTop].(*entrance).Proxy)
	k.swept, k.every = time.Now(), time.Hour
	if wait := k.look(t.Context()); wait != firstWait {
		t.Fatalf("nothing is going on, but the next look is in %s", wait)
	}
	conn, err := k.DialContext(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if wait := k.look(t.Context()); wait > time.Second {
		t.Errorf("a connection has just been opened, but the next look is in %s", wait)
	}
}
