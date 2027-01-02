// Package core runs mihomo inside the VPN Hub app. It is bound to Kotlin with gomobile.
//
// The Hub sends a profile with connections, the config is made here (see Build). Only the parts listed in
// `allowed` reach the core, so nothing can open a port on the device, start a controller or load a file.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/listener"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"gopkg.in/yaml.v3"
)

// What the VPN interface must be created with besides its address, see address.go. Its packets never leave the device, so
// they may be larger than those of a network: with 1500 a computer spends its time on their number, and Windows loads
// at 300 Mbit/s instead of 800.
const (
	TunAddressPrefix = 30
	TunMTU           = 9000
)

// allowed lists the only parts of the received config that reach the core.
var allowed = []string{"dns", "proxies", "proxy-groups", "rule-providers", "rules", "sniffer", "sub-rules"}

var (
	mu      sync.Mutex
	running bool
	watched context.CancelFunc
	// ends the watch over the routing, before the core changes it itself
	leaveRoutes = func() {}
	// the proxy for the programs of a computer, see door.go: "open", "busy" or empty
	doorState atomic.Value
	guestsNow = func() any { return nil } // the one for devices at home, see guests.go
	shutDoor  = func() {}
	// lets programs use the VPN interface while everything else is closed, see lock.go
	letCard = func() {}
)

// Check reports whether the core can run the profile with these settings, without starting anything.
func Check(home, profileJSON, settingsJSON string) error {
	mu.Lock()
	defer mu.Unlock()
	_, err := prepare(home, profileJSON, settingsJSON)
	if err != nil {
		note("cannot use the profile: %v", err)
	}
	return err
}

// run replaces the current run by the profile. The caller holds mu.
func run(cfg *config.Config, tun LC.Tun) error {
	tun.Enable = true
	tun.Stack = C.TunGvisor
	tun.DNSHijack = []string{"0.0.0.0:53"}
	tun.Inet4Address = []netip.Prefix{*tunPlace.Load()}
	if tun.MTU == 0 {
		tun.MTU = TunMTU
	}
	tun.DisableICMPForwarding = true // or pings would go past the VPN, whatever the rules say
	cfg.General.Tun = tun
	if tun.FileDescriptor != 0 {
		forgetInterface() // also when the new one happens to have the same number
	} // a computer keeps its interface, or everything would go past the VPN until the next one is ready
	old := tunnel.Proxies()
	cfg.Proxies[groupTop] = newEntrance(cfg.Proxies[groupTop])
	countWays(cfg.Proxies)
	kept := running && tun.Equal(listener.LastTunConf)
	if !kept {
		freeRoutes()
	}
	executor.ApplyConfig(cfg, true)
	goBy(cfg)
	closeConnections()
	closeProxies(old)
	statistic.DefaultManager.ResetStatistic()
	running = true
	if !listener.LastTunConf.Enable {
		stop()
		note("the VPN interface could not be opened")
		return errors.New("the VPN interface could not be opened")
	}
	if !kept {
		refused.forget() // without the interface no connection came to us
		leaveRoutes = keepRoutes()
	}
	letCard()
	note("started")
	if watched != nil {
		watched()
	}
	var ctx context.Context
	ctx, watched = context.WithCancel(context.Background())
	go watch(ctx)
	go watchNeeds(ctx)
	keepDNS(ctx, tun)
	return nil
}

// watch keeps the VPN on a connection that works, see failover.go, and writes down what happens.
func watch(ctx context.Context) {
	last, own := "", map[string]string{}
	proxies := tunnel.Proxies()
	keeper := newKeeper(proxies)
	keeper.startHunt()
	for _, lane := range lanesOf(proxies) {
		go lane.watch(ctx)
	}
	for wait := time.Duration(0); keeper.sleep(ctx, wait); {
		wait = keeper.look(ctx)
		own = noteOwn(proxies, own)
		chain, _, health := state(proxies)
		now := chain[len(chain)-1] + ": " + health
		if health == "down" && Listed() {
			now += ", only permitted sites open in this network"
		}
		if id := wears(firstOf(proxies)[inUse(firstOf(proxies))]); id != "" {
			now += ", " + id
		}
		if now != last {
			note("%s", now)
			last = now
			tellListener()
		}
	}
}

