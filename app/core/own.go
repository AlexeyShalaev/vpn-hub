package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"golang.org/x/net/publicsuffix"
)

// This file is about the WireGuard files of the person: a cluster of a study project, a router at home. A file with a few
// networks works next to the servers of the hub: its networks go through it and nowhere else, also when its server is
// silent, or the addresses and names inside would reach strangers. A file for the whole internet is one more city, and so
// is a key of another protocol, see own_link.go.

// Own is such a file in the settings, without what the app has no use for.
type Own struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	On       bool           `json:"on"`
	Networks []string       `json:"networks"` // IPv4 only; everything stands first, if it is there
	Names    []string       `json:"names"`    // sites inside, with their subdomains; the person changes them
	DNS      []string       `json:"dns"`      // servers inside the networks
	Core     map[string]any `json:"core"`     // the connection, like those of a hub

	// The list that it came with, and its name there, see own_list.go. Empty for a single file or key.
	From string `json:"from,omitempty"`
	Item string `json:"item,omitempty"`
}

const everything = "0.0.0.0/0"

// Whole tells that the file is for all the traffic, so it is a city.
func (o Own) Whole() bool { return slices.Contains(o.Networks, everything) }

// inner are the networks that go through the file whatever the city is.
func (o Own) inner() []string {
	return slices.DeleteFunc(slices.Clone(o.Networks), func(network string) bool { return network == everything })
}

var ownID = regexp.MustCompile(`^own-[a-z0-9]{4,32}$`)

// protocol is the second half of the name of its connection when it is the city.
func (o Own) protocol() string {
	kind, _ := o.Core["type"].(string)
	return kind
}

// connection gives the connection for the core. False means that it cannot be used.
func (o Own) connection() (map[string]any, bool) {
	conn, ok := cleanConnection(o.Core)
	if ok && in(keyTypes, o.protocol()) {
		port, _ := conn["port"].(float64)
		server, _ := conn["server"].(string)
		conn["udp"] = true
		return conn, o.Whole() && port >= 1 && port <= 65535 && goodHost(server)
	}
	if !ok || conn["type"] != "wireguard" || !keyFits(conn["private-key"]) || !keyFits(conn["public-key"]) {
		return nil, false
	}
	if shared, given := conn["pre-shared-key"]; given && !keyFits(shared) {
		return nil, false
	}
	address, _ := conn["ip"].(string)
	port, _ := conn["port"].(float64)
	server, _ := conn["server"].(string)
	if ip, err := netip.ParseAddr(address); err != nil || !ip.Is4() || port < 1 || port > 65535 || !goodHost(server) {
		return nil, false
	}
	conn["udp"] = true
	if !isAddress(server) {
		conn["refresh-server-ip-interval"] = 300 // a router at home often gets another address
	}
	if !o.Whole() {
		delete(conn, "persistent-keepalive") // nobody calls from there, and it would only empty the battery
	}
	conn["names"] = append([]string{}, o.Names...) // for ownWay
	return conn, true
}

func keyFits(value any) bool {
	text, _ := value.(string)
	key, err := base64.StdEncoding.DecodeString(text)
	return err == nil && len(key) == 32
}

func isAddress(host string) bool {
	_, err := netip.ParseAddr(host)
	return err == nil
}

func goodHost(host string) bool {
	return isAddress(host) || len(host) <= 253 && !slices.ContainsFunc(strings.Split(strings.ToLower(host), "."), func(part string) bool {
		return len(part) > 63 || !label.MatchString(part)
	})
}

// ownParts is what the files add to the config.
type ownParts struct {
	proxies []any
	city    map[string]any    // the group of the file that is chosen as the city
	rules   []string          // stand before all others
	names   []string          // get their real addresses
	policy  map[string]any    // who knows these names
	host    string            // the name of the city's server, when it has one
	whole   map[string]string // files for the whole internet by their ids, and the connections of these
}

