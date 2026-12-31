package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// The app may be installed on this very computer. A test that forgets to say where its service listens must not talk to
// the real one: one of them has turned the VPN of the person off again and again.
func TestMain(m *testing.M) {
	if client.Path = `\\.\pipe\vpnhub-test-of-no-service`; runtime.GOOS != "windows" {
		client.Path = filepath.Join(os.TempDir(), "vpnhub-test-of-no-service")
	}
	letIn = func() error { return nil }                                                // never the real firewall
	_ = os.Setenv("VPNHUB_HOME", filepath.Join(os.TempDir(), "vpnhub-test-of-no-hub")) // nor the hub of the person
	os.Exit(m.Run())
}

var pipes atomic.Int32

// pipe is a name that nobody uses: the app may run on this computer, other tests run at the same time, and Windows does
// not release a name at once.
func pipe() string { return fmt.Sprintf(`\\.\pipe\vpnhub-test-%d-%d`, os.Getpid(), pipes.Add(1)) }
