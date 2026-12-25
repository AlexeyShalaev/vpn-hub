//go:build !android

package core

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sagernet/netlink"
)

// nameCards takes the kind of the card, the program that holds it, and what NetworkManager knows about it.
func nameCards(cards []neighbour) {
	owners, managed := map[string]string{}, managedVPNs()
	for i := range cards {
		card, who := cards[i].Card, identity{}
		link, err := netlink.LinkByName(card)
		if err != nil {
			continue
		}
		brand := slices.IndexFunc(cardNames, func(name [2]string) bool { return strings.HasPrefix(card, name[0]) })
		switch link.Type() {
		case "wireguard":
			if who.Name, who.Tunnel = "WireGuard", card; brand >= 0 {
				who = identity{Name: cardNames[brand][1]}
			}
		case "amneziawg":
			who.Name, who.Tunnel = "AmneziaWG", card
		default:
			if len(owners) == 0 {
				owners = cardOwners()
			}
			who.Owner = owners[card]
			who.Name = programOf(who.Owner)
			if who.Name == "WireGuard" || who.Name == "AmneziaWG" {
				who.Tunnel = card
			}
		}
		if who.Name == amneziaVPN {
			who.Open = firstFile("/opt/AmneziaVPN/bin/AmneziaVPN", "/opt/AmneziaVPN/client/AmneziaVPN.sh")
		}
		for _, vpn := range managed {
			if brand < 0 && vpn.has(card) {
				who.Tunnel, who.off = vpn.name, "managed "+vpn.id
				who.System = who.Name == ""
			}
		}
		if who.off == "" && who.Tunnel == card && plainCard.MatchString(card) {
			who.off = "tunnel"
		}
		cards[i].Who = who
	}
}

// Programs that have WireGuard inside and call their cards always the same. Only they can turn it off.
var cardNames = [][2]string{{"nordlynx", "NordVPN"}, {"wg0-mullvad", "Mullvad"}, {"wg-mullvad", "Mullvad"}, {"wt0", "NetBird"}, {"proton", "Proton VPN"}}

func firstFile(files ...string) string {
	for _, file := range files {
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			return file
		}
	}
	return ""
}

// plainCard is a name that means nothing else to a program: no folder, no option.
var plainCard = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_=+.-]{0,14}$`)

// endOther turns a tunnel off in the way it was turned on, so that its rules and DNS servers go too. A tunnel that somebody
// has made by hand keeps its settings, and "ip link set up" brings it back.
func endOther(one neighbour) error {
	if id, found := strings.CutPrefix(one.Who.off, "managed "); found {
		return order("nmcli", "connection", "down", "uuid", id)
	}
	quick, folder := "wg-quick", "/etc/wireguard/"
	if one.Who.Name == "AmneziaWG" {
		quick, folder = "awg-quick", "/etc/amnezia/amneziawg/"
	}
	if unit := quick + "@" + one.Card + ".service"; order("systemctl", "is-active", "--quiet", unit) == nil {
		return order("systemctl", "stop", unit)
	}
	if _, err := os.Stat(folder + one.Card + ".conf"); err == nil && order(quick, "down", one.Card) == nil {
		return nil
	}
	link, err := netlink.LinkByName(one.Card)
	if err != nil {
		return nil // it is gone
	}
	return netlink.LinkSetDown(link)
}

func order(program string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, program, args...).CombinedOutput()
	if err != nil {
		return errors.Join(err, errors.New(strings.TrimSpace(string(out))))
	}
	return nil
}

// managedVPN is a VPN that NetworkManager keeps. It tells the card of WireGuard, and for others only the address inside.
type managedVPN struct{ id, name, card, address string }

func (v managedVPN) has(card string) bool {
	if v.card != "" {
		return v.card == card
	}
	about, err := net.InterfaceByName(card)
	if err != nil || v.address == "" {
		return false
	}
	addresses, _ := about.Addrs()
	return slices.ContainsFunc(addresses, func(one net.Addr) bool {
		ip, _, _ := strings.Cut(one.String(), "/")
		return ip == v.address
	})
}

func managedVPNs() []managedVPN {
	found := managedIn(managerSays("-t", "-f", "UUID,TYPE,DEVICE,NAME", "connection", "show", "--active"))
	for i := range found {
		if found[i].card == "" {
			first, _, _ := strings.Cut(managerSays("-g", "IP4.ADDRESS", "connection", "show", "uuid", found[i].id), "|")
			found[i].address, _, _ = strings.Cut(strings.TrimSpace(first), "/")
		}
	}
	return found
}

func managerSays(args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "nmcli", args...).Output()
	return string(out)
}

func managedIn(list string) (found []managedVPN) {
	for line := range strings.Lines(list) {
		parts := strings.SplitN(strings.TrimSpace(line), ":", 4)
		if len(parts) < 4 {
			continue
		}
		vpn := managedVPN{id: parts[0], name: strings.NewReplacer(`\:`, ":", `\\`, `\`).Replace(parts[3])}
		switch parts[1] {
		case "wireguard":
			vpn.card = parts[2]
		case "vpn": // the card here is the one below the VPN
		default:
			continue
		}
		found = append(found, vpn)
	}
	return found
}

// cardOwners finds the programs that hold cards made by programs. A program in a container has cards of its own, which may
// have the same names.
func cardOwners() map[string]string {
	owners := map[string]string{}
	here, _ := os.Readlink("/proc/self/ns/net")
	for _, program := range allProcesses() {
		files, _ := os.ReadDir(program + "/fd")
		for _, file := range files {
			if target, _ := os.Readlink(program + "/fd/" + file.Name()); target != "/dev/net/tun" {
				continue
			}
			about, _ := os.ReadFile(program + "/fdinfo/" + file.Name())
			card, network := cardIn(string(about)), ""
			if network, _ = os.Readlink(program + "/ns/net"); card == "" || network != here {
				continue
			}
			owners[card], _ = os.Readlink(program + "/exe")
		}
	}
	return owners
}

func cardIn(about string) string {
	for line := range strings.Lines(about) {
		if name, found := strings.CutPrefix(line, "iff:"); found {
			return strings.TrimSpace(name)
		}
	}
	return ""
}
