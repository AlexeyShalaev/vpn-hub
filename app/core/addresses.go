package core

import (
	"encoding/json"
	"net"
	"net/url"
	"slices"
	"strings"
)

// A hub may have more than one address: a spare one, or the next one before it moves. It tells them in the profile, the
// main one first. HubApi.kt and hub/client.go ask them, and whoever saves the profile writes next to it which address has
// answered and which one the choices of the person had then.

const mostAddresses = 6

type answered struct {
	Address string `json:"address"`
	URL     string `json:"url"`
	Profile struct {
		Addresses []string `json:"addresses"`
	} `json:"profile"`
}

func readAnswered(saved string) (last answered) {
	_ = json.Unmarshal([]byte(saved), &last)
	return last
}

// HubAddresses gives the addresses to ask for the profile in their order, one in a line. saved is the last answer as the
// app keeps it, own the address in the choices of the person.
func HubAddresses(saved, own string) string {
	last, listed := readAnswered(saved), []string{}
	for _, one := range last.Profile.Addresses {
		if AllowedAddress(one) && !slices.Contains(listed, one) && len(listed) < mostAddresses {
			listed = append(listed, one)
		}
	}
	switch {
	case slices.Contains(listed, own):
	case last.URL != own: // the person has just typed it, the list may be from before the hub moved
		listed = append([]string{own}, listed...)
	case slices.Contains(listed, last.Address): // moved, and the hub no longer names the old address: it may belong to a stranger
	default:
		listed = append(listed, own)
	}
	return strings.Join(listed, "\n")
}

// HubAt gives the address where the hub has answered last.
func HubAt(saved, own string) string {
	if last := readAnswered(saved); last.URL == own && AllowedAddress(last.Address) {
		return last.Address
	}
	return own
}

// AllowedAddress tells whether the keys of the VPN may come from there. Plain http is only for a hub on this very
// device.
func AllowedAddress(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Host != "" && u.User == nil && (u.Scheme == "https" || (u.Scheme == "http" && atHome(address)))
}

// atHome tells of a hub that runs on this very device, see athome. A test replaces it: its hubs are all here.
var atHome = func(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && ip.IsLoopback()
}

// The programs of that hub come in to the servers past the VPN: they are there to repair it. The folders are those of
// athome, on each system.
const hubAtHome = `PROCESS-PATH-REGEX,(?i)[/\\]vpn[ -]hub[/\\]hub[/\\]program-[0-9.]+[/\\]python[/\\],DIRECT`
