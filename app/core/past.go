package core

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/tunnel"
)

// Does a service open in this network without the VPN? The app looks only when it is asked to: the provider sees the name of
// the site, and the site sees the usual address of the person. It goes the way of the sites that are past the VPN. What it has
// found is kept for each network, see placeNow.

const (
	pastFile   = "past.json"
	pastLasts  = 7 * 24 * time.Hour
	pastPlaces = 50
	pastSites  = 200 // of a network

	// More than some networks let through before they freeze a connection, the names and the certificate included.
	pastEnough   = 40 << 10
	pastAgain    = 8 // times a small page is asked for over one connection
	pastRequests = 5 // redirects
)

// Tests replace them.
var (
	pastTimeout = 10 * time.Second // for one address
	pastSlow    = 2 * time.Second  // from the first byte: longer for so little means that somebody slows it down
	pastQuiet   = 3 * time.Second  // without a byte: frozen, not slow
	pastTLS     *tls.Config        // whose certificates to trust
	pastDial    dialContext        // instead of the network
)

// What the check says.
const (
	pastOpens   = "opens"
	pastCloses  = "closed"
	pastRefuses = "refuses" // it opens, but does not serve people from here
	pastUnsure  = "unsure"
)

// passedOne is an answer of the check. Why is one of "dns", "connect", "tls", "frozen", "slow", "status", "robots",
// "network" and "address", empty when it opens or refuses.
type passedOne struct {
	ID     string    `json:"id,omitempty"` // of the service, or the site; only in an answer
	Result string    `json:"result"`
	Why    string    `json:"why,omitempty"`
	Bytes  int64     `json:"bytes"`        // over one connection
	MS     int64     `json:"ms,omitempty"` // to the answer
	At     time.Time `json:"at"`
}

type passedBook struct {
	mu   sync.Mutex
	file string
	// place → service or site
	places map[string]map[string]passedOne
}

var passed passedBook

// OpensPast checks whether a service of the catalogue, or a site, opens in this network without the VPN, and answers with
// JSON: {"id": "youtube", "result": "opens", "bytes": 48211, "at": "…"}. It takes up to half a minute. A doubt is never "opens".
func OpensPast(home, what string) string {
	place, here := placeNow(), networks.Load()
	id, one := lookFor(what, pastWay)
	one.At = clock().Truncate(time.Second)
	if networks.Load() != here || placeNow() != place {
		one = passedOne{Result: pastUnsure, Why: "network", At: one.At}
	}
	if one.Result != pastUnsure && place != "" {
		passed.keep(home, place, id, one)
		lookAgain()
	}
	one.ID = id
	text, _ := json.Marshal(one)
	return string(text)
}

// OpensThrough is the same check through one connection of the VPN ("server id/protocol id"), with the VPN on and off. "unsure"
// and "network" mean that the connection itself does not work. Nothing is kept: the answer is about that server.
func OpensThrough(home, profileJSON, settingsJSON, name, what string) string {
	one := passedOne{Result: pastUnsure, Why: "network"}
	if proxy, done, err := probed(home, profileJSON, settingsJSON, name); err == nil {
		one = lookThrough(connector(proxy.DialContext), what)
		done()
	}
	one.At = clock().Truncate(time.Second)
	text, _ := json.Marshal(one)
	return string(text)
}

func lookThrough(dial dialContext, what string) passedOne {
	if !networkWorks(dial) { // a dead server would take half a minute
		return passedOne{Result: pastUnsure, Why: "network"}
	}
	id, one := lookFor(what, func() dialContext { return dial })
	one.ID = id
	return one
}

// OpenedPast gives as JSON what is known about this network without asking anybody: {"youtube": {"result": …}, …}.
func OpenedPast(home string) string {
	text, _ := json.Marshal(passed.known(home, placeNow()))
	return string(text)
}

func (b *passedBook) read(home string) {
	b.file, b.places = filepath.Join(home, pastFile), nil
	if text, err := os.ReadFile(b.file); err != nil || json.Unmarshal(text, &b.places) != nil || b.places == nil {
		b.places = map[string]map[string]passedOne{}
	}
	now := clock()
	for place, list := range b.places {
		for what, one := range list {
			if age := now.Sub(one.At); age < 0 || age >= pastLasts {
				delete(list, what)
			}
		}
		if len(list) == 0 {
			delete(b.places, place)
		}
	}
}

// known reads the file every time: it is small, and the app and the VPN of an iPhone are two processes.
func (b *passedBook) known(home, place string) map[string]passedOne {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.read(home)
	if place == "" || b.places[place] == nil {
		return map[string]passedOne{}
	}
	return b.places[place]
}

