package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/net/idna"
)

// Names of the groups. Names of servers and protocols never reach the core, only their ids, so a server
// called like a group cannot break anything.
const (
	groupTop  = "VPN" // also part of the DNS server addresses, so no spaces
	groupAuto = "auto"
)

var privateNetworks = []string{
	"10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/4",
}

// Profile is the answer of GET /api/v1/client/profile, only the parts the core needs.
type Profile struct {
	DirectSites []string `json:"directSites"`
	Servers     []struct {
		ID          string `json:"id"`
		Connections []struct {
			Proto string         `json:"proto"`
			State string         `json:"state"`
			Core  map[string]any `json:"core"`
		} `json:"connections"`
	} `json:"servers"`
}

// Settings are the choices of the person on this device.
type Settings struct {
	Server    string            `json:"server"`    // server id, empty for the automatic choice
	Through   string            `json:"through"`   // the server that stands before it, see chain.go: an id, "auto" or empty
	Protocols map[string]string `json:"protocols"` // server id → protocol id, absent for the automatic choice
	Order     []string          `json:"order"`     // server ids the automatic choice tries first; the others follow
	Skipped   []string          `json:"skipped"`   // server ids the automatic choice never uses
	OnlySites bool              `json:"onlySites"` // true: only the listed sites use the VPN
	Sites     []string          `json:"sites"`     // the list of the current mode
	Inside    []string          `json:"inside"`    // use the VPN whatever the other lists say (not with OnlySites)
	HubSites  bool              `json:"hubSites"`  // also use the shared list of the Hub (not with OnlySites)
	Lists     []string          `json:"lists"`     // ids of ready-made lists, see lists.go (not with OnlySites)
	DNS       string            `json:"dns"`       // own DNS server: address, https:// or tls://; empty for the default
	LAN       bool              `json:"lan"`       // keep the home network reachable
	NoAds     bool              `json:"noAds"`     // refuse connections to advertising and tracking
	Fraud     bool              `json:"fraud"`     // and to sites of fraud, see guard.go
	Allowed   []string          `json:"allowed"`   // names that stay open whatever those two lists say
	Hub       string            `json:"hub"`       // the id of the hub whose lists they are
	Hubs      []string          `json:"hubs"`      // addresses of all hubs, they stay open too
	// Programs of a computer: a file name on Windows (chrome.exe), the folder of a program elsewhere
	// (/Applications/Firefox.app, /opt/google/chrome/), a file on Linux when it has no folder of its own
	// (/usr/bin/telegram-desktop). Phones split apps with the system instead.
	Apps     []string `json:"apps"`
	OnlyApps bool     `json:"onlyApps"` // true: only these use the VPN
	Own      []Own    `json:"own"`      // WireGuard files of the person, see own.go
	Ways     []Way    `json:"ways"`     // sites and programs with a server of their own, see ways.go
	Usage    bool     `json:"usage"`    // count what takes the traffic, see usage.go
	// a service of the catalogue, or a site → "vpn", "direct" or "auto", see needs.go
	Services map[string]string `json:"services"`
	Tuning

	// Order and Skipped again, for the protocols of one server, by its id.
	ProtocolOrder   map[string][]string `json:"protocolOrder"`
	ProtocolSkipped map[string][]string `json:"protocolSkipped"`
}

