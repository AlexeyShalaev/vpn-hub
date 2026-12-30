package core

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"sync"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// Some networks do not let the usual settings of a connection through. A few of them only this device needs to know: the
// server works with any. These are the other values that the app tries by itself, see pick.go. What the person has set in
// the fine tuning stays, and so does a connection whose protocol is off.

// variant is one more set of values for a connection.
type variant struct {
	ID     string         `json:"id"`     // for the memory, the journal and the interface, see lib/words.dart
	Set    map[string]any `json:"set"`    // goes over the settings of the connection
	Frozen bool           `json:"frozen"` // helps only where the data stops
}

const variantsPart = "variants" // of a connection in the config

// The browsers that every Xray takes, old and new, measured with 25.8.3, 26.9.9 and 26.12.22 (BENCH=browser in
// quiet_test.go). The core has others, but their greeting has no ML-KEM, and Xray refuses it since 26.9.8. Chrome comes
// last: the one that the core plays is old, and there are networks where it does not pass.
var looks = []string{"firefox", "safari", "chrome"}

// What AmneziaWG sends before its greeting. The server never compares it with its own settings: it drops every packet that
// it does not know, see TestAmneziaServersDoNotCompareTheExtraPackets.
var extras = []struct {
	id  string
	set map[string]any
}{
	// the first packet looks like the beginning of QUIC: a header of version 1, two numbers and noise
	{"quic", map[string]any{"i1": "<b 0xc30000000108><r 8><b 0x0000449e><r 1182>", "jc": 4, "jmin": 40, "jmax": 120}},
	{"noise", map[string]any{"jc": 8, "jmin": 40, "jmax": 600}},
	// without the packet that all installations of Amnezia have in common
	{"plain", map[string]any{"jc": 3, "jmin": 60, "jmax": 250}},
}

const smallPacket = 1100

// vary adds the variants to a connection. Tune has been here before.
func (set Settings) vary(conn map[string]any) {
	if set.Pick != nil && !*set.Pick {
		return
	}
	out := []variant{}
	switch conn["type"] {
	case "vless", "trojan", "vmess":
		reality, _ := conn["reality-opts"].(map[string]any)
		if set.look() != "" || reality == nil {
			return
		}
		whole := maps.Clone(reality)
		whole["support-x25519mlkem768"] = true
		for _, look := range looks {
			if look != conn["client-fingerprint"] || reality["support-x25519mlkem768"] != true {
				out = append(out, variant{ID: look, Set: map[string]any{"client-fingerprint": look, "reality-opts": whole}})
			}
		}
	case "wireguard":
		given, _ := conn["amnezia-wg-option"].(map[string]any)
		if given == nil {
			return
		}
		small := variant{ID: "small", Set: map[string]any{"mtu": smallPacket}, Frozen: true}
		if mtu, ok := conn["mtu"].(float64); set.MTU == 0 && (!ok || mtu > smallPacket) {
			out = append(out, small)
		}
		for _, one := range extras {
			options := maps.Clone(given)
			for _, name := range []string{"i1", "i2", "i3", "i4", "i5"} {
				delete(options, name)
			}
			if one.id == "noise" && given["i1"] != nil {
				options["i1"] = given["i1"]
			}
			maps.Copy(options, one.set)
			out = append(out, variant{ID: one.id, Set: map[string]any{"amnezia-wg-option": options}})
		}
	}
	if len(out) > 0 {
		conn[variantsPart] = out
	}
}

// variantsOf reads them back from the config.
func variantsOf(connection map[string]any) (all []variant) {
	text, err := json.Marshal(connection[variantsPart])
	if err == nil {
		_ = json.Unmarshal(text, &all)
	}
	return all
}

// varied is a connection that can change its settings while the VPN is on.
type varied struct {
	C.ProxyAdapter // only for what never changes
	variants       []variant
	build          func(map[string]any) (C.ProxyAdapter, error) // with these values over its settings

	mu     sync.Mutex
	now    C.ProxyAdapter
	old    C.ProxyAdapter // the one before, programs may still have something open in it
	with   string         // the id of the variant, empty for the usual settings
	closed bool
}

func variedOf(proxy C.Proxy) *varied {
	if proxy == nil {
		return nil
	}
	found, _ := proxy.Adapter().(*varied)
	return found
}

// adapterOf gives the connection itself.
func adapterOf(proxy C.Proxy) C.ProxyAdapter {
	if way := variedOf(proxy); way != nil {
		return way.current()
	}
	if proxy == nil {
		return nil
	}
	return proxy.Adapter()
}

// wears gives the variant of a connection, empty for its usual settings.
func wears(proxy C.Proxy) string {
	way := variedOf(proxy)
	if way == nil {
		return ""
	}
	way.mu.Lock()
	defer way.mu.Unlock()
	return way.with
}

func (v *varied) current() C.ProxyAdapter {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.now
}

func (v *varied) DialContext(ctx context.Context, target *C.Metadata) (C.Conn, error) {
	return v.current().DialContext(ctx, target)
}

func (v *varied) ListenPacketContext(ctx context.Context, target *C.Metadata) (C.PacketConn, error) {
	return v.current().ListenPacketContext(ctx, target)
}

func (v *varied) Close() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.closed = true
	if v.old != nil {
		_ = v.old.Close()
	}
	return v.now.Close()
}

func (v *varied) alone() bool { return slices.Contains(alone, v.Type()) }

// wear changes the settings for the programs that come next. What the others have open goes on, unless the server answers
// only one of two with the same keys.
func (v *varied) wear(next C.ProxyAdapter, id string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		_ = next.Close()
		return
	}
	if v.old != nil {
		_ = v.old.Close()
	}
	v.old, v.now, v.with = v.now, next, id
	if v.alone() {
		_ = v.old.Close()
		v.old = nil
	}
}

func (v *varied) usual() {
	if next, err := v.build(nil); err == nil {
		v.wear(next, "")
	}
}

func (v *varied) find(id string) (variant, bool) {
	i := slices.IndexFunc(v.variants, func(one variant) bool { return one.ID == id })
	if i < 0 {
		return variant{}, false
	}
	return v.variants[i], true
}

// try loads something with a variant, and when that works, once more with the usual settings: a server that is back needs
// no others. The connection keeps what has worked.
func (v *varied) try(ctx context.Context, one variant) (usual bool, err error) {
	next, err := v.build(one.Set)
	if err != nil {
		return false, err
	}
	if v.alone() {
		v.wear(next, one.ID)
	}
	if _, err = load(ctx, next.DialContext); err != nil {
		if v.alone() {
			v.usual()
		} else {
			_ = next.Close()
		}
		return false, err
	}
	if v.alone() {
		v.usual()
	} else {
		renewed(v.current())
	}
	if !waitUntil(ctx, time.Now().Add(sweepApart)) { // programs may greet the server too
		if !v.alone() {
			_ = next.Close()
		}
		return false, ctx.Err()
	}
	short, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	if _, err := load(short, v.DialContext); err == nil {
		if !v.alone() {
			_ = next.Close()
		}
		return true, nil
	}
	if v.alone() { // closed since then
		if next, err = v.build(one.Set); err != nil {
			return false, err
		}
	}
	v.wear(next, one.ID)
	return false, nil
}

// variedLast: what works with its usual settings is always better.
func variedLast(proxies map[string]C.Proxy, names []string) []string {
	first, last := []string{}, []string{}
	for _, name := range names {
		if wears(proxies[name]) == "" {
			first = append(first, name)
		} else {
			last = append(last, name)
		}
	}
	return append(first, last...)
}
