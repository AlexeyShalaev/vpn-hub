package core

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
)

// country is a network that lets some sites through. The others are lost at once, so that the tests are quick.
type country struct {
	open map[string]string // the name of a site → the address of the server that answers for it

	mu    sync.Mutex
	asked []string
}

func (c *country) dial(ctx context.Context, target *C.Metadata) (C.Conn, error) {
	c.mu.Lock()
	c.asked = append(c.asked, target.Host)
	to, ok := c.open[target.Host]
	c.mu.Unlock()
	if !ok {
		return nil, errors.New("lost")
	}
	there := &C.Metadata{NetWork: C.TCP}
	if err := there.SetRemoteAddress(to); err != nil {
		return nil, err
	}
	return outbound.NewDirect().DialContext(ctx, there)
}

func (c *country) let(open map[string]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open = open
}

func useSites(t *testing.T, scheme string) {
	home, far, plain := homeSites, farSites, plainSite
	homeSites = []string{scheme + "home1.test", scheme + "home2.test", scheme + "home3.test"}
	farSites, plainSite = []string{scheme + "far1.test", scheme + "far2.test", scheme + "far3.test"}, "http://plain.test"
	t.Cleanup(func() { homeSites, farSites, plainSite = home, far, plain })
}

func TestOnlyPermittedSitesOpen(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer site.Close()
	login := httptest.NewServer(http.RedirectHandler("http://hotel.test/login", http.StatusFound))
	defer login.Close()
	forged := httptest.NewTLSServer(http.NotFoundHandler()) // nobody has signed its certificate
	defer forged.Close()
	at := func(server *httptest.Server, names ...string) map[string]string {
		open := map[string]string{}
		for _, name := range names {
			open[name] = server.Listener.Addr().String()
		}
		return open
	}
	all := []string{"home1.test", "home2.test", "home3.test", "far1.test", "far2.test", "far3.test", "plain.test"}
	garden := at(site, "home1.test", "home2.test")
	garden["plain.test"] = login.Listener.Addr().String()

	for name, one := range map[string]struct {
		scheme string
		open   map[string]string
		want   bool
		atMost int // questions
	}{
		"a list of permitted sites":              {"http://", at(site, "home1.test", "home2.test", "home3.test"), true, 6},
		"one of them is down":                    {"http://", at(site, "home2.test", "home3.test"), true, 7},
		"only our servers are down":              {"http://", at(site, all...), false, 3},
		"no internet":                            {"http://", nil, false, 3},
		"the first far site is down":             {"http://", at(site, all[1], all[0], all[4], all[5], all[6]), false, 5},
		"a hotel answers for every site":         {"https://", at(forged, all...), false, 3},
		"a hotel lets some sites through itself": {"http://", garden, false, 6},
	} {
		t.Run(name, func(t *testing.T) {
			useSites(t, one.scheme)
			c := &country{open: one.open}
			if got, _ := onlyListed(t.Context(), c.dial); got != one.want {
				t.Errorf("%v, want %v", got, one.want)
			}
			if len(c.asked) > one.atMost {
				t.Error("too many questions:", c.asked)
			}
		})
	}
}

// roundabout replaces the way past the VPN.
type roundabout struct {
	C.Proxy
	*country
}

func (a roundabout) DialContext(ctx context.Context, target *C.Metadata) (C.Conn, error) {
	return a.dial(ctx, target)
}

func TestServersAreLeftAloneWhileOnlyPermittedSitesOpen(t *testing.T) {
	site := httptest.NewServer(http.NotFoundHandler())
	defer site.Close()
	oldURL := checkURL
	checkURL = site.URL
	defer func() { checkURL = oldURL }()
	useSites(t, "http://")
	defer listedIn.Store(0)

	here := site.Listener.Addr().String()
	c := &country{open: map[string]string{"home1.test": here, "home2.test": here}}
	p := newPerson(t, 3, checkEvery, c)
	for _, w := range p.wires {
		w.set(t, refuses)
	}
	wait := func(what string, limit time.Duration, done func() bool) {
		t.Helper()
		for started := time.Now(); !done(); time.Sleep(50 * time.Millisecond) {
			if time.Since(started) > limit {
				t.Fatal(what, "\n", Journal())
			}
		}
	}
	asked := time.Time{}
	wait("it is not noticed", 15*time.Second, func() bool {
		if time.Since(asked) > time.Second { // a program asks again: one question may fall into a change of the server
			_, asked = p.visit(), time.Now()
		}
		return Listed()
	})
	time.Sleep(time.Second)
	if others := p.candidates("s1/p"); len(others) > 0 {
		t.Error("still tried: ", others)
	}
	networks.Add(1) // Wi-Fi
	if Listed() {
		t.Error("another network has a list of its own")
	}
	p.wires[1].set(t, works)
	p.wires[2].set(t, works)
	p.call()
	wait("no server in the new network", 8*time.Second, func() bool { return p.uses() == "s2/p" })
}
