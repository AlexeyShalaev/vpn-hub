//go:build !windows

package desktop

import (
	"errors"
	"net"
	"os"
	"path/filepath"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// Only the system can open the files of the service, that is enough without another key.
func seal(open []byte) ([]byte, error)     { return open, nil }
func unseal(sealed []byte) ([]byte, error) { return sealed, nil }

// Listen opens the place where the window finds the service.
func Listen() (net.Listener, error) { return listen(client.Path) }

// openFirewall has something to do only on Windows, see firewall_windows.go.
func openFirewall() error { return nil }

func listen(path string) (net.Listener, error) {
	_ = os.Remove(path) // left by a run that was interrupted
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := letPeopleIn(path); err != nil {
		listener.Close()
		return nil, err
	}
	return guarded(listener), nil
}

func privateDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// somebody else may have made it first
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return "", errors.Join(errors.New("not a folder: "+filepath.Base(dir)), err)
	}
	if err := os.Chown(dir, 0, 0); err != nil {
		return "", err
	}
	return dir, os.Chmod(dir, 0o700)
}
