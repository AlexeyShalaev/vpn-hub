//go:build trial

package trial

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const (
	id          = "io.github.alexeyshalaev.vpnhub"
	helperPath  = "/Applications/VPN Hub.app/Contents/MacOS/vpnhub-service"
	commandPath = "/usr/local/bin/vpnhub"
	nowhere     = "/dev/null"
	service     = "/Library/PrivilegedHelperTools/vpn-hub-service"
	data        = "/Library/Application Support/VPN Hub"
	curlID      = "curl"
	// places in the window
	direct, settings, mainButton = "250,411", "306,62", "170,553"
	hotkeyRow                    = "170,407"
	confirm, proceed, back       = "170,497", "170,553", "28,58"
	banks                        = "278,441"
	updateButton, updateConfirm  = "235,62", "239,404"
)

var everything = []string{
	"/Applications/VPN Hub.app", service, data, "/var/run/vpnhub.sock", commandPath,
	"/Library/LaunchDaemons/" + id + ".service.plist", "/Library/LaunchAgents/" + id + ".tray.plist",
}

func bindTo(fd uintptr, card int) error {
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, card)
}

func shot(t *testing.T, name string, clicks ...string) {
	t.Helper()
	out, err := exec.Command("bash", append([]string{"shot.sh", name}, clicks...)...).CombinedOutput()
	if err != nil {
		t.Errorf("shot %s: %v\n%s", name, err, out)
		_ = exec.Command("screencapture", "-x", filepath.Join(os.Getenv("SHOTS"), "failed-"+name+".png")).Run() // the whole screen
	}
}

func openLink(t *testing.T, link string) {
	t.Helper()
	run(t, "open", link)
	time.Sleep(3 * time.Second)
}

// Newer versions of macOS want a person in front of the screen for this.
func trust(t *testing.T, authority string) bool {
	t.Helper()
	out, err := exec.Command("sudo", "-n", "security", "add-trusted-cert", "-d", "-r", "trustRoot", "-k", "/Library/Keychains/System.keychain", authority).CombinedOutput()
	if err != nil {
		t.Logf("the window is tried without a hub: %v %s", err, out)
	}
	return err == nil
}

func startWindow(t *testing.T) {
	t.Helper()
	run(t, "open", "/Applications/VPN Hub.app")
	time.Sleep(6 * time.Second)
}

func closeWindow(t *testing.T) {
	t.Helper()
	run(t, "osascript", "-e", `tell application "System Events" to tell process "VPN Hub" to click button 1 of window 1`)
	time.Sleep(time.Second)
}

func programRuns() bool { return exec.Command("pgrep", "-x", "VPN Hub").Run() == nil }

func killProgram(t *testing.T) {
	t.Helper()
	run(t, "pkill", "-9", "-x", "VPN Hub")
	time.Sleep(time.Second)
}

func killService(t *testing.T) {
	t.Helper()
	run(t, "sudo", "launchctl", "kill", "SIGKILL", "system/"+id+".service")
}

func replaceService(t *testing.T, file string) {
	t.Helper()
	run(t, "sudo", "cp", file, service+".new")
	run(t, "sudo", "mv", service+".new", service)
	run(t, "sudo", "launchctl", "kickstart", "-k", "system/"+id+".service")
	time.Sleep(3 * time.Second)
}

func setupLog() string { return output("sudo", "cat", data+"/update/setup.log") }

func serviceExists() bool {
	return exec.Command("sudo", "launchctl", "print", "system/"+id+".service").Run() == nil
}

func serviceLog() string {
	text, _ := exec.Command("sudo", "cat", data+"/service.log").Output()
	return string(text)
}

func loseNetwork(t *testing.T, card int) {
	t.Helper()
	found, err := net.InterfaceByIndex(card)
	must(t, err)
	run(t, "sudo", "ifconfig", found.Name, "down")
	time.Sleep(8 * time.Second)
	run(t, "sudo", "ifconfig", found.Name, "up")
}

func network() string { return output("scutil", "--dns") + output("netstat", "-rn", "-f", "inet") }

func setup(t *testing.T) {
	t.Helper()
	run(t, "sudo", "installer", "-pkg", os.Getenv("SETUP"), "-target", "/")
}

