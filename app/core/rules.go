package core

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Most changes only say which site or program goes where. A new start of the VPN for that would break every call and every
// download, so the running core gets other rules, and only what has to go another way now is closed: programs open it again
// at once.

// routing are the choices that may change nothing but the rules. Whether they do, the config tells: one more site for a
// server of its own does, the first one brings a new connection.
var routing = []string{"sites", "inside", "onlySites", "hubSites", "lists", "lan", "apps", "onlyApps", "ways"}

// ruling is what the running core goes by. mu guards it.
var ruling struct {
	rules []C.Rule
	parts map[string][]C.Rule // the ones of door.go and guests.go
}

func goBy(cfg *config.Config) { ruling.rules, ruling.parts = cfg.Rules, cfg.SubRules }

// rerule gives other rules to the running core. It is false when that is not enough and the VPN has to start again. Nothing
// new at all is such a case too: whoever asks then wants a new start. Dress adds the rules of the system. The caller holds mu.
func rerule(home, profileJSON, settingsJSON string, dress func(*config.Config)) bool {
	if !running || home != atWork.home || profileJSON == atWork.profile && settingsJSON == atWork.settings {
		return false
	}
	proxies := tunnel.Proxies()
	if _, _, health := state(proxies); health == "down" { // a new start may help
		return false
	}
	if !sameChoices(settingsJSON, atWork.settings, routing...) || !sameButRules(profileJSON, settingsJSON) {
		return false
	}
	cfg, err := prepare(home, profileJSON, settingsJSON)
	if err != nil {
		return false
	}
	defer closeProxies(cfg.Proxies) // the running ones stay
	dress(cfg)
	for _, list := range cfg.RuleProviders {
		if list.Initial() != nil {
			return false
		}
	}
	open := []*going{}
	for _, c := range tracked(statistic.DefaultManager, hasWay) {
		one := &going{Tracker: c, about: *c.Info().Metadata}
		one.way = one.leads(proxies)
		open = append(open, one)
	}
	Guard(home, settingsJSON)
	CountUsage(home, settingsJSON)
	for _, l := range lanesOf(proxies) {
		if was, now := linesOf(atWork.settings, l.target), linesOf(settingsJSON, l.target); !reflect.DeepEqual(was, now) {
			l.chosen()
		}
	}
	tunnel.UpdateRules(cfg.Rules, cfg.SubRules, cfg.RuleProviders)
	changed := time.Now()
	goBy(cfg)
	atWork.profile, atWork.settings = profileJSON, settingsJSON
	sights.runs(profileJSON)

	moved := []statistic.Tracker{}
	for _, one := range open {
		if one.leads(proxies) != one.way {
			moved = append(moved, one.Tracker)
		}
	}
	moved = append(moved, tracked(statistic.DefaultManager, func(c statistic.Tracker) bool { // opened in between
		return hasWay(c) && c.Info().Start.Before(changed) &&
			!slices.ContainsFunc(open, func(one *going) bool { return one.Tracker == c })
	})...)
	var turns *turnstile
	if door, _ := proxies[groupTop].(*entrance); door != nil && loudWay(proxies, inUse(proxies)) {
		turns = &door.turns
	}
	closeAll(moved, turns)
	note("other rules, %d connections change their way", len(moved))
	return true
}

// linesOf gives what the person sends to this server.
func linesOf(settingsJSON, target string) (lines []Way) {
	var set Settings
	_ = json.Unmarshal([]byte(settingsJSON), &set)
	for _, way := range set.Ways {
		if way.target() == target {
			lines = append(lines, way)
		}
	}
	return lines
}

// sameButRules compares the config of these choices with the running one.
func sameButRules(profileJSON, settingsJSON string) bool {
	rest := func(profileJSON, settingsJSON string) (parts map[string]json.RawMessage) {
		text, err := Build(profileJSON, settingsJSON)
		if err != nil || json.Unmarshal([]byte(text), &parts) != nil {
			return nil
		}
		for _, one := range []string{"rules", "sub-rules", "rule-providers"} {
			delete(parts, one)
		}
		return parts
	}
	now := rest(atWork.profile, atWork.settings)
	return now != nil && reflect.DeepEqual(now, rest(profileJSON, settingsJSON))
}

// hasWay leaves out the connections that no choice of the person leads: those of the app itself and of other VPNs.
func hasWay(c statistic.Tracker) bool {
	m := c.Info().Metadata
	return m != nil && m.Type != C.INNER && m.SpecialProxy == "" && c.Info().RulePayload != besideRule{}.Payload()
}

// going is a connection of a program.
type going struct {
	statistic.Tracker
	about  C.Metadata // a copy, rules write into it
	looked bool       // for the program
	way    string
}

// leads finds the way of a connection by the rules of this moment, like the core does for a new one. What the guard closes
// now is left out: that holds for new connections only, and asking would count as an attempt to open it.
func (o *going) leads(proxies map[string]C.Proxy) string {
	list, ok := ruling.parts[o.about.SpecialRules]
	if !ok {
		list = ruling.rules
	}
	helper := C.RuleMatchHelper{ResolveIP: func() {}, FindProcess: o.findProgram}
	if tunnel.FindProcessMode() == process.FindProcessOff { // a rule does it, see beside_linux.go
		helper.FindProcess = nil
	}
	for _, rule := range list {
		if guest, ok := rule.(guestRule); ok { // without a look where the name leads
			rule = guest.Rule
		}
		if _, system := rule.(ofSystem); system || slices.ContainsFunc(rule.ProviderNames(), func(name string) bool { return slices.Contains(guardLists, name) }) {
			continue
		}
		found, way := rule.Match(&o.about, helper)
		if proxy := proxies[way]; found && proxy != nil && (o.about.NetWork != C.UDP || proxy.SupportUDP()) {
			return way
		}
	}
	return "DIRECT"
}

func (o *going) findProgram() {
	if o.looked || o.about.Process != "" {
		return
	}
	o.looked = true
	if process.DefaultPackageNameResolver != nil { // Android
		o.about.Process, _ = process.FindPackageName(&o.about)
	} else if _, path, err := process.FindProcessName(o.about.NetWork.String(), o.about.SrcIP, int(o.about.SrcPort)); err == nil {
		o.about.Process, o.about.ProcessPath = filepath.Base(path), path
	}
}

// ofSystem marks the rules that stand before those of the person and do not depend on them.
type ofSystem interface{ ofSystem() }
