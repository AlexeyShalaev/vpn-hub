//go:build !android

package core

import (
	"io"

	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/sirupsen/logrus"
)

// LogTo moves the log of the core: a service has no console.
func LogTo(file io.Writer) { logrus.SetOutput(file) }

// StartDesktop runs the profile on a VPN interface that the core makes itself, which takes the rights of an
// administrator. Strict routes also block IPv6 and DNS requests that try to pass by the VPN.
func StartDesktop(home, profileJSON, settingsJSON string) error {
	mu.Lock()
	defer mu.Unlock()
	cfg, err := prepare(home, profileJSON, settingsJSON)
	if err != nil {
		return err
	}
	return run(cfg, LC.Tun{Device: "VPN Hub", AutoRoute: true, AutoDetectInterface: true, StrictRoute: true})
}
