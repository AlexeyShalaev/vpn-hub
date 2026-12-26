package core

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// The services that hold the tunnels of WireGuard and of the programs made from it.
const wireGuardService, amneziaService = "WireGuardTunnel$", "AmneziaWGTunnel$"

// What the driver of a card says about it, or how its program calls it.
var cardWords = [][2]string{
	{"Check Point", "Check Point"}, {"Cisco", "Cisco"}, {"PANGP", "GlobalProtect"}, {"Fortinet", "FortiClient"}, {"Juniper", "Ivanti"},
	{"Pulse Secure", "Ivanti"}, {"Ivanti", "Ivanti"}, {"SonicWall", "SonicWall"}, {"Tailscale", "Tailscale"}, {"ZeroTier", "ZeroTier"},
	{"NordLynx", "NordVPN"}, {"ProtonVPN", "Proton VPN"}, {"Cloudflare", "Cloudflare WARP"}, {"Mullvad", "Mullvad"}, {"outline-tap", "Outline"},
}

// Drivers for cards of programs that do not tell their own names.
var madeByPrograms = []string{"TAP-Windows", "OpenVPN", "Wintun", "tun2socks"}

// Where the program is that the person has to open, inside the folder of programs.
var windowsOf = map[string][]string{
	amneziaVPN:  {`AmneziaVPN\AmneziaVPN.exe`},
	"WireGuard": {`WireGuard\wireguard.exe`},
	"AmneziaWG": {`AmneziaWG\amneziawg.exe`},
	"OpenVPN":   {`OpenVPN\bin\openvpn-gui.exe`, `OpenVPN Connect\OpenVPNConnect.exe`},
	"Tailscale": {`Tailscale\tailscale-ipn.exe`},
	"Outline":   {`Outline\Outline.exe`},
}

// nameCards asks the services, the drivers and the VPNs of Windows itself. A card for which nothing speaks gets the name of
// a program only when there is one such card and one such program.
func nameCards(cards []neighbour) {
	drivers := map[string]string{}
	adapters(func(one *windows.IpAdapterAddresses) {
		drivers[windows.UTF16PtrToString(one.FriendlyName)] = windows.UTF16PtrToString(one.Description)
	})
	dialled, _ := systemVPNs()
	nameless := []int{}
	for i := range cards {
		card, who := cards[i].Card, identity{}
		switch {
		case cards[i].Dialled:
			if _, found := dialled[card]; found {
				who = identity{Tunnel: card, System: true, off: "dialled"}
			}
		case tunnelRuns(wireGuardService+card, "wireguard.exe"):
			who = identity{Name: "WireGuard", Tunnel: card, off: "tunnel"}
		case card == amneziaVPN:
			who.Name = amneziaVPN // it closes the internet itself when its tunnel is gone, so only it can turn it off
		case tunnelRuns(amneziaService+card, "amneziawg.exe"):
			who = identity{Name: "AmneziaWG", Tunnel: card, off: "tunnel"}
		default:
			about := drivers[card] + " " + card
			if known := slices.IndexFunc(cardWords, func(word [2]string) bool { return strings.Contains(about, word[0]) }); known >= 0 {
				who.Name = cardWords[known][1]
			} else if slices.ContainsFunc(madeByPrograms, func(word string) bool { return strings.Contains(about, word) }) {
				nameless = append(nameless, i)
			}
		}
		cards[i].Who = who
	}
	if len(nameless) == 1 {
		if holders := cardHolders(); len(holders) == 1 {
			cards[nameless[0]].Who.Name = holders[0]
		}
	}
	for i := range cards {
		cards[i].Who.Open = windowOf(cards[i].Who.Name)
	}
}

func windowOf(name string) string {
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86} {
		root, err := windows.KnownFolderPath(folder, 0)
		if err != nil {
			continue
		}
		for _, file := range windowsOf[name] {
			if _, err := os.Stat(filepath.Join(root, file)); err == nil {
				return filepath.Join(root, file)
			}
		}
	}
	return ""
}

