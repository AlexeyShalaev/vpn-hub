//go:build !windows

package core

import (
	"errors"

	LC "github.com/metacubex/mihomo/listener/config"
	"golang.org/x/sys/unix"
)

// Host is what the core needs from the operating system of a phone.
type Host interface {
	// Protect keeps a socket of the core itself out of the VPN. False means the socket must not be used.
	Protect(fd int32) bool
}

// Start runs the profile on the VPN interface tunFd that the phone has made. The core works with its own
// copy, so the caller closes tunFd in any case. Calling it again replaces the previous run.
func Start(home, profileJSON, settingsJSON string, tunFd int32, host Host) error {
	mu.Lock()
	defer mu.Unlock()
	if host == nil || tunFd <= 0 {
		return errors.New("no VPN interface")
	}
	cfg, err := prepare(home, profileJSON, settingsJSON)
	if err != nil {
		return err
	}
	own, err := unix.FcntlInt(uintptr(tunFd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return err
	}
	protect(host)
	return run(cfg, LC.Tun{FileDescriptor: own})
}
