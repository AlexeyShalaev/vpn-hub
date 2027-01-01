//go:build trial

package trial

import (
	"fmt"
	"math/bits"
	"net"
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
	"golang.org/x/sys/windows/svc/mgr"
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
	direct, settings, mainButton = "258,418", "314,61", "178,553"
	pauseButton, shortPause      = "266,61", "178,457"
	ownPause                     = "178,551" // the button of the next sheet is there too
	appPart, hotkeyRow           = "178,457", "178,261"
	confirm, proceed, back       = "178,497", "178,553", "36,57"
	banks                        = "286,327"
	updateButton, updateConfirm  = "218,61", "247,404"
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

func stopService(t *testing.T) {
	t.Helper()
	run(t, "sc.exe", "stop", "VPNHub")
	for range 20 {
		if strings.Contains(output("sc.exe", "query", "VPNHub"), "STOPPED") {
			break
		}
		time.Sleep(time.Second)
	}
}

func startService(t *testing.T) {
	t.Helper()
	run(t, "sc.exe", "start", "VPNHub")
	time.Sleep(time.Second)
}

var asAdministrator = []string{helperPath}

func closeAtStart(*testing.T) {} // Windows keeps the rules, nothing has to happen

func rulesLeft() string {
	file := filepath.Join(os.TempDir(), "filters.xml")
	_ = output("netsh", "wfp", "show", "filters", "file="+file)
	text, err := os.ReadFile(file)
	if err != nil {
		return err.Error()
	}
	if strings.Contains(string(text), "no internet without the VPN") {
		return "filters"
	}
	return ""
}

func addIPv6(t *testing.T, card *net.Interface) {
	t.Helper()
	index := fmt.Sprint(card.Index)
	run(t, "netsh", "interface", "ipv6", "add", "address", index, "2001:db8:1::2/64", "store=active")
	run(t, "netsh", "interface", "ipv6", "add", "neighbors", index, "2001:db8:1::1", "02-00-00-00-00-01")
	run(t, "netsh", "interface", "ipv6", "add", "route", "2001:db8:9::/64", index, "2001:db8:1::1", "store=active")
}

func knockLikeApple(*testing.T) {}

// sendFromOurAddress sends what Windows sends when the interface of the VPN is gone together with the service: packets
// that have its address leave through the ordinary card. That lasts for milliseconds, so here the computer itself has the
// address, on its loopback interface: another address on the card would cost it the ones from DHCP.
func sendFromOurAddress(t *testing.T, card *net.Interface, to string) {
	t.Helper()
	const loopback = "1"
	both := []string{loopback, fmt.Sprint(card.Index)}
	for _, one := range both { // a packet may leave through a card that does not have its address
		run(t, "netsh", "interface", "ipv4", "set", "interface", one, "weakhostsend=enabled", "store=active")
	}
	for _, from := range []string{"172.19.0.1", strange} {
		run(t, "netsh", "interface", "ipv4", "add", "address", loopback, from, "255.255.255.255", "store=active", "skipassource=true")
		dialer, sent := net.Dialer{LocalAddr: &net.UDPAddr{IP: net.ParseIP(from)}}, 0
		for range 20 { // Windows looks first whether somebody else has the address
			if conn, err := dialer.Dial("udp4", to); err == nil {
				if _, err = conn.Write([]byte("stray")); err == nil {
					sent++
				}
				conn.Close()
			}
			time.Sleep(300 * time.Millisecond)
		}
		t.Logf("sent from %s: %d", from, sent)
		run(t, "netsh", "interface", "ipv4", "delete", "address", loopback, from, "store=active")
	}
	for _, one := range both {
		run(t, "netsh", "interface", "ipv4", "set", "interface", one, "weakhostsend=disabled", "store=active")
	}
}

// watchCard gives the text of what has gone through the card.
func watchCard(t *testing.T, card *net.Interface) (seen func() string) {
	t.Helper()
	list := output("pktmon", "list")
	args := []string{"start", "--capture", "--pkt-size", "0", "--comp"}
	address := strings.ToUpper(strings.ReplaceAll(card.HardwareAddr.String(), ":", "-"))
	for line := range strings.Lines(list) { // the interface of the VPN is not among them
		if fields := strings.Fields(line); len(fields) > 1 && fields[1] == address {
			args = append(args, fields[0])
		}
	}
	if args[len(args)-1] == "--comp" {
		t.Fatal("no such card:", address, list)
	}
	_ = output("pktmon", "stop")
	_ = output("pktmon", "filter", "remove")
	for _, what := range [][]string{{"-i", nobody}, {"-i", nobody6}, {"-i", "8.8.8.8"}, {"-i", farServer}, {"-p", "53"}, {"-p", "9998"}} {
		run(t, "pktmon", append([]string{"filter", "add", "trial"}, what...)...)
	}
	file := filepath.Join(t.TempDir(), "card")
	run(t, "pktmon", append(args, "--file-name", file+".etl")...)
	return func() string {
		_ = output("pktmon", "stop")
		_ = output("pktmon", "etl2txt", file+".etl", "--out", file+".txt")
		text, err := os.ReadFile(file + ".txt")
		if err != nil {
			t.Error(err)
		}
		return strings.ReplaceAll(string(text), "\x00", "") // it is UTF-16
	}
}

func replaceService(t *testing.T, file string) {
	t.Helper()
	stopService(t)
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
			if firewallKnowsUs() {
				t.Error("the rule of the firewall stays after the app")
			}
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

// takeAddress gives another interface what Hyper-V, WSL and Docker sometimes choose for theirs.
func takeAddress(t *testing.T) (free func()) {
	t.Helper()
	const card = "Loopback Pseudo-Interface 1"
	run(t, "netsh", "interface", "ipv4", "add", "address", card, "172.19.0.1", "255.255.240.0")
	return func() { _ = output("netsh", "interface", "ipv4", "delete", "address", card, "172.19.0.1") }
}

func leaveCard(*testing.T) func() { return nil }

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
	settings := c.settings(t, true, networks, zone)
	for range 5 { // Windows may still be removing the one before
		if exec.Command(wireguard, "/installtunnelservice", settings).Run() == nil {
			time.Sleep(4 * time.Second)
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatal("the other VPN does not start")
}

// companyAsUsual is a file for the whole internet: WireGuard closes everything that goes past it.
func companyAsUsual(t *testing.T, c *company) {
	t.Helper()
	companyOn(t, c, "0.0.0.0/0", "")
}

// companyStays tells whether the tunnel still starts with the computer.
func companyStays(*testing.T) bool {
	return strings.Contains(output("sc.exe", "qc", "WireGuardTunnel$"+companyCard), "AUTO_START")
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

const amneziaService = "AmneziaWGTunnel$AmneziaVPN"

// amneziaOn starts the tunnel of AmneziaVPN with the service that its program makes. The window cannot be asked for it.
func amneziaOn(t *testing.T, c *company) {
	t.Helper()
	settings, err := os.ReadFile(c.settings(t, true, allTraffic, ""))
	must(t, err)
	services, err := mgr.Connect()
	must(t, err)
	defer services.Disconnect()
	service, err := services.CreateService(amneziaService, `C:\Program Files\AmneziaVPN\AmneziaVPN-service.exe`,
		mgr.Config{StartType: mgr.StartManual, Dependencies: []string{"Nsi", "TcpIp"}, SidType: windows.SERVICE_SID_TYPE_UNRESTRICTED},
		"tunneldaemon", string(settings))
	must(t, err)
	defer service.Close()
	must(t, service.Start())
	time.Sleep(4 * time.Second)
}

func amneziaOff(*testing.T) {
	_ = output("sc.exe", "stop", amneziaService)
	time.Sleep(3 * time.Second)
	_ = output("sc.exe", "delete", amneziaService)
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
	if err != nil && what == "pick" && strings.Contains(string(out), "no line") { // the menu went away while it was read
		t.Logf("the menu once more:\n%s", out)
		out, err = powershell("menu.ps1", append([]string{what}, args...)...)
	}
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

func setClock(t *testing.T, to time.Time) {
	t.Helper()
	run(t, "powershell", "-NoProfile", "-Command", fmt.Sprintf("Set-Date ([DateTimeOffset]::FromUnixTimeSeconds(%d).LocalDateTime)", to.Unix()))
}