// Build makes the complete config of the core out of the profile and the settings, as JSON (which is YAML).
func Build(profileJSON, settingsJSON string) (string, error) {
	var profile Profile
	var set Settings
	if err := json.Unmarshal([]byte(profileJSON), &profile); err != nil {
		return "", fmt.Errorf("profile: %w", err)
	}
	if err := json.Unmarshal([]byte(settingsJSON), &set); err != nil {
		return "", fmt.Errorf("settings: %w", err)
	}

	own := set.ownParts(profile)
	proxies, servers, connections := []any{}, []string{}, map[string][]string{}
	hosts := map[string][]string{}  // the names of servers that have no bare address
	usable := map[string][]string{} // also what only the own ways use
	found := own.city != nil
	for _, server := range profile.Servers {
		if own.city != nil && server.ID == set.Server { // of a device without a hub, see alone.go
			continue
		}
		protos := []string{}
		for _, conn := range server.Connections {
			protos = append(protos, conn.Proto)
		}
		names, used := []string{}, set.ProtocolsOf(server.ID, protos)
		for _, conn := range server.Connections {
			usual := slices.Contains(used, conn.Proto)
			if conn.State != "ready" || conn.Core == nil || !usual && !set.wants(server.ID) {
				continue
			}
			proxy, ok := cleanConnection(conn.Core)
			if !ok {
				continue
			}
			set.tune(proxy)
			if set.wants(server.ID) {
				askInside(proxy, set.nameservers(true))
			}
			set.vary(proxy)
			name := server.ID + "/" + conn.Proto
			proxy["name"] = name
			proxies = append(proxies, proxy)
			usable[server.ID] = append(usable[server.ID], name)
			if host := serverName(proxy); host != "" {
				hosts[server.ID] = append(hosts[server.ID], host)
			}
		}
		for _, proto := range used {
			if name := server.ID + "/" + proto; slices.Contains(usable[server.ID], name) {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			connections[server.ID] = names
			servers = append(servers, server.ID)
			found = found || server.ID == set.Server
		}
	}
	if len(servers) == 0 && own.city == nil {
		return "", errors.New("no server is ready")
	}
	if set.Server != "" && !found {
		// never replace the choice silently: the person may need exactly that country
		return "", errors.New("the chosen server is not ready")
	}
	all := servers
	entries, err := set.entries(servers)
	if err != nil {
		return "", err
	}
	if set.Server != "" {
		servers = []string{set.Server}
	} else {
		servers = inOrder(servers, set.Order, set.Skipped)
		if len(entries) == 1 {
			servers = slices.DeleteFunc(servers, func(id string) bool { return id == entries[0] })
		}
		if len(servers) == 0 {
			return "", errors.New("no server of the automatic choice is ready")
		}
	}

	ways := set.wayParts(usable, own.whole)
	groups := append(groupsOf(servers, all, connections, set.Server == ""), ways.groups...)
	if own.city != nil {
		groups = append(groups, own.city)
	}

	// Android tries encrypted DNS with the address we gave it; an instant refusal is better than a timeout
	rules := []string{"IP-CIDR," + tunPlace.Load().Masked().String() + ",REJECT,no-resolve", "IP-CIDR6,::/0,REJECT,no-resolve"}
	rules = append(rules, own.rules...)
	if slices.ContainsFunc(set.Hubs, atHome) {
		rules = append(rules, hubAtHome)
	}
	fraud := []string{"RULE-SET," + fraudNames + ",REJECT"}
	rules = append(rules, fraud...)
	rules = append(rules, ways.sites...)
	rules = append(rules, ways.programs...)
	rules = append(rules, appRules(set.Apps, set.OnlyApps)...)
	bySite := needRulesOf()
	target, rest := "DIRECT", groupTop
	sites := set.Sites
	if set.OnlySites {
		target, rest = groupTop, "DIRECT"
	} else if set.HubSites {
		sites = append(append([]string{}, sites...), profile.DirectSites...)
	}
	add := func(sites []string, target string) {
		for _, site := range sites {
			clean, err := NormalizeSite(site)
			if err != nil {
				continue // a bad line must not switch the VPN off; the app checks lines when they are entered
			}
			bySite = append(bySite, siteRule(clean, target)...)
		}
	}
	if !set.OnlySites {
		add(set.Inside, groupTop)
	}
	add(sites, target)
	rules = append(rules, bySite...)
	if set.LAN {
		for _, network := range privateNetworks {
			rules = append(rules, "IP-CIDR,"+network+",DIRECT,no-resolve")
		}
	}
	chosen := map[string]bool{}
	for _, id := range set.Lists {
		chosen[id] = !set.OnlySites
	}
	ready, providers := readyLists(chosen)
	maps.Copy(providers, ways.sets)
	for _, list := range guardLists { // guard.go takes their place
		providers[list] = map[string]any{"type": "inline", "behavior": "domain", "payload": []string{}}
	}
	for _, one := range needRules { // and needs.go here
		providers[one.list] = providers[adNames]
	}
	last := []string{"RULE-SET," + adNames + ",REJECT"} // the ready lists have whole zones, so it stands before them
	last = append(last, ready...)
	last = append(last, orNothing("MATCH", rest, "")...)
	rules = append(rules, last...)

	if set.DNS != "" {
		if set.DNS, err = NormalizeDNS(set.DNS); err != nil {
			return "", err
		}
	}
	through := func(way string) (list []string) {
		for _, server := range set.nameservers(false) {
			list = append(list, server+"#"+way)
		}
		return list
	}

	dns := map[string]any{
		"enable": true, "ipv6": false, "enhanced-mode": "fake-ip", "fake-ip-range": "198.18.0.1/16",
		"default-nameserver": []string{"1.1.1.1", "1.0.0.1"},
		"nameserver":         through(groupTop),
		"direct-nameserver":  directDNS,
	}
	if len(own.names) > 0 {
		dns["fake-ip-filter"], dns["nameserver-policy"] = append(own.names, usualFilter...), own.policy
	}
	if own.host != "" {
		hosts[set.Server] = []string{own.host}
	}
	if len(hosts) > 0 { // they cannot be asked through the servers themselves
		dns["proxy-server-nameserver"] = directDNS
		if far := farHosts(hosts, entries); len(far) > 0 {
			policy := map[string]any{}
			for _, host := range far {
				policy[host] = through(groupEntry)
			}
			dns["proxy-server-nameserver-policy"] = policy
		}
	}
	hideNames(own.proxies)
	hideNames(proxies)
	special := map[string]any{doorRules: slices.Concat(own.rules, fraud, ways.sites, []string{"MATCH," + groupTop})}
	if runtime.GOOS != "android" && runtime.GOOS != "ios" { // a phone lets nobody in, and has little memory
		special[guestRules] = slices.Concat(fraud, notToOwn(ways.sites), bySite, last)
	}
	config := map[string]any{
		"mode": "rule", "ipv6": false, "log-level": "error",
		"profile": map[string]any{"store-selected": false, "store-fake-ip": false},
		"dns":     dns,
		// Apps with their own encrypted DNS connect to bare addresses. The name inside the connection still
		// tells which site it is, so the site lists keep working for them.
		"sniffer": map[string]any{
			"enable": true, "parse-pure-ip": true, "override-destination": false,
			"sniff": map[string]any{
				"TLS": map[string]any{"ports": []string{"443"}}, "QUIC": map[string]any{"ports": []string{"443"}},
				"HTTP": map[string]any{"ports": []string{"80"}},
			},
		},
		"proxies": append(own.proxies, proxies...), "proxy-groups": groups,
		"rule-providers": providers, "rules": rules,
		"sub-rules": special,
		waysPart:    ways.targets,
	}
	if entries != nil {
		config[groupEntry] = map[string]any{
			"proxies": proxies, "proxy-groups": append(groupsOf(entries, all, connections, len(entries) > 1), ways.groups...),
		}
	}
	out, err := json.Marshal(config)
	return string(out), err
}

// serverName gives the name of the server of a connection, empty when it is an address.
func serverName(proxy map[string]any) string {
	if host, _ := proxy["server"].(string); !isAddress(host) {
		return strings.ToLower(host)
	}
	return ""
}

// farHosts are the names that the network here must not hear, because these servers only stand second.
func farHosts(hosts map[string][]string, entries []string) (far []string) {
	if entries == nil {
		return nil
	}
	near := []string{}
	for _, id := range entries {
		near = append(near, hosts[id]...)
	}
	for _, names := range hosts {
		for _, host := range names {
			if !slices.Contains(near, host) {
				far = append(far, host)
			}
		}
	}
	return far
}

// nameservers are asked through a way of the VPN. Bare are those that need no other server to find them.
func (set Settings) nameservers(bare bool) []string {
	u, _ := url.Parse(set.DNS)
	if set.DNS != "" && (!bare || u == nil || u.Host == "" || isAddress(u.Hostname())) {
		return []string{set.DNS}
	}
	return []string{"https://1.1.1.1/dns-query", "https://1.0.0.1/dns-query"}
}

// doorRules lead everything from the proxy of a computer, see door.go, to the VPN, but the networks of a file of the
// person to that file, see own.go, and sites with a way of their own there, see ways.go.
const doorRules = "door"

// guestRules are for the devices at home that have no app, see guests.go: the same choice of sites as on this computer, and
// nothing of the networks inside the person's own files.
const guestRules = "guests"

// notToOwn closes the sites that the person sends into a file of their own.
func notToOwn(rules []string) []string {
	rules = slices.Clone(rules)
	for i, rule := range rules {
		parts := strings.Split(rule, ",")
		to := len(parts) - 1
		if parts[to] == "no-resolve" {
			to--
		}
		if strings.HasPrefix(parts[to], "own-") {
			parts[to] = "REJECT"
			rules[i] = strings.Join(parts, ",")
		}
	}
	return rules
}

// usualFilter is what the core itself has there: how Windows finds out whether there is the internet.
var usualFilter = []string{"dns.msftncsi.com", "www.msftncsi.com", "www.msftconnecttest.com"}

// NormalizeDNS checks the address of a person's own DNS server: 9.9.9.9, https://dns.example/dns-query or
// tls://dns.example.
func NormalizeDNS(text string) (string, error) {
	s := strings.TrimSpace(text)
	if addr, err := netip.ParseAddr(s); err == nil && addr.Is4() {
		return s, nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "tls") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return "", fmt.Errorf("not a DNS server: %q", text)
	}
	return u.String(), nil
}

