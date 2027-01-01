//go:build darwin

package core

import (
	"errors"
	"net/netip"
	"runtime/debug"
	"slices"

	"github.com/metacubex/mihomo/config"
	LC "github.com/metacubex/mihomo/listener/config"
	"golang.org/x/sys/unix"
)

// What the VPN interface of an iPhone is made with, besides its address and the constants in core.go. An iPhone becomes
// slow with packets longer than a page of its memory minus the place for a header.
const (
	TunnelMTU           = 4064
	TunnelAddress6Shift = 126
)

// SaveMemory is for the VPN extension of an iPhone: the system ends it at about 50 MB.
func SaveMemory() {
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(25 << 20)
}

// ChooseTunnelAddress is called before the system makes the interface.
func ChooseTunnelAddress() {
	mu.Lock()
	defer mu.Unlock()
	chooseAddress()
}

// StartTunnel runs the profile on an interface that the system has made for this process. The system itself keeps the
// sockets of this process out of the VPN. IPv6 enters the VPN and is refused there, see Build. Servers are the DNS of the
// network for the sites that go past the VPN. Calling it again replaces the previous run.
func StartTunnel(home, profileJSON, settingsJSON string, tunFd int, servers []string) error {
	mu.Lock()
	defer mu.Unlock()
	if tunFd <= 0 {
		return errors.New("no VPN interface")
	}
	if slices.Equal(directDNS, servers) && rerule(home, profileJSON, settingsJSON, func(*config.Config) {}) {
		return nil
	}
	directDNS = servers
	cfg, err := prepare(home, profileJSON, settingsJSON)
	if err != nil {
		return err
	}
	Guard(home, settingsJSON)
	runs(home, profileJSON, settingsJSON)
	own, err := unix.FcntlInt(uintptr(tunFd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return err
	}
	return run(cfg, LC.Tun{
		FileDescriptor: own, MTU: TunnelMTU,
		Inet6Address: []netip.Prefix{*tunPlace6.Load()},
	})
}

// Note adds a line to the journal.
func Note(text string) { note("%s", text) }
