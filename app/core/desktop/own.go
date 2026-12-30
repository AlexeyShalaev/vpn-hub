package desktop

import (
	"encoding/json"
	"net"
	"net/netip"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

// own is what the window and the command line ask about the WireGuard files of the person, see own.go of the core. They
// send the text of a file: the service has all rights and must not open files for others.
func own(method, text string, args json.RawMessage) any {
	if text != "" { // the window sends an object as a text
		args = json.RawMessage(text)
	}
	switch method {
	case "own":
		return core.OwnFile(text)
	case "ownName":
		if clean, err := core.NormalizeOwnName(text); err == nil {
			return clean
		}
		return nil
	case "ownProbe":
		return probeOwn(string(args))
	case "ownLoad": // the list of servers behind a link
		return loadOwn(string(args))
	case "ownMerge": // connections from another device
		return core.MergeOwn(string(args))
	}
	ask := map[string]any{}
	_ = json.Unmarshal(args, &ask)
	ask["home"] = homeNetworks()
	question, _ := json.Marshal(ask)
	return core.LookOwn(string(question))
}

// Tests replace them.
var (
	probeOwn, loadOwn = core.ProbeOwn, core.LoadOwn
	letIn             = openFirewall
)

// homeNetworks are the networks around the computer. The system reaches them itself, whatever the VPN says.
func homeNetworks() []string {
	out := []string{}
	cards, _ := net.Interfaces()
	for _, card := range cards {
		if card.Flags&net.FlagUp == 0 || card.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addresses, _ := card.Addrs()
		for _, address := range addresses {
			network, err := netip.ParsePrefix(address.String())
			if err == nil && network.Addr().Is4() && network.Bits() < 31 && network.Addr().String() != core.TunAddress() {
				out = append(out, network.String())
			}
		}
	}
	return out
}
