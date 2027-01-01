//go:build !android

package core

import (
	"io"
	"net/netip"
	"os"
	"runtime"
	"strings"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/sirupsen/logrus"
)

// LogTo moves the log of the core: a service has no console.
func LogTo(file io.Writer) { logrus.SetOutput(withoutOwn{file}) }

// StartDesktop runs the profile on a VPN interface that the core makes itself, which takes the rights of an
// administrator.
func StartDesktop(home, profileJSON, settingsJSON string) error {
	mu.Lock()
	defer mu.Unlock()
	if rerule(home, profileJSON, settingsJSON, desktopRules) {
		return nil
	}
	chooseAddress()
	lookAround(true)
	findDirectDNS()
	cfg, err := prepare(home, profileJSON, settingsJSON)
	if err != nil {
		return err
	}
	Guard(home, settingsJSON)
	runs(home, profileJSON, settingsJSON)
	desktopRules(cfg)
	tun := LC.Tun{Device: ownCard, AutoRoute: true, AutoDetectInterface: true}
	if runtime.GOOS != "darwin" {
		// refuses IPv6 when the VPN has no address for it, on Windows also DNS requests that try to pass by
		tun.StrictRoute = true
	}
	if runtime.GOOS != "windows" && hasIPv6() {
		// IPv6 enters the VPN and is refused there, see Build
		tun.Inet6Address = []netip.Prefix{*tunPlace6.Load()}
	}
	if runtime.GOOS != "windows" {
		tun.DNSMode = "hijack"
	}
	letCard = fitLock
	if err := run(cfg, tun); err != nil {
		return err
	}
	besideDNS{}.stand()
	leaveOthers()
	leaveOthers = watchOthers()
	shutDoor = func() {
		closeDoor()
		closeGuests()
	}
	moveDoor(doorOf(settingsJSON))
	guests.Lock()
	defer guests.Unlock()
	moveGuests(home, guestsOf(settingsJSON))
	return nil
}

func desktopRules(cfg *config.Config) {
	knowPrograms(cfg)
	cfg.Rules = append([]C.Rule{besideRule{}}, cfg.Rules...)
}

func deviceName() string {
	if runtime.GOOS == "linux" {
		return "vpnhub" // no spaces there
	}
	return "VPN Hub"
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