// ownParts looks into the profile too: without a hub the files for the whole internet are its servers, see alone.go.
func (set Settings) ownParts(profile Profile) ownParts {
	parts := ownParts{policy: map[string]any{}, whole: map[string]string{}}
	for _, own := range set.Own {
		if !own.On || !ownID.MatchString(own.ID) {
			continue
		}
		way := own.ID
		conn, ok := own.connection()
		if own.Whole() && own.ID != set.Server {
			if ok && set.wants(own.ID) && profile.has(own.ID) {
				parts.whole[own.ID] = own.ID + "/" + own.protocol()
			} else if ok && set.wants(own.ID) { // only for the sites of an own way, see ways.go
				set.tune(conn)
				delete(conn, "persistent-keepalive")
				conn["name"] = way
				askInside(conn, set.nameservers(true))
				if len(own.DNS) > 0 {
					askInside(conn, own.DNS)
				}
				parts.proxies, parts.whole[own.ID] = append(parts.proxies, conn), way
			}
			continue
		}
		if own.Whole() {
			if !ok {
				continue
			}
			way += "/" + own.protocol()
			parts.city, parts.whole[own.ID] = group(own.ID, []string{way}), way
			if host := conn["server"].(string); !isAddress(host) {
				parts.host = strings.ToLower(host)
			}
		}
		if ok {
			set.tune(conn)
			if own.protocol() != "wireguard" {
				set.vary(conn)
			}
			conn["name"] = way
			parts.proxies = append(parts.proxies, conn)
		} else {
			way = "REJECT" // rather nothing than another way
		}
		networks := []string{}
		for _, text := range own.inner() {
			if network, err := netip.ParsePrefix(text); err == nil && network.Addr().Is4() {
				networks = append(networks, "IP-CIDR,"+network.Masked().String())
				parts.rules = append(parts.rules, "IP-CIDR,"+network.Masked().String()+","+way+",no-resolve")
			}
		}
		servers := []string{}
		for _, server := range own.DNS {
			if ip, err := netip.ParseAddr(server); err == nil && ip.Is4() && ok {
				servers = append(servers, server+"#"+way)
			}
		}
		for _, text := range own.Names {
			name, err := NormalizeOwnName(text)
			if err != nil || slices.Contains(parts.names, "+."+name) {
				continue
			}
			parts.names = append(parts.names, "+."+name)
			if len(servers) > 0 {
				parts.policy["+."+name] = servers
			}
			// A program may come with the name instead of the address: through the proxy, or with a made-up address
			// that it has got before. Without an address the name goes nowhere, or a server of the hub would hear it.
			if len(networks) > 0 {
				parts.rules = append(parts.rules, "AND,((DOMAIN-SUFFIX,"+name+"),(OR,(("+strings.Join(networks, "),(")+")))),"+way)
			}
			parts.rules = append(parts.rules, "AND,((DOMAIN-SUFFIX,"+name+"),(NOT,((IP-CIDR,"+everything+")))),REJECT")
		}
	}
	return parts
}

// NormalizeOwnName gives the clean form of a name inside a file: node1.cluster.local, or only lan. A zone of the internet,
// such as com, is refused: all its names would be told to the DNS server of the file.
func NormalizeOwnName(text string) (string, error) {
	name, err := NormalizeSite(text)
	if err != nil {
		name = strings.Trim(strings.ToLower(strings.TrimSpace(text)), "~*.")
		if !label.MatchString(name) || strings.Trim(name, "0123456789") == "" {
			return "", err
		}
	}
	if zone, known := publicsuffix.PublicSuffix(name); strings.Contains(name, "/") || known && zone == name {
		return "", fmt.Errorf("not a name of a network: %q", text)
	}
	return name, nil
}

// --- reading a file ---

// wrongFile is what the person sees, in Russian and in English. It has no keys.
type wrongFile [2]string

func (w wrongFile) Error() string { return w[1] }

func wrong(ru, en string) error { return wrongFile{ru, en} }

// OwnFile reads a file for the interface: {"own": {…}, "ignored": ["PostUp"]} or {"error": {"ru": "…", "en": "…"}}. For
// several keys it gives a list, see ownList, and for the address of a list {"link": "https://…"}.
func OwnFile(text string) string {
	if link := linkOf(text); link != "" {
		return asJSON(map[string]string{"link": link})
	}
	own, ignored, err := ReadOwn(text)
	if err == nil {
		return asJSON(map[string]any{"own": own, "ignored": ignored})
	}
	if list, bad := readServers(text); bad == nil && (len(list.List) > 0 || len(list.Skipped) > 1) {
		return asJSON(list)
	}
	return asJSON(map[string]any{"error": textsOf(err)})
}

