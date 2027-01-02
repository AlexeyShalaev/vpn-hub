//go:build !android

package core

import (
	"context"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
	LC "github.com/metacubex/mihomo/listener/config"
)

// Where the real DNS servers of the network are written: with systemd-resolved, with a helper of
// NetworkManager, without any helper.
var serverLists = []string{"/run/systemd/resolve/resolv.conf", "/run/NetworkManager/no-stub-resolv.conf", "/etc/resolv.conf"}

// networkDNS gives the DNS servers of the network that this computer is in. While the VPN is on, everybody
// else gets the VPN as the DNS server, the core included.
func networkDNS() []string {
	for _, file := range serverLists {
		text, _ := os.ReadFile(file)
		if servers := listedDNS(string(text)); len(servers) > 0 {
			return servers
		}
	}
	return nil
}

func listedDNS(text string) (servers []string) {
	own := tunPlace.Load().Masked()
	for _, line := range strings.Split(text, "\n") {
		words := strings.Fields(line)
		if len(words) < 2 || words[0] != "nameserver" {
			continue
		}
		ip, err := netip.ParseAddr(words[1])
		if err == nil && ip.Is4() && !ip.IsLoopback() && !own.Contains(ip) && !slices.Contains(servers, words[1]) {
			servers = append(servers, words[1])
		}
	}
	return servers
}

// keepDNS makes systemd-resolved ask only the VPN for addresses, and does it again when that is lost: the core
// itself sets this once and does not look at the result. Without it the names of all sites go past the VPN.
func keepDNS(ctx context.Context, tun LC.Tun) {
	path, err := exec.LookPath("resolvectl")
	if err != nil {
		return // the requests of such a system are caught on their way
	}
	resolvectl := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, path, args...).Output()
		return string(out), err
	}
	servers := []string{}
	for _, own := range slices.Concat(tun.Inet4Address, tun.Inet6Address) {
		servers = append(servers, own.Addr().Next().String()) // the same ones as the core sets
	}
	// The server comes last: with it and without the domain, names are asked both here and past the VPN for a moment.
	wanted := [][]string{{"domain", tun.Device, "~."}, {"default-route", tun.Device, "yes"}, append([]string{"dns", tun.Device}, servers...)}
	// ready is false while systemd-resolved cannot use the VPN yet: it learns about a new interface and its address
	// from the kernel, a moment later than this process, and refuses to set anything before
	look := func() (missing, ready bool) {
		ready = true
		for _, setting := range wanted {
			now, err := resolvectl(setting[:2]...)
			missing, ready = missing || err == nil && !linkHas(now, setting[2:]), ready && err == nil
		}
		if missing || !ready {
			return missing, false
		}
		now, err := resolvectl("status", tun.Device)
		return false, err == nil && asksLink(now)
	}
	repair := func() (lost, ready bool) {
		missing, ready := look()
		if !missing {
			return false, ready
		}
		for _, setting := range wanted { // all of them: the ones that were still there may be gone by now
			_, err := resolvectl(setting...)
			lost = lost || err == nil
		}
		_, ready = look()
		return lost, ready
	}
	// nobody hears "on" before this
	for started, good := time.Now(), 0; ; time.Sleep(50 * time.Millisecond) {
		if _, ready := repair(); ready && linkSettled(netifLinks, tun.Device) {
			good++
		} else {
			good = 0
		}
		if _, err := os.Stat(netifLinks); good > 1 || good > 0 && err != nil {
			break
		}
		if _, err := resolvectl("dns"); err != nil {
			break // the service does not run, there is nothing to set
		}
		if time.Since(started) > dnsLimit {
			log.Printf("the DNS server of the VPN is not set yet")
			break
		}
	}
	go func() {
		moved := watchLinks(ctx, resolvedLinks)
		for pause := time.Second; ; pause = min(2*pause, 30*time.Second) {
			select {
			case <-ctx.Done():
				return
			case <-moved:
			case <-time.After(pause): // the files may be somewhere else, or tell nothing
			}
			lost, ready := repair()
			if !lost {
				continue
			}
			refused.forget() // the names of that moment were looked up past us too, so their programs refuse nothing
			log.Printf("the DNS server of the VPN was lost; it is put back")
			if pause = time.Second; !ready { // another program is still at it
				pause = time.Second / 2
			}
			select { // and if it never stops, this must not keep the computer busy
			case <-ctx.Done():
				return
			case <-time.After(time.Second / 5):
			}
		}
	}()
}

// resolvedLinks is where systemd-resolved keeps what it was told about every interface, so that it survives its own restart.
var resolvedLinks = "/run/systemd/resolve/netif"

// watchLinks tells when a file there changes: waiting for the next look would let the names of sites go past the VPN
// for up to half a minute.
func watchLinks(ctx context.Context, dir string) <-chan struct{} {
	moved := make(chan struct{}, 1)
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("the settings of DNS are only looked at now and then: %v", err)
		return moved
	}
	go func() {
		defer watcher.Close()
		again := time.NewTicker(10 * time.Second) // the folder may appear later, or be made anew
		defer again.Stop()
		for {
			_ = watcher.Add(dir)
			select {
			case <-ctx.Done():
				return
			case <-again.C:
			case <-watcher.Errors:
			case event := <-watcher.Events:
				if event.Op == fsnotify.Chmod {
					continue
				}
				select {
				case moved <- struct{}{}:
				default:
				}
			}
		}
	}()
	return moved
}

const dnsLimit = 5 * time.Second

// netifLinks is where systemd-networkd writes what it thinks of every interface.
var netifLinks = "/run/systemd/netif/links"

// linkSettled waits for systemd-networkd to decide that the interface is not its business. The systemd-resolved of
// Ubuntu 22.04 drops all the settings of the interface at that moment, also the ones that have just been set.
func linkSettled(dir, name string) bool {
	if _, err := os.Stat(dir); err != nil {
		return true // another program looks after the network
	}
	link, err := net.InterfaceByName(name)
	if err != nil {
		return false
	}
	text, _ := os.ReadFile(filepath.Join(dir, strconv.Itoa(link.Index)))
	return settled(string(text))
}

func settled(state string) bool {
	for line := range strings.Lines(state) {
		if word, found := strings.CutPrefix(strings.TrimSpace(line), "ADMIN_STATE="); found {
			return word != "pending" && word != "initialized"
		}
	}
	return false
}

// asksLink reads from "resolvectl status" whether names are looked up through the interface: "Current Scopes: DNS".
func asksLink(status string) bool {
	for line := range strings.Lines(status) {
		if _, scopes, found := strings.Cut(line, "Current Scopes:"); found {
			return slices.Contains(strings.Fields(scopes), "DNS")
		}
	}
	return true // another version of systemd
}

// linkHas reads an answer of resolvectl like "Link 5 (vpnhub): 172.19.0.2 fdfe:dcba:9876::2".
func linkHas(answer string, wanted []string) bool {
	_, values, _ := strings.Cut(answer, "): ")
	return slices.Equal(strings.Fields(values), wanted)
}
