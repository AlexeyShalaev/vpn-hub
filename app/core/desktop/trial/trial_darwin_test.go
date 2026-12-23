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
	id         = "io.github.alexeyshalaev.vpnhub"
	helperPath = "/Applications/VPN Hub.app/Contents/MacOS/vpnhub-service"
	service    = "/Library/PrivilegedHelperTools/vpn-hub-service"
	data       = "/Library/Application Support/VPN Hub"
	curlID     = "curl"
	// places in the window
	pastTheVPN, settings, bigSwitch = "220,594", "400,60", "220,303"
	confirm, proceed, back          = "220,551", "220,607", "28,58"
	updateButton, updateConfirm     = "326,62", "330,429"
)

var everything = []string{
	"/Applications/VPN Hub.app", service, data, "/var/run/vpnhub.sock",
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
	if _, err := os.ReadDir(data); err != nil {
		return string(out) + "STORE CLOSED"
	}
	return string(out)
}

func loseDNS(*testing.T) bool { return false }

func updateWhileFilesAreRead(*testing.T) bool { return false }