const amneziaNumbers, amneziaTexts = "jc jmin jmax s1 s2 s3 s4", "h1 h2 h3 h4 i1 i2 i3 i4 i5"

// What the file may tell to a system but means nothing here. The commands are never run.
var ownIgnored = strings.Fields("PreUp PostUp PreDown PostDown")

// ReadOwn understands a file of WireGuard or AmneziaWG, also inside a key of AmneziaVPN. Ignored are the lines that change nothing here.
func ReadOwn(text string) (own Own, ignored []string, err error) {
	text = strings.TrimPrefix(text, "\ufeff")
	if trimmed := strings.TrimSpace(text); strings.HasPrefix(trimmed, "vpn://") {
		if text, own.Name, err = amneziaKey(trimmed); err != nil {
			return own, nil, err
		}
	}
	if trimmed := strings.TrimSpace(text); isKey(trimmed) {
		name := own.Name
		if own, ignored, err = ReadLink(trimmed); own.Name == "" {
			own.Name = name
		}
		return own, ignored, err
	}
	ignored = []string{}
	skip := func(what string) {
		if !slices.Contains(ignored, what) {
			ignored = append(ignored, what)
		}
	}
	values := map[string][]string{} // "peer.allowedips" → every value
	section, peers := "", 0
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(strings.Trim(line, "[] \t"))
			if section == "peer" {
				peers++
			} else if section == "device" { // of AmneziaWG 3, about the same device
				section = "interface"
			}
			continue
		}
		name, value, found := strings.Cut(line, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		key := section + "." + strings.ToLower(name)
		option := strings.TrimPrefix(key, "interface.")
		switch {
		case !found || section == "" || len(name) > 40:
		case in("address dns privatekey mtu", option) || in(amneziaNumbers+" "+amneziaTexts, option) || awg3Line(option),
			in("peer.publickey peer.presharedkey peer.endpoint peer.allowedips peer.persistentkeepalive", key):
			if value == "" {
				continue
			}
			if in("address dns peer.allowedips", strings.TrimPrefix(key, "interface.")) {
				for _, one := range strings.Split(value, ",") {
					if one = strings.TrimSpace(one); one != "" {
						values[option] = append(values[option], one)
					}
				}
			} else {
				values[option] = []string{value}
			}
		case in("listenport table fwmark saveconfig", option): // ways of the system to do what the app does itself
		default:
			for _, known := range ownIgnored {
				if strings.EqualFold(known, name) {
					name = known
				}
			}
			skip(name)
		}
	}
	first := func(key string) string {
		if len(values[key]) == 0 {
			return ""
		}
		return values[key][0]
	}
	switch {
	case first("privatekey") == "" && peers == 0:
		return own, nil, wrong("Это не файл WireGuard: в нём нет разделов [Interface] и [Peer]",
			"This is not a WireGuard file: it has no [Interface] and [Peer] parts")
	case peers > 1:
		return own, nil, wrong("В файле несколько серверов: больше одного раздела [Peer]. Приложение умеет только один. Сделайте отдельный файл для каждого",
			"The file has several servers: more than one [Peer] part. The app takes only one. Make a file for each of them")
	case peers == 0:
		return own, nil, wrong("В файле нет сервера: раздела [Peer]", "The file has no server: no [Peer] part")
	}
	for _, key := range [][2]string{{"privatekey", "PrivateKey"}, {"peer.publickey", "PublicKey"}, {"peer.presharedkey", "PresharedKey"}} {
		if value := first(key[0]); !keyFits(value) && (value != "" || key[0] != "peer.presharedkey") {
			return own, nil, wrong("Ключ "+key[1]+" в файле отсутствует или испорчен. Скопируйте файл ещё раз целиком",
				"The key "+key[1]+" is missing or broken. Copy the whole file once more")
		}
	}
	core := map[string]any{"type": "wireguard", "udp": true, "private-key": first("privatekey"), "public-key": first("peer.publickey")}
	if shared := first("peer.presharedkey"); shared != "" {
		core["pre-shared-key"] = shared
	}
	host, port, _ := net.SplitHostPort(first("peer.endpoint"))
	number, _ := strconv.ParseUint(port, 10, 16)
	if number == 0 || !goodHost(host) {
		return own, nil, wrong("Не указан или испорчен адрес сервера (Endpoint). Он выглядит так: vpn.example.com:51820",
			"The address of the server (Endpoint) is missing or broken. It looks like vpn.example.com:51820")
	}
	core["server"], core["port"] = host, float64(number)
	for _, text := range values["address"] {
		if ip, err := addressOf(text); err == nil && ip.Is4() && core["ip"] == nil {
			core["ip"] = ip.String()
		}
	}
	if core["ip"] == nil {
		return own, nil, wrong("Не указан адрес IPv4 этого устройства (Address)", "The IPv4 address of this device (Address) is missing")
	}
	if own.Networks, err = networksOf(values["peer.allowedips"], skip); err != nil {
		return own, nil, err
	}
	own.Names, own.DNS = []string{}, []string{}
	for _, text := range values["dns"] {
		if ip, err := netip.ParseAddr(text); err == nil {
			if ip.Is4() && slices.ContainsFunc(own.Networks, func(network string) bool { return netip.MustParsePrefix(network).Contains(ip) }) {
				own.DNS = append(own.DNS, text)
			} else {
				skip("DNS " + text)
			}
		} else if name, err := NormalizeOwnName(text); err == nil {
			own.Names = append(own.Names, name)
		} else {
			skip("DNS " + text)
		}
	}
	for option, key := range map[string]string{"mtu": "mtu", "peer.persistentkeepalive": "persistent-keepalive"} {
		text := first(option)
		if option != "mtu" { // a range since AmneziaWG 3; the core wants one number
			text, _, _ = strings.Cut(strings.Trim(text, "()"), "-")
			text = strings.TrimSpace(text)
		}
		if text != "" && !strings.EqualFold(text, "off") {
			number, err := strconv.ParseUint(text, 10, 16)
			if err != nil {
				return own, nil, wrongLine(option)
			}
			core[key] = float64(number)
		}
	}
	amnezia := map[string]any{}
	for _, option := range strings.Fields(amneziaNumbers) {
		if text := first(option); text != "" {
			number, err := strconv.ParseUint(text, 10, 16)
			if err != nil {
				return own, nil, wrongLine(option)
			}
			amnezia[option] = float64(number)
		}
	}
	for _, option := range strings.Fields(amneziaTexts) {
		if text := first(option); text != "" {
			amnezia[option] = text
		}
	}
	for line, name := range awg3 {
		if text := first(strings.ToLower(line)); text != "" {
			value, ok := awg3Value(name, text)
			if !ok {
				return own, nil, wrong("Непонятное значение в строке "+line, "The value in the line "+line+" is not clear")
			}
			if value != nil {
				amnezia[name] = value
			}
		}
	}
	if len(amnezia) > 0 {
		core["amnezia-wg-option"] = amnezia
	}
	if own.Core = core; !sane(core) {
		return own, nil, wrong("В файле есть числа, с которыми соединение не работает. Проверьте MTU, Jc, Jmin, Jmax и S1–S4",
			"The file has numbers that no connection can work with. Check MTU, Jc, Jmin, Jmax and S1–S4")
	}
	return own, ignored, nil
}

