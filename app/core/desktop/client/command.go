package client

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// CommandPath is where the command line of the app stands. The program that asks may be the command itself, or the helper of
// the window, which stands in the folder of the app.
func CommandPath() (string, error) {
	program, err := os.Executable()
	if err != nil {
		return "", err
	}
	if name := strings.TrimSuffix(strings.ToLower(filepath.Base(program)), ".exe"); name == "vpnhub" {
		return program, nil
	}
	path := filepath.Join(filepath.Dir(program), "vpnhub")
	switch runtime.GOOS {
	case "windows":
		path = filepath.Join(filepath.Dir(program), "cli", "vpnhub.exe") // vpnhub.exe next to it is the window
	case "linux":
		path = "/usr/bin/vpnhub"
	}
	return path, nil
}
