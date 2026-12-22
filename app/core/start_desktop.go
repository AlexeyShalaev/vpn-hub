//go:build !android

package core

import (
	"io"
	"net/netip"
	"runtime"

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
	if runtime.GOOS == "windows" {
		tun.StrictRoute = true // also blocks IPv6 and DNS requests that try to pass by the VPN
	} else {
		// IPv6 enters the VPN and is refused there, see Build
		tun.Inet6Address = []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/126")}
		tun.DNSMode = "hijack"
	}
	return run(cfg, tun)
}