func awg3Line(option string) bool {
	for line := range awg3 {
		if strings.EqualFold(line, option) {
			return true
		}
	}
	return false
}

// awg3Value understands what stands in such a line. Nil is for one that switches something off.
func awg3Value(name, text string) (value any, ok bool) {
	text = strings.Join(strings.Fields(text), "")
	if name == headerKey {
		if key, err := hex.DecodeString(text); err == nil && len(key) == 32 {
			text = base64.StdEncoding.EncodeToString(key)
		}
		return text, keyFits(text)
	}
	text = strings.ToLower(text)
	if in("0 0-0 off no false disabled", text) {
		return nil, true
	}
	if in(awg3Switches, name) {
		return true, in("on yes true 1 enabled", text)
	}
	_, ok = saneRange(awg3Range, text)
	return text, ok
}

func wrongLine(option string) error {
	name := strings.ToUpper(strings.TrimPrefix(option, "peer."))
	return wrong("В строке "+name+" должно быть число", "The line "+name+" must have a number")
}

func addressOf(text string) (netip.Addr, error) {
	if network, err := netip.ParsePrefix(text); err == nil {
		return network.Addr(), nil
	}
	return netip.ParseAddr(text)
}

func networksOf(list []string, skip func(string)) ([]string, error) {
	all := neighbour{}
	for _, text := range list {
		ip, err := addressOf(text)
		if err != nil {
			return nil, wrong("Непонятная сеть в AllowedIPs: "+text, "A network in AllowedIPs is not clear: "+text)
		}
		if !ip.Is4() {
			skip("IPv6")
			continue
		}
		network, err := netip.ParsePrefix(text)
		if err != nil {
			network = netip.PrefixFrom(ip, 32)
		}
		if network = network.Masked(); !slices.Contains(all.Networks, network) {
			all.Networks = append(all.Networks, network)
		}
	}
	if len(all.Networks) == 0 {
		return nil, wrong("Не указаны сети, которые открывает файл (AllowedIPs), или там только IPv6",
			"The networks that the file opens (AllowedIPs) are missing, or there is only IPv6")
	}
	out := []string{}
	if all.whole() { // also as a long list with holes for the home network
		out = append(out, everything)
	}
	for _, network := range all.Networks {
		private := slices.ContainsFunc(privateNetworks, func(text string) bool {
			wide := netip.MustParsePrefix(text)
			return wide.Contains(network.Addr()) && wide.Bits() <= network.Bits()
		})
		if network.Bits() > 0 && (private || !all.whole()) {
			out = append(out, network.String())
		}
	}
	return out, nil
}

