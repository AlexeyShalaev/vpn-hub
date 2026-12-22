package desktop

import (
	"os"
	"os/user"
	"strconv"
)

// Not ready yet: the shared part is only tested here.
var socketPath = "/run/vpnhub/service.sock"

// letPeopleIn allows the members of the group vpnhub to use the switch.
func letPeopleIn(path string) error {
	if group, err := user.LookupGroup("vpnhub"); err == nil && os.Geteuid() == 0 {
		id, err := strconv.Atoi(group.Gid)
		if err != nil {
			return err
		}
		if err := os.Chown(path, 0, id); err != nil {
			return err
		}
	}
	return os.Chmod(path, 0o660)
}

// DataDir is where the service keeps its files.
func DataDir() (string, error) { return privateDir("/var/lib/vpnhub") }

func osVersion() string { return "Linux" }
