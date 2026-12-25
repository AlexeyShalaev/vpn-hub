package client

import (
	"os/exec"
	"syscall"
)

// Path is where the service listens.
var Path = "/run/vpnhub/service.sock"

func open(page string) error {
	return exec.Command("xdg-open", page).Run()
}

// start does not end with the window of this app.
func start(program string) error {
	command := exec.Command(program)
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return err
	}
	go func() { _ = command.Wait() }()
	return nil
}
