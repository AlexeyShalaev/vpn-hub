// The service of the VPN Hub app for the Mac, and the helper that connects the window with it. launchd
// starts the service, see app/macos/setup.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop"
)

var version = "dev" // set by tool/build_macos.sh

func main() {
	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	var err error
	switch command {
	case "run":
		err = run()
	case "bridge":
		desktop.Bridge(os.Stdin, os.Stdout)
	case "uninstall":
		err = uninstall()
	default:
		err = errors.New("usage: vpnhub-service run|bridge|uninstall")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	dir, err := desktop.DataDir()
	if err != nil {
		return err
	}
	if file, err := desktop.LogTo(dir); err == nil {
		_ = syscall.Dup2(int(file.Fd()), 2) // a crash of the runtime is written there too
	}
	log.Printf("version %s", version)
	vpn, err := desktop.Open(dir, version)
	if err != nil {
		return err
	}
	listener, err := desktop.Listen()
	if err != nil {
		return err
	}
	go func() { _ = vpn.Serve(listener) }()
	go vpn.Resume()
	end := make(chan os.Signal, 1)
	signal.Notify(end, syscall.SIGTERM, syscall.SIGINT)
	<-end
	listener.Close()
	vpn.Close()
	return nil
}

// uninstall removes everything that the installer and the service have made. It is this very program that
// asks launchd to stop the service, so the VPN is closed properly first.
func uninstall() error {
	if os.Geteuid() != 0 {
		return errors.New("only an administrator can do this")
	}
	const id = "io.github.alexeyshalaev.vpnhub"
	_ = exec.Command("/bin/launchctl", "bootout", "system/"+id+".service").Run()
	_ = exec.Command("/usr/bin/pkill", "-x", "VPN Hub").Run()
	var errs []error
	for _, path := range []string{
		"/Library/LaunchDaemons/" + id + ".service.plist", "/Library/LaunchAgents/" + id + ".tray.plist",
		"/Library/PrivilegedHelperTools/" + id + ".service", "/Library/Application Support/VPN Hub",
		"/Applications/VPN Hub.app", "/var/run/vpnhub.sock",
	} {
		errs = append(errs, os.RemoveAll(path))
	}
	_ = exec.Command("/usr/sbin/pkgutil", "--forget", id).Run()
	return errors.Join(errs...)
}
