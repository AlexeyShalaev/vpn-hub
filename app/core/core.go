// Package core runs mihomo inside the VPN Hub app. It is bound to Kotlin with gomobile.
//
// The Hub sends a profile with connections, the config is made here (see Build). Only the parts listed in
// `allowed` reach the core, so nothing can open a port on the device, start a controller or load a file.
package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"sync"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/listener"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

// Host is what the core needs from the operating system.
type Host interface {
	// Protect keeps a socket of the core itself out of the VPN. False means the socket must not be used.
	Protect(fd int32) bool
}

// TunAddress and TunDNS are what the VPN interface must be created with.
const (
	TunAddress       = "172.19.0.1"
	TunAddressPrefix = 30
	TunDNS           = "172.19.0.2"
	TunMTU           = 1500
)

// allowed lists the only parts of the received config that reach the core.
var allowed = []string{"dns", "proxies", "proxy-groups", "rule-providers", "rules", "sniffer"}

var (
	mu      sync.Mutex
	running bool
)

// Check reports whether the core can run the profile with these settings, without starting anything.
func Check(home, profileJSON, settingsJSON string) error {
	mu.Lock()
	defer mu.Unlock()
	_, err := prepare(home, profileJSON, settingsJSON)
	return err
}

// Start runs the profile on the VPN interface tunFd. The core works with its own copy, so the caller closes
// tunFd in any case. Calling it again replaces the previous run.
func Start(home, profileJSON, settingsJSON string, tunFd int32, host Host) error {
	mu.Lock()
	defer mu.Unlock()
	if host == nil || tunFd <= 0 {
		return errors.New("no VPN interface")
	}
	cfg, err := prepare(home, profileJSON, settingsJSON)
	if err != nil {
		return err
	}
	own, err := unix.FcntlInt(uintptr(tunFd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return err
	}
	protect(host)
	cfg.General.Tun = LC.Tun{
		Enable:         true,
		Stack:          C.TunGvisor,
		DNSHijack:      []string{"0.0.0.0:53"},
		Inet4Address:   []netip.Prefix{netip.PrefixFrom(netip.MustParseAddr(TunAddress), TunAddressPrefix)},
		MTU:            TunMTU,
		FileDescriptor: own,
	}
	statistic.DefaultManager.ResetStatistic()
	forgetInterface() // also when the new one happens to have the same number
	executor.ApplyConfig(cfg, true)
	running = true
	if !listener.LastTunConf.Enable {
		stop()
		return errors.New("the VPN interface could not be opened")
	}
	return nil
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

func stop() {
	closeConnections()
	executor.Shutdown()
	forgetInterface()
	running = false
}

// NetworkChanged tells the core that the device moved to another network. Connections made through the old
// one are dead, but apps would wait for them to time out. DNS servers are comma separated.
func NetworkChanged(servers string) {
	mu.Lock()
	defer mu.Unlock()
	setSystemDNS(dnsServers(servers))
	if running {
		closeConnections()
	}
}

func closeConnections() {
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
		_ = c.Close()
		return true
	})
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
		"log-level": "warning",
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
	return executor.ParseWithBytes(clean)
}

// Status describes the current run for the main screen as JSON. The last two names in `chain` are the
// server id and "server id/protocol id" of the connection in use.
func Status() string {
	up, down := statistic.DefaultManager.Now()
	upTotal, downTotal := statistic.DefaultManager.Total()
	out := map[string]any{"up": up, "down": down, "upTotal": upTotal, "downTotal": downTotal}
	chain, proxies := []string{}, tunnel.Proxies()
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
	out["chain"] = chain
	// last measured delay of each connection, 0 when the last check failed
	delays := map[string]uint16{}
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
	health := "checking"
	if delay, known := delays[chain[len(chain)-1]]; known && delay > 0 {
		health = "ok"
	} else if known {
		health = "down"
	}
	out["delays"], out["health"] = delays, health
	text, _ := json.Marshal(out)
	return string(text)
}

func init() {
	log.SetLevel(log.WARNING)
}