func remove(t *testing.T) {
	t.Helper()
	run(t, "sudo", service, "uninstall")
}

// The test itself runs without rights here.
func asOrdinaryPerson(t *testing.T) string {
	t.Helper()
	command := exec.Command(helperPath, "bridge")
	command.Stdin = strings.NewReader(`{"id": 1, "method": "device"}` + "\n")
	out, err := command.CombinedOutput()
	must(t, err)
	out = append(out, terminal(t, 0, "--json")...)
	if _, err := os.ReadDir(data); err != nil {
		return string(out) + "STORE CLOSED"
	}
	return string(out)
}

func inPath(*testing.T) bool {
	found, err := exec.LookPath("vpnhub")
	return err == nil && found == commandPath
}

func completed(t *testing.T, line string) []string {
	t.Helper()
	return strings.Fields(output("bash", "-c", `eval "$(vpnhub completion bash)"
		COMP_WORDS=(vpnhub `+line+`); COMP_CWORD=$((${#COMP_WORDS[@]} - 1)); _vpnhub; echo "${COMPREPLY[@]}"`))
}

func loseDNS(*testing.T) bool { return false }

func updateWhileFilesAreRead(*testing.T) bool { return false }

const companyMac = "utun77"

const allTraffic = "0.0.0.0/0"

func companyOn(t *testing.T, c *company, networks, zone string) {
	t.Helper()
	wg(t, brew+"/wireguard-go", companyMac)
	wg(t, brew+"/wg", "setconf", companyMac, c.settings(t, false, networks, zone))
	wg(t, "ifconfig", companyMac, "inet", "10.77.0.2/32", "10.77.0.2", "mtu", "1280", "up")
	routes := []string{networks, "10.78.0.0/24"}
	if networks == "0.0.0.0/0" { // as wg-quick does it
		routes = []string{"0.0.0.0/1", "128.0.0.0/1"}
	}
	for _, network := range routes {
		wg(t, "route", "-q", "-n", "add", "-inet", network, "-interface", companyMac)
	}
	// what the VPNs of a Mac tell the system
	if zone == "" { // wg-quick gives its server to all the usual cards
		for _, service := range services() {
			wg(t, "networksetup", "-setdnsservers", service, companyDNS)
		}
		return
	}
	tell(t, "d.init\nd.add ServerAddresses * "+companyDNS+"\nd.add InterfaceName "+companyMac+
		"\nd.add SupplementalMatchDomains * "+zone+"\nset State:/Network/Service/company/DNS\n"+
		"d.init\nd.add Addresses * 10.77.0.2\nd.add InterfaceName "+companyMac+"\nset State:/Network/Service/company/IPv4\n")
}

func services() (list []string) {
	for line := range strings.Lines(output("networksetup", "-listallnetworkservices")) {
		if line = strings.TrimSpace(line); line != "" && !strings.Contains(line, "*") {
			list = append(list, line)
		}
	}
	return list
}

func tell(t *testing.T, commands string) {
	t.Helper()
	command := exec.Command("sudo", "scutil")
	command.Stdin = strings.NewReader(commands + "quit\n")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func companyOff(t *testing.T) {
	t.Helper()
	tell(t, "remove State:/Network/Service/company/DNS\nremove State:/Network/Service/company/IPv4\n")
	for _, service := range services() {
		_ = output("sudo", "networksetup", "-setdnsservers", service, "empty")
	}
	_ = output("sudo", "rm", "-f", "/var/run/wireguard/"+companyMac+".sock") // the program ends without it
	time.Sleep(time.Second)
}

func nameRule(*testing.T, string, bool) bool { return false }

var brew = func() string {
	if _, err := os.Stat("/opt/homebrew/bin/wg"); err == nil {
		return "/opt/homebrew/bin"
	}
	return "/usr/local/bin"
}()

// next uses what is in the menu bar, see menu.sh.
func next(t *testing.T, what string, args ...string) string {
	t.Helper()
	return run(t, "bash", append([]string{"menu.sh", what}, args...)...)
}

func otherProgram() *exec.Cmd { return exec.Command("bash", "menu.sh", "hold") }

var messageButtons = [][2]string{{"button", "Сменить город"}, {"button", "Выключить"}}

func secondLanguage(*testing.T, bool) bool { return false }
