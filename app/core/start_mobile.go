//go:build !windows

package core

import (
	"errors"

	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	LC "github.com/metacubex/mihomo/listener/config"
	"golang.org/x/sys/unix"
)

// Host is what the core needs from the operating system of a phone.
type Host interface {
	// Protect keeps a socket of the core itself out of the VPN. False means the socket must not be used.
	Protect(fd int32) bool
	// Inside tells whether a connection that came through the interface belongs to an app that uses the VPN. The site is
	// empty for a bare address.
	Inside(udp bool, from string, fromPort int32, to string, toPort int32, site string) bool
	// Program names the app that opened a connection, for the own ways, see ways.go. Empty when it is not known.
	Program(udp bool, from string, fromPort int32, to string, toPort int32) string
}

// Retune lets the running core take new choices when they only say what goes where. The interface stays, and with it
// whatever the apps have open. False means that the VPN has to start again.
func Retune(home, profileJSON, settingsJSON string, host Host) bool {
	mu.Lock()
	defer mu.Unlock()
	return host != nil && rerule(home, profileJSON, settingsJSON, phoneRules(host))
}

func phoneRules(host Host) func(*config.Config) {
	return func(cfg *config.Config) { cfg.Rules = append([]C.Rule{ownerRule{host}}, cfg.Rules...) }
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
	Guard(home, settingsJSON)
	runs(home, profileJSON, settingsJSON)
	phoneRules(host)(cfg)
	process.DefaultPackageNameResolver = func(m *C.Metadata) (string, error) {
		from, _ := netAddress(m.RawSrcAddr)
		to, udp := netAddress(m.RawDstAddr)
		if from == nil || to == nil {
			return "", process.ErrNotFound
		}
		return host.Program(udp, from.IP.String(), int32(from.Port), to.IP.String(), int32(to.Port)), nil
	}
	own, err := unix.FcntlInt(uintptr(tunFd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return err
	}
	protect(host)
	return run(cfg, LC.Tun{FileDescriptor: own})
}
