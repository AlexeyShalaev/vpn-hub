//go:build !android

package core

import LC "github.com/metacubex/mihomo/listener/config"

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
