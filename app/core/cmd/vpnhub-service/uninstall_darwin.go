package main

import (
	"errors"
	"os"
	"os/exec"
	"strings"
)

// uninstall removes everything that the installer and the service have made. It is this very program that
// asks launchd to stop the service, so the VPN is closed properly first.
func uninstall() error {
	if os.Geteuid() != 0 {
		return errors.New("only an administrator can do this")
	}
	const id = "io.github.alexeyshalaev.vpnhub"
	_ = exec.Command("/bin/launchctl", "bootout", "system/"+id+".service").Run()
	_ = exec.Command("/usr/bin/pkill", "-x", "VPN Hub").Run()
	const command = "/usr/local/bin/vpnhub"
	if to, _ := os.Readlink(command); strings.HasPrefix(to, "/Applications/VPN Hub.app/") {
		_ = os.Remove(command)
	}
	var errs []error
	for _, path := range []string{
		"/Library/LaunchDaemons/" + id + ".service.plist", "/Library/LaunchAgents/" + id + ".tray.plist",
		"/Library/PrivilegedHelperTools/vpn-hub-service", "/Library/Application Support/VPN Hub",
		"/Applications/VPN Hub.app", "/var/run/vpnhub.sock",
	} {
		errs = append(errs, os.RemoveAll(path))
	}
	_ = exec.Command("/usr/sbin/pkgutil", "--forget", id).Run()
	return errors.Join(errs...)
}
