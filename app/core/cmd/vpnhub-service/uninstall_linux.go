package main

import "errors"

// beKnown is for the Mac: here the rules of core.CloseInternet know the service by what systemd says.
func beKnown() {}

func uninstall() error {
	return errors.New("use the package manager, for example: sudo apt remove vpn-hub or sudo dnf remove vpn-hub")
}
