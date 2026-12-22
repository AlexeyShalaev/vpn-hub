package core

import (
	"errors"
	"syscall"

	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/dns"
)

// protect makes every socket of the core bypass the VPN. Without it the core would connect to itself.
func protect(host Host) {
	dialer.DefaultSocketHook = func(_, _ string, conn syscall.RawConn) error {
		ok := false
		if err := conn.Control(func(fd uintptr) { ok = host.Protect(int32(fd)) }); err != nil {
			return err
		}
		if !ok {
			return errors.New("the socket could not be kept out of the VPN")
		}
		return nil
	}
}

func setSystemDNS(servers []string) {
	dns.UpdateSystemDNS(servers)
	dns.FlushCacheWithDefaultResolver()
}
