package client

import "os/exec"

// Path is where the service listens.
var Path = "/run/vpnhub/service.sock"

func open(page string) error {
	return exec.Command("xdg-open", page).Run()
}
