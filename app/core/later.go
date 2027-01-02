package core

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// The hub gives a device another profile whenever its owner opens one more server for the family or closes one. A new
// start of the VPN with it breaks every call and every download. So it waits for a quiet moment as long as all that is in
// use stays the way it was. Whatever starts the VPN again takes the new profile too.

const (
	quietBytes = 1 << 20 // a voice call takes twice as much in that time
	quietFor   = 3 * time.Minute
)

// calm is the moment since when less than quietBytes have gone through, and how much there had been. mu guards it.
var calm struct {
	since time.Time
	went  int64
}

// CanWait tells that the VPN works, that nothing it uses has changed in this newer profile, and that somebody may be in
// the middle of something. Ask again until it says no: only the questions measure how quiet it is.
func CanWait(profileJSON, settingsJSON string) bool {
	mu.Lock()
	defer mu.Unlock()
	if !running || !sameChoices(settingsJSON, atWork.settings) {
		return false
	}
	proxies := tunnel.Proxies()
	if _, _, health := state(proxies); health == "down" { // the new profile may have what helps
		return false
	}
	used := []string{inUse(proxies), inUse(firstOf(proxies))}
	for _, l := range lanesOf(proxies) {
		used = append(used, inUse(l.ways))
	}
	if !sameWays(atWork.profile, profileJSON, settingsJSON, used) {
		return false
	}
	up, down := statistic.DefaultManager.Total()
	now := clock()
	if went := up + down; calm.since.IsZero() || went-calm.went > quietBytes {
		calm.since, calm.went = now, went
	}
	return now.Sub(calm.since) < quietFor
}

// sameChoices leaves out what a running VPN takes without a new start, see Guard, CountUsage and LetGuests, and also these.
func sameChoices(one, other string, also ...string) bool {
	if one == other {
		return true
	}
	var a, b map[string]any
	if json.Unmarshal([]byte(one), &a) != nil || json.Unmarshal([]byte(other), &b) != nil {
		return false
	}
	for _, key := range append([]string{"noAds", "fraud", "allowed", "services", "usage", "guests"}, also...) {
		delete(a, key)
		delete(b, key)
	}
	return reflect.DeepEqual(a, b)
}

// sameWays compares what is in use, as in "s1/awg", and what the person has asked for by name: when that has not been
// there before, somebody waits for it.
func sameWays(before, after, settingsJSON string, used []string) bool {
	var old, fresh Profile
	var settings Settings
	if json.Unmarshal([]byte(before), &old) != nil || json.Unmarshal([]byte(after), &fresh) != nil ||
		json.Unmarshal([]byte(settingsJSON), &settings) != nil {
		return false
	}
	if settings.HubSites && !slices.Equal(old.DirectSites, fresh.DirectSites) {
		return false
	}
	had, has := old.cores(), fresh.cores()
	for _, name := range used { // a file of the person is not in the profile
		if was, known := had[name]; known && !reflect.DeepEqual(was, has[name]) {
			return false
		}
	}
	for _, way := range append([]Way{{Server: settings.Server}, {Server: settings.Through}}, settings.Ways...) {
		proto := way.Proto
		if proto == "" {
			proto = settings.Protocols[way.Server]
		}
		for _, name := range []string{way.Server + "/", way.Server + "/" + proto} {
			if offered(has, name) && !offered(had, name) {
				return false
			}
		}
	}
	return true
}

// offered looks for "s1/awg", or with "s1/" for any connection of that server.
func offered(cores map[string]map[string]any, name string) bool {
	for one := range cores {
		if one == name || strings.HasSuffix(name, "/") && strings.HasPrefix(one, name) {
			return true
		}
	}
	return false
}

// cores gives the connections that can be used, by their names.
func (p Profile) cores() map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, server := range p.Servers {
		for _, conn := range server.Connections {
			if conn.Core != nil {
				out[server.ID+"/"+conn.Proto] = conn.Core
			}
		}
	}
	return out
}
