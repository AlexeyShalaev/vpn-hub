package core

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/iface"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
	D "github.com/miekg/dns"
)

// This file lets the VPN work beside another one on the same computer: the VPN of a company, WireGuard, Amnezia. The
// routes need no help, those of the other VPN are narrower than ours. Three things do:
//   - names that only the DNS servers of the other VPN know, see besideDNS;
//   - the connection of the other VPN to its own server, see besideRule;
//   - telling the person when both VPNs want the whole internet.
// Phones have one VPN at a time.

// neighbour is the network card of another VPN.
type neighbour struct {
	Card     string
	Networks []netip.Prefix
	DNS      []netip.Addr
	Zones    []string // names that the system leaves to these DNS servers: corp.example
	Dialled  bool     // a PPP card: a VPN of the system, but also a modem or the line of an internet provider
	Who      identity
}

// whole tells that the other VPN wants all the traffic. Some do it with two or more routes instead of one.
func (n neighbour) whole() bool {
	for _, far := range []string{"1.1.1.1", "77.88.8.8", "142.250.1.1", "203.0.114.1"} {
		if !n.has(netip.MustParseAddr(far)) {
			return false
		}
	}
	return true
}

func (n neighbour) has(ip netip.Addr) bool {
	return slices.ContainsFunc(n.Networks, func(network netip.Prefix) bool { return network.Contains(ip) })
}

func (n neighbour) knows(name string) bool {
	return slices.ContainsFunc(n.Zones, func(zone string) bool { return name == zone || strings.HasSuffix(name, "."+zone) })
}

// surroundings are the other VPNs of the computer at one moment. Nobody changes it after it is stored.
type surroundings struct {
	cards []neighbour
	peers []netip.AddrPort // servers of the VPNs that live in the system itself and have no program
	// DNS servers that the system asks by a rule of its own and not through us, see AllowDNS in third_party/sing-tun
	ruled  []netip.Addr
	theirs bool // the internet goes through the other VPN now
	// a rule of Windows leaves all names to another VPN. Its servers stay closed, or it would learn everything a person
	// opens, and a rule of ours does not win over it: no site opens
	nameless bool
}

var (
	around       atomic.Pointer[surroundings]
	looking      sync.Mutex
	watching     bool // between the start and the end of the VPN, under looking
	leaveOthers  = func() {}
	lookInterval = 2 * time.Second
)

// lookAround finds the other VPNs and tells whether their cards are other ones than before. Their DNS, their servers and
// their programs cost more to find, so without deep those found before stay.
func lookAround(deep bool) (moved bool) {
	looking.Lock()
	defer looking.Unlock()
	next := &surroundings{cards: neighbours(otherCards())}
	before := around.Load()
	if before == nil {
		before = &surroundings{}
	}
	moved = !slices.EqualFunc(before.cards, next.cards, func(a, b neighbour) bool {
		return a.Card == b.Card && slices.Equal(a.Networks, b.Networks)
	})
	if moved {
		iface.FlushCache() // the core remembers the cards for 20 seconds
	}
	if len(next.cards) > 0 && (deep || moved) {
		next.ruled, next.nameless = otherDNS(next.cards)
		next.peers = systemPeers()
		nameCards(next.cards)
	} else if len(next.cards) > 0 {
		for i := range next.cards {
			next.cards[i].DNS, next.cards[i].Zones, next.cards[i].Who = before.cards[i].DNS, before.cards[i].Zones, before.cards[i].Who
		}
		next.ruled, next.nameless, next.peers = before.ruled, before.nameless, before.peers
	}
	if len(next.cards) > 0 {
		next.theirs = slices.ContainsFunc(next.cards, neighbour.whole) && !weHaveTheInternet()
	}
	if around.Load() == nil || !before.same(next) {
		around.Store(next)
		tellAround(before, next)
	}
	return moved
}

// neighbours leaves out the card that is the internet itself. Some providers and modems give it through a card that looks
// like a VPN, and then no ordinary card has a default route. When a provider's card has everything and an ordinary one has
// a default route as well, nothing tells it from a VPN: the screen speaks of another VPN, and all the rest works.
func neighbours(cards []neighbour, ordinary bool) []neighbour {
	if ordinary {
		return cards
	}
	dialled := slices.ContainsFunc(cards, func(card neighbour) bool { return card.whole() && card.Dialled })
	return slices.DeleteFunc(slices.Clone(cards), func(card neighbour) bool {
		return card.whole() && card.Dialled == dialled // a full VPN over a modem stays
	})
}

