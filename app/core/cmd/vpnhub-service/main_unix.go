//go:build darwin || linux

// The service of the VPN Hub app for the Mac and Linux, and the helper that connects the window with it. The
// system starts the service, see app/macos/setup and app/linux/setup.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"

	"golang.org/x/sys/unix"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop"
)

var version = "dev" // set by tool/build_macos.sh and tool/build_linux.sh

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
		desktop.Bridge(os.Stdin, os.Stdout, version)
	case "open":
		err = withDir(desktop.OpenInternet)
	case "lock":
		err = withDir(desktop.LockAtStart)
	case "uninstall":
		err = uninstall()
	default:
		err = errors.New("usage: vpnhub-service run|bridge|open|lock|uninstall")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func withDir(do func(dir string) error) error {
	dir, err := desktop.DataDir()
	if err != nil {
		return err
	}
	return do(dir)
}

func run() error {
	beKnown()
	dir, err := desktop.DataDir()
	if err != nil {
		return err
	}
	if file, err := desktop.LogTo(dir); err == nil {
		_ = unix.Dup2(int(file.Fd()), 2) // a crash of the runtime is written there too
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
	vpn.OpenWidget()
	go vpn.Resume()
	end := make(chan os.Signal, 1)
	signal.Notify(end, unix.SIGTERM, unix.SIGINT)
	<-end
	listener.Close()
	vpn.Close()
	return nil
}
