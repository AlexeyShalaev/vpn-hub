package core

import (
	"errors"
	"runtime"
	"slices"
	"strings"
)

// This file tells the person which program another VPN belongs to, and turns the VPN off when the person asks for it.
// Only VPNs that are on are looked at, and only their cards: a program that has no card here is nobody's business. What
// the computer does not tell stays without a name. The names never leave the computer.

// identity is what the computer tells about another VPN.
type identity struct {
	Name   string // the program: WireGuard. Empty when nothing tells it
	Tunnel string // what the person calls the VPN inside it: office
	System bool   // a VPN of the system itself, without a program
	Owner  string // the file of the program that holds the card, when it is known
	Open   string // the program that the person can open
	off    string // how the service turns it off, see endOther. Empty when only its own program can
}

const amneziaVPN = "AmneziaVPN"

// OtherVPN is what the screens show of one.
type OtherVPN struct {
	ID     string `json:"id"` // the same the next time, for what the person has decided about it
	Card   string `json:"card"`
	Name   string `json:"name"`
	Tunnel string `json:"tunnel"`
	System bool   `json:"system"`
	Clash  bool   `json:"clashes"` // it takes what our VPN needs, otherwise the two work side by side
	Stops  bool   `json:"stops"`   // the service can turn it off
	Open   string `json:"open"`
	Work   bool   `json:"work"`  // such programs are given by a company
	Moves  bool   `json:"moves"` // its keys may work here
}

func others() []OtherVPN {
	out := []OtherVPN{}
	if now := around.Load(); now != nil {
		for _, card := range now.cards {
			out = append(out, card.shown(now.clashes(card)))
		}
	}
	return out
}

var (
	workPrograms = []string{"Check Point", "Endpoint Security", "Cisco", "GlobalProtect", "Forti", "Ivanti", "Pulse Secure", "SonicWall"}
	movable      = []string{"", "WireGuard", "AmneziaWG", amneziaVPN}
)

// clashes is true for a VPN that wants all the traffic, or the names of all sites. The rule for the names does not tell whose
// it is, so then only a single other VPN is to blame.
func (s *surroundings) clashes(card neighbour) bool {
	return card.whole() || s.nameless && len(s.cards) == 1
}

func (n neighbour) shown(clash bool) OtherVPN {
	who := n.Who
	id := who.Name + "/" + who.Tunnel
	if who.System {
		id = "system/" + who.Tunnel
	} else if who.Name == "" {
		if id = who.Owner; id == "" {
			id = n.Card
		}
	}
	return OtherVPN{
		ID: id, Card: n.Card, Name: who.Name, Tunnel: who.Tunnel, System: who.System, Clash: clash, Stops: who.off != "", Open: who.Open,
		Work:  slices.ContainsFunc(workPrograms, func(part string) bool { return strings.Contains(who.Name, part) }),
		Moves: !who.System && slices.Contains(movable, who.Name),
	}
}

// TurnOffOther turns off another VPN with this card. It takes no names of services or programs: whoever may use the switch
// of our VPN gets no power over the rest of the computer. So the card has to be one that is found here and now, it has to
// be in the way of ours, and what is stopped is decided here.
func TurnOffOther(card string) error {
	lookAround(true)
	now := around.Load()
	i := slices.IndexFunc(now.cards, func(one neighbour) bool { return one.Card == card })
	if i < 0 {
		return errors.New("there is no such VPN")
	}
	one := now.cards[i]
	if !now.clashes(one) || one.Who.off == "" {
		return errors.New("this VPN is not ours to turn off")
	}
	note("the person turns off another VPN: %s", card)
	return endOther(one)
}

// programOf names a program by its file: by the folder of the app on a Mac, or when it is known.
func programOf(file string) (name string) {
	parts := strings.FieldsFunc(file, func(r rune) bool { return r == '/' || r == '\\' && runtime.GOOS == "windows" })
	for _, part := range parts {
		if app, found := strings.CutSuffix(part, ".app"); found && runtime.GOOS == "darwin" {
			return app
		}
		if part == amneziaVPN { // it brings the programs of others with it
			return amneziaVPN
		}
	}
	if len(parts) == 0 {
		return ""
	}
	name = vpnPrograms[strings.TrimSuffix(strings.ToLower(parts[len(parts)-1]), ".exe")]
	if slices.Contains([]string{"OpenVPN", "WireGuard", "AmneziaWG"}, name) { // many VPNs have these inside
		usual := slices.ContainsFunc([]string{"/usr/", "/bin/", "/sbin/", "/opt/homebrew/"}, func(folder string) bool { return strings.HasPrefix(file, folder) })
		if !usual && !slices.Contains(parts, name) {
			return ""
		}
	}
	return name
}