// Clash lists what two files both want: networks and names. Only one of them can be on then.
func (o Own) Clash(other Own) (what []string) {
	add := func(one string) {
		if !slices.Contains(what, one) {
			what = append(what, one)
		}
	}
	for _, mine := range o.inner() {
		for _, theirs := range other.inner() {
			a, e1 := netip.ParsePrefix(mine)
			b, e2 := netip.ParsePrefix(theirs)
			if e1 == nil && e2 == nil && a.Overlaps(b) {
				if a.Bits() > b.Bits() {
					add(mine)
				} else {
					add(theirs)
				}
			}
		}
	}
	for _, mine := range o.Names {
		for _, theirs := range other.Names {
			if mine == theirs || strings.HasSuffix(mine, "."+theirs) {
				add(mine)
			} else if strings.HasSuffix(theirs, "."+mine) {
				add(theirs)
			}
		}
	}
	return what
}

func masked(networks []string) (out []string) {
	for _, text := range networks {
		if network, err := netip.ParsePrefix(text); err == nil {
			out = append(out, network.Masked().String())
		}
	}
	return out
}

// LookOwn tells what is in the way of a file, for the interface. It gets {"own": all files, "id": which one, "home": the
// networks of the device} and gives {"clash": [{"id": "…", "what": ["10.0.0.0/8"]}], "home": ["192.168.1.0/24"]}, with
// only the files that are on.
func LookOwn(text string) string {
	type clash struct {
		ID   string   `json:"id"`
		What []string `json:"what"`
	}
	var ask struct {
		Own  []Own
		ID   string
		Home []string
	}
	out := struct {
		Clash []clash  `json:"clash"`
		Home  []string `json:"home"`
	}{[]clash{}, []string{}}
	_ = json.Unmarshal([]byte(text), &ask)
	if i := slices.IndexFunc(ask.Own, func(o Own) bool { return o.ID == ask.ID }); i >= 0 {
		mine := ask.Own[i]
		for _, other := range ask.Own {
			if what := mine.Clash(other); other.On && other.ID != mine.ID && len(what) > 0 {
				out.Clash = append(out.Clash, clash{other.ID, what})
			}
		}
		out.Home = append(out.Home, mine.Clash(Own{Networks: masked(ask.Home)})...)
	}
	answer, _ := json.Marshal(out)
	return string(answer)
}

// --- a file at work ---

// ownWay is a file at work.
type ownWay struct {
	C.ProxyAdapter
	names []string
	road  *road
}

// newOwnWay makes the connection out of its settings. It is silent until a program wants something inside.
func newOwnWay(settings map[string]any, out C.Dialer) (*ownWay, error) {
	amnezia, _ := settings["amnezia-wg-option"].(map[string]any)
	padding, _ := strconv.Atoi(fmt.Sprint(amnezia["s1"]))
	names := []string{}
	switch list := settings["names"].(type) {
	case []string:
		names = list
	case []any:
		for _, name := range list {
			names = append(names, fmt.Sprint(name))
		}
	}
	settings = maps.Clone(settings)
	delete(settings, "names")
	way := &ownWay{names: names, road: &road{out: out, greeting: 148 + padding, answer: make(chan struct{}, 1)}}
	way.road.tails = fmt.Sprint(amnezia["random-trailers"]) == "true"
	proxy, err := adapter.ParseProxy(settings, adapter.WithDialerForAPI(way.road))
	if err == nil {
		way.ProxyAdapter = proxy.Adapter()
	}
	return way, err
}

