package core

import (
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"golang.org/x/net/publicsuffix"
)

// The guard closes names of advertising and of fraud. The lists come from the hub, which loads them once a day, and a list
// for ads is also built in. Which names somebody opens stays on the device: the app takes whole lists and asks nobody
// about a site. New lists and new choices take their place at once, without a new start of the VPN.

// The two lists. They are also the names of rule providers in the config, see Build.
const (
	adNames    = "ads"
	fraudNames = "fraud"
)

var guardLists = []string{adNames, fraudNames}

const (
	mostNames   = 400_000
	mostText    = 16 << 20 // of a list without compression
	mostClosed  = 100      // sites that the app remembers for each list
	newsApart   = time.Minute
	listsInHome = "lists"
)

// guard is what is closed now. It never changes: another one takes its place.
type guard struct {
	builtin *trie.DomainSet            // of ads
	lists   map[string]*trie.DomainSet // of the hub, whole names
	allowed []string                   // by the person, and the hubs themselves
	needs   map[string]string          // what the person sends through the VPN or past it, see needs.go
}

var guarding atomic.Pointer[guard]

// guardWork is for making the next one.
var guardWork struct {
	sync.Mutex
	home, settings string // of the running VPN
	loaded         map[string]*guardList
	builtin        *trie.DomainSet
}

type guardList struct {
	head guardHead
	file os.FileInfo
	set  *trie.DomainSet
}

type guardHead struct {
	Digest string `json:"digest"` // of what the hub has sent
	Count  int    `json:"count"`
	At     int64  `json:"at"`  // when the hub has loaded it
	Sum    string `json:"sum"` // of the rest of the file: a damaged one would crash the core
}

// parentOf gives the listed name that closes a host: the host itself or a zone around it.
func parentOf(host string, set *trie.DomainSet) string {
	if set == nil {
		return ""
	}
	for i := len(host) - 1; i >= 0; i-- { // the widest first
		if zone := host[i:]; (i == 0 || host[i-1] == '.') && set.Has(zone) {
			return zone
		}
	}
	return ""
}

func inZone(host, zone string) bool {
	return strings.HasSuffix(host, zone) && (len(host) == len(zone) || host[len(host)-len(zone)-1] == '.')
}

// closes gives the listed name that closes a host, empty when it is open.
func (g *guard) closes(list, host string) string {
	if g == nil || host == "" || slices.ContainsFunc(g.allowed, func(zone string) bool { return inZone(host, zone) }) {
		return ""
	}
	if name := parentOf(host, g.lists[list]); name != "" || list != adNames {
		return name
	}
	return parentOf(host, g.builtin)
}

// guardRule stands in the place of a rule provider, so that rules ask whatever list is there at the moment.
type guardRule struct{ list string }

func (r guardRule) Name() string             { return r.list }
func (guardRule) VehicleType() P.VehicleType { return P.Inline }
func (guardRule) Type() P.ProviderType       { return P.Rule }
func (guardRule) Initial() error             { return nil }
func (guardRule) Update() error              { return nil }
func (guardRule) Behavior() P.RuleBehavior   { return P.Domain }
func (guardRule) Count() int                 { return 1 }
func (guardRule) Strategy() any              { return nil }

func (r guardRule) Match(m *C.Metadata, _ C.RuleMatchHelper) bool {
	name := guarding.Load().closes(r.list, strings.TrimSuffix(strings.ToLower(m.RuleHost()), "."))
	if name != "" {
		remember(r.list, name)
	}
	return name != ""
}

// Guard takes the choices of the person about ads, fraud and allowed names. The VPN calls it before every start, and the
// interface after a change while the VPN is on.
func Guard(home, settingsJSON string) {
	guardWork.Lock()
	defer guardWork.Unlock()
	guardWork.home, guardWork.settings = home, settingsJSON
	fitGuard()
}

// fitGuard reads only the lists that have changed. The caller holds guardWork.
func fitGuard() {
	var set Settings
	if err := json.Unmarshal([]byte(guardWork.settings), &set); err != nil {
		return
	}
	next, loaded := &guard{lists: map[string]*trie.DomainSet{}, needs: set.needs()}, map[string]*guardList{}
	for _, text := range slices.Concat(set.Allowed, set.Hubs) {
		if site, err := NormalizeSite(text); err == nil {
			next.allowed = append(next.allowed, site)
		}
	}
	for _, list := range guardLists {
		path, err := listFile(guardWork.home, set.Hub, list)
		if err != nil || !set.guards(list) {
			continue
		}
		file, err := os.Stat(path)
		if err != nil {
			continue
		}
		have := guardWork.loaded[list]
		if have == nil || !os.SameFile(have.file, file) || have.file.ModTime() != file.ModTime() {
			if have, err = readList(path); err != nil {
				note("the list %s cannot be read: %v", list, err)
				_ = os.Remove(path) // the hub gives it again
				continue
			}
			have.file = file
		}
		loaded[list], next.lists[list] = have, have.set
	}
	if set.NoAds {
		if guardWork.builtin == nil {
			guardWork.builtin = builtinAds()
		}
		next.builtin = guardWork.builtin
	}
	guardWork.loaded = loaded
	guarding.Store(next)
	lookAgain()
}

