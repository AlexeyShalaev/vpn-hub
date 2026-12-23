//go:build trial

package trial

import (
	"net"
	"net/url"
	"os"
	"os/exec"
	"testing"
)

// TestSimulator goes the way of a person in a simulated iPhone, see ios/RunnerUITests. The VPN itself needs a real one.
func TestSimulator(t *testing.T) {
	simulator := os.Getenv("SIMULATOR")
	if simulator == "" {
		t.Skip("only with a simulator, see app-ios.yml")
	}
	server := &vpnServer{}
	address, err := server.open("127.0.0.1:0")
	must(t, err)
	_, port, _ := net.SplitHostPort(address)
	hub := openHub(t, "127.0.0.1", port)
	xray := `"core": {"type": "vless", "server": "127.0.0.1", "port": 9, "uuid": "b831381d-6324-4d53-ad4f-8cda48b30811", "tls": true, "servername": "example.com"}`
	hub.more.Store(`, {"id": "s2", "name": "Хельсинки", "location": "Финляндия", "state": "ready", "usage": {"used": 734003200, "limit": 107374182400},
		"connections": [{"proto": "xray", "state": "ready", ` + xray + `}, {"proto": "xray_xhttp", "state": "ready", ` + xray + `},
		{"proto": "hysteria2", "state": "paused"}]},
		{"id": "s3", "name": "Осло", "location": "Норвегия", "state": "ready", "connections": [{"proto": "xray_xhttp", "state": "ready", ` + xray + `}]}`)

	command := exec.Command("xcodebuild", "test-without-building", "-workspace", os.Getenv("WORKSPACE"), "-scheme", "Runner",
		"-configuration", "Debug", "-derivedDataPath", os.Getenv("DERIVED"), "-destination", "id="+simulator, "-parallel-testing-enabled", "NO")
	command.Env = append(os.Environ(), "TEST_RUNNER_SHOTS="+os.Getenv("SHOTS"),
		"TEST_RUNNER_LINK=vpnhub://pair?url="+url.QueryEscape(hub.URL)+"&code=ABCD2345", "TEST_RUNNER_HUB="+hub.URL)
	out, err := command.CombinedOutput()
	t.Logf("%s", out)
	must(t, err)
	if server.countAll() == 0 {
		t.Error("the check of the connection has not come to the server")
	}
}
