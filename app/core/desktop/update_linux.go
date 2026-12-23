package desktop

import (
	"fmt"
	"os/exec"
	"strings"
)

// runInstaller asks systemd to run the installer: the service itself may not write to the system, and its
// processes end together with it.
func runInstaller(file string) error {
	out, err := exec.Command("systemd-run", "--collect", "--unit=vpn-hub-update", "--setenv=DEBIAN_FRONTEND=noninteractive",
		"apt-get", "install", "--yes", "--reinstall", "--option=DPkg::Lock::Timeout=120", "--option=Dpkg::Options::=--force-confold", file).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemd-run: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
