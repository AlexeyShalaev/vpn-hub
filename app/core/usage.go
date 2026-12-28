package core

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// The app can count what takes the traffic: how many bytes every service had in a day, through the VPN and past it. The
// person allows it, and it stays in one file on this device. There is no time of a visit in it, no address of a page, no
// part of a site, and nothing goes to the hub.
//
// A connection is counted when it ends, so a short one is not missed, and nobody asks every second. Long ones are counted
// now and then too.

const (
	usageFile   = "usage.json"
	usageDays   = 30
	usageEvery  = 5 * time.Minute // long connections are counted and the file is written
	mostToday   = 200             // services, sites and programs of a day
	mostBefore  = 60              // of a day that is over
	longestName = 100

	// what is not a service or a site in the file; a site has a dot, a service has none
	usedByProgram = "app:"
	usedNoName    = "-"
	usedRest      = "*" // the smallest ones when there are too many
)

// used are the bytes of one service in one day.
type used struct {
	VPN    int64 `json:"vpn,omitempty"`
	Direct int64 `json:"direct,omitempty"`
}

func (u used) all() int64 { return u.VPN + u.Direct }

func (u *used) add(more used) {
	u.VPN += more.VPN
	u.Direct += more.Direct
}

type usageBook struct {
	on atomic.Bool

	saving sync.Mutex // is taken before mu: programs do not wait for the disk

	mu    sync.Mutex
	file  string
	days  map[string]map[string]*used // day → service, site or program
	open  map[*usageOf]bool
	fresh bool // there is something that the file does not have
	timer *time.Timer

	past statistic.Manager // the connections that go past the VPN
}

var usage = usageBook{days: map[string]map[string]*used{}, open: map[*usageOf]bool{}}

// CountUsage takes the choice of the person, "usage" in the settings. The VPN calls it before every start, and the interface
// after a change. Without the permission the file is deleted.
func CountUsage(home, settingsJSON string) {
	var set Settings
	if json.Unmarshal([]byte(settingsJSON), &set) != nil {
		return
	}
	usage.runs(home, set.Usage)
}

func (b *usageBook) runs(home string, on bool) {
	b.saving.Lock()
	defer b.saving.Unlock()
	b.mu.Lock()
	defer b.mu.Unlock()
	if file := filepath.Join(home, usageFile); file != b.file {
		b.file, b.days = file, readUsage(file)
	}
	if b.on.Store(on); on {
		return
	}
	for one := range b.open {
		one.left = true
	}
	clear(b.open)
	b.forget()
}

// forget leaves nothing of what was counted. The caller holds both locks.
func (b *usageBook) forget() {
	clear(b.days)
	b.fresh = false
	removeUsage(b.file)
}

func removeUsage(file string) {
	_ = os.Remove(file)
	_ = os.Remove(file + ".new")
}

// ForgetUsage is for the button that clears it all, the answers of OpensPast included: they name sites too. The counting
// goes on from there.
func ForgetUsage(home string) {
	usage.saving.Lock()
	defer usage.saving.Unlock()
	usage.mu.Lock()
	defer usage.mu.Unlock()
	if file := filepath.Join(home, usageFile); file != usage.file {
		removeUsage(file)
	} else {
		for one := range usage.open {
			one.counted = one.info.UploadTotal.Load() + one.info.DownloadTotal.Load()
		}
		usage.forget()
	}
	passed.forget(home)
	lookAgain() // what goes past the VPN by itself has to be asked about once more
}