func (s *surroundings) same(other *surroundings) bool {
	return s.theirs == other.theirs && s.nameless == other.nameless && slices.Equal(s.peers, other.peers) && slices.Equal(s.ruled, other.ruled) &&
		slices.EqualFunc(s.cards, other.cards, func(a, b neighbour) bool {
			return a.Card == b.Card && a.Who == b.Who && slices.Equal(a.Networks, b.Networks) && slices.Equal(a.DNS, b.DNS) && slices.Equal(a.Zones, b.Zones)
		})
}

func tellAround(before, now *surroundings) {
	if watching {
		letDNS(now.ruled)
	}
	whose.forget()
	refused.forget()
	for _, card := range now.cards {
		if !slices.ContainsFunc(before.cards, func(old neighbour) bool { return old.Card == card.Card }) {
			note("another VPN: %s, %d networks, %d DNS servers, all traffic: %v", card.Card, len(card.Networks), len(card.DNS), card.whole())
		}
	}
	for _, old := range before.cards {
		if !slices.ContainsFunc(now.cards, func(card neighbour) bool { return old.Card == card.Card }) {
			note("another VPN is off: %s", old.Card)
		}
	}
}

// watchOthers notices other VPNs that come and go, until the returned function is called.
func watchOthers() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	lookAround(false) // our routes are there only now, see theirs
	looking.Lock()
	watching = true
	letDNS(around.Load().ruled)
	looking.Unlock()
	var ended sync.WaitGroup
	ended.Go(func() {
		for round, fresh := 1, 0; ; round, fresh = round+1, fresh-1 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(lookInterval):
			}
			before := around.Load()
			if lookAround(fresh > 0 || round%5 == 0) {
				fresh = 5 // a VPN sets its DNS servers a moment after its card
			}
			if now := around.Load(); now != before && !slices.Equal(now.peers, before.peers) {
				leaveTunnels()
			}
		}
	})
	return func() {
		cancel()
		ended.Wait()
		looking.Lock()
		defer looking.Unlock()
		watching = false
		letDNS(nil)
	}
}

// leaveTunnels closes what another VPN has opened to its server through us, before we knew the server. Its next
// packet goes past us.
func leaveTunnels() {
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
		info := c.Info()
		if info.Metadata != nil && info.Metadata.NetWork == C.UDP && !slices.Contains(info.Chain, "DIRECT") && toPeer(info.Metadata) {
			_ = c.Close()
		}
		return true
	})
}