// watchOwn puts it in the place of the connection that the core has made. Through is for the way through another server.
func watchOwn(whole *adapter.Proxy, settings map[string]any, through C.Dialer) error {
	name, _ := settings["name"].(string)
	if through == nil || !strings.Contains(name, "/") { // the networks of a file have nothing to do with the city
		through = dialer.NewDialer()
	} else {
		fitInside(settings)
	}
	way, err := newOwnWay(settings, through)
	if err == nil {
		_ = whole.ProxyAdapter.Close()
		whole.ProxyAdapter = way
	}
	return err
}

// road is the way of the packets to the server of a file. WireGuard tells nobody whether its server answers. But it greets
// the server again and again until there is an answer, so counting is enough and nothing has to be asked: a file that
// nobody uses stays silent.
type road struct {
	out      C.Dialer
	greeting int  // how long the first packet is
	tails    bool // and that is only the least, see greets
	answer   chan struct{}

	mu      sync.Mutex
	greeted time.Time // the last time
	greets  int       // without an answer
	heard   time.Time
}

const forgotten = 3 * time.Minute // after the last greeting nobody knows any more

func (r *road) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	for {
		conn, err := r.out.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		if fmt.Sprint(conn.LocalAddr()) != address {
			return watchedConn{conn, r}, nil
		}
		// A server on this computer has stopped, and the system gave its port to us: we would hear only ourselves, take
		// that for an answer and never let the server start again.
		defer conn.Close() // the next one gets another port
	}
}

func (r *road) ListenPacket(ctx context.Context, network, address string, to netip.AddrPort) (net.PacketConn, error) {
	return r.out.ListenPacket(ctx, network, address, to)
}

type watchedConn struct {
	net.Conn
	road *road
}

func (c watchedConn) SetReadBuffer(size int) error {
	if conn, ok := c.Conn.(interface{ SetReadBuffer(int) error }); ok {
		return conn.SetReadBuffer(size)
	}
	return nil
}

func (c watchedConn) SetWriteBuffer(size int) error {
	if conn, ok := c.Conn.(interface{ SetWriteBuffer(int) error }); ok {
		return conn.SetWriteBuffer(size)
	}
	return nil
}

func (c watchedConn) Write(packet []byte) (int, error) {
	c.road.sent(len(packet), time.Now())
	return c.Conn.Write(packet)
}

// With tails of any length a greeting looks like all the rest. But while the server is silent there is nothing else, and
// the next one comes after five seconds.
const nextGreeting = 4 * time.Second

func (r *road) sent(size int, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if size == r.greeting || r.tails && size > r.greeting && now.Sub(r.greeted) > nextGreeting {
		r.greets++
		r.greeted = now
	}
}

func (c watchedConn) Read(packet []byte) (int, error) {
	n, err := c.Conn.Read(packet)
	if n > 0 {
		c.road.mu.Lock()
		c.road.greets, c.road.heard = 0, time.Now()
		c.road.mu.Unlock()
		select {
		case c.road.answer <- struct{}{}:
		default:
		}
	}
	return n, err
}

// health is "ok", "down", or empty while nobody has asked for anything.
func (r *road) health() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	usual := 1
	if r.tails { // a program that only sends gets a word back from the server every ten seconds
		usual = 3
	}
	switch {
	case r.greets > usual && time.Since(r.greeted) < forgotten:
		return "down"
	case !r.heard.IsZero() && r.greets <= usual:
		return "ok"
	}
	return ""
}

func ownWays(proxies map[string]C.Proxy) map[string]*ownWay {
	ways := map[string]*ownWay{}
	for name, proxy := range proxies {
		if way, ok := proxy.Adapter().(*ownWay); ok {
			id, _, _ := strings.Cut(name, "/")
			ways[id] = way
		}
	}
	return ways
}

