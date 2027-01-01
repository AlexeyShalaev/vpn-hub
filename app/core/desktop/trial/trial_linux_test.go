//go:build trial && !phone

package trial

import (
	"bufio"
	"fmt"
	"io"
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
	helperPath  = "/opt/vpn-hub/vpnhub-service"
	commandPath = "/usr/bin/vpnhub"
	nowhere     = "/dev/null"
	service     = "vpn-hub.service"
	data        = "/var/lib/vpnhub"
	curlID      = "/usr/bin/curl"
	names       = "vpnhub|vpn-hub"
	// places in the window
	direct, settings, mainButton = "250,386", "306,30", "170,521"
	pauseButton, shortPause      = "258,30", "170,425"
	ownPause                     = "170,519" // the button of the next sheet is there too
	appPart, hotkeyRow           = "170,425", "170,229"
	confirm, proceed, back       = "170,465", "170,521", "28,26"
	banks                        = "278,295"
	updateButton, updateConfirm  = "210,30", "239,372"
)

var everything = []string{
	"/opt/vpn-hub", data, "/run/vpnhub", "/usr/bin/vpn-hub", commandPath, "/usr/lib/systemd/system/" + service,
	"/usr/share/applications/io.github.alexeyshalaev.vpnhub.desktop", "/etc/xdg/autostart/io.github.alexeyshalaev.vpnhub.desktop",
}

func bindTo(fd uintptr, card int) error {
	found, err := net.InterfaceByIndex(card)
	if err != nil {
		return err
	}
	return unix.BindToDevice(int(fd), found.Name)
}

func shot(t *testing.T, name string, clicks ...string) {
	t.Helper()
	out, err := exec.Command("bash", append([]string{"shot_linux.sh", name}, clicks...)...).CombinedOutput()
	if err != nil {
		t.Errorf("shot %s: %v\n%s", name, err, out)
	}
}

func openLink(t *testing.T, link string) {
	t.Helper()
	launch(t, "xdg-open", link)
	time.Sleep(3 * time.Second)
}

