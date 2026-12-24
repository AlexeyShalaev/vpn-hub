//go:build trial && !phone

package trial

import (
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const (
	helperPath = "/opt/vpn-hub/vpnhub-service"
	service    = "vpn-hub.service"
	data       = "/var/lib/vpnhub"
	curlID     = "/usr/bin/curl"
	names      = "vpnhub|vpn-hub"
	// places in the window
	direct, settings, mainButton = "250,379", "306,30", "170,521"
	confirm, proceed, back       = "170,465", "170,521", "28,26"
	updateButton, updateConfirm  = "235,30", "239,372"
)

var everything = []string{
	"/opt/vpn-hub", data, "/run/vpnhub", "/usr/bin/vpn-hub", "/usr/lib/systemd/system/" + service,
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
	must(t, command.Start())
	go func() { _ = command.Wait() }()
}

func trust(t *testing.T, authority string) bool {
	t.Helper()
	run(t, "sudo", "cp", authority, "/usr/local/share/ca-certificates/vpnhub-trial.crt")
	run(t, "sudo", "update-ca-certificates")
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

func setupLog() string { return output("journalctl", "--no-pager", "-u", "vpn-hub-update") }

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
	t.Log(run(t, "python3", "panel.py", "click", "Открыть|Open"))
	time.Sleep(2 * time.Second)
	shot(t, "6-from-the-icon")
	run(t, "python3", "panel.py", "click", "Закрыть приложение|Close the app")
	time.Sleep(2 * time.Second)
	if programRuns() {
		t.Error("still runs")
		killProgram(t)
	}
}

func loseDNS(t *testing.T) bool {
	t.Helper()
	run(t, "sudo", "resolvectl", "revert", "vpnhub")
	return true
}

func updateWhileFilesAreRead(*testing.T) bool { return false }
