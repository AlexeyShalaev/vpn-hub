package core

import (
	"context"
	"net/netip"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	C "github.com/metacubex/mihomo/constant"
	tun "github.com/metacubex/sing-tun"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func worthAsking() bool { return true } // finding the program of a connection is quick here

func reallyHas(*C.Metadata) bool { return true } // the core takes no other program here

const (
	propVirtual  = 53 // the cards of WireGuard, OpenVPN and most others
	hardwareCard = 1  // in InterfaceAndOperStatusFlags
)

func adapters(use func(*windows.IpAdapterAddresses)) {
	const flags = windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST
	for size := uint32(32 << 10); ; {
		buffer := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, flags, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err == nil {
			for one := first; one != nil; one = one.Next {
				use(one)
			}
		}
		return
	}
}

// otherCards are those that may belong to another VPN. ordinary tells that a usual card has a default route.
func otherCards() (cards []neighbour, ordinary bool) {
	networks := map[uint64][]netip.Prefix{}
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_INET, &table); err != nil {
		return nil, true
	}
	for _, row := range unsafe.Slice(&table.Table[0], table.NumEntries) {
		to := (*windows.RawSockaddrInet4)(unsafe.Pointer(&row.DestinationPrefix.Prefix))
		network := netip.PrefixFrom(netip.AddrFrom4(to.Addr), int(row.DestinationPrefix.PrefixLength))
		if ip := network.Addr(); !ip.IsMulticast() && !ip.IsLinkLocalUnicast() && ip != netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
			networks[row.InterfaceLuid] = append(networks[row.InterfaceLuid], network)
		}
	}
	windows.FreeMibTable(unsafe.Pointer(table))

	adapters(func(one *windows.IpAdapterAddresses) {
		name := windows.UTF16PtrToString(one.FriendlyName)
		if one.OperStatus != windows.IfOperStatusUp || name == ownCard {
			return
		}
		routes := networks[one.Luid]
		everything := slices.ContainsFunc(routes, func(network netip.Prefix) bool { return network.Bits() == 0 })
		switch one.IfType {
		case propVirtual, windows.IF_TYPE_PPP, windows.IF_TYPE_TUNNEL:
		case windows.IF_TYPE_ETHERNET_CSMACD:
			// Some VPNs look like a usual network card. The cards of virtual machines have only their own network.
			row := windows.MibIfRow2{InterfaceLuid: one.Luid}
			if windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &row) != nil || row.InterfaceAndOperStatusFlags&hardwareCard != 0 {
				ordinary = ordinary || everything
				return
			}
			own := ownNetworks(one)
			far := func(network netip.Prefix) bool {
				return !slices.ContainsFunc(own, func(mine netip.Prefix) bool { return mine.Bits() <= network.Bits() && mine.Contains(network.Addr()) })
			}
			if everything || !slices.ContainsFunc(routes, far) {
				ordinary = ordinary || everything
				return
			}
		default:
			ordinary = ordinary || everything
			return
		}
		if len(routes) > 0 {
			cards = append(cards, neighbour{Card: name, Networks: inLine(slices.Clone(routes)), Dialled: one.IfType == windows.IF_TYPE_PPP})
		}
	})
	return cards, ordinary
}

func ownNetworks(one *windows.IpAdapterAddresses) (own []netip.Prefix) {
	for address := one.FirstUnicastAddress; address != nil; address = address.Next {
		if ip, ok := netip.AddrFromSlice(address.Address.IP()); ok {
			own = append(own, netip.PrefixFrom(ip.Unmap(), int(address.OnLinkPrefixLength)).Masked())
		}
	}
	return own
}

func otherDNS(cards []neighbour) (ruled []netip.Addr, nameless bool) {
	if len(cards) == 0 {
		return nil, false
	}
	adapters(func(one *windows.IpAdapterAddresses) {
		name, servers := windows.UTF16PtrToString(one.FriendlyName), []netip.Addr{}
		if !slices.ContainsFunc(cards, func(card neighbour) bool { return card.Card == name }) {
			return
		}
		for server := one.FirstDnsServerAddress; server != nil; server = server.Next {
			if ip, ok := netip.AddrFromSlice(server.Address.IP()); ok {
				servers = append(servers, ip.Unmap())
			}
		}
		zones := []string{windows.UTF16PtrToString(one.DnsSuffix)}
		for suffix := one.FirstDnsSuffix; suffix != nil; suffix = suffix.Next {
			zones = append(zones, windows.UTF16ToString(suffix.String[:]))
		}
		giveDNS(cards, name, servers, zones)
	})
	rules := nameRules()
	if slices.ContainsFunc(rules["."], func(server netip.Addr) bool { return !server.IsLoopback() }) {
		return nil, true
	}
	for zone, servers := range rules {
		giveDNS(cards, "", servers, []string{zone})
		for _, server := range servers {
			if slices.ContainsFunc(cards, func(card neighbour) bool { return !card.whole() && card.has(server) }) && !slices.Contains(ruled, server) {
				ruled = append(ruled, server)
			}
		}
	}
	slices.SortFunc(ruled, netip.Addr.Compare)
	return ruled, false
}

// nameRules reads which names Windows leaves to which DNS servers (NRPT).
func nameRules() map[string][]netip.Addr {
	rules := map[string][]netip.Addr{}
	for _, place := range nameRulePlaces {
		all, err := registry.OpenKey(registry.LOCAL_MACHINE, place, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		names, _ := all.ReadSubKeyNames(-1)
		all.Close()
		for _, name := range names {
			if isOurNameRule(name) {
				continue
			}
			rule, err := registry.OpenKey(registry.LOCAL_MACHINE, place+`\`+name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			zones, _, _ := rule.GetStringsValue("Name")
			servers, _, _ := rule.GetStringValue("GenericDNSServers")
			rule.Close()
			for _, zone := range zones {
				rules[zone] = append(rules[zone], addressesOf(strings.FieldsFunc(servers, func(r rune) bool { return r == ';' || r == ',' || r == ' ' }))...)
			}
		}
	}
	return rules
}

// letDNS opens these servers for Windows, or closes all.
func letDNS(servers []netip.Addr) {
	open := func(servers []netip.Addr) error {
		letDNSPastLock(servers)
		return tun.AllowDNS(servers)
	}
	if err := openServers(servers, keepNames, FreeNames, open); err != nil {
		note("the DNS servers of the other VPN stay closed: %v", err)
	}
}

// systemPeers asks WireGuard for its servers: its connections belong to a driver and not to a program. The folder is
// closed for people without the rights of an administrator.
func systemPeers() []netip.AddrPort {
	folder, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, filepath.Join(folder, "WireGuard", "wg.exe"), "show", "all", "endpoints")
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, _ := command.Output()
	return listedPeers(string(out))
}
