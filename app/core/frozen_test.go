package core

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/transport/shadowsocks/core"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel"
)

// shadowsocks is a server that stops the data of every connection after `limit` bytes, 0 for never.
func shadowsocks(t *testing.T, limit int64) (port int) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	cipher, err := core.PickCipher("chacha20-ietf-poly1305", nil, "x")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			raw, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer raw.Close()
				conn := cipher.StreamConn(raw)
				target, err := socks5.ReadAddr(conn, make([]byte, socks5.MaxAddrLen))
				if err != nil {
					return
				}
				out, err := net.Dial("tcp4", target.String())
				if err != nil {
					return
				}
				defer out.Close()
				go func() { _, _ = io.Copy(out, conn) }()
				if limit == 0 {
					_, _ = io.Copy(conn, out)
					return
				}
				_, _ = io.CopyN(conn, out, limit)
				_, _ = io.Copy(io.Discard, raw) // silent until the other side gives up
			}()
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port
}

func TestAFrozenConnectionIsLeft(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, probeSize))
	}))
	defer site.Close()
	oldURL, oldTimeout := probeURL, probeTimeout
	probeURL, probeTimeout = site.URL, time.Second
	defer func() { probeURL, probeTimeout = oldURL, oldTimeout }()

	freezes, works := shadowsocks(t, 16<<10), shadowsocks(t, 0)
	run := func(settings string, ports ...int) []string {
		t.Helper()
		connection := `{"proto": "p%d", "state": "ready", "core": {"type": "ss", "server": "127.0.0.1", "port": %d, "cipher": "chacha20-ietf-poly1305", "password": "x"}}`
		text, err := Build(fmt.Sprintf(`{"servers": [{"id": "s1", "connections": [`+connection+`, `+connection+`]}, {"id": "s2", "connections": [`+connection+`]}]}`,
			1, ports[0], 2, ports[1], 3, ports[2]), settings)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := parse(t.TempDir(), text)
		if err != nil {
			t.Fatal(err)
		}
		tunnel.UpdateProxies(cfg.Proxies, cfg.Providers)
		defer tunnel.UpdateProxies(nil, nil)
		chain, _, _ := state(cfg.Proxies)
		leaveFrozen(context.Background(), cfg.Proxies, chain[len(chain)-1])
		chain, _, _ = state(cfg.Proxies)
		return chain[1:]
	}
	for name, one := range map[string]struct {
		settings string
		ports    []int
		want     []string
	}{
		"nothing is frozen":                {`{}`, []int{works, works, works}, []string{"auto", "s1", "s1/p1"}},
		"another way to the same server":   {`{}`, []int{freezes, works, works}, []string{"auto", "s1", "s1/p2"}},
		"another server":                   {`{}`, []int{freezes, freezes, works}, []string{"auto", "s2", "s2/p3"}},
		"everything is frozen":             {`{}`, []int{freezes, freezes, freezes}, []string{"auto", "s1", "s1/p1"}},
		"the chosen server is kept":        {`{"server": "s1"}`, []int{freezes, freezes, works}, []string{"s1", "s1/p1"}},
		"the chosen way is kept":           {`{"server": "s1", "protocols": {"s1": "p1"}}`, []int{freezes, works, works}, []string{"s1", "s1/p1"}},
		"another way on the chosen server": {`{"server": "s1"}`, []int{freezes, works, works}, []string{"s1", "s1/p2"}},
	} {
		if got := run(one.settings, one.ports...); !reflect.DeepEqual(got, one.want) {
			t.Errorf("%s: %v, want %v", name, got, one.want)
		}
	}
}
