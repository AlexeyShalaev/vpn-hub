package core

import (
	"cmp"
	_ "embed"
	"net/netip"
	"strings"
	"sync"
)

// The catalogue tells which service a name belongs to: youtube.com, googlevideo.com and ytimg.com are all YouTube. It is
// made by tool/services.py, see lists/README.md. An iPhone has little memory, so the names stay in the program as they are,
// one text that is sorted, and nothing is built out of them.

// service is one line of the catalogue. The common networks that carry sites of everybody have the kind sharedKind: nobody
// can say whose data it is, so the app never offers to send it another way.
type service struct {
	ID, Kind, Name string
	pages          []string // what to open to see whether it works, see past.go
	networks       []netip.Prefix
}

const sharedKind = "cdn"

var (
	//go:embed lists/services.txt
	servicesText string
	//go:embed lists/service_names.txt
	serviceNames string
)

var services = sync.OnceValue(readServices)

func readServices() map[string]service {
	all := map[string]service{}
	for line := range strings.Lines(servicesText) {
		parts := strings.Split(strings.TrimSpace(line), "|")
		if len(parts) != 5 {
			continue
		}
		one := service{ID: parts[0], Kind: parts[1], Name: parts[2], pages: strings.Fields(parts[3])}
		for _, text := range strings.Fields(parts[4]) {
			if network, err := netip.ParsePrefix(text); err == nil {
				one.networks = append(one.networks, network)
			}
		}
		all[one.ID] = one
	}
	return all
}

// serviceOf gives the id of the service that has a name, by the longest zone around it that the catalogue knows. The name
// has small letters only.
func serviceOf(host string) string {
	for inner := true; inner; _, host, inner = strings.Cut(host, ".") {
		if id := serviceAt(host); id != "" {
			return id
		}
	}
	return ""
}

func serviceAt(name string) string {
	for low, high := 0, len(serviceNames); low < high; { // both are where lines begin
		middle := (low + high) / 2
		from := low + strings.LastIndexByte(serviceNames[low:middle], '\n') + 1
		line, _, _ := strings.Cut(serviceNames[from:high], "\n")
		known, id, _ := strings.Cut(line, " ")
		switch cmp.Compare(name, known) {
		case 0:
			return strings.TrimSuffix(id, "\r") // git on Windows ends lines like that
		case -1:
			high = from
		default:
			low = from + len(line) + 1
		}
	}
	return ""
}

// serviceAtAddress is for programs that come without a name.
func serviceAtAddress(ip netip.Addr) string {
	for id, one := range services() {
		for _, network := range one.networks {
			if network.Contains(ip) {
				return id
			}
		}
	}
	return ""
}