func (b *passedBook) keep(home, place, what string, one passedOne) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.read(home)
	if b.places[place] == nil {
		b.places[place] = map[string]passedOne{}
	}
	b.places[place][what] = one
	last := func(list map[string]passedOne) (at time.Time) {
		for _, one := range list {
			if one.At.After(at) {
				at = one.At
			}
		}
		return at
	}
	dropOldest(b.places[place], pastSites, func(one passedOne) time.Time { return one.At })
	dropOldest(b.places, pastPlaces, last)
	text, _ := json.Marshal(b.places)
	_ = WriteFile(b.file, text)
}

func dropOldest[T any](list map[string]T, most int, at func(T) time.Time) {
	for len(list) > most {
		oldest, found := "", false
		for name, one := range list {
			if !found || at(one).Before(at(list[oldest])) {
				oldest, found = name, true
			}
		}
		delete(list, oldest)
	}
}

func (b *passedBook) forget(home string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	_ = os.Remove(filepath.Join(home, pastFile))
	_ = os.Remove(filepath.Join(home, pastFile+".new"))
}

// --- the check ---

// pastWay connects like the sites that go past the VPN do, also in what finds their addresses.
func pastWay() dialContext {
	if pastDial != nil {
		return pastDial
	}
	mu.Lock()
	direct, ok := tunnel.Proxies()["DIRECT"]
	ok = ok && running
	mu.Unlock()
	if ok {
		return connector(direct.DialContext)
	}
	return func(ctx context.Context, _, address string) (net.Conn, error) { return Dial(ctx, "tcp4", address) }
}

// lookFor gives the id that the answer is kept under too.
func lookFor(what string, way func() dialContext) (string, passedOne) {
	pages := []string{}
	if one, ok := services()[what]; ok {
		pages = one.pages
	} else if name, err := NormalizeSite(what); err == nil && !strings.Contains(name, "/") {
		what, pages = name, []string{name}
	}
	if len(pages) == 0 {
		return "", passedOne{Result: pastUnsure, Why: "address"}
	}
	dial := way()
	answers := make(chan passedOne, len(pages))
	for _, page := range pages {
		go func() { answers <- lookTwice(dial, page) }()
	}
	worst := []string{pastCloses, pastRefuses, pastUnsure, pastOpens}
	rank := func(one passedOne) int {
		for i, result := range worst {
			if one.Result == result {
				return i
			}
		}
		return 0
	}
	all := <-answers
	for range len(pages) - 1 {
		if one := <-answers; rank(one) < rank(all) || rank(one) == rank(all) && one.Bytes > all.Bytes {
			all = one
		}
	}
	if all.Result == pastCloses && !networkWorks(dial) {
		all.Result, all.Why = pastUnsure, "network"
	}
	return what, all
}

// lookTwice does not believe one failure.
func lookTwice(dial dialContext, page string) passedOne {
	one := look(dial, page, plainAgent)
	if one.Result == pastRefuses { // some sites refuse programs, and others what only says that it is a browser
		if other := look(dial, page, browserAgent); other.Result != pastCloses {
			return other
		}
		return one
	}
	if one.Result == pastCloses && site(page) == page { // some sites have only the other name
		if other := look(dial, "www."+page, plainAgent); other.Result != pastCloses {
			return other
		}
	}
	if one.Result == pastCloses {
		one = look(dial, page, plainAgent)
	}
	return one
}

// How the check calls itself. Nobody learns from it which app that is.
const (
	plainAgent   = "curl/8.7.1"
	browserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0"
)

// networkWorks tells that a failure is not that of the whole network. While only permitted sites open, see listed.go, it
// says no: that is over soon.
func networkWorks(dial dialContext) bool {
	client := &http.Client{CheckRedirect: noRedirect, Transport: pastTransport(dial), Timeout: siteTimeout}
	defer client.CloseIdleConnections()
	works := make(chan bool, len(farSites))
	for _, far := range farSites {
		go func() {
			answer, err := client.Head(far)
			if err == nil {
				answer.Body.Close()
			}
			works <- err == nil
		}()
	}
	for range farSites {
		if <-works {
			return true
		}
	}
	return false
}

func pastTransport(dial dialContext) *http.Transport {
	return &http.Transport{
		DialContext: dial, TLSClientConfig: pastTLS.Clone(), ForceAttemptHTTP2: true,
		DisableCompression: true, // what goes over the network counts, not the size of the page
	}
}

