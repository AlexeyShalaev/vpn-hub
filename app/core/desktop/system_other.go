//go:build !windows

package desktop

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
)

// Only Windows is ready. This keeps the shared part testable on the computer of a developer.

func socketPath() string { return filepath.Join(os.TempDir(), "vpnhub.sock") }

// Listen opens the place where the window finds the service.
func Listen() (net.Listener, error) {
	_ = os.Remove(socketPath()) // left by a run that was interrupted
	return net.Listen("unix", socketPath())
}

func dial() (net.Conn, error) { return net.Dial("unix", socketPath()) }

func seal(open []byte) ([]byte, error)     { return open, nil }
func unseal(sealed []byte) ([]byte, error) { return sealed, nil }

func osVersion() string { return runtime.GOOS }
