package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
)

// networks counts the networks this device was in: another one may treat the same connection differently.
var networks atomic.Int32

// leaveFrozen loads a little data through the connection in use. Some networks let it start and then freeze it,
// while the short checks of the core still pass, so the core would stay there. Then the first connection that
// really works is chosen instead: another way to the same server, or another server if the choice is automatic.
// Follow brings the programs there. Stuck tells that everything else fails too, search that it matters where there is
// nothing else.
func leaveFrozen(ctx context.Context, proxies map[string]C.Proxy, now string, search bool, follow func(from, to string)) (stuck bool) {
	others := alternatives(proxies, now)
	if len(others) == 0 && !(search && variedOf(proxies[now]) != nil) || !frozen(ctx, proxies, now, freezePause) || ctx.Err() != nil {
		return false
	}
	note("%s: this network freezes it", now)
	for _, name := range others {
		_, err := load(ctx, proxies[name].DialContext)
		if ctx.Err() != nil {
			return false
		}
		if err != nil {
			continue
		}
		use(proxies, name)
		follow(now, name)
		note("%s: chosen instead", name)
		return false
	}
	return true
}

// frozen loads something twice, because the network or the server may have been lost meanwhile. A server that a filter holds
// just now for another reason tells nothing about the data: with a pause it is asked again after that.
func frozen(ctx context.Context, proxies map[string]C.Proxy, name string, pause time.Duration) bool {
	proxy, ok := proxies[name]
	if !ok {
		return false
	}
	patience, stopped := probeTimeout, false
	for range 4 {
		once, cancel := context.WithTimeout(ctx, patience)
		_, err := load(once, proxy.DialContext)
		cancel()
		switch {
		case err == nil || ctx.Err() != nil:
			return false
		case !errors.Is(err, errFrozen):
			if pause == 0 || !waitUntil(ctx, time.Now().Add(pause)) {
				return false
			}
		case stopped:
			return true
		default:
			patience, stopped = probeTimeout/2, true
		}
		if way := sharedOf(proxy); way != nil { // it would ask through the same frozen connection
			way.renew()
		}
	}
	return false
}

// ranking lists the connections that the choices of the person allow, the best first.
func ranking(proxies map[string]C.Proxy, now string) (out []string) {
	servers := members(proxies, groupAuto)
	if len(servers) == 0 {
		if servers = members(proxies, groupTop); len(servers) == 0 || strings.Contains(servers[0], "/") { // an own way
			servers = []string{serverOf(now)}
		}
	}
	if entryOf(proxies) == nil && len(servers) > 1 {
		servers = blockedLast(servers)
	}
	other := ""
	if end := otherEnd(proxies); end != nil {
		other = serverOf(inUse(end))
	}
	for _, id := range servers {
		if id == other { // one server is never both ends
			continue
		}
		out = append(out, quietFirst(proxies, members(proxies, id))...)
	}
	if entryOf(proxies) != nil { // a tunnel that an own way has open would lose its server
		out = slices.DeleteFunc(out, func(name string) bool { return name != now && keepsOne(proxies[name]) && laneNeeds(proxies, name) })
	}
	return variedLast(proxies, out)
}

// alternatives lists what can be used instead of a connection, the same server first.
func alternatives(proxies map[string]C.Proxy, now string) []string {
	server, _, _ := strings.Cut(now, "/")
	other := func(name string) int {
		if strings.HasPrefix(name, server+"/") {
			return 0
		}
		return 1
	}
	out := slices.DeleteFunc(ranking(proxies, now), func(name string) bool { return name == now })
	slices.SortStableFunc(out, func(a, b string) int { return other(a) - other(b) })
	return out
}

// leaveBlocked starts with another server than the one that the hub takes for blocked in this kind of network.
func leaveBlocked(proxies map[string]C.Proxy) {
	now := inUse(proxies)
	if len(members(proxies, groupAuto)) == 0 || !sights.avoids(serverOf(now)) {
		return
	}
	if order := ranking(proxies, now); len(order) > 0 && order[0] != now {
		use(proxies, order[0])
	}
}

func groupOf(proxies map[string]C.Proxy, name string) *outboundgroup.Selector {
	if proxy, ok := proxies[name]; ok {
		group, _ := proxy.Adapter().(*outboundgroup.Selector)
		return group
	}
	return nil
}

func members(proxies map[string]C.Proxy, name string) (names []string) {
	if group := groupOf(proxies, name); group != nil {
		for _, member := range group.Proxies() {
			names = append(names, member.Name())
		}
	}
	return names
}

// use makes this the connection in use.
func use(proxies map[string]C.Proxy, name string) {
	server := serverOf(name)
	for other, proxy := range otherEnd(proxies) {
		if way := singleOf(proxy); way != nil && serverOf(other) == server && !laneNeeds(proxies, other) {
			way.drop()
		}
	}
	for group, member := range map[string]string{server: name, groupAuto: server} {
		if found := groupOf(proxies, group); found != nil {
			_ = found.Set(member)
		}
	}
}
