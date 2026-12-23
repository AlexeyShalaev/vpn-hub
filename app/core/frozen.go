package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
)

// networks counts the networks this device was in: another one may treat the same connection differently.
var networks atomic.Int32

// leaveFrozen loads a little data through the connection in use. Some networks let it start and then freeze it,
// while the short checks of the core still pass, so the core would stay there. Then the first connection that
// really works is chosen instead: another way to the same server, or another server if the choice is automatic.
func leaveFrozen(ctx context.Context, proxies map[string]C.Proxy, now string) {
	others := alternatives(proxies, now)
	if len(others) == 0 || !frozen(proxies, now) || ctx.Err() != nil {
		return
	}
	note("%s: this network freezes it", now)
	for _, name := range others {
		_, err := load(proxies[name].DialContext)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			continue
		}
		server, _, _ := strings.Cut(name, "/")
		choose(proxies, server, name)
		choose(proxies, groupAuto, server)
		closeConnections() // the frozen ones, apps would wait for them
		note("%s: chosen instead", name)
		return
	}
}

func frozen(proxies map[string]C.Proxy, name string) bool {
	proxy, ok := proxies[name]
	if !ok {
		return false
	}
	_, err := load(proxy.DialContext)
	return errors.Is(err, errFrozen)
}

// alternatives lists the connections that the choices of the person allow, the same server first.
func alternatives(proxies map[string]C.Proxy, now string) (out []string) {
	server, _, _ := strings.Cut(now, "/")
	servers := []string{server}
	for _, other := range members(proxies, groupAuto) {
		if other != server {
			servers = append(servers, other)
		}
	}
	for _, id := range servers {
		out = append(out, members(proxies, id)...)
	}
	return slices.DeleteFunc(out, func(name string) bool { return name == now })
}

func fallbackGroup(proxies map[string]C.Proxy, name string) *outboundgroup.Fallback {
	if proxy, ok := proxies[name]; ok {
		group, _ := proxy.Adapter().(*outboundgroup.Fallback)
		return group
	}
	return nil
}

func members(proxies map[string]C.Proxy, name string) (names []string) {
	if group := fallbackGroup(proxies, name); group != nil {
		for _, member := range group.Proxies() {
			names = append(names, member.Name())
		}
	}
	return names
}

func choose(proxies map[string]C.Proxy, group, member string) {
	if found := fallbackGroup(proxies, group); found != nil {
		_ = found.Set(member)
	}
}
