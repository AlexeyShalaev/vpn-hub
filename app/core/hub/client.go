package hub

import (
	"encoding/json"
	"errors"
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
	headers := c.headers(h)
	if last.Etag != "" && last.Profile != nil {
		headers["If-None-Match"] = last.Etag
	}
	if st.reports() {
		if words := core.Reach(string(last.Profile)); words != "" {
			headers["X-Reach"] = words
		}
	}
	answer, err := fetch(h.URL+"/api/v1/client/profile", headers)
	if err != nil {
		return "", err
	}
	if answer.Code == http.StatusOK || answer.Code == http.StatusNotModified {
		core.ReachTold()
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
			core.ReachHint(answer.Body)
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

// News tells that the hub should hear about its servers before the usual time, see core/reach.go.
func (c Client) News() bool {
	if !core.ReachNews() {
		return false
	}
	st, err := c.Store.State()
	return err == nil && st.reports()
}

// SoonAfter is the shortest time between two questions, for a server that has just fallen silent. Each next one waits
// twice as long.
const SoonAfter = 30 * time.Second

// Lost tells that no server answers here: maybe one has another address already, and only the hub knows it.
func Lost() bool { return core.Health() == "down" && !core.Listed() }

func (c Client) headers(h Hub) map[string]string {
	return map[string]string{"Authorization": "Bearer " + h.Token, "X-App-Version": c.Version, "X-Os-Version": c.OS}
}

// RefreshLists takes newer lists of ads and fraud from the chosen hub, see core/guard.go. It does not wait for them. The
// core keeps them in its folder, home.
func (c Client) RefreshLists(home string) {
	p, err := c.Store.Plan()
	if err != nil {
		return
	}
	st, err := c.Store.State()
	if err != nil {
		return
	}
	if h, ok := st.Hub(p.HubID); ok && AllowedAddress(h.URL) {
		headers, _ := json.Marshal(c.headers(h))
		core.RefreshLists(home, h.ID, h.URL, string(headers), p.Profile, p.Settings)
	}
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

func fetch(address string, headers map[string]string) (*core.Answer, error) {
	if !AllowedAddress(address) {
		return nil, errors.New("the hub needs https")
	}
	text, err := json.Marshal(headers)
	if err != nil {
		return nil, err
	}
	return core.FetchHub(address, string(text))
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