// ProtocolsOf gives those protocols of a server that the VPN may use, the first one first: only the one that the person
// has chosen, or all that are not left out.
func (set Settings) ProtocolsOf(server string, protos []string) []string {
	if only := set.Protocols[server]; only != "" {
		return slices.DeleteFunc(slices.Clone(protos), func(proto string) bool { return proto != only })
	}
	return set.automatic(server, protos)
}

func (set Settings) automatic(server string, protos []string) []string {
	return inOrder(protos, set.ProtocolOrder[server], set.ProtocolSkipped[server])
}

// inOrder puts servers, or protocols of one server, in the order the person has chosen. What the hub has added since then
// comes last.
func inOrder(servers, first, skipped []string) []string {
	place := func(id string) int {
		if i := slices.Index(first, id); i >= 0 {
			return i
		}
		return len(first)
	}
	used := slices.DeleteFunc(slices.Clone(servers), func(id string) bool { return slices.Contains(skipped, id) })
	slices.SortStableFunc(used, func(a, b string) int { return place(a) - place(b) })
	return used
}

// group has one member in use, see failover.go.
func group(name string, members []string) map[string]any {
	return map[string]any{"name": name, "type": "select", "proxies": members}
}

// Folders that hold everything, not one program. Settings from a file may name them.
var tooWide = regexp.MustCompile(`^/([^/]+/)?$|^/(usr|home)/[^/]+/$|^/usr/local/[^/]+/$`)

