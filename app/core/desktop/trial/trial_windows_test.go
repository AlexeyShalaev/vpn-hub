//go:build trial

package trial

import (
	"fmt"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

var (
	setupArgs   = []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"}
	program     = filepath.Join(os.Getenv("ProgramFiles"), "VPN Hub")
	data        = filepath.Join(os.Getenv("ProgramData"), "VPN Hub")
	helperPath  = filepath.Join(program, "vpnhub-service.exe")
	commandPath = filepath.Join(program, "cli", "vpnhub.exe")
	everything  = []string{program, data}
)

const (
	curlID  = "curl.exe"
	nowhere = "NUL"
	// places in the window
	direct, settings, mainButton = "258,411", "314,61", "178,553"
	hotkeyRow                    = "178,406"
	confirm, proceed, back       = "178,497", "178,553", "36,57"
	banks                        = "286,441"
	updateButton, updateConfirm  = "243,61", "247,404"
)

func bindTo(fd uintptr, card int) error {
	const unicastInterface = 31 // takes the number in the network order of bytes
	index := bits.ReverseBytes32(uint32(card))
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, unicastInterface, int(int32(index)))
}

func powershell(script string, args ...string) ([]byte, error) {
	command := exec.Command("powershell", append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script}, args...)...)
	command.Env = usualEnv()
	return command.CombinedOutput()
}

// usualEnv is without the modules of PowerShell 7, which PowerShell 5 cannot use.
func usualEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(value string) bool {
		return strings.HasPrefix(strings.ToUpper(value), "PSMODULEPATH=")
	})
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
	command := exec.Command(filepath.Join(program, "vpnhub.exe"))
	command.Env = usualEnv()
	must(t, command.Start())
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

func replaceService(t *testing.T, file string) {
	t.Helper()
	run(t, "sc.exe", "stop", "VPNHub")
	for range 20 {
		if strings.Contains(output("sc.exe", "query", "VPNHub"), "STOPPED") {
			break
		}
		time.Sleep(time.Second)
	}
	_ = output("taskkill", "/F", "/IM", "vpnhub-service.exe") // the helpers of windows
	time.Sleep(time.Second)
	text, err := os.ReadFile(file)
	must(t, err)
	must(t, os.WriteFile(helperPath, text, 0o755))
	run(t, "sc.exe", "start", "VPNHub")
}

func setupLog() string {
	text, _ := os.ReadFile(filepath.Join(data, "update", "setup.log"))
	return string(text)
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
	run(t, os.Getenv("SETUP"), setupArgs...)
}

// hold is another program that reads a file of the app. A kind one lets others move the file.
func hold(t *testing.T, kind bool) (release func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(filepath.Join(program, "flutter_windows.dll"))
	must(t, err)
	share := uint32(windows.FILE_SHARE_READ)
	if kind {
		share |= windows.FILE_SHARE_DELETE
	}
	file, err := windows.CreateFile(name, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, 0, 0)
	must(t, err)
	return func() { windows.CloseHandle(file) }
}

// updateWhileFilesAreRead: when the setup cannot replace everything, the previous version stays and works.
func updateWhileFilesAreRead(t *testing.T) bool {
	t.Helper()
	release := hold(t, false)
	if out, err := exec.Command(os.Getenv("SETUP"), setupArgs...).CombinedOutput(); err == nil {
		t.Error("the setup could not replace the file, but was content:", string(out))
	}
	release()
	openWindow(t).until("on with the previous version", working)
	if left, _ := filepath.Glob(filepath.Join(program, "before*")); len(left) > 0 {
		t.Error("left behind:", left)
	}
	startWindow(t)
	shot(t, "4-after-a-refused-update")
	release = hold(t, true) // like an antivirus
	setup(t)
	release()
	openWindow(t).until("on with the new version", working)
	startWindow(t) // the next parts expect it
	return true
}

func remove(t *testing.T) {
	t.Helper()
	run(t, filepath.Join(program, "unins000.exe"), setupArgs...)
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

// inPath looks at what new programs get; this one is older than the setup.
func inPath(t *testing.T) bool {
	t.Helper()
	all := run(t, "powershell", "-NoProfile", "-Command", "[Environment]::GetEnvironmentVariable('Path', 'Machine')")
	if !strings.Contains(strings.ToLower(all), `\system32`) {
		t.Error("the PATH is broken:", all)
	}
	return slices.Contains(strings.Split(strings.TrimSpace(all), ";"), filepath.Dir(commandPath))
}

// completed is what PowerShell offers after Tab.
func completed(t *testing.T, line string) []string {
	t.Helper()
	command := exec.Command("powershell", "-NoProfile", "-Command", "$env:Path += ';"+filepath.Dir(commandPath)+"'; vpnhub completion powershell | Out-String | Invoke-Expression; "+
		"(TabExpansion2 'vpnhub "+line+"' "+strconv.Itoa(len("vpnhub "+line))+").CompletionMatches | ForEach-Object CompletionText")
	command.Env = usualEnv()
	out, err := command.CombinedOutput()
	if err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	return strings.Fields(string(out))
}

func loseDNS(*testing.T) bool { return false }

var wireguard = filepath.Join(os.Getenv("ProgramFiles"), "WireGuard", "wireguard.exe")

// allTraffic is two halves: with 0.0.0.0/0 WireGuard for Windows blocks what goes past it, ours too
const allTraffic = "0.0.0.0/1, 128.0.0.0/1"

func companyOn(t *testing.T, c *company, networks, zone string) {
	t.Helper()
	run(t, wireguard, "/installtunnelservice", c.settings(t, true, networks, zone))
	time.Sleep(4 * time.Second)
}

func companyOff(*testing.T) {
	_ = output(wireguard, "/uninstalltunnelservice", companyCard)
	for range 30 { // it does not take the same tunnel again before Windows has removed the old one
		if exec.Command("sc.exe", "query", "WireGuardTunnel$"+companyCard).Run() != nil {
			break
		}
		time.Sleep(time.Second)
	}
	time.Sleep(4 * time.Second)
}

func nameRule(t *testing.T, zone string, add bool) bool {
	t.Helper()
	command := "Get-DnsClientNrptRule | Where-Object Comment -eq trial | Remove-DnsClientNrptRule -Force"
	if add {
		command = "Add-DnsClientNrptRule -Namespace ." + zone + " -NameServers " + companyDNS + " -Comment trial"
	}
	run(t, "powershell", "-NoProfile", "-Command", command+"; Clear-DnsClientCache")
	return true
}

// next uses what is next to the clock, see menu.ps1.
func next(t *testing.T, what string, args ...string) string {
	t.Helper()
	out, err := powershell("menu.ps1", append([]string{what}, args...)...)
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", what, args, err, out)
	}
	return string(out)
}

func otherProgram() *exec.Cmd {
	command := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "menu.ps1", "hold")
	command.Env = usualEnv()
	return command
}

// how to press which button of a message; an old one is in the list of messages
var messageButtons = [][2]string{{"button", "Сменить город"}, {"button", "Выключить"}, {"center", "Выключить"}}

func secondLanguage(*testing.T, bool) bool { return false }
