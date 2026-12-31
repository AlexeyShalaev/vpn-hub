package hub

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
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
	if hubID == core.Alone { // nobody to ask
		return Same
	}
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
	saved, _ := json.Marshal(last)
	answer, address, err := ask(strings.Split(core.HubAddresses(string(saved), h.URL), "\n"), headers)
	if err != nil {
		return "", err
	}
	if answer.Code == http.StatusOK || answer.Code == http.StatusNotModified {
		core.ReachTold()
	}
	now := time.Now().UnixMilli()
	switch {
	case answer.Code == http.StatusNotModified && last.Profile != nil:
		last.FetchedAt, last.Address, last.URL = now, address, h.URL
		return Same, c.keep(hubID, last)
	case answer.Code == http.StatusOK:
		before := last.Revision()
		fresh := Saved{Etag: answer.Etag, FetchedAt: now, Profile: json.RawMessage(answer.Body), Address: address, URL: h.URL}
		if err := c.keep(hubID, fresh); err != nil {
			return "", err
		}
		if before == fresh.Revision() {
			core.ReachHint(answer.Body)
			return Same, nil
		}
		return Updated, nil
	case refused(answer):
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
	return err == nil && st.reports() && len(st.Hubs) > 0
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
	if h, ok := st.Hub(p.HubID); ok && core.AllowedAddress(c.Store.At(h)) {
		headers, _ := json.Marshal(c.headers(h))
		core.RefreshLists(home, h.ID, c.Store.At(h), string(headers), p.Profile, p.Settings)
	}
}

// Only the hub itself can take the keys away; the sign-in page of a hotel network cannot.
func refused(answer *core.Answer) bool {
	var said struct {
		Code string `json:"code"`
	}
	return answer.Code == http.StatusUnauthorized && json.Unmarshal([]byte(answer.Body), &said) == nil && said.Code == "UNAUTHORIZED"
}

// tells is false for a page that only looks like an answer: a parked name, the notice of a provider.
func tells(answer *core.Answer) bool {
	if answer.Code != http.StatusOK {
		return answer.Code == http.StatusNotModified
	}
	var shape struct {
		Revision string            `json:"revision"`
		Servers  []json.RawMessage `json:"servers"`
	}
	return json.Unmarshal([]byte(answer.Body), &shape) == nil && shape.Revision != "" && shape.Servers != nil
}

// headStart is how long an address may think before the next one is asked too.
var headStart = 4 * time.Second

// ask gives the first profile that one of the addresses answers with, and that address. A refusal counts only when
// nobody has a profile. The way through the VPN comes last, for all of them: it is slower and takes memory.
func ask(addresses []string, headers map[string]string) (*core.Answer, string, error) {
	text, err := json.Marshal(headers)
	if err != nil {
		return nil, "", err
	}
	type heard struct {
		*core.Answer
		at  string
		err error
	}
	load := func(by func(string, string) (*core.Answer, error), at string) heard {
		if !core.AllowedAddress(at) {
			return heard{at: at, err: errors.New("the hub needs https")}
		}
		answer, err := by(at+"/api/v1/client/profile", string(text))
		if err == nil && !tells(answer) && !refused(answer) {
			err = errors.New("the answer is not a profile: " + http.StatusText(answer.Code))
		}
		return heard{answer, at, err}
	}
	answers := make(chan heard, len(addresses))
	var no *heard
	var trouble error
	for asked, left := 0, len(addresses); left > 0; {
		var next <-chan time.Time
		if asked < len(addresses) {
			go func(at string) { answers <- load(core.FetchPast, at) }(addresses[asked])
			if asked++; asked < len(addresses) {
				next = time.After(headStart)
			}
		}
		select {
		case one := <-answers:
			left--
			switch {
			case one.err != nil:
				trouble = errors.Join(trouble, one.err)
			case tells(one.Answer):
				return one.Answer, one.at, nil
			default:
				no = &one
			}
		case <-next:
		}
	}
	if no == nil && core.Running() {
		for _, at := range addresses {
			switch one := load(core.Fetch, at); {
			case one.err != nil:
				trouble = errors.Join(trouble, one.err)
			case tells(one.Answer):
				return one.Answer, at, nil
			default:
				no = &one
			}
		}
	}
	if no != nil {
		return no.Answer, no.at, nil
	}
	return nil, "", trouble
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