// Usage lists as JSON what took the traffic in the last days, today included, the largest first. The kind is that of a
// service in the catalogue ("video", "games", …; "cdn" is shared by everybody and must never be offered to go another way),
// or "site", "program", "noname" and "rest". From is the first day that there is something about.
func Usage(home string, days int) string {
	type item struct {
		ID     string `json:"id"`
		Kind   string `json:"kind"`
		Name   string `json:"name"`
		VPN    int64  `json:"vpn"`
		Direct int64  `json:"direct"`
	}
	first, all := dayBefore(days-1), map[string]*used{}
	out := struct {
		From  string `json:"from"`
		Items []item `json:"items"`
	}{Items: []item{}}
	usage.mu.Lock()
	from := usage.days
	if file := filepath.Join(home, usageFile); file != usage.file || !usage.on.Load() {
		from = readUsage(file) // another process may count, as on an iPhone
	} else {
		usage.count()
	}
	for day, list := range from {
		if day < first {
			continue
		}
		if out.From == "" || day < out.From {
			out.From = day
		}
		for what, bytes := range list {
			if all[what] == nil {
				all[what] = &used{}
			}
			all[what].add(*bytes)
		}
	}
	usage.mu.Unlock()
	for what, bytes := range all {
		one := item{what, "site", what, bytes.VPN, bytes.Direct}
		if known, ok := services()[what]; ok {
			one.Kind, one.Name = known.Kind, known.Name
		} else if program, ok := strings.CutPrefix(what, usedByProgram); ok {
			one.ID, one.Kind, one.Name = program, "program", program
		} else if what == usedNoName {
			one.ID, one.Kind, one.Name = "", "noname", ""
		} else if !strings.Contains(what, ".") { // also a service that the catalogue has no more
			one.ID, one.Kind, one.Name = "", "rest", ""
		}
		out.Items = append(out.Items, one)
	}
	slices.SortFunc(out.Items, func(a, b item) int {
		return cmp.Or(cmp.Compare(b.VPN+b.Direct, a.VPN+a.Direct), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
	})
	text, _ := json.Marshal(out)
	return string(text)
}

func dayBefore(days int) string { return clock().AddDate(0, 0, -days).Format(time.DateOnly) }

func readUsage(file string) map[string]map[string]*used {
	days := map[string]map[string]*used{}
	if text, err := os.ReadFile(file); err == nil && json.Unmarshal(text, &days) != nil || days == nil {
		days = map[string]map[string]*used{}
	}
	for day, list := range days {
		maps.DeleteFunc(list, func(_ string, bytes *used) bool { return bytes == nil })
		if list == nil {
			delete(days, day)
		}
	}
	return days
}

// save counts what is open and writes the file when there is something new.
func (b *usageBook) save() {
	b.saving.Lock()
	defer b.saving.Unlock()
	text, file := b.text()
	if file == "" {
		return
	}
	err := os.WriteFile(file+".new", text, 0o600)
	if err == nil {
		err = os.Rename(file+".new", file)
	}
	if err != nil {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.fresh = true
	}
}

// text is what goes into the file. There is no file when nothing is new.
func (b *usageBook) text() (text []byte, file string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.on.Load() {
		return nil, ""
	}
	b.count()
	first, today, tomorrow := dayBefore(usageDays-1), dayBefore(0), dayBefore(-1)
	for day, list := range b.days {
		if day < first || day > tomorrow { // the clock was wrong
			delete(b.days, day)
			b.fresh = true
		} else if day < today {
			fold(list, mostBefore)
		}
	}
	if !b.fresh {
		return nil, ""
	}
	b.fresh = false
	text, _ = json.Marshal(b.days)
	return text, b.file
}

// fold puts the smallest ones together until there are not more than that many.
func fold(list map[string]*used, most int) {
	if len(list) <= most {
		return
	}
	names := slices.SortedFunc(maps.Keys(list), func(a, b string) int {
		return cmp.Or(cmp.Compare(list[a].all(), list[b].all()), cmp.Compare(a, b))
	})
	rest := &used{}
	for _, name := range names[:len(list)-most+1] {
		rest.add(*list[name])
		delete(list, name)
	}
	if list[usedRest] != nil {
		rest.add(*list[usedRest])
	}
	list[usedRest] = rest
}

// count adds what the open connections had since the last time. The caller holds mu.
func (b *usageBook) count() {
	for one := range b.open {
		b.add(one)
	}
}

func (b *usageBook) add(one *usageOf) {
	bytes := one.info.UploadTotal.Load() + one.info.DownloadTotal.Load()
	more := used{VPN: bytes - one.counted}
	if one.counted = bytes; more.VPN == 0 {
		return
	}
	if one.past {
		more = used{Direct: more.VPN}
	}
	today := dayBefore(0)
	list := b.days[today]
	if list == nil {
		list = map[string]*used{}
		b.days[today] = list
	}
	if list[one.what] == nil {
		list[one.what] = &used{}
	}
	list[one.what].add(more)
	fold(list, mostToday)
	b.fresh = true
}

// again sets the clock for the next look at what is open. Without a connection there is no clock. The caller holds mu.
func (b *usageBook) again() {
	if b.timer == nil {
		b.timer = time.AfterFunc(usageEvery, func() {
			b.save()
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.timer = nil; b.on.Load() && len(b.open) > 0 {
				b.again()
			}
		})
	}
}

// --- connections ---

// usageOf is a connection of a program.
type usageOf struct {
	info    *statistic.TrackerInfo
	what    string
	past    bool // the VPN
	counted int64
	left    bool // the person does not want it any more
}

// begin gives nil for what is not counted: the checks of the app itself, and what stays at home or inside another VPN.
func (b *usageBook) begin(info *statistic.TrackerInfo, past bool) *usageOf {
	m := info.Metadata
	if !b.on.Load() || m.Type == C.INNER {
		return nil
	}
	ip := m.DstIP
	if past && !ip.IsValid() {
		ip, _ = netip.ParseAddr(m.RemoteDst)
	}
	if staysHome(ip) {
		return nil
	}
	one := &usageOf{info: info, what: usedBy(m), past: past}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.on.Load() {
		return nil
	}
	b.open[one] = true
	b.again()
	return one
}

// end may come several times: what is still on its way after the first one is added too.
func (b *usageBook) end(one *usageOf) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if delete(b.open, one); !one.left {
		b.add(one)
		b.again()
	}
}

