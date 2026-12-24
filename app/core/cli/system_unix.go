//go:build !windows

package cli

import (
	"os"
	"syscall"
)

// replace never comes back: the command takes the place of this program, with its signals and its exit code.
func (c *cli) replace(path string, args, env []string) error {
	return syscall.Exec(path, args, env)
}

func colors(*os.File) bool { return true }
