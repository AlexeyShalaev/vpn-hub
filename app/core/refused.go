package core

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	D "github.com/miekg/dns"

	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
)

// The core gives a made-up address, 198.18.x.x, to every name. Some programs refuse to connect to an address that is
// not of the internet, so that nobody leads them into the network at home: Ollama does it when it downloads a model.
// Such a program asks for the name again and again and never connects. The name then gets its real address. The traffic
// goes the same way as before, because the core remembers whose address it is.

const (
	refusalAfter  = 500 * time.Millisecond // programs ask twice at once for many reasons
	refusalWithin = 30 * time.Second
	refusalNames  = 1000
)

// refusers are known, so their first try works too.
var refusers = []string{"r2.cloudflarestorage.com"} // the models of Ollama

type refusals struct {
	mu       sync.Mutex
	waiting  map[string]time.Time // names that were asked for and not connected to yet
	refusing map[string]bool
}

var refused = refusals{waiting: map[string]time.Time{}, refusing: map[string]bool{}}

// asked tells whether the name has to get its real address.
func (r *refusals) asked(name string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refusing[name] || (neighbour{Zones: refusers}).knows(name) {
		return true
	}
	if beside := around.Load(); beside != nil && slices.ContainsFunc(beside.cards, neighbour.whole) {
		return false // the program may have connected, but through the other VPN
	}
	first, found := r.waiting[name]
	switch waited := now.Sub(first); {
	case !found || waited > refusalWithin:
		if len(r.waiting) >= refusalNames {
			clear(r.waiting)
		}
		r.waiting[name] = now
		return false
	case waited < refusalAfter:
		return false
	}
	delete(r.waiting, name)
	if len(r.refusing) >= refusalNames {
		clear(r.refusing)
	}
	r.refusing[name] = true
	note("a program does not connect to our address of a site, it gets the real one") // which site is private
	return true
}

// forget is called when another VPN comes, changes or goes, and when connections did not come to us for a moment. What
// was learned before may be the work of that.
func (r *refusals) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.waiting)
	clear(r.refusing)
}

// connected is called for every connection, also for one that is refused by a rule.
func (r *refusals) connected(m *C.Metadata) {
	if m.Host == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.waiting, strings.ToLower(m.Host))
}

// realAnswer is nil when the internet does not know the name now, or gives an address of a home network: the made-up one
// keeps the program out of there.
func realAnswer(ctx context.Context, name string, question *D.Msg) *D.Msg {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	answer, err := askInternet(ctx, question)
	if err != nil {
		return nil
	}
	ips := ipsOf(answer)
	if len(ips) == 0 || slices.ContainsFunc(ips, func(ip netip.Addr) bool { return !ip.IsGlobalUnicast() || ip.IsPrivate() }) {
		return nil
	}
	for _, ip := range ips {
		resolver.InsertHostByIP(ip, name) // the rules for sites need the name
	}
	return short(question, answer)
}
