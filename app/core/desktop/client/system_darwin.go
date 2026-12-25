package client

import "os/exec"

// Path is where the service listens.
var Path = "/var/run/vpnhub.sock"

func open(page string) error {
	return exec.Command("/usr/bin/open", page).Run()
}

func start(app string) error { return exec.Command("/usr/bin/open", "-a", app).Run() }