// heardConn counts what comes from the network.
type heardConn struct {
	net.Conn
	all *heard
	got atomic.Int64
}

type heard struct {
	most atomic.Int64 // over one connection
	last atomic.Int64 // when, in nanoseconds
}

func (c *heardConn) Read(into []byte) (int, error) {
	n, err := c.Conn.Read(into)
	if n > 0 {
		c.all.last.Store(time.Now().UnixNano())
		for got, most := c.got.Add(int64(n)), c.all.most.Load(); got > most && !c.all.most.CompareAndSwap(most, got); {
			most = c.all.most.Load()
		}
	}
	return n, err
}

// moved to a page that says so, as Claude does
var notFromHere = regexp.MustCompile(`(?i)(unavailable|unsupported|not-?(available|supported)|restricted).{0,20}(region|country|location|territory)`)

// look opens a page and reads as much as a network that freezes connections would not let through. A small page is asked for
// again over the same connection.
func look(dial dialContext, page, agent string) passedOne {
	page, onlyAnswer := strings.CutPrefix(page, "~")
	ctx, cancel := context.WithTimeout(context.Background(), pastTimeout)
	defer cancel()
	all, step := &heard{}, atomic.Pointer[string]{}
	at := func(name string) { step.Store(&name) }
	at("connect")
	client := &http.Client{
		Transport: pastTransport(func(ctx context.Context, network, address string) (net.Conn, error) {
			at("connect")
			conn, err := dial(ctx, network, address)
			if err != nil {
				if noSuchName(err) {
					at("dns")
				}
				return nil, err
			}
			at("tls")
			return &heardConn{Conn: conn, all: all}, nil
		}),
		CheckRedirect: func(next *http.Request, before []*http.Request) error {
			if len(before) >= pastRequests || next.URL.Scheme != "https" || notFromHere.MatchString(next.URL.Path) {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	defer client.CloseIdleConnections()
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { at("frozen") }})
	started, answered := time.Now(), int64(0)
	says := func(result, why string) passedOne {
		return passedOne{Result: result, Why: why, Bytes: all.most.Load(), MS: answered}
	}
	failed := func() passedOne {
		if why := *step.Load(); why != "frozen" || time.Since(time.Unix(0, all.last.Load())) >= pastQuiet || ctx.Err() == nil {
			return says(pastCloses, why)
		}
		return says(pastUnsure, "slow") // the time is over, and something still comes
	}

	var first time.Time
	for address, round := "https://"+page, 0; round < pastAgain && all.most.Load() < pastEnough; round++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return says(pastUnsure, "address")
		}
		request.Header.Set("User-Agent", agent)
		request.Header.Set("Accept-Encoding", "identity")
		before := all.most.Load()
		answer, err := client.Do(request)
		if err != nil {
			return failed()
		}
		if first.IsZero() {
			first = time.Now()
			answered = max(1, first.Sub(started).Milliseconds())
		}
		if one, ok := judge(answer, onlyAnswer); !ok {
			answer.Body.Close()
			return says(one.Result, one.Why)
		}
		for err == nil && all.most.Load() < pastEnough {
			_, err = io.CopyN(io.Discard, answer.Body, 1024)
		}
		answer.Body.Close()
		if err != nil && !errors.Is(err, io.EOF) {
			return failed()
		}
		if address = answer.Request.URL.String(); round > 0 && all.most.Load() == before { // every answer has a new connection
			break
		}
	}
	if time.Since(first) > pastSlow {
		return says(pastUnsure, "slow")
	}
	return says(pastOpens, "")
}

// judge says what the answer itself means. True is for a page that is worth reading.
func judge(answer *http.Response, onlyAnswer bool) (passedOne, bool) {
	code := answer.StatusCode
	switch {
	case code == http.StatusUnavailableForLegalReasons, notFromHere.MatchString(answer.Header.Get("Location")):
		return passedOne{Result: pastRefuses}, false
	case onlyAnswer:
		return passedOne{}, true
	case code == http.StatusForbidden && answer.Header.Get("Cf-Mitigated") == "challenge": // it wants to see a browser
		return passedOne{Result: pastUnsure, Why: "robots"}, false
	case code == http.StatusForbidden:
		return passedOne{Result: pastRefuses}, false
	case code != http.StatusOK:
		return passedOne{Result: pastUnsure, Why: "status"}, false
	}
	return passedOne{}, true
}

func noSuchName(err error) bool {
	var dns *net.DNSError
	return errors.As(err, &dns) || errors.Is(err, resolver.ErrIPNotFound) || strings.Contains(err.Error(), "dns resolve failed")
}
