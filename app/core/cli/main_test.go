package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// The app may be installed on this very computer. A test that forgets to say where its service listens must not talk to
// the real one: one of them has turned the VPN of the person off again and again.
func TestMain(m *testing.M) {
	if client.Path = `\\.\pipe\vpnhub-test-of-no-service`; runtime.GOOS != "windows" {
		client.Path = filepath.Join(os.TempDir(), "vpnhub-test-of-no-service")
	}
	_ = os.Setenv("VPNHUB_HOME", filepath.Join(os.TempDir(), "vpnhub-test-of-no-hub")) // nor the hub of the person
	os.Exit(m.Run())
}
