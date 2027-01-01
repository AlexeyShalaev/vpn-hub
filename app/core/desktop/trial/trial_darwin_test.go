//go:build trial

package trial

import (
	"fmt"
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
	direct, settings, mainButton = "250,418", "306,62", "170,553"
	pauseButton, shortPause      = "258,62", "170,457"
	ownPause                     = "170,551" // the button of the next sheet is there too
	appPart, hotkeyRow           = "170,457", "170,261"
	confirm, proceed, back       = "170,497", "170,553", "28,58"
	banks                        = "278,327"
	updateButton, updateConfirm  = "210,62", "239,404"
)

var everything = []string{
	"/Applications/VPN Hub.app", service, data, "/var/run/vpnhub.sock", "/var/run/vpnhub-widget.sock", commandPath,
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

func stopService(t *testing.T) {
	t.Helper()
	run(t, "sudo", "launchctl", "bootout", "system/"+id+".service")
	time.Sleep(time.Second)
}

func startService(t *testing.T) {
	t.Helper()
	run(t, "sudo", "launchctl", "bootstrap", "system", "/Library/LaunchDaemons/"+id+".service.plist")
	time.Sleep(time.Second)
}

var asAdministrator = []string{"sudo", service}

func closeAtStart(*testing.T) {} // a Mac keeps no rules, the service brings them

func rulesLeft() string {
	return output("sh", "-c", "sudo pfctl -a com.apple/vpnhub -s rules 2>/dev/null; ls /var/run/vpnhub.pf 2>/dev/null")
}

func addIPv6(t *testing.T, card *net.Interface) {
	t.Helper()
	run(t, "sudo", "ifconfig", card.Name, "inet6", "2001:db8:1::2", "prefixlen", "64", "alias")
	run(t, "sudo", "ndp", "-s", "2001:db8:1::1", "2:0:0:0:0:1")
	run(t, "sudo", "route", "-n", "add", "-inet6", "-net", "2001:db8:9::", "-prefixlen", "64", "2001:db8:1::1")
}

// knockLikeApple starts knock.swift.
func knockLikeApple(t *testing.T) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "knock")
	run(t, "swiftc", "-o", file, "knock.swift")
	command := exec.Command(file, noApple)
	must(t, command.Start())
	t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
	traces["a program of macOS"] = "> " + noApple
}

func sendFromOurAddress(*testing.T, *net.Interface, string) {}

// watchCard gives the text of what has gone through the card.
func watchCard(t *testing.T, card *net.Interface) (seen func() string) {
	t.Helper()
	command := exec.Command("sudo", "tcpdump", "-i", card.Name, "-n", "-l", "-s", "0", "host", nobody, "or", "host", noApple, "or", "host", "8.8.8.8", "or", "host", nobody6,
		"or", "host", farServer, "or", "port", "53", "or", "port", "9998")
	text := &strings.Builder{}
	command.Stdout = text
	must(t, command.Start())
	return func() string {
		_ = output("sudo", "pkill", "-INT", "-x", "tcpdump")
		_ = command.Wait()
		return text.String()
	}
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

// takeAddress gives another interface the address of ours.
func takeAddress(t *testing.T) (free func()) {
	t.Helper()
	run(t, "sudo", "ifconfig", "lo0", "alias", "172.19.0.1", "netmask", "255.255.0.0")
	return func() { _ = output("sudo", "ifconfig", "lo0", "-alias", "172.19.0.1") }
}

// leaveCard makes what a service leaves when another program still holds its interface: the address and the routes.
func leaveCard(t *testing.T) (goes func()) {
	t.Helper()
	const card = "utun78"
	wg(t, brew+"/wireguard-go", card)
	wg(t, "ifconfig", card, "inet", "172.19.0.1/30", "172.19.0.1", "up")
	wg(t, "route", "-q", "-n", "add", "-inet", "1.0.0.0/8", "172.19.0.1")
	return func() { _ = output("sudo", "rm", "-f", "/var/run/wireguard/"+card+".sock") } // the program ends without it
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
	wg(t, "sh", "-c", "echo "+companyMac+" > "+companyNote) // as wg-quick does it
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
	_ = output("sudo", "rm", "-f", "/var/run/wireguard/"+companyMac+".sock", companyNote) // the program ends without it
	time.Sleep(time.Second)
}

const companyNote = "/var/run/wireguard/" + companyCard + ".name"

// companyAsUsual is nothing more here: when wg-quick goes, it removes the route to its server, and that is this very Mac.
func companyAsUsual(t *testing.T, _ *company) {
	t.Skip("wg-quick would take the way to this Mac itself away")
}

func companyStays(*testing.T) bool { return true }

// amneziaOn starts the part of AmneziaVPN that holds its card, as its service does. The window cannot be asked for it.
func amneziaOn(t *testing.T, _ *company) {
	t.Helper()
	wg(t, "/Applications/AmneziaVPN.app/Contents/MacOS/amneziawg-go", amneziaCard)
	wg(t, "ifconfig", amneziaCard, "inet", "10.79.0.2/32", "10.79.0.2", "mtu", "1280", "up")
	for _, network := range []string{"0.0.0.0/1", "128.0.0.0/1"} {
		wg(t, "route", "-q", "-n", "add", "-inet", network, "-interface", amneziaCard)
	}
}

// amneziaOff also closes the window, which its installer opens, and the question of macOS about it: it would stay above
// our window in the trials after this one.
func amneziaOff(*testing.T) {
	_ = output("sudo", "pkill", "-f", "amneziawg-go "+amneziaCard)
	_ = output("pkill", "-x", "AmneziaVPN")
	_ = output("pkill", "-x", "UserNotificationCenter")
}

const amneziaCard = "utun88"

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

func setClock(t *testing.T, to time.Time) {
	t.Helper()
	run(t, "sudo", "date", "-f", "%s", fmt.Sprint(to.Unix()))
}
