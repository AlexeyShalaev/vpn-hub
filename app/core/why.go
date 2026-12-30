package core

import (
	"encoding/json"
	"net/netip"
	"slices"
	"strings"

	"github.com/metacubex/mihomo/component/trie"
)

// Which of the choices of the person decides where a site goes? The answer comes from the settings, in the order that the
// rules of Build have, see TestWhyAgreesWithTheRules. Nothing is opened and nobody is asked, so it also tells what other
// settings would do.

// Reason is one answer of Why.
type Reason struct {
	What string `json:"what"` // the question as it was
	Site string `json:"site"` // that was looked at: the page of a service. Empty for a program
	Way  string `json:"way"`  // vpn, direct, blocked, or where a line of the person leads: a server, server/protocol or a file
	// own, fraud, way, program, service, inside, only, site, hub, home, ads, list, or rest when nothing is said about it
	Rule string `json:"rule"`
	By   string `json:"by"`   // the line, the service or the list that decides
	Auto bool   `json:"auto"` // the service finds its way itself, and this is what it has now
}

const wayBlocked = "blocked"

// Why answers with JSON, one Reason for each question: a site, an address, the id of a service, or "app:" and a program.
// What is none of them is left out.
func Why(home, profileJSON, settingsJSON string, questions []string) string {
	var profile Profile
	w := whyWork{opens: passed.known(home, placeNow())}
	_ = json.Unmarshal([]byte(profileJSON), &profile)
	_ = json.Unmarshal([]byte(settingsJSON), &w.Settings)
	w.guard, w.hubSites = w.guardNow(), cleanSites(profile.DirectSites)
	w.Sites, w.Inside = cleanSites(w.Sites), cleanSites(w.Inside)
	out := []Reason{}
	for _, what := range questions {
		if one, ok := w.why(what); ok {
			one.What = what
			out = append(out, one)
		}
	}
	text, _ := json.Marshal(out)
	return string(text)
}

type whyWork struct {
	Settings
	guard    *guard
	opens    map[string]passedOne // without the VPN, in this network
	hubSites []string
}

// guardNow is the guard for settings that may not be at work. The lists of the hub are known only while the VPN runs.
func (set Settings) guardNow() *guard {
	guardWork.Lock()
	defer guardWork.Unlock()
	g := &guard{lists: map[string]*trie.DomainSet{}, needs: set.needs(), allowed: cleanSites(slices.Concat(set.Allowed, set.Hubs))}
	for list, loaded := range guardWork.loaded {
		if set.guards(list) {
			g.lists[list] = loaded.set
		}
	}
	if set.NoAds {
		if g.builtin = guardWork.builtin; g.builtin == nil {
			g.builtin = builtinAds()
		}
	}
	return g
}

func cleanSites(list []string) (sites []string) {
	for _, text := range list {
		if site, err := NormalizeSite(text); err == nil {
			sites = append(sites, site)
		}
	}
	return sites
}

func (w whyWork) why(what string) (Reason, bool) {
	if program, ok := strings.CutPrefix(what, usedByProgram); ok {
		return w.whyProgram(program), program != ""
	}
	if one, ok := services()[what]; ok {
		if one.Kind == sharedKind {
			return w.rest(), true
		}
		what, _, _ = strings.Cut(strings.TrimPrefix(one.pages[0], "~"), "/")
	}
	site, err := NormalizeSite(what)
	if err != nil {
		return Reason{}, false
	}
	out := w.whySite(site)
	out.Site = strings.TrimSuffix(site, "/32")
	return out, true
}

func (w whyWork) whySite(site string) Reason {
	host, ip := site, netip.Addr{}
	if network, err := netip.ParsePrefix(site); err == nil {
		host, ip = "", network.Addr()
	}
	if one, line := w.ownAt(site); line != "" {
		return Reason{Way: one, Rule: "own", By: line}
	}
	if name := w.guard.closes(fraudNames, host); name != "" {
		return Reason{Way: wayBlocked, Rule: "fraud", By: name}
	}
	ad := w.guard.closes(adNames, host)
	closed := Reason{Way: wayBlocked, Rule: "ads", By: ad}
	if target, line, set := led(site, w.Ways); target != "" {
		if set && ad != "" {
			return closed
		}
		return Reason{Way: target, Rule: "way", By: line}
	}
	if what, way := w.guard.needAt(host, ip); way != "" {
		if ad != "" {
			return closed
		}
		out := Reason{Way: way, Rule: "service", By: what}
		if way == needsCheck {
			out.Way, out.Auto = needsVPN, true
			if w.opens[what].Result == pastOpens {
				out.Way = needsNoVPN
			}
		}
		return out
	}
	if line := lineFor(site, w.Inside); line != "" && !w.OnlySites {
		return Reason{Way: needsVPN, Rule: "inside", By: line}
	}
	if line := lineFor(site, w.Sites); line != "" {
		if w.OnlySites {
			return Reason{Way: needsVPN, Rule: "only", By: line}
		}
		return Reason{Way: needsNoVPN, Rule: "site", By: line}
	}
	if line := lineFor(site, w.hubSites); line != "" && w.HubSites && !w.OnlySites {
		return Reason{Way: needsNoVPN, Rule: "hub", By: line}
	}
	if line := lineFor(site, privateNetworks); line != "" && w.LAN {
		return Reason{Way: needsNoVPN, Rule: "home", By: line}
	}
	if ad != "" {
		return closed
	}
	if list := ReadyList(site, w.Lists); list != "" && !w.OnlySites {
		return Reason{Way: needsNoVPN, Rule: "list", By: list}
	}
	return w.rest()
}

func (w whyWork) rest() Reason {
	if w.OnlySites {
		return Reason{Way: needsNoVPN, Rule: "rest"}
	}
	return Reason{Way: needsVPN, Rule: "rest"}
}

// whyProgram is for what has no name of a site.
func (w whyWork) whyProgram(program string) Reason {
	is := func(app string) bool { return app == program || programName(app) == program }
	for _, way := range w.Ways {
		if way.Server != "" && way.App != "" && is(way.App) {
			return Reason{Way: way.target(), Rule: "way", By: way.App}
		}
	}
	i := slices.IndexFunc(w.Apps, is)
	if i >= 0 && !w.OnlyApps {
		return Reason{Way: needsNoVPN, Rule: "program", By: w.Apps[i]}
	}
	if i < 0 && w.OnlyApps && len(programRules(w.Apps)) > 0 {
		return Reason{Way: needsNoVPN, Rule: "program"}
	}
	return w.rest()
}

// ownAt gives the file that has the site inside, and its line.
func (w whyWork) ownAt(site string) (id, line string) {
	for _, own := range w.Own {
		if !own.On || !ownID.MatchString(own.ID) || own.Whole() && own.ID != w.Server {
			continue
		}
		names := []string{}
		for _, text := range own.Names {
			if name, err := NormalizeOwnName(text); err == nil {
				names = append(names, name)
			}
		}
		if line := lineFor(site, append(own.inner(), names...)); line != "" {
			return own.ID, line
		}
	}
	return "", ""
}

// lineFor gives the line of a list that takes in a site or a network.
func lineFor(site string, list []string) string {
	for _, one := range list {
		if takesIn(one, site) {
			return one
		}
	}
	return ""
}

func takesIn(whole, site string) bool {
	if strings.Contains(site, "/") || strings.Contains(whole, "/") {
		return within(site, whole)
	}
	return inZone(site, whole)
}
