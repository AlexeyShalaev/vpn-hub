//go:build !android

package core

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/sagernet/netlink"
	"github.com/sagernet/netlink/nl"
	"golang.org/x/sys/unix"
)

// ofVPN tells that another VPN opened the connection. The core is not asked, see programRule: a site would pass for the
// server of the other VPN, go past ours and stay open for everybody, see lock.go.
func ofVPN(m *C.Metadata, _ C.RuleMatchHelper) bool {
	return m.RawSrcAddr != nil && worthAsking() && holderOf(m, vpnProcesses) != ""
}

// holderOf finds the program that holds the connection, like "/proc/1234", among those that are given.
func holderOf(m *C.Metadata, among func() []string) string {
	from, _ := netAddress(m.RawSrcAddr)
	to, udp := netAddress(m.RawDstAddr) // not DstIP: for a site it is empty here
	if from == nil || to == nil {
		return ""
	}
	socket := socketOf(from, to, udp)
	if socket == "" {
		return ""
	}
	for _, program := range among() {
		files, _ := os.ReadDir(program + "/fd")
		for _, file := range files {
			if name, _ := os.Readlink(program + "/fd/" + file.Name()); name == socket {
				return program
			}
		}
	}
	return ""
}

func allProcesses() []string {
	all, _ := filepath.Glob("/proc/[0-9]*")
	return all
}

// programRule finds the program for the rules that come after it, and never matches itself. The core looks for the program
// by the source of the connection only, and Linux gives one source to several connections when they lead to different
// addresses: a site would go the way of a program that has nothing to do with it.
type programRule struct{}

func (programRule) RuleType() C.RuleType    { return C.ProcessPath }
func (programRule) Adapter() string         { return "DIRECT" }
func (programRule) Payload() string         { return "the program" }
func (programRule) ProviderNames() []string { return nil }

func (programRule) Match(m *C.Metadata, _ C.RuleMatchHelper) (bool, string) {
	if holder := holderOf(m, allProcesses); holder != "" {
		if file, err := os.Readlink(holder + "/exe"); err == nil {
			m.Process, m.ProcessPath = filepath.Base(file), file
		}
	}
	return false, ""
}

// knowPrograms puts it before the rules for programs, see appRules, and leaves the core without its own search.
func knowPrograms(cfg *config.Config) {
	cfg.General.FindProcessMode = process.FindProcessOff
	first := slices.IndexFunc(cfg.Rules, func(rule C.Rule) bool {
		return slices.Contains([]C.RuleType{C.ProcessName, C.ProcessPath, C.ProcessPathRegex, C.NOT}, rule.RuleType())
	})
	if first >= 0 {
		cfg.Rules = slices.Insert(cfg.Rules, first, C.Rule(programRule{}))
	}
}

var programs struct {
	sync.Mutex
	seen  time.Time
	found bool
}

// worthAsking is true when a VPN program runs here: finding the program of a connection takes a while on Linux.
func worthAsking() bool {
	programs.Lock()
	defer programs.Unlock()
	if time.Since(programs.seen) > time.Second {
		programs.seen, programs.found = time.Now(), len(vpnProcesses()) > 0
	}
	return programs.found
}

// vpnProcesses are the VPN programs that run here, like "/proc/1234".
func vpnProcesses() (found []string) {
	for _, one := range allProcesses() {
		text, _ := os.ReadFile(one + "/comm") // the system cuts it to 15 letters
		name := strings.ToLower(strings.TrimSpace(string(text)))
		for known := range vpnPrograms {
			if name != "" && name == known[:min(15, len(known))] {
				if program, _ := os.Readlink(one + "/exe"); isVPN(filepath.Base(program), nil) {
					found = append(found, one)
				}
				break
			}
		}
	}
	return found
}

// socketOf finds the socket of exactly this connection, like "socket:[5678]". A UDP socket may also serve all addresses.
func socketOf(from, to *net.TCPAddr, udp bool) (found string) {
	network := "tcp"
	if udp {
		network = "udp"
	}
	for _, version := range []string{"", "6"} {
		list, _ := os.ReadFile("/proc/net/" + network + version)
		for line := range strings.Lines(string(list)) {
			words := strings.Fields(line)
			if len(words) < 10 || words[9] == "0" { // closed already
				continue
			}
			socket := "socket:[" + words[9] + "]"
			if inProc(words[1], from.IP, from.Port) && inProc(words[2], to.IP, to.Port) {
				return socket
			}
			everywhere := inProc(words[1], net.IPv4zero, from.Port) || inProc(words[1], net.IPv6zero, from.Port)
			if udp && strings.HasSuffix(words[2], ":0000") && (everywhere && found == "" || inProc(words[1], from.IP, from.Port)) {
				found = socket
			}
		}
	}
	return found
}

// inProc compares an address with one in /proc/net: "0100007F:1F90" is 127.0.0.1:8080.
func inProc(text string, ip net.IP, port int) bool {
	address, end, _ := strings.Cut(text, ":")
	raw, err := hex.DecodeString(address)
	if err != nil || len(raw)%4 != 0 || end != fmt.Sprintf("%04X", port) {
		return false
	}
	for i := 0; i < len(raw); i += 4 {
		binary.NativeEndian.PutUint32(raw[i:], binary.BigEndian.Uint32(raw[i:]))
	}
	return ip.Equal(raw)
}