// The core skips an interface whose settings, its number included, did not change since the last run.
func forgetInterface() {
	listener.ReCreateTun(LC.Tun{}, tunnel.Tunnel)
}

// Stop closes the interface and all connections.
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if running {
		stop()
	}
}

func freeRoutes() {
	leaveRoutes()
	leaveRoutes = func() {}
}

func stop() {
	if watched != nil {
		watched()
		watched = nil
	}
	freeRoutes()
	leaveOthers()
	leaveOthers = func() {}
	shutDoor()
	note("stopped")
	closeConnections()
	usage.save()
	executor.Shutdown()
	forgetInterface()
	closeProxies(forgetProxies())
	leaveGuard()
	sights.forget()
	ruling.rules, ruling.parts = nil, nil
	running = false
}

// forgetProxies leaves nothing to connect through and returns what there was. A packet that comes in now goes
// nowhere: the core takes DIRECT for it without a look whether there is one, and without one the app would crash.
func forgetProxies() map[string]C.Proxy {
	old, _ := tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": adapter.NewProxy(outbound.NewReject())}, nil)
	return old
}

// closeProxies ends what the connections to the servers do on their own: WireGuard greets its server for as
// long as it lives, and the hub would show the device online.
func closeProxies(proxies map[string]C.Proxy) {
	for _, proxy := range proxies {
		_ = proxy.Close()
	}
}

// Running tells whether the core holds the VPN interface.
func Running() bool {
	mu.Lock()
	defer mu.Unlock()
	return running
}

// NetworkChanged tells the core that the device moved to another network. Connections made through the old
// one are dead, but apps would wait for them to time out. DNS servers are comma separated.
func NetworkChanged(servers string) {
	mu.Lock()
	defer mu.Unlock()
	setSystemDNS(dnsServers(servers))
	networks.Add(1)
	opensHere.Store(&map[string]bool{}) // that was in another network
	lookAgain()
	if !running {
		return
	}
	note("another network")
	proxies := tunnel.Proxies()
	first := firstOf(proxies)
	for _, proxy := range first {
		renew(proxy)
	}
	leaveBlocked(first)
	preferQuiet(first)
	exit := inUse(proxies)
	if entry := entryOf(proxies); entry != nil {
		for _, proxy := range proxies {
			renew(proxy)
		}
		if !oneEach(proxies[exit]) {
			entry.cut("")
		}
	}
	for _, l := range lanesOf(proxies) { // a tunnel would find out only after fifteen seconds
		if way := singleOf(first[inUse(l.ways)]); way != nil && (entryOf(proxies) == nil || inUse(first) != inUse(l.ways)) {
			way.drop()
		}
	}
	inTurns := map[string]*turnstile{}
	if door, _ := proxies[groupTop].(*entrance); door != nil && loudWay(proxies, exit) {
		inTurns[groupTop] = &door.turns
	}
	for _, l := range lanesOf(proxies) {
		if loud(l.ways[inUse(l.ways)]) {
			inTurns[l.Name()] = &l.turns
		}
	}
	through := func(c statistic.Tracker) string {
		for _, name := range c.Chains() {
			if inTurns[name] != nil {
				return name
			}
		}
		return ""
	}
	breakOff(statistic.DefaultManager, nil, func(c statistic.Tracker) bool { return through(c) == "" })
	for name, turns := range inTurns {
		breakOff(statistic.DefaultManager, turns, func(c statistic.Tracker) bool { return through(c) == name })
	}
}

func closeConnections() {
	breakOff(statistic.DefaultManager, nil, func(statistic.Tracker) bool { return true })
}

func prepare(home, profileJSON, settingsJSON string) (*config.Config, error) {
	text, err := Build(profileJSON, settingsJSON)
	if err != nil {
		return nil, err
	}
	return parse(home, text)
}

