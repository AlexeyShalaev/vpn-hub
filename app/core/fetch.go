package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

const (
	fetchTimeout = 30 * time.Second
	otherTimeout = 10 * time.Second // through a server that is not in use
	mostOthers   = 3
	fetchLimit   = 4 << 20
)

// Answer is what a page answered to Fetch.
type Answer struct {
	Code       int
	Body, Etag string

	header http.Header
}

// Fetch loads a page through the running VPN. The app itself stays outside of its own VPN, so this is its
// way to a hub whose address is blocked. The headers are a JSON object.
func Fetch(url, headersJSON string) (*Answer, error) {
	if atHome(url) { // at the other end of the VPN the same address is somebody else
		return FetchPast(url, headersJSON)
	}
	answer, err := fetchBy(groupTop, url, headersJSON)
	if err != nil {
		if other := fetchByOthers(url, headersJSON); other != nil {
			return other, nil
		}
	}
	return answer, err
}

// what the core runs, for fetchByOthers and CanWait
var atWork struct{ home, profile, settings string }

// runs is called by every start of the core.
func runs(home, profileJSON, settingsJSON string) {
	atWork.home, atWork.profile, atWork.settings = home, profileJSON, settingsJSON
	calm.since = time.Time{}
	sights.runs(profileJSON)
	picks.runs(home, settingsJSON)
	CountUsage(home, settingsJSON)
}

// fetchByOthers loads a page through servers that the VPN may not use now: the person has chosen one, it is dead, and only
// the hub knows its new address. Programs stay where they are, and the connection is closed at once.
func fetchByOthers(url, headersJSON string) *Answer {
	mu.Lock()
	if !running {
		mu.Unlock()
		return nil
	}
	proxies := tunnel.Proxies()
	here := firstOf(proxies)
	tried := append(members(here, groupAuto), serverOf(inUse(here)), serverOf(inUse(proxies)))
	for _, l := range lanesOf(proxies) { // two connections with the same keys would break each other
		tried = append(tried, serverOf(l.target))
	}
	if !sights.hasOther(tried) { // to read the profile again takes memory, and an iPhone has little
		mu.Unlock()
		return nil
	}
	cfg, err := prepare(atWork.home, atWork.profile, tuningOf(atWork.settings))
	mu.Unlock()
	if err != nil {
		return nil
	}
	defer closeProxies(cfg.Proxies)
	left := mostOthers
	for _, name := range ranking(cfg.Proxies, "") {
		server := serverOf(name)
		if left == 0 || slices.Contains(tried, server) {
			continue
		}
		tried = append(tried, server)
		left--
		if answer, err := fetch(cfg.Proxies[name].DialContext, otherTimeout, url, headersJSON); err == nil {
			note("%s: the hub was asked through it", name)
			return answer
		}
	}
	return nil
}

// FetchDirect loads a page past the running VPN.
func FetchDirect(url, headersJSON string) (*Answer, error) {
	return fetchBy("DIRECT", url, headersJSON)
}

// FetchHub asks a hub, also while the VPN is off: past the VPN first, and through it when the address of the hub is blocked
// here.
func FetchHub(url, headersJSON string) (*Answer, error) {
	answer, err := FetchPast(url, headersJSON)
	if err != nil && Running() && !atHome(url) {
		answer, err = Fetch(url, headersJSON)
	}
	return answer, err
}

// FetchPast loads a page past the VPN, whether it is on or off.
func FetchPast(url, headersJSON string) (*Answer, error) {
	if atHome(url) {
		return ask(&http.Client{CheckRedirect: noRedirect, Transport: &http.Transport{DisableKeepAlives: true}}, fetchTimeout, url, headersJSON)
	}
	if Running() {
		return FetchDirect(url, headersJSON)
	}
	return ask(&http.Client{
		CheckRedirect: noRedirect,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, DialContext: Dial, ForceAttemptHTTP2: true, DisableKeepAlives: true,
		},
	}, fetchTimeout, url, headersJSON)
}

func fetchBy(name, url, headersJSON string) (*Answer, error) {
	mu.Lock()
	proxy, ok := tunnel.Proxies()[name]
	ok = ok && running
	mu.Unlock()
	if !ok {
		return nil, errors.New("the VPN is off")
	}
	return fetch(proxy.DialContext, fetchTimeout, url, headersJSON)
}

func fetch(dial dialFunc, limit time.Duration, url, headersJSON string) (*Answer, error) {
	return ask(through(dial), limit, url, headersJSON)
}

func ask(client *http.Client, limit time.Duration, url, headersJSON string) (*Answer, error) {
	headers := map[string]string{}
	if err := json.Unmarshal([]byte(headersJSON), &headers); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	answer, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	body, err := io.ReadAll(io.LimitReader(answer.Body, fetchLimit+1))
	if err != nil {
		return nil, err
	}
	if len(body) > fetchLimit {
		return nil, errors.New("answer too large")
	}
	return &Answer{Code: answer.StatusCode, Body: string(body), Etag: answer.Header.Get("ETag"), header: answer.Header}, nil
}

type (
	dialFunc    = func(context.Context, *C.Metadata) (C.Conn, error)
	dialContext = func(ctx context.Context, network, address string) (net.Conn, error)
)

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// connector makes the connections of the app itself out of dial, for HTTP.
func connector(dial dialFunc) dialContext {
	return func(ctx context.Context, _, address string) (net.Conn, error) {
		target := &C.Metadata{NetWork: C.TCP, Type: C.INNER} // not a program, see usage.go
		if err := target.SetRemoteAddress(address); err != nil {
			return nil, err
		}
		return dial(ctx, target)
	}
}

// through makes a client that connects with dial. It does not follow redirects: headers with a token are
// meant for one address only.
func through(dial dialFunc) *http.Client {
	return &http.Client{
		CheckRedirect: noRedirect,
		Transport: &http.Transport{
			DisableKeepAlives: true, DialContext: connector(dial),
		},
	}
}
