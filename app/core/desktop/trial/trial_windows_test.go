//go:build trial

package trial

import (
	"fmt"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

var (
	program    = filepath.Join(os.Getenv("ProgramFiles"), "VPN Hub")
	data       = filepath.Join(os.Getenv("ProgramData"), "VPN Hub")
	helperPath = filepath.Join(program, "vpnhub-service.exe")
	everything = []string{program, data}
)

const (
	curlID = "curl.exe"
	// places in the window
	pastTheVPN, settings, bigSwitch = "220,761", "392,59", "220,385"
	confirm, proceed, back          = "220,717", "220,773", "36,57"
)

func bindTo(fd uintptr, card int) error {
	const unicastInterface = 31 // takes the number in the network order of bytes
	index := bits.ReverseBytes32(uint32(card))
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, unicastInterface, int(int32(index)))
}

func powershell(script string, args ...string) ([]byte, error) {
	command := exec.Command("powershell", append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script}, args...)...)
	for _, value := range os.Environ() { // PowerShell 5 fails with the modules of PowerShell 7
		if !strings.HasPrefix(strings.ToUpper(value), "PSMODULEPATH=") {
			command.Env = append(command.Env, value)
		}
	}
	return command.CombinedOutput()
}

func shot(t *testing.T, name string, clicks ...string) {
	t.Helper()
	if out, err := powershell("shot.ps1", append([]string{name}, clicks...)...); err != nil {
		t.Errorf("shot %s: %v\n%s", name, err, out)
	}
}

func openLink(t *testing.T, link string) {
	t.Helper()
	run(t, "rundll32", "url.dll,FileProtocolHandler", link)
	time.Sleep(3 * time.Second)
}

func trust(t *testing.T, authority string) bool {
	t.Helper()
	run(t, "certutil", "-f", "-addstore", "Root", authority)
	return true
}

func startWindow(t *testing.T) {
	t.Helper()
	must(t, exec.Command(filepath.Join(program, "vpnhub.exe")).Start())
	time.Sleep(6 * time.Second)
}

func closeWindow(t *testing.T) {
	t.Helper()
	run(t, "taskkill", "/IM", "vpnhub.exe") // politely, like the cross in the corner
	time.Sleep(time.Second)
}

func programRuns() bool {
	out, _ := exec.Command("tasklist", "/FI", "IMAGENAME eq vpnhub.exe").Output()
	return strings.Contains(string(out), "vpnhub.exe")
}

func killProgram(t *testing.T) {
	t.Helper()
	run(t, "taskkill", "/F", "/IM", "vpnhub.exe")
}

func killService(t *testing.T) {
	t.Helper()
	pid := regexp.MustCompile(`PID\s+: (\d+)`).FindStringSubmatch(run(t, "sc.exe", "queryex", "VPNHub"))
	run(t, "taskkill", "/F", "/PID", pid[1])
}

func serviceExists() bool { return exec.Command("sc.exe", "query", "VPNHub").Run() == nil }

func serviceLog() string {
	text, _ := os.ReadFile(filepath.Join(data, "service.log"))
	return string(text)
}

func loseNetwork(t *testing.T, card int) {
	t.Helper()
	run(t, "powershell", "-NoProfile", "-Command", fmt.Sprintf(
		"Get-NetAdapter -InterfaceIndex %d | Disable-NetAdapter -Confirm:$false; Start-Sleep 8; Get-NetAdapter -InterfaceIndex %d | Enable-NetAdapter", card, card))
}

func network() string { return output("ipconfig", "/all") }

func setup(t *testing.T) {
	t.Helper()
	run(t, os.Getenv("SETUP"), "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART")
}

func remove(t *testing.T) {
	t.Helper()
	run(t, filepath.Join(program, "unins000.exe"), "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART")
	for range 30 { // it goes on in a copy of itself
		if _, err := os.Stat(program); err != nil {
			return
		}
		time.Sleep(time.Second)
	}
}

func asOrdinaryPerson(t *testing.T) string {
	t.Helper()
	out, err := powershell("limited.ps1", program)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return string(out)
}

func loseDNS(*testing.T) bool { return false }
