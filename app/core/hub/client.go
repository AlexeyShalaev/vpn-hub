package hub

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

// What Refresh answers.
const (
	Updated = "updated" // the connections changed
	Same    = "same"
	Revoked = "revoked"
	Offline = "offline"
)

const answerLimit = 4 << 20

// Client asks the hubs whose addresses and tokens are in the store.
type Client struct {
	Store   *Store
	Version string // of this app
	OS      string // with its version
}

// Refresh loads the profile of a hub and keeps it. Any trouble that is not a clear answer of the hub counts
// as offline, so the last profile stays in use.
func (c Client) Refresh(hubID string) string {
	result, err := c.load(hubID)
	if err != nil {
		log.Printf("refresh: %v", err)
		return Offline
	}
	return result
}

func (c Client) load(hubID string) (string, error) {
	st, err := c.Store.State()
	if err != nil {
		return "", err
	}
	h, ok := st.Hub(hubID)
	if !ok {
		return Revoked, nil
	}
	last, err := c.Store.Saved(hubID)
	if err != nil {
		return "", err
	}
	headers := map[string]string{
		"Authorization": "Bearer " + h.Token, "X-App-Version": c.Version, "X-Os-Version": c.OS,
	}
	if last.Etag != "" && last.Profile != nil {
		headers["If-None-Match"] = last.Etag
	}
	answer, err := fetch(h.URL+"/api/v1/client/profile", headers)
	if err != nil {
		return "", err
	}
	now := time.Now().UnixMilli()
	switch {
	case answer.Code == http.StatusNotModified && last.Profile != nil:
		last.FetchedAt = now
		return Same, c.keep(hubID, last)
	case answer.Code == http.StatusOK:
		var shape struct {
			Revision string            `json:"revision"`
			Servers  []json.RawMessage `json:"servers"`
		}
		if err := json.Unmarshal([]byte(answer.Body), &shape); err != nil || shape.Revision == "" || shape.Servers == nil {
			return "", errors.New("the answer is not a profile")
		}
		before := last.Revision()
		fresh := Saved{Etag: answer.Etag, FetchedAt: now, Profile: json.RawMessage(answer.Body)}
		if err := c.keep(hubID, fresh); err != nil {
			return "", err
		}
		if before == shape.Revision {
			return Same, nil
		}
		return Updated, nil
	case answer.Code == http.StatusUnauthorized && isUnauthorized(answer.Body):
		if last.Revoked {
			return Revoked, nil
		}
		return Revoked, c.keep(hubID, Saved{Revoked: true})
	}
	return "", errors.New("unexpected answer: " + http.StatusText(answer.Code))
}

// Only the hub itself can take the keys away; the sign-in page of a hotel network cannot.
func isUnauthorized(body string) bool {
	var answer struct {
		Code string `json:"code"`
	}
	return json.Unmarshal([]byte(body), &answer) == nil && answer.Code == "UNAUTHORIZED"
}

// keep saves an answer. A hub that was removed while its answer was on the way must not come back.
func (c Client) keep(hubID string, value Saved) error {
	st, err := c.Store.State()
	if err != nil {
		return err
	}
	if _, ok := st.Hub(hubID); !ok {
		return nil
	}
	text, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.Store.Write("profile-"+hubID, string(text))
}

// fetch goes past the VPN first, and through it when the address of the hub is blocked here.
func fetch(address string, headers map[string]string) (*core.Answer, error) {
	if !AllowedAddress(address) {
		return nil, errors.New("the hub needs https")
	}
	text, err := json.Marshal(headers)
	if err != nil {
		return nil, err
	}
	if core.Running() {
		answer, err := core.FetchDirect(address, string(text))
		if err != nil {
			answer, err = core.Fetch(address, string(text))
		}
		return answer, err
	}
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	client := http.Client{
		Timeout: 25 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, DialContext: core.Dial, ForceAttemptHTTP2: true, DisableKeepAlives: true,
		},
		// the token is meant for this address only
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	answer, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	body, err := io.ReadAll(io.LimitReader(answer.Body, answerLimit))
	if err != nil {
		return nil, err
	}
	return &core.Answer{Code: answer.StatusCode, Body: string(body), Etag: answer.Header.Get("ETag")}, nil
}

// AllowedAddress tells whether the keys of the VPN may come from there. Plain http is only for a hub on this very
// device.
func AllowedAddress(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "https" || (u.Scheme == "http" && ip != nil && ip.IsLoopback())
}