// ownHealth tells about every file at work, by its id.
func ownHealth(proxies map[string]C.Proxy) map[string]string {
	out := map[string]string{}
	for id, way := range ownWays(proxies) {
		out[id] = way.road.health()
	}
	if city := serverOf(inUse(proxies)); ownID.MatchString(city) && ownWays(proxies)[city] == nil {
		if _, _, health := state(proxies); health != "checking" { // it is checked like a city of the hub
			out[city] = health
		}
	}
	if door := entryOf(proxies); door != nil {
		city := serverOf(inUse(proxies))
		if _, _, first := state(door.way); first == "down" && out[city] == "down" {
			out[city] = "" // the server before it is to blame
		}
	}
	return out
}

// ownKnows tells whether a name is inside a file: another VPN of the computer must not hear it.
func ownKnows(name string) bool {
	for _, way := range ownWays(tunnel.Proxies()) {
		if (neighbour{Zones: way.names}).knows(name) {
			return true
		}
	}
	return false
}

// withoutOwn keeps out of a log what the core itself says about the files: the names of their servers are there. The
// journal tells that a server is silent.
type withoutOwn struct{ io.Writer }

func (w withoutOwn) Write(line []byte) (int, error) {
	if bytes.Contains(line, []byte("](own-")) {
		return len(line), nil
	}
	return w.Writer.Write(line)
}

// noteOwn writes the changes into the journal, without the names of files.
func noteOwn(proxies map[string]C.Proxy, before map[string]string) map[string]string {
	now := ownHealth(proxies)
	for id, health := range now {
		if health != before[id] && health != "" {
			note("%s: %s", id, health)
		}
	}
	return now
}

const ownPatience = 12 * time.Second // the server of a connection in use may take ten to answer

// ProbeOwn asks the server of a file for an answer: {"ms": 40} or {"error": "connect"}. What is inside does not matter.
func ProbeOwn(text string) string {
	var own Own
	if err := json.Unmarshal([]byte(text), &own); err != nil {
		return probeAnswer(0, err)
	}
	if own.protocol() != "wireguard" {
		return own.probeLink()
	}
	way := ownWays(tunnel.Proxies())[own.ID] // a second connection with the same keys would break the one in use
	if proxy := tunnel.Proxies()[own.ID+"/"+own.protocol()]; way == nil && proxy != nil && own.Whole() {
		return probeAnswer(load(context.Background(), proxy.DialContext)) // "automatic" has it, see alone.go
	}
	patience := ownPatience
	if way == nil {
		conn, ok := own.connection()
		if !ok {
			return probeAnswer(0, errors.New("a broken file"))
		}
		conn["name"] = own.ID
		var err error
		if way, err = newOwnWay(conn, dialer.NewDialer()); err != nil {
			return probeAnswer(0, err)
		}
		defer way.Close()
		patience /= 2
	}
	where := netip.MustParseAddr("1.1.1.1")
	if len(own.DNS) > 0 { // it is sure to be there, so the answer comes at once
		where, _ = netip.ParseAddr(own.DNS[0])
	} else if list := own.inner(); len(list) > 0 && !own.Whole() {
		if network, err := netip.ParsePrefix(list[0]); err == nil {
			if where = network.Addr(); network.Bits() < 31 {
				where = where.Next()
			}
		}
	}
	select {
	case <-way.road.answer: // an old one
	default:
	}
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	started, tried := time.Now(), make(chan error, 1)
	go func() {
		conn, err := way.DialContext(ctx, &C.Metadata{NetWork: C.TCP, DstIP: where, DstPort: 53})
		if err == nil {
			_ = conn.Close()
		}
		tried <- err
	}()
	select {
	case <-way.road.answer:
		return probeAnswer(max(1, time.Since(started).Milliseconds()), nil)
	case <-ctx.Done():
	}
	return probeAnswer(0, ctx.Err())
}

// probeLink loads a page through a key of Xray: its server greets only those who ask for something.
func (o Own) probeLink() string {
	conn, ok := o.connection()
	if !ok {
		return probeAnswer(0, errors.New("a broken key"))
	}
	conn["name"] = o.ID
	proxy, err := adapter.ParseProxy(conn)
	if err != nil {
		return probeAnswer(0, err)
	}
	defer proxy.Close()
	return probeAnswer(load(context.Background(), proxy.DialContext))
}
