package desktop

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

const (
	updated = "updated" // the connections changed
	same    = "same"
	revoked = "revoked"
	offline = "offline"
)

const answerLimit = 4 << 20

// refresh loads the profile of a hub and keeps it. Any trouble that is not a clear answer of the hub counts
// as offline, so the last profile stays in use.
func (v *VPN) refresh(hubID string) string {
	result, err := v.load(hubID)
	if err != nil {
		log.Printf("refresh: %v", err)
		return offline
	}
	return result
}

func (v *VPN) load(hubID string) (string, error) {
	st, err := v.store.state()
	if err != nil {
		return "", err
	}
	h, ok := st.hub(hubID)
	if !ok {
		return revoked, nil
	}
	last, err := v.store.saved(hubID)
	if err != nil {
		return "", err
	}
	headers := map[string]string{
		"Authorization": "Bearer " + h.Token, "X-App-Version": v.Version, "X-Os-Version": osVersion(),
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
		return same, v.keep(hubID, last)
	case answer.Code == http.StatusOK:
		var shape struct {
			Revision string            `json:"revision"`
			Servers  []json.RawMessage `json:"servers"`
		}
		if err := json.Unmarshal([]byte(answer.Body), &shape); err != nil || shape.Revision == "" || shape.Servers == nil {
			return "", errors.New("the answer is not a profile")
		}
		before := last.revision()
		fresh := saved{Etag: answer.Etag, FetchedAt: now, Profile: json.RawMessage(answer.Body)}
		if err := v.keep(hubID, fresh); err != nil {
			return "", err
		}
		if before == shape.Revision {
			return same, nil
		}
		return updated, nil
	case answer.Code == http.StatusUnauthorized && isUnauthorized(answer.Body):
		if last.Revoked {
			return revoked, nil
		}
		return revoked, v.keep(hubID, saved{Revoked: true})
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
func (v *VPN) keep(hubID string, value saved) error {
	st, err := v.store.state()
	if err != nil {
		return err
	}
	if _, ok := st.hub(hubID); !ok {
		return nil
	}
	text, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return v.store.write("profile-"+hubID, string(text))
}

// fetch goes past the VPN first, and through it when the address of the hub is blocked here.
func fetch(address string, headers map[string]string) (*core.Answer, error) {
	if !allowedAddress(address) {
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

// The keys of the VPN come over this connection. Plain http is only for a hub on this very computer.
func allowedAddress(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "https" || (u.Scheme == "http" && ip != nil && ip.IsLoopback())
}
