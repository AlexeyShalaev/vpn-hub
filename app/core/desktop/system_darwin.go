package desktop

import (
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// letPeopleIn allows every person of this Mac to use the switch: they all belong to the group staff.
func letPeopleIn(path string) error {
	const staff = 20
	if os.Geteuid() == 0 {
		if err := os.Chown(path, 0, staff); err != nil {
			return err
		}
	}
	return os.Chmod(path, 0o660)
}

func guarded(listener net.Listener) net.Listener { return listener }

// DataDir is where the service keeps its files.
func DataDir() (string, error) { return privateDir("/Library/Application Support/VPN Hub") }

func osVersion() string {
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		return "macOS"
	}
	parts := strings.Split(version, ".")
	return "macOS " + strings.Join(parts[:min(2, len(parts))], ".")
}

// sinceStart is how long the computer runs, with the time that it has slept. CLOCK_MONOTONIC of a Mac moves when somebody
// sets the time, and a pause would end early.
func sinceStart() time.Duration {
	var now unix.Timespec
	_ = unix.ClockGettime(unix.CLOCK_MONOTONIC_RAW, &now)
	return time.Duration(now.Nano())
}
