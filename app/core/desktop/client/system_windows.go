package client

import (
	"errors"
	"net"
	"time"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

// Path is where the service listens.
var Path = `\\.\pipe\vpnhub`

func dial() (net.Conn, error) {
	timeout := 2 * time.Second
	conn, err := winio.DialPipe(Path, &timeout)
	if err != nil {
		return nil, err
	}
	// while the service is down, another program could take its place and get the keys
	pipe, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		conn.Close()
		return nil, errNotTheService
	}
	info, err := windows.GetSecurityInfo(windows.Handle(pipe.Fd()), windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil || !IsService(info) {
		conn.Close()
		return nil, errors.Join(errNotTheService, err)
	}
	return conn, nil
}

// IsService looks at who has opened the pipe. Tests replace it: only an administrator can open one for the system.
var IsService = OwnedBySystem

var errNotTheService = errors.New("the pipe does not belong to the service")

// OwnedBySystem is false for everything that an ordinary person can make.
func OwnedBySystem(info *windows.SECURITY_DESCRIPTOR) bool {
	owner, _, err := info.Owner()
	return err == nil && owner != nil &&
		(owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid))
}

func open(page string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(page)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

func start(program string) error { return open(program) }
