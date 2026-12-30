package desktop

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// runInstaller asks systemd to run the installer: the service itself may not write to the system, and its
// processes end together with it.
func runInstaller(file string) error {
	command := installer(file, func(name string) bool { _, err := exec.LookPath(name); return err == nil })
	if command == nil {
		return errors.New("no known package manager")
	}
	out, err := exec.Command("systemd-run", append([]string{"--collect", "--unit=vpn-hub-update"}, command...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemd-run: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// installer is the package manager of this system with everything it needs to ask nothing. Our .rpm has no signature
// of its own, only the one that update.go has checked already.
func installer(file string, has func(string) bool) []string {
	switch {
	case filepath.Ext(file) == ".deb" && has("apt-get"):
		return []string{"--setenv=DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "--yes", "--reinstall",
			"--option=DPkg::Lock::Timeout=120", "--option=Dpkg::Options::=--force-confold", file}
	case filepath.Ext(file) == ".rpm" && has("dnf"):
		return []string{"dnf", "install", "--assumeyes", "--nogpgcheck", file}
	case filepath.Ext(file) == ".rpm" && has("zypper"):
		return []string{"--setenv=ZYPP_LOCK_TIMEOUT=120", "zypper", "--non-interactive", "--no-gpg-checks", "install", "--allow-unsigned-rpm", file}
	}
	return nil
}