func parse(home, text string) (*config.Config, error) {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	C.SetHomeDir(home)
	var received map[string]any
	if err := yaml.Unmarshal([]byte(text), &received); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	kept := map[string]any{
		"mode":      "rule",
		"ipv6":      false,
		"log-level": "error", // warnings name the sites that were visited
		"profile":   map[string]any{"store-selected": false, "store-fake-ip": false},
	}
	for _, key := range allowed {
		if value, ok := received[key]; ok {
			kept[key] = value
		}
	}
	dns, _ := kept["dns"].(map[string]any)
	if dns == nil || kept["proxy-groups"] == nil || kept["rules"] == nil {
		return nil, errors.New("config: dns, proxy-groups or rules are missing")
	}
	delete(dns, "listen")
	clean, err := yaml.Marshal(kept)
	if err != nil {
		return nil, err
	}
	var entry *entrance
	if part, ok := received[groupEntry]; ok {
		if entry, err = openEntry(part); err != nil {
			return nil, err
		}
	}
	cfg, err := executor.ParseWithBytes(clean)
	if err != nil {
		return nil, err
	}
	for _, list := range guardLists {
		cfg.RuleProviders[list] = guardRule{list}
	}
	for _, one := range needRules {
		cfg.RuleProviders[one.list] = one
	}
	ways, _ := received[waysPart].([]any)
	if entry != nil {
		err = entry.put(cfg.Proxies, kept["proxies"])
	} else {
		err = finish(cfg.Proxies, kept["proxies"], len(ways) > 0, nil)
	}
	if err != nil {
		return nil, err
	}
	openLanes(cfg.Proxies, ways)
	wary(cfg.SubRules[guestRules])
	return cfg, nil
}

// Status describes the current run for the main screen as JSON. The last two names in `chain` are the
// server id and "server id/protocol id" of the connection in use.
func Status() string {
	up, down := statistic.DefaultManager.Now()
	upTotal, downTotal := statistic.DefaultManager.Total()
	proxies := tunnel.Proxies()
	chain, delays, health := state(proxies)
	entry, dead := "", false
	if door := entryOf(proxies); door != nil {
		_, _, first := state(door.way)
		entry, dead = inUse(door.way), first == "down"
	}
	text, _ := json.Marshal(map[string]any{
		"up": up, "down": down, "upTotal": upTotal, "downTotal": downTotal,
		"chain": chain, "delays": delays, "health": health, "proxy": doorState.Load(), "guests": guestsNow(), "beside": beside(), "others": others(),
		"listed": health == "down" && Listed(), "entry": entry, "entryDown": dead, "own": ownHealth(proxies),
		"ways": waysHealth(proxies), "guard": guardStatus(), "picking": Picking(), "picked": wears(firstOf(proxies)[inUse(firstOf(proxies))]),
	})
	return string(text)
}

// Health tells whether the connection in use works: "ok", "down" or "checking".
func Health() string {
	_, _, health := state(tunnel.Proxies())
	return health
}

func chainOf(proxies map[string]C.Proxy) (chain []string) {
	for name := groupTop; name != "" && len(chain) < 8; {
		chain = append(chain, name)
		proxy, ok := proxies[name]
		if !ok {
			break
		}
		group, ok := proxy.Adapter().(outboundgroup.ProxyGroup)
		if !ok {
			break
		}
		name = group.Now()
	}
	return chain
}

func state(proxies map[string]C.Proxy) (chain []string, delays map[string]uint16, health string) {
	chain = chainOf(proxies)
	// last measured delay of each connection, 0 when the last check failed
	delays = map[string]uint16{}
	for name, proxy := range proxies {
		if strings.Contains(name, "/") {
			if delay := proxy.LastDelayForTestUrl(checkURL); delay != 0xffff {
				delays[name] = delay
			} else if !proxy.AliveForTestUrl(checkURL) {
				delays[name] = 0
			}
		}
	}
	// only the connection in use tells whether the internet works: another server may be fine, but the core
	// does not go there when the person has chosen this one
	health = "checking"
	if delay, known := delays[chain[len(chain)-1]]; known && delay > 0 {
		health = "ok"
	} else if known {
		health = "down"
	}
	if door := entryOf(proxies); door != nil {
		if _, _, first := state(door.way); first == "down" { // whatever the exit has said before
			health = first
		}
	}
	return chain, delays, health
}

func init() {
	log.SetLevel(log.ERROR)
}
