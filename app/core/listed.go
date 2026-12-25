package core

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"
)

// At times the mobile networks of Russia let through only the sites of a list. Then no server can answer, whatever the
// app tries, and the person should know that the VPN is not broken. Tests replace the addresses.
var (
	homeSites = []string{"https://ya.ru", "https://vk.com", "https://mail.ru"} // on that list
	// far away, not on it, and open in Russia without a VPN. No server of ours stands there.
	farSites = []string{"https://www.gstatic.com/generate_204", "https://www.wikipedia.org", "https://www.debian.org"}
	// answers with 204 and nothing else; the login page of a hotel stands in its place
	plainSite = "http://connectivitycheck.gstatic.com/generate_204"
)

const (
	siteTimeout = 5 * time.Second
	listedPause = 2 * time.Minute // between the checks while only permitted sites open
)

// listedIn is the network, as a number of networks plus one, where only permitted sites open.
var listedIn atomic.Int32

// Listed tells whether the network lets through only the sites that it permits. It matters while no server answers.
func Listed() bool { return listedIn.Load() == networks.Load()+1 }

func answers(ctx context.Context, dial dialFunc, site string) (code int) {
	ctx, cancel := context.WithTimeout(ctx, siteTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, site, nil)
	if err != nil {
		return 0
	}
	answer, err := through(dial).Do(request) // a page of somebody else has no certificate for the name
	if err != nil {
		return 0
	}
	answer.Body.Close()
	return answer.StatusCode
}

// onlyListed asks a few sites past the VPN. It stops as soon as something else explains the silence of the servers:
// a far site answers, or no site does, or a login page wants to be seen first. Open tells that the site answers which
// the servers are asked for too, so their silence is theirs.
func onlyListed(ctx context.Context, dial dialFunc) (listed, open bool) {
	far := make(chan bool, len(farSites))
	ask := func(site string) { far <- answers(ctx, dial, site) > 0 }
	go ask(farSites[0])
	home := 0
	for i, site := range homeSites {
		if home+len(homeSites)-i < 2 {
			break
		}
		if answers(ctx, dial, site) > 0 {
			home++
		}
		if home == 2 {
			break
		}
	}
	if open = <-far; open || home < 2 {
		return false, open
	}
	for _, site := range farSites[1:] {
		go ask(site)
	}
	for range farSites[1:] {
		if <-far {
			return false, false
		}
	}
	return answers(ctx, dial, plainSite) == 0 && ctx.Err() == nil, false
}

// lookAtNetwork finds out why no server answers. It runs aside, one at a time, and seldom.
func (k *keeper) lookAtNetwork(ctx context.Context) {
	direct, ok := k.proxies["DIRECT"]
	was, here := Listed(), networks.Load()
	if !ok || !was && time.Now().Before(k.explained) || !k.explaining.CompareAndSwap(false, true) {
		return
	}
	k.explained, k.explainEvery = time.Now().Add(k.explainEvery), min(2*k.explainEvery, longestExplain)
	first := k
	if k.entry != nil {
		first = k.entry
	}
	silent, sees := first.silent, first.sees()
	go func() {
		defer k.explaining.Store(false)
		now, open := false, false
		if was { // one site is enough to see that it is over
			open = answers(ctx, direct.DialContext, farSites[0]) > 0
			now = !open
		} else {
			now, open = onlyListed(ctx, direct.DialContext)
		}
		if ctx.Err() != nil || networks.Load() != here {
			return
		}
		if open {
			if k.hunt != nil {
				k.hunt.alive.Store(here + 1)
			}
			for _, name := range silent {
				sees.quiet(name, here, false)
			}
		}
		if now {
			listedIn.Store(here + 1)
		} else {
			listedIn.Store(0)
		}
		if now != was {
			k.changed.Store(true)
			k.call()
		}
	}()
}
