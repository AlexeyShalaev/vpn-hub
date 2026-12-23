package core

import (
	"context"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
)

type ear chan bool

func (e ear) Changed() { e <- true }

func TestTheListenerHearsAChange(t *testing.T) {
	text, err := Build(`{"servers": [{"id": "s1", "connections": [{"proto": "p1", "state": "ready", "core":
		{"type": "ss", "server": "127.0.0.1", "port": 9, "cipher": "chacha20-ietf-poly1305", "password": "x"}}]}]}`, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := parse(t.TempDir(), text)
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateProxies(cfg.Proxies, cfg.Providers)
	defer tunnel.UpdateProxies(nil, nil)
	heard := make(ear, 9)
	Listen(heard)
	defer hears.Store(nil)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go watch(ctx)
	select {
	case <-heard:
	case <-time.After(firstWait + 5*time.Second):
		t.Fatal("nothing heard")
	}
}
