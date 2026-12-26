package desktop

import (
	"net"
	"os"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// letPeopleIn opens the switch for every person of this computer. The other services on it stay out, see
// peopleOnly.
func letPeopleIn(path string) error { return os.Chmod(path, 0o666) }

func guarded(listener net.Listener) net.Listener { return peopleOnly{listener} }

type peopleOnly struct{ net.Listener }

func (l peopleOnly) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if uid, err := peer(conn); err == nil && isPerson(uid) {
			return conn, nil
		}
		conn.Close()
	}
}

// isPerson tells people and the administrator from the accounts that services run under: those below 1000, and
// from 61184 the ones that systemd makes up. Accounts of a company can have large numbers.
func isPerson(uid uint32) bool {
	return uid == 0 || uint32(os.Geteuid()) == uid || (uid >= 1000 && (uid < 61184 || uid > 65535))
}

func peer(conn net.Conn) (uid uint32, err error) {
	raw, err := conn.(*net.UnixConn).SyscallConn()
	if err != nil {
		return 0, err
	}
	var who *syscall.Ucred
	if e := raw.Control(func(fd uintptr) {
		who, err = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); e != nil {
		return 0, e
	}
	if err != nil {
		return 0, err
	}
	return who.Uid, nil
}

// DataDir is where the service keeps its files.
func DataDir() (string, error) { return privateDir("/var/lib/vpnhub") }

func osVersion() string {
	text, _ := os.ReadFile("/etc/os-release")
	for _, line := range strings.Split(string(text), "\n") {
		if name, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			name = strings.Trim(strings.TrimSpace(name), `"'`)
			return name[:min(40, len(name))]
		}
	}
	return "Linux"
}

// sinceStart is how long the computer runs, with the time that it has slept.
func sinceStart() time.Duration {
	var now unix.Timespec
	_ = unix.ClockGettime(unix.CLOCK_BOOTTIME, &now)
	return time.Duration(now.Nano())
}

// OpenWidget is for the Mac.
func (v *VPN) OpenWidget() {}
