// The service of the VPN Hub app for Windows, and the helper that connects the window with it.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const name = "VPNHub"

var version = "dev" // set by tool/build_windows.sh

func main() {
	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	var err error
	switch command {
	case "run":
		err = svc.Run(name, service{})
	case "bridge":
		desktop.Bridge(os.Stdin, os.Stdout, version)
	case "install":
		err = install()
	case "leave":
		err = leave()
	case "uninstall":
		desktop.LetNobodyIn()
		err = errors.Join(leave(), core.OpenInternet())
	case "open":
		var dir string
		if dir, err = desktop.DataDir(); err == nil {
			err = desktop.OpenInternet(dir)
		}
	default:
		err = errors.New("usage: vpnhub-service run|bridge|install|leave|uninstall|open")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type service struct{}

func (service) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	vpn, err := open()
	if err != nil {
		log.Print(err)
		return true, 1
	}
	listener, err := desktop.Listen()
	if err != nil {
		log.Print(err)
		return true, 2
	}
	go func() { _ = vpn.Serve(listener) }()
	go vpn.Resume()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for request := range requests {
		switch request.Cmd {
		case svc.Interrogate:
			status <- request.CurrentStatus
		case svc.Stop, svc.Shutdown:
			status <- svc.Status{State: svc.StopPending, WaitHint: 10_000}
			// Windows waits for a service that hangs for ever, and the computer has no internet meanwhile
			time.AfterFunc(20*time.Second, func() { os.Exit(4) })
			listener.Close()
			vpn.Close()
			return false, 0
		}
	}
	return false, 0
}

func open() (*desktop.VPN, error) {
	dir, err := desktop.DataDir()
	if err != nil {
		return nil, err
	}
	if file, err := desktop.LogTo(dir); err == nil {
		// a crash of the runtime is written there too
		_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(file.Fd()))
		os.Stdout, os.Stderr = file, file
	}
	log.Printf("version %s", version)
	vpn, err := desktop.Open(dir, version)
	core.FreeNames()
	return vpn, err
}

func install() error {
	if err := leave(); err != nil {
		return err
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	created, err := manager.CreateService(name, path, mgr.Config{
		StartType: mgr.StartAutomatic, DisplayName: "VPN Hub", Description: "Keeps the VPN of the VPN Hub app on.",
		Dependencies: []string{"nsi", "tcpip"}, ServiceStartName: "LocalSystem",
	}, "run")
	if err != nil {
		return err
	}
	defer created.Close()
	again := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: time.Second}
	if err := created.SetRecoveryActions([]mgr.RecoveryAction{again, again, again}, 3600); err != nil {
		return err
	}
	return created.Start("run")
}

// leave removes the service for an update: when the internet past the VPN is closed, it stays closed.
func leave() error {
	defer core.FreeNames()
	manager, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer manager.Disconnect()
	old, err := manager.OpenService(name)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	_, _ = old.Control(svc.Stop)
	for range 100 {
		if now, err := old.Query(); err != nil || now.State == svc.Stopped {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	err = old.Delete()
	old.Close()
	if err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return err
	}
	// the name is free only when everybody has closed the service
	for range 50 {
		left, err := manager.OpenService(name)
		if err != nil {
			return nil
		}
		left.Close()
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("Windows has not removed the old service yet")
}
