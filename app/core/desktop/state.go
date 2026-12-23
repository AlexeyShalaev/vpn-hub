package desktop

import (
	"encoding/json"
	"errors"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

var errNoHub = errors.New("no hub")

type hub struct {
	ID        string            `json:"id"`
	URL       string            `json:"url"`
	Name      string            `json:"name"`
	Token     string            `json:"token"`
	HubSites  bool              `json:"hubSites"`
	Server    string            `json:"server"`
	Protocols map[string]string `json:"protocols"`
	Order     []string          `json:"order"`
	Skipped   []string          `json:"skipped"`
}

// state is what the window saves, see lib/model.dart.
type state struct {
	Hubs      []hub    `json:"hubs"`
	Active    string   `json:"active"`
	OnlySites bool     `json:"onlySites"`
	Sites     []string `json:"sites"`
	VPNSites  []string `json:"vpnSites"`
	Lists     []string `json:"lists"`
	OnlyApps  bool     `json:"onlyApps"`
	Apps      []string `json:"apps"`
	VPNApps   []string `json:"vpnApps"`
	LAN       *bool    `json:"lan"`
	NoAds     bool     `json:"noAds"`
	DNS       string   `json:"dns"`
	AutoStart *bool    `json:"autoStart"`
	// new versions are installed without a click
	AutoUpdate *bool `json:"autoUpdate"`
	core.Tuning
	Proxy struct {
		core.Door
		On bool `json:"on"`
	} `json:"proxy"`
}

// saved is the last answer of a hub, kept so that the VPN works without the hub.
type saved struct {
	Etag      string          `json:"etag,omitempty"`
	FetchedAt int64           `json:"fetchedAt,omitempty"`
	Profile   json.RawMessage `json:"profile,omitempty"`
	Revoked   bool            `json:"revoked,omitempty"`
}

func (p saved) revision() string {
	var profile struct {
		Revision string `json:"revision"`
	}
	_ = json.Unmarshal(p.Profile, &profile)
	return profile.Revision
}

func (s *store) state() (state, error) {
	var out state
	text, err := s.read("state")
	if err != nil || text == "" {
		return out, err
	}
	return out, json.Unmarshal([]byte(text), &out)
}

func (s *store) saved(hubID string) (saved, error) {
	var out saved
	text, err := s.read("profile-" + hubID)
	if err != nil || text == "" {
		return out, err
	}
	return out, json.Unmarshal([]byte(text), &out)
}

func (s state) hub(id string) (hub, bool) {
	for _, h := range s.Hubs {
		if h.ID == id {
			return h, true
		}
	}
	return hub{}, false
}

// plan is everything needed to switch the VPN on without the window.
type plan struct {
	hubID, revision, profile, settings string
}

// plan gives errNoHub when there is no hub or its keys were taken away.
func (s *store) plan() (plan, error) {
	st, err := s.state()
	if err != nil {
		return plan{}, err
	}
	h, ok := st.hub(st.Active)
	if !ok {
		return plan{}, errNoHub
	}
	last, err := s.saved(h.ID)
	if err != nil {
		return plan{}, err
	}
	if last.Profile == nil {
		return plan{}, errNoHub
	}
	sites, apps := st.Sites, st.Apps
	if st.OnlySites {
		sites = st.VPNSites
	}
	if st.OnlyApps {
		apps = st.VPNApps
	}
	var door core.Door
	if st.Proxy.On {
		door = st.Proxy.Door
	}
	settings, err := json.Marshal(map[string]any{
		"server": h.Server, "protocols": h.Protocols, "order": h.Order, "skipped": h.Skipped,
		"hubSites": h.HubSites, "onlySites": st.OnlySites, "sites": sites, "lists": st.Lists, "lan": st.LAN == nil || *st.LAN, "dns": st.DNS, "noAds": st.NoAds,
		"onlyApps": st.OnlyApps, "apps": apps, "proxy": door,
		"mtu": st.MTU, "browser": st.Browser, "up": st.Up, "down": st.Down,
	})
	return plan{h.ID, last.revision(), string(last.Profile), string(settings)}, err
}