// cardHolders names the programs that run now and give the computer a card without a name of its own.
func cardHolders() (names []string) {
	list, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(list)
	one := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(list, &one); err == nil; err = windows.Process32Next(list, &one) {
		file := strings.ToLower(windows.UTF16ToString(one.ExeFile[:]))
		if file != "openvpn.exe" && file != "tun2socks.exe" && file != "openconnect.exe" {
			continue
		}
		if name := programOf(processFile(one.ProcessID)); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

func processFile(pid uint32) string {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if windows.QueryFullProcessImageName(process, 0, &buffer[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(buffer[:size])
}

// endOther stops the service of a tunnel, as the window of WireGuard does, or hangs up a VPN of Windows. A service that
// starts with the computer goes on doing so.
func endOther(one neighbour) error {
	if one.Who.off == "dialled" {
		dialled, err := systemVPNs()
		if connection, found := dialled[one.Card]; found {
			return hangUp(connection)
		}
		return err
	}
	prefix := wireGuardService
	if one.Who.Name == "AmneziaWG" {
		prefix = amneziaService
	}
	return withService(prefix+one.Card, windows.SERVICE_STOP, func(service *mgr.Service) error {
		_, err := service.Control(svc.Stop)
		return err
	})
}

// tunnelRuns tells whether the service holds a tunnel now, and is of this program: others have taken over the names of its
// services together with its code.
func tunnelRuns(name, program string) (runs bool) {
	_ = withService(name, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG, func(service *mgr.Service) error {
		now, err := service.Query()
		if err != nil || now.State != svc.Running {
			return err
		}
		about, err := service.Config()
		runs = err == nil && runsProgram(about.BinaryPathName, program)
		return err
	})
	return runs
}

func runsProgram(command, program string) bool {
	args, err := windows.DecomposeCommandLine(command)
	return err == nil && len(args) > 0 && strings.EqualFold(filepath.Base(args[0]), program)
}

func withService(name string, rights uint32, do func(*mgr.Service) error) error {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(manager)
	text, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	service, err := windows.OpenService(manager, text, rights)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(service)
	return do(&mgr.Service{Name: name, Handle: service})
}

// dialledConnection is RASCONNW of ras.h, where everything stands at a multiple of four.
type dialledConnection struct {
	size        uint32
	handle      [unsafe.Sizeof(uintptr(0)) / 4]uint32
	name        [257]uint16
	kind        [17]uint16
	device      [129]uint16
	book        [260]uint16
	part        uint32
	id          [4]uint32
	flags       uint32
	luid        [2]uint32
	correlation [4]uint32
}

var (
	remoteAccess    = windows.NewLazySystemDLL("rasapi32.dll")
	listConnections = remoteAccess.NewProc("RasEnumConnectionsW")
	endConnection   = remoteAccess.NewProc("RasHangUpW")
)

// systemVPNs are the VPNs of Windows itself that are on, by their names, which are also those of their cards. The line of
// an internet provider is in the same list and does not belong here.
func systemVPNs() (map[string]dialledConnection, error) {
	if err := listConnections.Find(); err != nil {
		return nil, err // a server without this part of Windows
	}
	list := make([]dialledConnection, 16)
	list[0].size = uint32(unsafe.Sizeof(list[0]))
	size, count := uint32(len(list))*list[0].size, uint32(0)
	code, _, _ := listConnections.Call(uintptr(unsafe.Pointer(&list[0])), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)))
	if code != 0 {
		return nil, syscall.Errno(code)
	}
	found := map[string]dialledConnection{}
	for _, one := range list[:min(int(count), len(list))] {
		if strings.EqualFold(windows.UTF16ToString(one.kind[:]), "vpn") {
			found[windows.UTF16ToString(one.name[:])] = one
		}
	}
	return found, nil
}

func hangUp(one dialledConnection) error {
	if code, _, _ := endConnection.Call(*(*uintptr)(unsafe.Pointer(&one.handle))); code != 0 {
		return errors.Join(errors.New("Windows does not hang up"), syscall.Errno(code))
	}
	return nil
}