var homePrefixes = sync.OnceValue(func() (list []netip.Prefix) {
	for _, network := range privateNetworks {
		list = append(list, netip.MustParsePrefix(network))
	}
	return list
})

// Tests replace it: all their servers are at home.
var staysHome = func(ip netip.Addr) bool {
	return ip.IsValid() && slices.ContainsFunc(homePrefixes(), func(network netip.Prefix) bool { return network.Contains(ip) })
}

// usedBy gives a service, a whole site, or a program for a bare address.
func usedBy(m *C.Metadata) string {
	if host := m.RuleHost(); host != "" && !isAddress(host) {
		name, err := NormalizeSite(host) // a program may put anything there
		if err != nil || strings.Contains(name, "/") {
			return usedNoName
		}
		if id := serviceOf(name); id != "" {
			return id
		}
		if name = site(name); strings.Contains(name, ".") && len(name) <= longestName {
			return strings.Clone(name)
		}
		return usedNoName
	}
	if id := serviceAtAddress(m.DstIP); id != "" {
		return id
	}
	if name := programName(cmp.Or(m.ProcessPath, m.Process)); name != "" {
		return usedByProgram + name
	}
	return usedNoName
}

// programName is short: "Telegram" for /Applications/Telegram.app/Contents/MacOS/Telegram. The whole path may have the name
// of the person.
func programName(file string) string {
	file = strings.ReplaceAll(file, `\`, "/")
	for part := range strings.SplitSeq(file, "/") {
		if name, ok := strings.CutSuffix(part, ".app"); ok && part != file { // an app of Android has such an id
			file = name
			break
		}
	}
	if file == "" {
		return ""
	}
	name := path.Base(file)
	return strings.ToValidUTF8(name[:min(len(name), longestName)], "")
}

// trackedConn is what the core counts the bytes with. It has to look the same from outside, or the core would copy slower.
type trackedConn interface {
	C.Conn
	Info() *statistic.TrackerInfo
	UnwrapReader() (io.Reader, []N.CountFunc)
	UnwrapWriter() (io.Writer, []N.CountFunc)
	Upstream() any
}

type trackedPackets interface {
	C.PacketConn
	Info() *statistic.TrackerInfo
	Upstream() any
}

type countedConn struct {
	trackedConn
	of *usageOf
}

func (c countedConn) Close() error {
	defer usage.end(c.of)
	return c.trackedConn.Close()
}

type countedPackets struct {
	trackedPackets
	of *usageOf
}

func (c countedPackets) Close() error {
	defer usage.end(c.of)
	return c.trackedPackets.Close()
}

func (b *usageBook) conn(conn trackedConn, past bool) C.Conn {
	if of := b.begin(conn.Info(), past); of != nil {
		return countedConn{conn, of}
	}
	return conn
}

func (b *usageBook) packets(conn trackedPackets, past bool) C.PacketConn {
	if of := b.begin(conn.Info(), past); of != nil {
		return countedPackets{conn, of}
	}
	return conn
}

// countedWay counts what goes past the entrance of the VPN: directly, or through a file of the person for the whole
// internet, see ways.go.
type countedWay struct {
	C.Proxy
	past bool
}

func (w countedWay) DialContext(ctx context.Context, target *C.Metadata) (C.Conn, error) {
	conn, err := w.Proxy.DialContext(ctx, target)
	if err != nil || !usage.on.Load() || target.Type == C.INNER {
		return conn, err
	}
	return usage.conn(statistic.NewTCPTracker(conn, &usage.past, target, nil, 0, 0, false), w.past), nil
}

func (w countedWay) ListenPacketContext(ctx context.Context, target *C.Metadata) (C.PacketConn, error) {
	conn, err := w.Proxy.ListenPacketContext(ctx, target)
	if err != nil || !usage.on.Load() || target.Type == C.INNER {
		return conn, err
	}
	return usage.packets(statistic.NewUDPTracker(conn, &usage.past, target, nil, 0, 0, false), w.past), nil
}

// countWays is for the ways that have no entrance.
func countWays(proxies map[string]C.Proxy) {
	for name, proxy := range proxies {
		if name == "DIRECT" || ownID.MatchString(name) {
			proxies[name] = countedWay{proxy, name == "DIRECT"}
		}
	}
}
