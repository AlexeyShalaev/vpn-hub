//go:build !android

package core

import (
	"io"
	"net/netip"
	"os"
	"runtime"
	"strings"

	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/sirupsen/logrus"
)

// LogTo moves the log of the core: a service has no console.
func LogTo(file io.Writer) { logrus.SetOutput(file) }

// StartDesktop runs the profile on a VPN interface that the core makes itself, which takes the rights of an
// administrator.
func StartDesktop(home, profileJSON, settingsJSON string) error {
	mu.Lock()
	defer mu.Unlock()
	findDirectDNS()
	cfg, err := prepare(home, profileJSON, settingsJSON)
	if err != nil {
		return err
	}
	tun := LC.Tun{Device: "VPN Hub", AutoRoute: true, AutoDetectInterface: true}
	if runtime.GOOS == "linux" {
		tun.Device = "vpnhub" // no spaces there
	}
	if runtime.GOOS != "darwin" {
		// refuses IPv6 when the VPN has no address for it, on Windows also DNS requests that try to pass by
		tun.StrictRoute = true
	}
	if runtime.GOOS != "windows" && hasIPv6() {
		// IPv6 enters the VPN and is refused there, see Build
		tun.Inet6Address = []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/126")}
	}
	if runtime.GOOS != "windows" {
		tun.DNSMode = "hijack"
	}
	if err := run(cfg, tun); err != nil {
		return err
	}
	shutDoor = closeDoor
	moveDoor(doorOf(settingsJSON))
	return nil
}

// hasIPv6 is false on a Linux where it is switched off: an interface with such an address would not open there.
func hasIPv6() bool {
	if runtime.GOOS != "linux" {
		return true
	}
	for _, card := range []string{"all", "default"} {
		off, err := os.ReadFile("/proc/sys/net/ipv6/conf/" + card + "/disable_ipv6")
		if err != nil || strings.TrimSpace(string(off)) != "0" {
			return false
		}
	}
	return true
}
