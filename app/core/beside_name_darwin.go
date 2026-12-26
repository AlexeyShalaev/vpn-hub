//go:build darwin && !ios

package core

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// nameCards finds the program that holds the card, and the VPN in the settings of the system when there is one.
func nameCards(cards []neighbour) {
	owners, services := cardOwners(), systemVPNs()
	for i := range cards {
		card := cards[i].Card
		who := identity{Owner: owners[card]}
		if who.Name = programOf(who.Owner); who.Name != "" {
			if end := strings.Index(who.Owner, ".app/"); end > 0 {
				who.Open = who.Owner[:end+len(".app")]
			}
		}
		if vpn, found := services[card]; found {
			who.Tunnel, who.off = vpn.name, "service "+vpn.id
			who.System = who.Name == ""
		}
		if who.off == "" && who.Open == "" { // wg-quick, see endOther
			for _, folder := range []string{"wireguard", "amneziawg"} {
				if _, err := os.Stat(socketFile(folder, card)); err == nil {
					who.off, who.Tunnel = "socket "+folder, quickName("/var/run/"+folder, card)
				}
			}
		}
		cards[i].Who = who
	}
}

func socketFile(folder, card string) string { return "/var/run/" + folder + "/" + card + ".sock" }

// quickName is what the person calls a tunnel of wg-quick: it notes the card in office.name.
func quickName(folder, card string) string {
	notes, _ := filepath.Glob(folder + "/*.name")
	for _, note := range notes {
		if text, _ := os.ReadFile(note); strings.TrimSpace(string(text)) == card {
			return strings.TrimSuffix(filepath.Base(note), ".name")
		}
	}
	return ""
}

// endOther turns a VPN off the way its authors describe: the system stops its own ones, and WireGuard ends when its socket
// is removed: then wg-quick cleans up after itself. Its script is not run, the person may change it without an administrator.
func endOther(one neighbour) error {
	kind, what, _ := strings.Cut(one.Who.off, " ")
	if kind == "service" {
		_, err := scutil("", "--nc", "stop", what)
		return err
	}
	return os.Remove(socketFile(what, one.Card))
}

func scutil(commands string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "/usr/sbin/scutil", args...)
	command.Stdin = strings.NewReader(commands)
	out, err := command.Output()
	return string(out), err
}

type systemVPN struct{ id, name string }

var (
	connectedVPN = regexp.MustCompile(`(?m)^\*?\s*\(Connected\)\s+([0-9A-Fa-f-]{36})\s.*?"(.*)"`)
	cardOfVPN    = regexp.MustCompile(`InterfaceName : (\S+)`)
)

// systemVPNs are the VPNs in the settings of the system that are on, by their cards. Apps from the App Store are there too.
func systemVPNs() map[string]systemVPN {
	found := map[string]systemVPN{}
	list, _ := scutil("", "--nc", "list")
	for _, vpn := range connectedIn(list) {
		status, _ := scutil("", "--nc", "status", vpn.id)
		network, _ := scutil("show State:/Network/Service/" + vpn.id + "/IPv4\nquit\n")
		if card := cardOfVPN.FindStringSubmatch(status + network); card != nil {
			found[card[1]] = vpn
		}
	}
	return found
}

func connectedIn(list string) (found []systemVPN) {
	for _, line := range connectedVPN.FindAllStringSubmatch(list, -1) {
		found = append(found, systemVPN{line[1], line[2]})
	}
	return found
}

// What the system tells about the files of a program, see sys/proc_info.h.
const (
	allPrograms, aboutProgram, aboutFile = 1, 2, 3 // calls of proc_info
	listFiles, socketInfo, programPath   = 1, 3, 11
	fileSize, isSocket                   = 8, 2
	socketSize, socketKind               = 792, 256
	cardNumber, socketName               = 284, 288
	kernelControl                        = 6
)

func procInfo(call, pid, what, arg int, out []byte) []byte {
	n, _, err := syscall.Syscall6(syscall.SYS_PROC_INFO, uintptr(call), uintptr(pid), uintptr(what), uintptr(arg),
		uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)))
	if err != 0 || int(n) > len(out) {
		return nil
	}
	return out[:n]
}

// cardOwners finds the programs that hold the cards called utun: such a card is a socket of its program.
func cardOwners() map[string]string {
	owners := map[string]string{}
	programs := procInfo(allPrograms, 1, 0, 0, make([]byte, 64<<10))
	files, about := make([]byte, 64<<10), make([]byte, socketSize)
	for ; len(programs) >= 4; programs = programs[4:] {
		pid := int(binary.NativeEndian.Uint32(programs))
		if pid == 0 || pid == os.Getpid() {
			continue
		}
		for list := procInfo(aboutProgram, pid, listFiles, 0, files); len(list) >= fileSize; list = list[fileSize:] {
			if binary.NativeEndian.Uint32(list[4:]) != isSocket {
				continue
			}
			socket := procInfo(aboutFile, pid, socketInfo, int(binary.NativeEndian.Uint32(list)), about)
			if len(socket) < socketSize || binary.NativeEndian.Uint32(socket[socketKind:]) != kernelControl ||
				unix.ByteSliceToString(socket[socketName:]) != "com.apple.net.utun_control" {
				continue
			}
			card := "utun" + strconv.Itoa(int(binary.NativeEndian.Uint32(socket[cardNumber:]))-1)
			file := programFile(pid)
			// a part of the system may hold the card of an app too
			if before := owners[card]; before == "" || programOf(before) == "" && programOf(file) != "" {
				owners[card] = file
			}
		}
	}
	return owners
}

func programFile(pid int) string {
	path := make([]byte, 4096)
	procInfo(aboutProgram, pid, programPath, 0, path)
	return unix.ByteSliceToString(path)
}