func appRules(apps []string, only bool) (rules []string) {
	names := programRules(apps)
	if len(names) == 0 {
		return nil
	}
	if only {
		return []string{"NOT,((OR,((" + strings.Join(names, "),(") + ")))),DIRECT"}
	}
	for _, name := range names {
		rules = append(rules, name+",DIRECT")
	}
	return rules
}

// programRules tells the core how to know them.
func programRules(apps []string) (names []string) {
	for _, app := range apps {
		if app == "" || strings.ContainsAny(app, ",()\r\n") { // these would break the rule apart
			continue
		}
		if !strings.HasPrefix(app, "/") {
			names = append(names, "PROCESS-NAME,"+app)
			continue
		}
		if !strings.HasSuffix(app, ".app") && !strings.HasSuffix(app, "/") {
			// the second form is a program whose file was replaced by an update while it runs
			names = append(names, "PROCESS-PATH,"+app, "PROCESS-PATH-REGEX,^"+regexp.QuoteMeta(app)+`\s`)
			continue
		}
		if tooWide.MatchString(app) {
			continue
		}
		names = append(names, "PROCESS-PATH-REGEX,^"+regexp.QuoteMeta(strings.TrimSuffix(app, "/"))+"/")
		if strings.HasSuffix(app, "/Safari.app") { // a part of the system loads the pages for it
			names = append(names, "PROCESS-NAME,com.apple.WebKit.Networking")
		}
	}
	return names
}

func siteRule(site, target string) []string {
	if strings.Contains(site, "/") {
		return orNothing("IP-CIDR,"+site, target, ",no-resolve")
	}
	return orNothing("DOMAIN-SUFFIX,"+site, target, "")
}

// orNothing closes a rule that leads to the VPN. The core skips such a rule for UDP when the server cannot carry
// it, and what no rule wants goes past the VPN. Browsers then use TCP.
func orNothing(rule, target, options string) []string {
	rules := []string{rule + "," + target + options}
	if target != "DIRECT" && target != "REJECT" {
		rules = append(rules, rule+",REJECT"+options)
	}
	return rules
}

var label = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?$`)

// NormalizeSite turns what people type or paste (a link, *.site, a Cyrillic domain, an address, a network)
// into a domain or an IPv4 network. The Hub does the same with its shared list.
func NormalizeSite(text string) (string, error) {
	bad := fmt.Errorf("not a site: %q", text)
	s := strings.ToLower(strings.TrimSpace(text))
	if prefix, err := netip.ParsePrefix(s); err == nil {
		// IPv6 never enters the tunnel, and a wide network would quietly take most of the traffic with it
		if !prefix.Addr().Is4() || prefix.Bits() < 8 {
			return "", bad
		}
		return prefix.Masked().String(), nil
	}
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	if host, port, ok := strings.Cut(s, ":"); ok && !strings.Contains(port, ":") {
		s = host
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		if !addr.Is4() {
			return "", bad
		}
		return addr.String() + "/32", nil
	}
	s = strings.Trim(strings.TrimPrefix(s, "*."), ".")
	ascii, err := idna.Lookup.ToASCII(s)
	if err != nil {
		ascii = s // underscores and similar are fine for a rule, checked below
	}
	labels := strings.Split(ascii, ".")
	// "ru" is almost always a typo; a national zone written in full, such as "рф", is allowed
	if len(ascii) > 253 || (len(labels) < 2 && !strings.HasPrefix(ascii, "xn--")) {
		return "", bad
	}
	for _, part := range labels {
		if len(part) > 63 || !label.MatchString(part) {
			return "", bad
		}
	}
	if strings.Trim(labels[len(labels)-1], "0123456789") == "" {
		return "", bad // 1.2.3 is a mistyped address, not a domain
	}
	return ascii, nil
}
