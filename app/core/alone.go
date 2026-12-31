package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/metacubex/mihomo/tunnel"
)

// Alone is the place of a device that has no hub, instead of the id of one. Its cities are the person's own connections
// for the whole internet, see own.go, and "automatic" takes them like the servers of a hub.
const Alone = "own"

// OwnProfile makes the profile of that place out of the choices of the person, in the form in which the answer of a hub
// is kept. It is empty when no connection can carry the whole internet.
func OwnProfile(stateJSON string) string {
	var state struct {
		Own []Own `json:"own"`
	}
	if json.Unmarshal([]byte(stateJSON), &state) != nil {
		return ""
	}
	type connection struct {
		Proto string         `json:"proto"`
		State string         `json:"state"`
		Core  map[string]any `json:"core"`
	}
	type server struct {
		ID          string       `json:"id"`
		Name        string       `json:"name"`
		Location    string       `json:"location"`
		State       string       `json:"state"`
		Connections []connection `json:"connections"`
	}
	servers, known, used := []server{}, map[string]bool{}, []any{}
	for _, own := range state.Own {
		conn, ok := own.connection()
		if !ok || !own.On || !own.Whole() || !ownID.MatchString(own.ID) || known[own.ID] {
			continue
		}
		delete(conn, "names") // they work only while this one is chosen by itself
		known[own.ID], used = true, append(used, own.ID, conn)
		servers = append(servers, server{own.ID, own.Name, "", "ready", []connection{{own.protocol(), "ready", conn}}})
	}
	if len(servers) == 0 {
		return ""
	}
	text, _ := json.Marshal(used) // another name is no reason to connect again
	sum := sha256.Sum256(text)
	return asJSON(map[string]any{"profile": map[string]any{
		"schema": 1, "revision": hex.EncodeToString(sum[:8]), "directSites": []string{}, "servers": servers,
	}})
}

// has tells whether the profile offers this server.
func (p Profile) has(id string) bool {
	for _, server := range p.Servers {
		if server.ID == id {
			return true
		}
	}
	return false
}

// Gone tells that the running VPN uses a connection of the person's own that they have removed or turned off since. It
// must not go on with that key, also when there is nothing else to connect to.
func Gone(settingsJSON string) bool {
	var set struct{ Own []Own }
	if json.Unmarshal([]byte(settingsJSON), &set) != nil {
		return false
	}
	mu.Lock()
	defer mu.Unlock()
	if !running {
		return false
	}
	proxies := tunnel.Proxies()
	used := []string{serverOf(inUse(proxies))}
	if entry := entryOf(proxies); entry != nil {
		used = append(used, serverOf(inUse(entry.way)))
	}
	return slices.ContainsFunc(used, func(id string) bool {
		return ownID.MatchString(id) && !slices.ContainsFunc(set.Own, func(own Own) bool { return own.ID == id && own.On })
	})
}