// launch does not wait: the program stays open.
func launch(t *testing.T, name string, args ...string) {
	t.Helper()
	command := exec.Command(name, args...)
	if said, err := os.OpenFile(filepath.Join(os.Getenv("SHOTS"), "program.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		defer said.Close()
		command.Stdout, command.Stderr = said, said
	}
	must(t, command.Start())
	go func() { _ = command.Wait() }()
}

func trust(t *testing.T, authority string) bool {
	t.Helper()
	for _, place := range [][2]string{ // Fedora, openSUSE, Debian
		{"/etc/pki/ca-trust/source/anchors", "update-ca-trust"}, {"/etc/pki/trust/anchors", "update-ca-certificates"},
		{"/usr/local/share/ca-certificates", "update-ca-certificates"},
	} {
		if _, err := os.Stat(place[0]); err == nil {
			run(t, "sudo", "cp", authority, place[0]+"/vpnhub-trial.crt")
			run(t, "sudo", place[1])
			break
		}
	}
	run(t, "sudo", "systemctl", "restart", service) // it has read the old list already
	time.Sleep(time.Second)
	return true
}

func startWindow(t *testing.T) {
	t.Helper()
	launch(t, "vpn-hub")
	time.Sleep(6 * time.Second)
	// the first start on a busy machine takes longer
	for started := time.Now(); exec.Command("xdotool", "search", "--onlyvisible", "--name", "^VPN Hub$").Run() != nil; time.Sleep(time.Second) {
		if time.Since(started) > 30*time.Second {
			t.Fatal("the window does not open")
		}
	}
}

func closeWindow(t *testing.T) {
	t.Helper()
	run(t, "wmctrl", "-c", "VPN Hub")
	time.Sleep(time.Second)
}

func programRuns() bool { return exec.Command("pgrep", "-x", names).Run() == nil }

func killProgram(t *testing.T) {
	t.Helper()
	run(t, "pkill", "-9", "-x", names)
	time.Sleep(time.Second)
}

func killService(t *testing.T) {
	t.Helper()
	run(t, "sudo", "systemctl", "kill", "-s", "SIGKILL", service)
}

func replaceService(t *testing.T, file string) {
	t.Helper()
	run(t, "sudo", "install", "-m", "755", file, helperPath+".new")
	run(t, "sudo", "mv", helperPath+".new", helperPath)
	run(t, "sudo", "systemctl", "restart", service)
}

func stopService(t *testing.T) { t.Helper(); run(t, "sudo", "systemctl", "stop", service) }
func startService(t *testing.T) {
	t.Helper()
	run(t, "sudo", "systemctl", "start", service)
	time.Sleep(time.Second)
}

var asAdministrator = []string{"sudo", helperPath}

// closeAtStart does what a start of the computer does: the rules are gone, and there is no service yet.
func closeAtStart(t *testing.T) {
	t.Helper()
	run(t, "sudo", "sh", "-c", "nft delete table inet vpnhub && systemctl restart vpn-hub-lock.service")
}

func rulesLeft() string { return output("sh", "-c", "sudo nft list tables | grep vpnhub") }

func addIPv6(t *testing.T, card *net.Interface) {
	t.Helper()
	run(t, "sudo", "ip", "-6", "address", "add", "2001:db8:1::2/64", "dev", card.Name, "nodad")
	run(t, "sudo", "ip", "-6", "neighbour", "add", "2001:db8:1::1", "lladdr", "02:00:00:00:00:01", "dev", card.Name)
	run(t, "sudo", "ip", "-6", "route", "add", "2001:db8:9::/64", "via", "2001:db8:1::1", "dev", card.Name)
}

func knockLikeApple(*testing.T) {}

func sendFromOurAddress(*testing.T, *net.Interface, string) {}

// watchCard gives the text of what has gone through the card.
func watchCard(t *testing.T, card *net.Interface) (seen func() string) {
	t.Helper()
	command := exec.Command("sudo", "tcpdump", "-i", card.Name, "-n", "-l", "-s", "0", "host", nobody, "or", "host", "8.8.8.8", "or", "host", nobody6,
		"or", "host", farServer, "or", "port", "53", "or", "port", "9998")
	text := &strings.Builder{}
	command.Stdout = text
	says, err := command.StderrPipe()
	must(t, err)
	must(t, command.Start())
	// sudo looks for the name of the computer first, that takes ten seconds while the DNS is closed
	for lines := bufio.NewScanner(says); lines.Scan() && !strings.Contains(lines.Text(), "listening on"); {
	}
	go func() { _, _ = io.Copy(io.Discard, says) }()
	return func() string {
		_ = output("sudo", "pkill", "-INT", "-x", "tcpdump")
		_ = command.Wait()
		return text.String()
	}
}

func setupLog() string { return output("sudo", "journalctl", "--no-pager", "-u", "vpn-hub-update") }

func serviceExists() bool { return exec.Command("systemctl", "cat", service).Run() == nil }

func serviceLog() string {
	return output("sudo", "cat", data+"/service.log") + output("systemctl", "status", service)
}

func loseNetwork(t *testing.T, card int) {
	t.Helper()
	found, err := net.InterfaceByIndex(card)
	must(t, err)
	run(t, "sudo", "ip", "link", "set", found.Name, "down")
	time.Sleep(8 * time.Second)
	run(t, "sudo", "ip", "link", "set", found.Name, "up")
	_ = output("sudo", "networkctl", "reconfigure", found.Name)
}

func network() string {
	return output("resolvectl", "status") + output("ip", "rule") + output("ip", "route", "show", "table", "all")
}

func setup(t *testing.T) {
	t.Helper()
	run(t, "sudo", "dpkg", "-i", os.Getenv("SETUP"))
	untilItListens()
}

// untilItListens waits for the service: the installer does not, the window does.
func untilItListens() {
	for range 50 {
		if conn, err := net.Dial("unix", "/run/vpnhub/service.sock"); err == nil {
			conn.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func remove(t *testing.T) {
	t.Helper()
	run(t, "sudo", "apt-get", "remove", "-y", "vpn-hub")
}

// The test itself runs without rights here.
func asOrdinaryPerson(t *testing.T) string {
	t.Helper()
	const question = `{"id": 1, "method": "device"}` + "\n"
	command := exec.Command(helperPath, "bridge")
	command.Stdin = strings.NewReader(question)
	out, err := command.CombinedOutput()
	must(t, err)
	command = exec.Command("sudo", "-u", "www-data", helperPath, "bridge") // the account of some service
	command.Stdin = strings.NewReader(question)
	if other, _ := command.CombinedOutput(); strings.Contains(string(other), `"version"`) {
		t.Error("the switch is open for services: ", string(other))
	}
	if said := output("sudo", "-u", "www-data", commandPath); !strings.HasPrefix(said, "vpnhub: ") {
		t.Error("the terminal of a service: ", said)
	}
	out = append(out, terminal(t, 0, "--json")...)
	if _, err := os.ReadDir(data); err != nil {
		return string(out) + "STORE CLOSED"
	}
	return string(out)
}

// TestIcon uses the icon in the panel like a person does. It runs before the test that removes the app.
func TestIcon(t *testing.T) {
	launch(t, "/opt/vpn-hub/vpnhub", "--tray")
	time.Sleep(6 * time.Second)
	if out, _ := exec.Command("xdotool", "search", "--onlyvisible", "--name", "^VPN Hub$").Output(); len(out) > 0 {
		t.Error("a start with the computer must not open the window")
	}
	t.Log(run(t, "python3", "panel.py", "click", "Открыть VPN Hub|Open VPN Hub"))
	time.Sleep(2 * time.Second)
	shot(t, "6-from-the-icon")
	run(t, "python3", "panel.py", "click", "Выйти|Quit")
	time.Sleep(2 * time.Second)
	if programRuns() {
		t.Error("still runs")
		killProgram(t)
	}
}

// takeAddress makes what Docker makes for a network of its own.
func takeAddress(t *testing.T) (free func()) {
	t.Helper()
	const card = "br-other"
	run(t, "sudo", "ip", "link", "add", card, "type", "dummy")
	run(t, "sudo", "ip", "address", "add", "172.19.0.1/16", "dev", card)
	run(t, "sudo", "ip", "link", "set", card, "up")
	return func() { _ = output("sudo", "ip", "link", "delete", card) }
}

func leaveCard(*testing.T) func() { return nil }

func inPath(*testing.T) bool {
	found, err := exec.LookPath("vpnhub")
	return err == nil && found == commandPath
}

func completed(t *testing.T, line string) []string {
	t.Helper()
	return strings.Fields(output("bash", "-c", `eval "$(vpnhub completion bash)"
		COMP_WORDS=(vpnhub `+line+`); COMP_CWORD=$((${#COMP_WORDS[@]} - 1)); _vpnhub; echo "${COMPREPLY[@]}"`))
}

func loseDNS(t *testing.T) bool {
	t.Helper()
	run(t, "sudo", "resolvectl", "revert", "vpnhub")
	return true
}

func updateWhileFilesAreRead(*testing.T) bool { return false }

const allTraffic = "0.0.0.0/0"

func companyOn(t *testing.T, c *company, networks, zone string) {
	t.Helper()
	wg(t, "ip", "link", "add", companyCard, "type", "wireguard")
	// where people keep it: since Ubuntu 26.04 AppArmor lets wg read no other folder
	wg(t, "install", "-D", "-m", "600", c.settings(t, false, networks, zone), companyFile)
	wg(t, "wg", "setconf", companyCard, companyFile)
	wg(t, "ip", "address", "add", "10.77.0.2/32", "dev", companyCard)
	wg(t, "ip", "link", "set", companyCard, "mtu", "1280", "up")
	wg(t, "ip", "route", "add", "10.78.0.0/24", "dev", companyCard)
	if networks == "0.0.0.0/0" { // as wg-quick does it
		wg(t, "ip", "route", "add", "0.0.0.0/0", "dev", companyCard, "table", "51820")
		wg(t, "ip", "rule", "add", "not", "fwmark", "51820", "table", "51820")
	} else {
		wg(t, "ip", "route", "add", networks, "dev", companyCard)
	}
	if exec.Command("resolvectl", "status").Run() != nil { // one list of servers for everything, the VPN puts its own first
		if usualNames == nil {
			usualNames, _ = os.ReadFile("/etc/resolv.conf")
		}
		names := "nameserver " + companyDNS + "\n"
		if zone != "" {
			names += "search " + zone + "\n"
		}
		must(t, os.WriteFile("/etc/resolv.conf", append([]byte(names), usualNames...), 0o644))
		return
	}
	wg(t, "resolvectl", "dns", companyCard, companyDNS)
	if zone != "" {
		wg(t, "resolvectl", "domain", companyCard, "~"+zone)
	}
}

const companyFile = "/etc/wireguard/" + companyCard + ".conf"

var usualNames []byte // what /etc/resolv.conf was

// companyAsUsual turns it on the way people do, without the DNS server, which needs one more program.
func companyAsUsual(t *testing.T, c *company) {
	t.Helper()
	file := c.settings(t, true, allTraffic, "")
	wg(t, "sed", "-i", "/^DNS/d", file)
	wg(t, "install", "-D", "-m", "600", file, companyFile)
	wg(t, "systemctl", "start", "wg-quick@"+companyCard)
}

func companyStays(*testing.T) bool {
	return exec.Command("sudo", "test", "-s", companyFile).Run() == nil
}

func companyOff(*testing.T) {
	if usualNames != nil {
		_ = os.WriteFile("/etc/resolv.conf", usualNames, 0o644)
	}
	_ = output("sudo", "systemctl", "stop", "wg-quick@"+companyCard)
	_ = output("sudo", "ip", "link", "del", companyCard)
	_ = output("sudo", "rm", "-f", companyFile)
	_ = output("sudo", "ip", "rule", "del", "not", "fwmark", "51820", "table", "51820")
}

// amneziaOn starts the part of AmneziaVPN that holds its card, as its service does. The window cannot be asked for it.
func amneziaOn(t *testing.T, _ *company) {
	t.Helper()
	wg(t, "/opt/AmneziaVPN/bin/amneziawg-go", "amn0")
	wg(t, "ip", "address", "add", "10.79.0.2/32", "dev", "amn0")
	wg(t, "ip", "link", "set", "amn0", "mtu", "1280", "up")
	for _, network := range []string{"0.0.0.0/1", "128.0.0.0/1"} {
		wg(t, "ip", "route", "add", network, "dev", "amn0")
	}
}

func amneziaOff(*testing.T) { _ = output("sudo", "pkill", "-f", "amneziawg-go amn0") }

func nameRule(*testing.T, string, bool) bool { return false }

// next uses what is next to the clock, see panel.py.
func next(t *testing.T, what string, args ...string) string {
	t.Helper()
	switch what {
	case "press":
		return run(t, "xdotool", "key", "ctrl+alt+v")
	case "screen":
		return run(t, "import", "-window", "root", filepath.Join(os.Getenv("SHOTS"), args[0]+".png"))
	case "loud", "allow", "quiet":
		return ""
	case "button":
		return run(t, "bash", "message_linux.sh", "button", args[0], args[1])
	}
	return run(t, "python3", append([]string{"panel.py", what}, args...)...)
}

func otherProgram() *exec.Cmd { return exec.Command("python3", "panel.py", "hold") }

var messageButtons = [][2]string{{"button", "Сменить город"}, {"button", "Выключить"}}

// secondLanguage switches the keyboard to Russian and back.
func secondLanguage(t *testing.T, on bool) bool {
	t.Helper()
	if on {
		run(t, "setxkbmap", "-layout", "us,ru")
		run(t, "python3", "panel.py", "language", "1")
	} else {
		run(t, "setxkbmap", "-layout", "us")
	}
	return true
}

func setClock(t *testing.T, to time.Time) {
	t.Helper()
	run(t, "sudo", "date", "-s", fmt.Sprintf("@%d", to.Unix()))
}
