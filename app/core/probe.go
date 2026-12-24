package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

const probeSize = 65536

// Some networks let the connection start and then freeze it after about 16 KB, so a check that only opens a page
// would call such a connection healthy. Tests replace both.
var (
	probeURLs = []string{
		"https://speed.cloudflare.com/__down?bytes=65536",
		"https://cdn.jsdelivr.net/npm/jquery@3.7.1/dist/jquery.js", // 82 KB on the way
	}
	probeTimeout = 12 * time.Second
)

// Probe tries one connection ("server id/protocol id") by loading 64 KB through it and answers with JSON:
// {"ms": 120} or {"error": "connect" | "frozen"}. It works with the VPN on and off. Of the settings only the tuning matters.
func Probe(home, profileJSON, settingsJSON, name string) string {
	proxy, done, err := probed(home, profileJSON, settingsJSON, name)
	if err != nil {
		return probeAnswer(0, err)
	}
	defer done()
	ms, err := load(context.Background(), proxy.DialContext)
	if err != nil {
		note("check of %s: %v", name, err)
	}
	return probeAnswer(ms, err)
}

func probed(home, profileJSON, settingsJSON, name string) (C.Proxy, func(), error) {
	mu.Lock()
	defer mu.Unlock()
	if running {
		// a second connection with the same keys would break the one in use
		proxies := tunnel.Proxies()
		if first := firstOf(proxies); serverOf(name) != serverOf(inUse(proxies)) { // or through itself
			proxies = first
		}
		if proxy, ok := proxies[name]; ok {
			return proxy, func() { quit(proxies, name) }, nil
		}
	}
	cfg, err := prepare(home, profileJSON, tuningOf(settingsJSON))
	if err != nil {
		return nil, nil, err
	}
	for id, other := range cfg.Proxies {
		if id != name {
			_ = other.Close()
		}
	}
	proxy, ok := cfg.Proxies[name]
	if !ok {
		return nil, nil, errors.New("no such connection")
	}
	return proxy, func() { _ = proxy.Close() }, nil
}

var errFrozen = errors.New("frozen")

// load asks the next site when the one before is late or fails: a site that is down says nothing about the connection.
func load(ctx context.Context, dial dialFunc) (int64, error) {
	if !waitUntil(ctx, ownTurns.book(apart)) {
		return 0, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	type result struct {
		ms  int64
		err error
	}
	results := make(chan result, len(probeURLs))
	ask := func(site string) {
		ms, err := loadFrom(ctx, dial, site)
		results <- result{ms, err}
	}
	var failed error
	for asked, answered := 0, 0; answered < len(probeURLs); {
		var late <-chan time.Time
		if asked < len(probeURLs) {
			if asked == answered { // nobody is on the way
				go ask(probeURLs[asked])
				asked++
				continue
			}
			late = time.After(probeTimeout / 3)
		}
		select {
		case <-late:
			go ask(probeURLs[asked])
			asked++
		case got := <-results:
			if got.err == nil {
				return got.ms, nil
			}
			if answered++; failed == nil || errors.Is(got.err, errFrozen) {
				failed = got.err
			}
		}
	}
	return 0, failed
}

func loadFrom(ctx context.Context, dial dialFunc, site string) (int64, error) {
	started := time.Now()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, site, nil)
	if err != nil {
		return 0, err
	}
	answer, err := through(dial).Do(request)
	if err != nil {
		return 0, err
	}
	defer answer.Body.Close()
	first := time.Since(started).Milliseconds()
	if answer.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("status %d", answer.StatusCode)
	}
	if size, err := io.Copy(io.Discard, answer.Body); err != nil || size < probeSize {
		return 0, errFrozen
	}
	return first, nil
}

func probeAnswer(ms int64, err error) string {
	out := map[string]any{"ms": ms}
	if errors.Is(err, errFrozen) {
		out = map[string]any{"error": "frozen"}
	} else if err != nil {
		out = map[string]any{"error": "connect"}
	}
	text, _ := json.Marshal(out)
	return string(text)
}