func (set Settings) guards(list string) bool {
	return list == adNames && set.NoAds || list == fraudNames && set.Fraud
}

func builtinAds() *trie.DomainSet {
	var names trie.DomainSetBuilder
	for _, name := range strings.Fields(ads) {
		_ = names.Insert(name)
	}
	return names.Build()
}

// leaveGuard frees the memory of the lists and forgets what was closed.
func leaveGuard() {
	guardWork.Lock()
	defer guardWork.Unlock()
	guardWork.home, guardWork.settings, guardWork.loaded, guardWork.builtin = "", "", nil, nil
	guarding.Store(nil)
	closed.Lock()
	defer closed.Unlock()
	closed.sites, closed.total, closed.told, closed.news, closed.fresh = nil, nil, nil, guardNews{}, false
}

// --- lists of the hub ---

var hubID = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

func listFile(home, hub, list string) (string, error) {
	if home == "" || !hubID.MatchString(hub) {
		return "", errors.New("no hub")
	}
	return filepath.Join(home, listsInHome, hub+"-"+list), nil
}

// ForgetLists removes the lists of a hub that the person has disconnected.
func ForgetLists(home, hub string) {
	for _, list := range guardLists {
		if path, err := listFile(home, hub, list); err == nil {
			_ = os.Remove(path)
		}
	}
}

var refreshingLists sync.Mutex

// RefreshLists takes newer lists from the hub, when its profile tells about them. It answers at once and does the work
// aside: a profile must not wait for a list.
func RefreshLists(home, hub, address, headersJSON, profileJSON, settingsJSON string) {
	go func() {
		if !refreshingLists.TryLock() {
			return
		}
		defer refreshingLists.Unlock()
		refreshLists(home, hub, profileJSON, settingsJSON, func(list string) (*Answer, error) {
			return FetchHub(address+"/api/v1/client/lists/"+list, headersJSON)
		})
	}()
}

func refreshLists(home, hub, profileJSON, settingsJSON string, fetch func(list string) (*Answer, error)) {
	var profile struct {
		Lists map[string]guardHead `json:"lists"`
	}
	var set Settings
	if json.Unmarshal([]byte(profileJSON), &profile) != nil || json.Unmarshal([]byte(settingsJSON), &set) != nil {
		return
	}
	changed := false
	for _, list := range guardLists {
		path, err := listFile(home, hub, list)
		if err != nil {
			return
		}
		offered, known := profile.Lists[list]
		if !known { // an old hub, or its owner has turned the lists off
			changed = os.Remove(path) == nil || changed
			continue
		}
		if !set.guards(list) || headOf(path).Digest == offered.Digest {
			continue
		}
		answer, err := fetch(list)
		if err == nil && answer.Code != 200 {
			err = fmt.Errorf("the hub answers %d", answer.Code)
		}
		if err == nil {
			err = saveList(path, []byte(answer.Body), offered)
		}
		if err != nil {
			note("no new list %s: %v", list, err)
			continue
		}
		note("a new list %s, %d names", list, headOf(path).Count)
		changed = true
	}
	guardWork.Lock()
	defer guardWork.Unlock()
	if changed && guardWork.home == home {
		fitGuard()
	}
}

// saveList checks a list and keeps it in the form that the core works with. A list is data from the internet, also when
// the hub has checked it.
func saveList(path string, packed []byte, offered guardHead) error {
	sum := sha256.Sum256(packed)
	if digest := hex.EncodeToString(sum[:]); offered.Digest == "" || !strings.HasPrefix(digest, offered.Digest) {
		return errors.New("not the list that was offered")
	}
	unpacked, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return err
	}
	var names trie.DomainSetBuilder
	count, text := 0, &io.LimitedReader{R: unpacked, N: mostText + 1}
	lines := bufio.NewScanner(text)
	for lines.Scan() {
		name := lines.Text()
		if name == "" || name[0] == '#' || !isName(name) {
			continue
		}
		if count++; count > mostNames {
			return errors.New("too many names")
		}
		if err := names.Insert(name); err != nil {
			return err
		}
	}
	if err := lines.Err(); err != nil {
		return err
	}
	if text.N <= 0 {
		return errors.New("too long")
	}
	if count == 0 {
		return errors.New("no names in it")
	}
	var body bytes.Buffer
	if err := names.Build().WriteBin(&body); err != nil {
		return err
	}
	sum = sha256.Sum256(body.Bytes())
	head, err := json.Marshal(guardHead{offered.Digest, count, offered.At, hex.EncodeToString(sum[:])})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".part", append(append(head, '\n'), body.Bytes()...), 0o600); err != nil {
		return err
	}
	return os.Rename(path+".part", path)
}