// otherCards are those that may belong to another VPN. ordinary tells that a usual card has a default route.
func otherCards() (cards []neighbour, ordinary bool) {
	links, _ := netlink.LinkList()
	routes, _ := netlink.RouteListFiltered(unix.AF_INET, &netlink.Route{}, netlink.RT_FILTER_TABLE)
	for _, link := range links {
		about := link.Attrs()
		_, tunnel := link.(*netlink.Tuntap)
		if about.Name == ownCard || about.Flags&net.FlagUp == 0 {
			continue
		}
		if about.EncapType != "none" && about.EncapType != "ppp" && !tunnel {
			ordinary = ordinary || slices.ContainsFunc(routes, func(route netlink.Route) bool {
				all := route.Dst == nil || route.Dst.IP.IsUnspecified() && slices.Max(route.Dst.Mask) == 0
				return all && route.Type == unix.RTN_UNICAST && (route.LinkIndex == about.Index ||
					slices.ContainsFunc(route.MultiPath, func(hop *netlink.NexthopInfo) bool { return hop.LinkIndex == about.Index }))
			})
			continue
		}
		card := neighbour{Card: about.Name, Dialled: about.EncapType == "ppp"}
		for _, route := range routes {
			if route.LinkIndex != about.Index || route.Type != unix.RTN_UNICAST {
				continue
			}
			network := netip.PrefixFrom(netip.IPv4Unspecified(), 0)
			if route.Dst != nil {
				ip, _ := netip.AddrFromSlice(route.Dst.IP)
				size, _ := route.Dst.Mask.Size()
				network = netip.PrefixFrom(ip.Unmap(), size)
			}
			card.Networks = append(card.Networks, network)
		}
		if len(card.Networks) > 0 {
			card.Networks = inLine(card.Networks)
			cards = append(cards, card)
		}
	}
	return cards, ordinary
}

func otherDNS(cards []neighbour) ([]netip.Addr, bool) {
	if len(cards) == 0 {
		return nil, false
	}
	ask := func(what string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, _ := exec.CommandContext(ctx, "resolvectl", what).Output()
		return string(out)
	}
	servers, zones := perLink(ask("dns")), perLink(ask("domain"))
	for _, card := range cards {
		giveDNS(cards, card.Card, addressesOf(servers[card.Card]), zones[card.Card])
	}
	if len(servers) == 0 { // no systemd-resolved: one list for everything
		text, _ := os.ReadFile("/etc/resolv.conf")
		listed, searched := []string{}, []string{}
		for line := range strings.Lines(string(text)) {
			if words := strings.Fields(line); len(words) > 1 && words[0] == "nameserver" {
				listed = append(listed, words[1])
			} else if len(words) > 1 && (words[0] == "search" || words[0] == "domain") {
				searched = append(searched, words[1:]...)
			}
		}
		giveDNS(cards, "", addressesOf(listed), searched)
	}
	return nil, false
}

// perLink reads lines of resolvectl like "Link 5 (wg0): 10.0.0.53 10.0.0.54".
func perLink(answer string) map[string][]string {
	out := map[string][]string{}
	for line := range strings.Lines(answer) {
		if name, values, found := strings.Cut(line, "): "); found {
			if _, name, found = strings.Cut(name, " ("); found {
				out[name] = strings.Fields(values)
			}
		}
	}
	return out
}

func letDNS([]netip.Addr) {} // the system reaches them itself

// systemPeers asks the WireGuard and the AmneziaWG of the kernel for the servers of their interfaces.
func systemPeers() (peers []netip.AddrPort) {
	links, _ := netlink.LinkList()
	for _, kind := range []string{"wireguard", "amneziawg"} {
		number := uint16(0)
		for _, link := range links {
			if link.Type() != kind {
				continue
			}
			if number == 0 {
				family, err := netlink.GenlFamilyGet(kind)
				if err != nil {
					break
				}
				number = family.ID
			}
			ask := nl.NewNetlinkRequest(int(number), unix.NLM_F_DUMP)
			ask.AddData(&nl.Genlmsg{Command: 0, Version: 1})                   // WG_CMD_GET_DEVICE
			ask.AddData(nl.NewRtAttr(2, nl.ZeroTerminated(link.Attrs().Name))) // WGDEVICE_A_IFNAME
			parts, _ := ask.Execute(unix.NETLINK_GENERIC, 0)
			for _, part := range parts {
				peers = append(peers, endpointsOf(part[nl.SizeofGenlmsg:])...)
			}
		}
	}
	slices.SortFunc(peers, netip.AddrPort.Compare)
	return slices.Compact(peers)
}

// endpointsOf reads WGPEER_A_ENDPOINT (4) of every peer in WGDEVICE_A_PEERS (8), a sockaddr_in.
func endpointsOf(device []byte) (found []netip.AddrPort) {
	each(device, 8, func(list []byte) {
		each(list, -1, func(peer []byte) {
			each(peer, 4, func(address []byte) {
				if len(address) >= 8 && binary.NativeEndian.Uint16(address) == unix.AF_INET {
					ip, _ := netip.AddrFromSlice(address[4:8])
					found = append(found, netip.AddrPortFrom(ip, binary.BigEndian.Uint16(address[2:])))
				}
			})
		})
	})
	return found
}

func each(data []byte, kind int, do func([]byte)) {
	list, err := nl.ParseRouteAttr(data)
	if err != nil {
		return
	}
	for _, one := range list {
		if kind < 0 || int(one.Attr.Type)&0x3fff == kind {
			do(one.Value)
		}
	}
}