// weHaveTheInternet asks the system which way a new connection would go. Nothing is sent.
func weHaveTheInternet() bool {
	conn, err := net.Dial("udp4", "1.1.1.1:443")
	if err != nil {
		return true // no network at all is not the fault of the other VPN
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap().String() == TunAddress()
}

func namesAreTheirs() bool {
	now := around.Load()
	return now != nil && now.nameless
}

// beside is for the main screen: "split" when another VPN has networks of its own, "both" when both want the whole
// internet and it goes through us, "theirs" when it goes through the other one, "names" when no site opens because of it.
func beside() string {
	now := around.Load()
	switch {
	case now == nil || len(now.cards) == 0:
		return ""
	case namesAreTheirs():
		return "names"
	case now.theirs:
		return "theirs"
	case slices.ContainsFunc(now.cards, neighbour.whole):
		return "both"
	}
	return "split"
}

// besideRule sends the connections of other VPNs to their servers past ours: a VPN inside a VPN is slow, and some
// servers stop answering when the address changes. It stands before all other rules.
type besideRule struct{}

func (besideRule) RuleType() C.RuleType    { return C.ProcessName }
func (besideRule) Adapter() string         { return "DIRECT" }
func (besideRule) Payload() string         { return "another VPN" }
func (besideRule) ProviderNames() []string { return nil }
func (besideRule) ofSystem()               {}

func (besideRule) Match(m *C.Metadata, helper C.RuleMatchHelper) (bool, string) {
	if m.Type != C.TUN {
		return false, "DIRECT"
	}
	refused.connected(m)
	found := m.NetWork == C.UDP && toPeer(m)
	if found = found || ofVPN(m, helper); found {
		rememberServer(m.DstIP)
		if m.Host != "" {
			gateways.Store(strings.ToLower(m.Host), true)
		}
	}
	return found, "DIRECT"
}

func toPeer(m *C.Metadata) bool {
	now := around.Load()
	return now != nil && slices.ContainsFunc(now.peers, func(peer netip.AddrPort) bool {
		if peer.Port() != m.DstPort {
			return false
		}
		if peer.Addr() == m.DstIP {
			return true
		}
		host, known := resolver.FindHostByIP(peer.Addr()) // the other VPN has got a made-up address from us
		return known && resolver.IsFakeIP(peer.Addr()) && host == m.Host
	})
}

// Programs that hold the connection of a VPN, without .exe and in small letters, and the names that people know them by.
// The name of a program can be checked with the list of the system while such a VPN is on.
var vpnPrograms = map[string]string{
	"tracsrvwrapper": "Check Point", "trac": "Check Point",
	"vpnagent": "Cisco", "vpnagentd": "Cisco", "csc_vpnagent": "Cisco", "vpnui": "Cisco", "acvpnagent": "Cisco",
	"openvpn": "OpenVPN", "openvpnserv": "OpenVPN", "ovpnagent": "OpenVPN", "ovpnconnector": "OpenVPN", "ovpncli": "OpenVPN", "openvpn3-service-client": "OpenVPN",
	"openconnect": "OpenConnect", "pangps": "GlobalProtect", "pangpa": "GlobalProtect",
	"fortisslvpndaemon": "FortiClient", "fortisslvpnclient": "FortiClient", "fortivpn": "FortiClient", "openfortivpn": "openfortivpn", "sslvpnd": "FortiClient",
	"dsaccessservice": "Ivanti", "pulsesecure": "Ivanti", "neservice": "SonicWall",
	"wireguard": "WireGuard", "wireguard-go": "WireGuard", "wireguardnetworkextension": "WireGuard", "boringtun-cli": "WireGuard",
	"amneziawg": "AmneziaWG", "amneziawg-go": "AmneziaWG", "awg-go": "AmneziaWG", "amneziavpn-service": amneziaVPN, "amneziawgnetworkextension": "AmneziaWG",
	"tailscaled": "Tailscale", "netbird": "NetBird", "zerotier-one": "ZeroTier", "zerotier-one_x64": "ZeroTier",
	"charon": "strongSwan", "charon-systemd": "strongSwan", "charon-nm": "strongSwan",
	"racoon": "", "neikev2provider": "", "xl2tpd": "", "pptp": "", "sstpc": "", // parts of the system
}

func isVPN(program string, m *C.Metadata) bool {
	name := strings.TrimSuffix(strings.ToLower(program), ".exe")
	if runtime.GOOS == "windows" && name == "svchost" { // the VPN of Windows itself, but not everything of Windows
		return m.NetWork == C.UDP && (m.DstPort == 500 || m.DstPort == 4500 || m.DstPort == 1701)
	}
	_, known := vpnPrograms[name]
	return known
}

// gateways are the names of servers of other VPNs. They get real addresses, so that the other VPN keeps its connection
// when ours is turned off.
var gateways sync.Map

// besideDNS answers names for the programs of the computer. The core gives a made-up address to every name and learns
// the site from it, which is wrong for the names inside another VPN: their traffic never comes to us.
type besideDNS struct{ usual resolver.Service }

// stand puts it before the DNS service of the core. The core has a new one after every start.
func (besideDNS) stand() {
	if _, already := resolver.DefaultService.(besideDNS); !already && resolver.DefaultService != nil {
		resolver.DefaultService = besideDNS{resolver.DefaultService}
	}
}

func (s besideDNS) ServeMsg(ctx context.Context, question *D.Msg) (*D.Msg, error) {
	if len(question.Question) != 1 {
		return s.usual.ServeMsg(ctx, question)
	}
	name := strings.ToLower(strings.TrimSuffix(question.Question[0].Name, "."))
	if strings.HasPrefix(name, testStart) && strings.Contains(name, testEnd) || ownKnows(name) {
		return s.usual.ServeMsg(ctx, question)
	}
	if _, found := gateways.Load(name); found && question.Question[0].Qtype == D.TypeA {
		if ips, err := resolver.LookupIPv4WithResolver(ctx, name, resolver.DirectHostResolver); err == nil && len(ips) > 0 {
			return addresses(question, ips), nil
		}
	}
	if now := around.Load(); now != nil {
		if answer := now.answer(ctx, name, question); answer != nil {
			return answer, nil
		}
	}
	if question.Question[0].Qtype == D.TypeA && refused.asked(name, time.Now()) {
		if answer := realAnswer(ctx, name, question); answer != nil {
			return answer, nil
		}
	}
	return s.usual.ServeMsg(ctx, question)
}

// The names that dns_windows.go makes up to test Windows. They wait for no check, and another VPN never hears them.
const testStart, testEnd = "vpn-hub-", ".example.com"

// answer is nil when the name has nothing to do with the other VPNs.
func (s *surroundings) answer(ctx context.Context, name string, question *D.Msg) *D.Msg {
	servers := slices.ContainsFunc(s.cards, func(card neighbour) bool { return len(card.DNS) > 0 })
	if !servers || !strings.Contains(name, ".") && question.Question[0].Qtype != D.TypeA {
		return nil
	}
	for _, card := range s.cards {
		if card.knows(name) {
			if answer, err := card.ask(ctx, question); err == nil {
				return answer
			}
		}
	}
	// The other VPN learns only names that the internet does not know: what a person opens is nobody else's business.
	switch whose.of(D.Type(question.Question[0].Qtype).String()+" "+name, func() (owner, bool) { return s.lookFor(ctx, name, question) }) {
	case inside:
		for _, card := range s.cards {
			if answer, err := card.ask(ctx, question); err == nil && answer.Rcode == D.RcodeSuccess {
				return answer
			}
		}
	case routed:
		if answer, err := askInternet(ctx, question); err == nil {
			return short(question, answer)
		}
	}
	return nil
}

// owner tells where a name belongs.
type owner int

const (
	usual  owner = iota // the internet
	inside              // only the DNS servers of another VPN know it
	routed              // everybody knows it, and its address is in a network of another VPN
)

// lookFor finds the owner of a name. The second result is false when it is only a guess.
func (s *surroundings) lookFor(ctx context.Context, name string, question *D.Msg) (owner, bool) {
	kind := question.Question[0].Qtype
	if kind == D.TypeAAAA || kind == D.TypeHTTPS || kind == D.TypeSVCB {
		kind = D.TypeA
	}
	ask := new(D.Msg).SetQuestion(D.Fqdn(name), kind)
	public, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	answer, err := askInternet(public, ask)
	if err != nil || answer.Rcode != D.RcodeSuccess && answer.Rcode != D.RcodeNameError {
		return usual, false
	}
	if len(answer.Answer) > 0 {
		ips := ipsOf(answer)
		for _, ip := range ips {
			if !slices.ContainsFunc(s.cards, func(card neighbour) bool { return !card.whole() && card.has(ip) }) {
				return usual, true
			}
		}
		if len(ips) > 0 {
			return routed, true
		}
		return usual, true
	}
	for _, card := range s.cards {
		if found, err := card.ask(ctx, ask); err == nil && found.Rcode == D.RcodeSuccess && len(found.Answer) > 0 {
			return inside, true
		}
	}
	return usual, true
}

func (n neighbour) ask(ctx context.Context, question *D.Msg) (*D.Msg, error) {
	err := errors.New("no DNS server")
	for _, server := range n.DNS {
		var answer *D.Msg
		if answer, err = askThrough(ctx, n.Card, server, question); err == nil && answer.Rcode != D.RcodeServerFailure && answer.Rcode != D.RcodeRefused {
			return short(question, answer), nil
		}
	}
	return nil, errors.Join(err, errors.New("no answer"))
}

// askInternet goes through our VPN.
var askInternet = func(ctx context.Context, question *D.Msg) (*D.Msg, error) {
	return resolver.DefaultResolver.ExchangeContext(ctx, question)
}

// askThrough sends the question from the card of the other VPN: without the card named, the system would bring it back
// to us.
var askThrough = func(ctx context.Context, card string, server netip.Addr, question *D.Msg) (*D.Msg, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ask := question.Copy()
	ask.Id = D.Id()
	for _, network := range []string{"udp", "tcp"} {
		conn, err := dialer.DialContext(ctx, network, netip.AddrPortFrom(server, 53).String(), dialer.WithInterface(card))
		if err != nil {
			return nil, err
		}
		client := D.Client{Net: network, Timeout: 2 * time.Second}
		answer, _, err := client.ExchangeWithConnContext(ctx, ask, &D.Conn{Conn: conn, UDPSize: 1232})
		conn.Close()
		if err != nil {
			return nil, err
		}
		if !answer.Truncated {
			return answer, nil
		}
	}
	return nil, errors.New("the answer is cut")
}

// short makes the answer fit the question. Programs must not remember it for long, the other VPN may be turned off.
func short(question, answer *D.Msg) *D.Msg {
	out := answer.Copy()
	out.Id, out.Question, out.Response, out.RecursionAvailable = question.Id, question.Question, true, true
	for _, list := range [][]D.RR{out.Answer, out.Ns, out.Extra} {
		for _, record := range list {
			if record.Header().Rrtype != D.TypeOPT {
				record.Header().Ttl = min(record.Header().Ttl, 20)
			}
		}
	}
	return out
}

func addresses(question *D.Msg, ips []netip.Addr) *D.Msg {
	out := new(D.Msg).SetReply(question)
	out.RecursionAvailable = true
	for _, ip := range ips {
		out.Answer = append(out.Answer, &D.A{
			Hdr: D.RR_Header{Name: question.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: ip.AsSlice(),
		})
	}
	return out
}

func ipsOf(answer *D.Msg) (ips []netip.Addr) {
	for _, record := range answer.Answer {
		if a, ok := record.(*D.A); ok {
			if ip, ok := netip.AddrFromSlice(a.A); ok {
				ips = append(ips, ip.Unmap())
			}
		}
	}
	return ips
}

// owners remembers where names belong, or every page would wait for the check.
type owners struct {
	mu    sync.Mutex
	names map[string]*owned
}

type owned struct {
	once  sync.Once
	who   owner
	until time.Time
}

var whose owners

const ownersLimit = 10000

func (o *owners) of(name string, find func() (owner, bool)) owner {
	o.mu.Lock()
	one := o.names[name]
	if one == nil || !one.until.IsZero() && time.Now().After(one.until) {
		if o.names == nil || len(o.names) > ownersLimit {
			o.names = map[string]*owned{}
		}
		one = &owned{}
		o.names[name] = one
	}
	o.mu.Unlock()
	one.once.Do(func() {
		who, sure := find()
		keep := 10 * time.Minute
		if !sure {
			keep = 2 * time.Second
		}
		o.mu.Lock()
		one.who, one.until = who, time.Now().Add(keep)
		o.mu.Unlock()
	})
	return one.who
}

func (o *owners) forget() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.names = nil
}

// notTheirs is about the DNS servers for the sites that go past our VPN: some systems keep all servers in one list. Those
// of another VPN answer only through its card. They are left out when the network has its own, but not those of a VPN
// with all the traffic: it may be the internet provider, see neighbours. Something is always left of a list.
func notTheirs(servers []string) (out []string) {
	now := around.Load()
	if now == nil {
		return servers
	}
	inside := []string{}
	for _, server := range servers {
		ip, err := netip.ParseAddr(server)
		owner := slices.IndexFunc(now.cards, func(card neighbour) bool {
			return err == nil && (slices.Contains(card.DNS, ip) || !card.whole() && card.has(ip))
		})
		switch {
		case owner < 0:
			out = append(out, server)
		case now.cards[owner].whole():
			out = append(out, server+"#"+now.cards[owner].Card)
		default:
			inside = append(inside, server+"#"+now.cards[owner].Card)
		}
	}
	if len(out) == 0 {
		return inside
	}
	return out
}

// openServers lets Windows ask these DNS servers past us, but only while keep holds all other names back. Without that
// the other VPN would learn everything a person opens, so then the servers stay closed.
func openServers(servers []netip.Addr, keep func() error, free func(), open func([]netip.Addr) error) error {
	if len(servers) > 0 {
		err := keep()
		if err == nil {
			err = open(servers)
		}
		if err == nil {
			return nil
		}
		return errors.Join(err, openServers(nil, keep, free, open))
	}
	err := open(nil)
	free() // not before the servers are closed
	return err
}

// cleanZone gives a name without dots at its ends, or nothing for what is not a zone of a company.
func cleanZone(text string) string {
	zone := strings.ToLower(strings.Trim(strings.TrimPrefix(strings.TrimSpace(text), "~"), "."))
	if zone == "" || zone == "local" || strings.ContainsAny(zone, " */") {
		return ""
	}
	return zone
}

func addressesOf(list []string) (out []netip.Addr) {
	for _, text := range list {
		if ip, err := netip.ParseAddr(text); err == nil && ip.Is4() {
			out = append(out, ip)
		}
	}
	return out
}

// giveDNS adds servers and zones to the card named, or to the one whose networks have the server.
func giveDNS(cards []neighbour, card string, servers []netip.Addr, zones []string) {
	for i := range cards {
		one := &cards[i]
		for _, server := range servers {
			if !server.Is4() || card != one.Card && (card != "" || !one.has(server) || one.whole()) {
				continue
			}
			if !slices.Contains(one.DNS, server) {
				one.DNS = append(one.DNS, server)
			}
			for _, zone := range zones {
				if zone = cleanZone(zone); zone != "" && !slices.Contains(one.Zones, zone) {
					one.Zones = append(one.Zones, zone)
				}
			}
		}
	}
}