// isName leaves out what is not a name in small letters, and zones where everybody has sites: com, co.uk, github.io.
func isName(text string) bool {
	if len(text) > 253 || !strings.Contains(text, ".") {
		return false
	}
	for part := range strings.SplitSeq(text, ".") {
		if len(part) > 63 || !label.MatchString(part) {
			return false
		}
	}
	zone, _ := publicsuffix.PublicSuffix(text)
	return zone != text
}

func headOf(path string) (head guardHead) {
	file, err := os.Open(path)
	if err != nil {
		return head
	}
	defer file.Close()
	line, _ := bufio.NewReader(file).ReadBytes('\n')
	_ = json.Unmarshal(line, &head)
	return head
}

func readList(path string) (*guardList, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	line, body, _ := bytes.Cut(text, []byte("\n"))
	list := &guardList{}
	if err := json.Unmarshal(line, &list.head); err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != list.head.Sum {
		return nil, errors.New("the file is damaged")
	}
	list.set, err = trie.ReadDomainSetBin(bytes.NewReader(body))
	return list, err
}

// --- what was closed ---

// closedSite is a line for the screen that shows what was closed. It lives only in memory.
type closedSite struct {
	Site  string `json:"site"` // the name in the list, so allowing it opens all of it
	List  string `json:"list"`
	Count int    `json:"count"`
	At    int64  `json:"at"` // the last time, in milliseconds
}

type guardNews struct {
	Site string `json:"site"`
	At   int64  `json:"at"`
}

var closed struct {
	sync.Mutex
	sites map[string]map[string]*closedSite // list → site
	total map[string]int
	told  map[string]bool // sites of fraud that the person has heard about
	news  guardNews       // the last of them
	fresh bool            // nobody has asked for it yet
}

func remember(list, name string) {
	now := time.Now()
	closed.Lock()
	defer closed.Unlock()
	if closed.sites == nil {
		closed.sites = map[string]map[string]*closedSite{adNames: {}, fraudNames: {}}
		closed.total, closed.told = map[string]int{}, map[string]bool{}
	}
	closed.total[list]++
	sites := closed.sites[list]
	if sites[name] == nil {
		if len(sites) == mostClosed {
			oldest := slices.MinFunc(slices.Collect(maps.Values(sites)), func(a, b *closedSite) int { return cmp.Compare(a.At, b.At) })
			delete(sites, oldest.Site)
		}
		sites[name] = &closedSite{Site: name, List: list}
	}
	sites[name].Count++
	sites[name].At = now.UnixMilli()
	// programs may ask for a bad site again and again, and one message is enough
	if list == fraudNames && !closed.told[name] && now.Sub(time.UnixMilli(closed.news.At)) > newsApart {
		closed.told[name], closed.news, closed.fresh = true, guardNews{name, now.UnixMilli()}, true
		tellListener()
	}
}

// Closed lists as JSON what was closed since the VPN is on, the last first.
func Closed() string {
	closed.Lock()
	defer closed.Unlock()
	all := []*closedSite{}
	for _, sites := range closed.sites {
		all = slices.AppendSeq(all, maps.Values(sites))
	}
	slices.SortFunc(all, func(a, b *closedSite) int { return cmp.Or(cmp.Compare(b.At, a.At), cmp.Compare(a.Site, b.Site)) })
	text, _ := json.Marshal(all)
	return string(text)
}

// ClosedNews gives a site of fraud that was closed just now, once. Empty when there is nothing to tell.
func ClosedNews() string {
	closed.Lock()
	defer closed.Unlock()
	if !closed.fresh {
		return ""
	}
	closed.fresh = false
	return closed.news.Site
}

// guardStatus is for the interface and for the report, so it has numbers and only the last site of fraud.
func guardStatus() map[string]any {
	guardWork.Lock()
	out := map[string]any{}
	for list, loaded := range guardWork.loaded {
		out[list] = map[string]any{"count": loaded.head.Count, "at": loaded.head.At}
	}
	guardWork.Unlock()
	closed.Lock()
	defer closed.Unlock()
	out["closed"] = maps.Clone(closed.total)
	if closed.news.Site != "" {
		out["news"] = closed.news
	}
	return out
}
