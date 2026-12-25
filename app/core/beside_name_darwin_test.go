//go:build darwin && !ios

package core

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// A card of a VPN takes the rights of an administrator, so the way to the owner of a socket is tried with another one of
// the same kind: the numbers inside have to be where this file looks for them.
func TestWhatAMacTellsAboutTheSocketsOfAProgram(t *testing.T) {
	fd, err := unix.Socket(unix.AF_SYSTEM, unix.SOCK_DGRAM, 2) // SYSPROTO_CONTROL
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	control := &unix.CtlInfo{}
	copy(control.Name[:], "com.apple.network.statistics")
	if err := unix.IoctlCtlInfo(fd, control); err != nil {
		t.Fatal(err)
	}
	if err := unix.Connect(fd, &unix.SockaddrCtl{ID: control.Id}); err != nil {
		t.Fatal(err)
	}
	about := procInfo(aboutFile, os.Getpid(), socketInfo, fd, make([]byte, socketSize))
	if len(about) != socketSize || about[socketKind] != kernelControl || unix.ByteSliceToString(about[socketName:]) != "com.apple.network.statistics" ||
		about[cardNumber] == 0 && about[cardNumber+1] == 0 {
		t.Error(len(about), about)
	}
	if file, _ := os.Executable(); filepath.Base(programFile(os.Getpid())) != filepath.Base(file) {
		t.Error(programFile(os.Getpid()), file)
	}
	cardOwners() // only an administrator sees all of them
}

func TestConnectedVPNsOfAMac(t *testing.T) {
	got := connectedIn(`Available network connection services in the current set (*=enabled):
* (Disconnected)   11111111-2222-3333-4444-555555555555 VPN (com.wireguard.macos) "home"                         [VPN:com.wireguard.macos]
* (Connected)      21111111-2222-3333-4444-555555555555 VPN (com.wireguard.macos) "office "x""                   [VPN:com.wireguard.macos]
* (Connecting)     31111111-2222-3333-4444-555555555555 PPP --> L2TP       "slow"                         [PPP:L2TP]
* (Connected)      41111111-2222-3333-4444-555555555555 PPP --> L2TP       "Работа"                         [PPP:L2TP]
`)
	if len(got) != 2 || got[0] != (systemVPN{"21111111-2222-3333-4444-555555555555", `office "x"`}) || got[1].name != "Работа" {
		t.Error(got)
	}
}

func TestNameOfAQuickTunnel(t *testing.T) {
	folder := t.TempDir()
	for name, card := range map[string]string{"home.name": "utun3\n", "office.name": "utun7\n", "utun7.sock": ""} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(card), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if office, none := quickName(folder, "utun7"), quickName(folder, "utun9"); office != "office" || none != "" {
		t.Error(office, none)
	}
}
