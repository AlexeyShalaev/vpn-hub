package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

const (
	fetchTimeout = 30 * time.Second
	fetchLimit   = 4 << 20
)

// Answer is what a page answered to Fetch.
type Answer struct {
	Code       int
	Body, Etag string
}

// Fetch loads a page through the running VPN. The app itself stays outside of its own VPN, so this is its
// way to a hub whose address is blocked. The headers are a JSON object.
func Fetch(url, headersJSON string) (*Answer, error) {
	return fetchBy(groupTop, url, headersJSON)
}

// FetchDirect loads a page past the running VPN.
func FetchDirect(url, headersJSON string) (*Answer, error) {
	return fetchBy("DIRECT", url, headersJSON)
}

// FetchHub asks a hub, also while the VPN is off: past the VPN first, and through it when the address of the hub is blocked
// here.
func FetchHub(url, headersJSON string) (*Answer, error) {
	if Running() {
		answer, err := FetchDirect(url, headersJSON)
		if err != nil {
			answer, err = Fetch(url, headersJSON)
		}
		return answer, err
	}
	return ask(&http.Client{
		CheckRedirect: noRedirect,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, DialContext: Dial, ForceAttemptHTTP2: true, DisableKeepAlives: true,
		},
	}, url, headersJSON)
}

func fetchBy(name, url, headersJSON string) (*Answer, error) {
	mu.Lock()
	proxy, ok := tunnel.Proxies()[name]
	ok = ok && running
	mu.Unlock()
	if !ok {
		return nil, errors.New("the VPN is off")
	}
	return fetch(proxy.DialContext, url, headersJSON)
}

func fetch(dial dialFunc, url, headersJSON string) (*Answer, error) {
	return ask(through(dial), url, headersJSON)
}

func ask(client *http.Client, url, headersJSON string) (*Answer, error) {
	headers := map[string]string{}
	if err := json.Unmarshal([]byte(headersJSON), &headers); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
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
	return &Answer{Code: answer.StatusCode, Body: string(body), Etag: answer.Header.Get("ETag")}, nil
}

type dialFunc = func(context.Context, *C.Metadata) (C.Conn, error)

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// through makes a client that connects with dial. It does not follow redirects: headers with a token are
// meant for one address only.
func through(dial dialFunc) *http.Client {
	return &http.Client{
		CheckRedirect: noRedirect,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
				target := &C.Metadata{NetWork: C.TCP}
				if err := target.SetRemoteAddress(addr); err != nil {
					return nil, err
				}
				return dial(ctx, target)
			},
		},
	}
}
