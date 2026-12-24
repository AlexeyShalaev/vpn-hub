package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func runInstaller(file string) error {
	output, err := os.Create(filepath.Join(filepath.Dir(file), "setup.log"))
	if err != nil {
		return err
	}
	defer output.Close()
	command := exec.Command("/usr/sbin/installer", "-pkg", file, "-target", "/")
	command.Stdout, command.Stderr = output, output
	// launchd ends the group of the service with it; its files must not get the group that the service itself has
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Credential: &syscall.Credential{}}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}
