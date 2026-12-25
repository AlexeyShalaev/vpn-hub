//go:build darwin

package iphone

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

// order tells which protocols an iPhone tries first: the ones that need the least memory. Xray XHTTP is not here: it
// takes from 60 to 150 MB, and the system ends a VPN at about 50. The interface says so too, see lib/words.dart.
var order = strings.Fields("xray outline awg awg_legacy hysteria2 openvpn")

// atOnce is how many connections the core holds. When none of them works, the next ones take their place.
const atOnce = 3

type choice struct {
	server, connection int
	rank               int
}

// fit leaves only a few connections in a profile and tells how many such sets there are. Everything that the core does
// not need stays as it is.
func fit(profileJSON, settingsJSON string, round int) (string, int, error) {
	var profile map[string]any
	var set core.Settings
	if err := json.Unmarshal([]byte(profileJSON), &profile); err != nil {
		return "", 0, err
	}
	if err := json.Unmarshal([]byte(settingsJSON), &set); err != nil {
		return "", 0, err
	}
	text := func(of map[string]any, key string) string { s, _ := of[key].(string); return s }
	servers, _ := profile["servers"].([]any)
	choices := []choice{}
	for i, one := range servers {
		server, _ := one.(map[string]any)
		id := text(server, "id")
		if set.Server != "" && set.Server != id {
			continue
		}
		connections, _ := server["connections"].([]any)
		for j, one := range connections {
			connection, _ := one.(map[string]any)
			proto := text(connection, "proto")
			rank := slices.Index(order, proto)
			if rank < 0 || text(connection, "state") != "ready" || len(set.ProtocolsOf(id, []string{proto})) == 0 {
				continue
			}
			if mine := set.ProtocolOrder[id]; len(mine) > 0 {
				rank = slices.Index(set.ProtocolsOf(id, slices.Concat(mine, order)), proto) // what the person wants first
			}
			choices = append(choices, choice{i, j, rank})
		}
	}
	slices.SortStableFunc(choices, func(a, b choice) int { return cmp.Compare(a.rank, b.rank) })
	sets := (len(choices) + atOnce - 1) / atOnce
	if sets > 0 {
		from := round % sets * atOnce
		choices = choices[from:min(from+atOnce, len(choices))]
	}
	kept := []any{}
	for i, one := range servers {
		server, _ := one.(map[string]any)
		connections, _ := server["connections"].([]any)
		few := []any{}
		for j, connection := range connections { // in the order of the hub
			if slices.ContainsFunc(choices, func(c choice) bool { return c.server == i && c.connection == j }) {
				few = append(few, connection)
			}
		}
		if len(few) > 0 {
			server["connections"] = few
			kept = append(kept, server)
		}
	}
	profile["servers"] = kept
	out, err := json.Marshal(profile)
	return string(out), sets, err
}

// ownSettings drops what an iPhone cannot do, a file from another device may have it. iOS does not tell which program
// opens a connection, and with "only these use the VPN" everything would go past it. Two servers need too much memory.
func ownSettings(settingsJSON string) (string, error) {
	var set map[string]any
	if err := json.Unmarshal([]byte(settingsJSON), &set); err != nil {
		return "", err
	}
	delete(set, "apps")
	delete(set, "onlyApps")
	delete(set, "through")
	delete(set, "own")   // no trial of it on an iPhone yet
	delete(set, "ways")  // several connections at once, and nobody has measured the memory
	delete(set, "fraud") // the list of the hub needs memory too, the one for ads that is built in is small
	delete(set, "hub")
	text, err := json.Marshal(set)
	return string(text), err
}
