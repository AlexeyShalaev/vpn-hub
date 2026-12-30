package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// openFirewall allows the other devices at home to come to the programs of the app. Without a rule Windows asks the person, and
// a wrong answer lasts: such rules go away here too. Only the home network may come in, and only while a program listens.
func openFirewall() error {
	files, err := programFiles()
	for _, file := range files {
		_ = netsh("delete", "rule", "name=all", "program="+file)
		err = errors.Join(err, netsh("add", "rule", "name=VPN Hub", "dir=in", "action=allow", "protocol=TCP", "program="+file, "remoteip=localsubnet"))
	}
	return err
}

// LetNobodyIn removes these rules together with the app.
func LetNobodyIn() {
	files, _ := programFiles()
	for _, file := range files {
		_ = netsh("delete", "rule", "name=all", "program="+file)
	}
}

// programFiles are the helper of the window and the command line.
func programFiles() ([]string, error) {
	program, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return []string{program, filepath.Join(filepath.Dir(program), "cli", "vpnhub.exe")}, nil
}

func netsh(args ...string) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	command := exec.Command(filepath.Join(system, "netsh.exe"), append([]string{"advfirewall", "firewall"}, args...)...)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("the firewall: %w: %s", err, strings.TrimSpace(strings.ToValidUTF8(string(out), "")))
	}
	return nil
}
