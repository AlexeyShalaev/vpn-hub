package hub

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

// ErrNoHub means that there is no hub or its keys were taken away, and no own connection takes its place.
var ErrNoHub = errors.New("no hub")

// ErrNothing is an ErrNoHub that no hub can solve by answering again: the person has removed the last way out.
var ErrNothing = fmt.Errorf("nothing is left: %w", ErrNoHub)

// Hub is one connected hub.
type Hub struct {
	ID        string            `json:"id"`
	URL       string            `json:"url"`
	Name      string            `json:"name"`
	Token     string            `json:"token"`
	HubSites  bool              `json:"hubSites"`
	Server    string            `json:"server"`
	Protocols map[string]string `json:"protocols"`
	Order     []string          `json:"order"`
	Skipped   []string          `json:"skipped"`
	Through   string            `json:"through"`

	// Order and Skipped again, for the protocols of one server, by its id.
	ProtocolOrder   map[string][]string `json:"protocolOrder"`
	ProtocolSkipped map[string][]string `json:"protocolSkipped"`
}

// State is what the interface saves, see lib/model.dart.
type State struct {
	Hubs      []Hub      `json:"hubs"`
	Active    string     `json:"active"`
	OnlySites bool       `json:"onlySites"`
	Sites     []string   `json:"sites"`
	VPNSites  []string   `json:"vpnSites"`
	Inside    []string   `json:"inside"`
	Lists     []string   `json:"lists"`
	OnlyApps  bool       `json:"onlyApps"`
	Apps      []string   `json:"apps"`
	VPNApps   []string   `json:"vpnApps"`
	LAN       *bool      `json:"lan"`
	NoAds     bool       `json:"noAds"`
	Fraud     *bool      `json:"fraud"`   // sites of fraud are closed, see core/guard.go
	Allowed   []string   `json:"allowed"` // names that stay open anyway
	DNS       string     `json:"dns"`
	Alone     Hub        `json:"alone"` // the choice of the city while there is no hub, see Place
	Own       []core.Own `json:"own"`   // WireGuard files, with their keys
	Ways      []core.Way `json:"ways"`  // sites and programs with a server of their own
	Usage     bool       `json:"usage"` // the device counts what takes the traffic, see core/usage.go
	// a service or a site → "vpn", "direct" or "auto", see core/needs.go
	Services  map[string]string `json:"services"`
	Lock      bool              `json:"lock"` // no internet without the VPN, see desktop/lock.go
	AutoStart *bool             `json:"autoStart"`
	// new versions are installed without a click
	AutoUpdate *bool `json:"autoUpdate"`
	Reports    *bool `json:"reports"` // the hub hears which of its servers do not answer, see core/reach.go
	Pause      int   `json:"pause"`   // the length that the person has set last, in minutes
	core.Tuning
	Proxy struct {
		core.Door
		On bool `json:"on"`
	} `json:"proxy"`
	Guests struct { // devices at home without the app, see core/guests.go
		On       bool   `json:"on"`
		Port     int    `json:"port"`
		Password string `json:"password"`
		Devices  []struct {
			Card string `json:"card"`
			Name string `json:"name"`
		} `json:"devices"`
	} `json:"guests"`
}

func (s State) reports() bool { return s.Reports == nil || *s.Reports }

// Saved is the last answer of a hub, kept so that the VPN works without the hub.
type Saved struct {
	Etag      string          `json:"etag,omitempty"`
	FetchedAt int64           `json:"fetchedAt,omitempty"`
	Profile   json.RawMessage `json:"profile,omitempty"`
	Revoked   bool            `json:"revoked,omitempty"`

	// where it came from, and what the choices of the person had as the address then, see core/addresses.go
	Address string `json:"address,omitempty"`
	URL     string `json:"url,omitempty"`
}

// Revision changes together with the connections.
func (p Saved) Revision() string {
	var profile struct {
		Revision string `json:"revision"`
	}
	_ = json.Unmarshal(p.Profile, &profile)
	return profile.Revision
}

// State reads the choices of the person.
func (s *Store) State() (State, error) {
	var out State
	text, err := s.Read("state")
	if err != nil || text == "" {
		return out, err
	}
	return out, json.Unmarshal([]byte(text), &out)
}

// Saved reads the last answer of a hub, an empty one when there is none.
func (s *Store) Saved(hubID string) (Saved, error) {
	var out Saved
	text, err := s.Read("profile-" + hubID)
	if err != nil || text == "" {
		return out, err
	}
	return out, json.Unmarshal([]byte(text), &out)
}

// At gives the address where the hub has answered last.
func (s *Store) At(h Hub) string {
	saved, _ := s.Read("profile-" + h.ID)
	return core.HubAt(saved, h.URL)
}

// Hub finds a hub by its id. The place without a hub, core.Alone, is there while something can take the internet.
func (s State) Hub(id string) (Hub, bool) {
	if id == core.Alone {
		if !slices.ContainsFunc(s.Own, func(own core.Own) bool { return own.On && own.Whole() }) {
			return Hub{}, false
		}
		alone := s.Alone
		alone.ID, alone.URL, alone.Token, alone.HubSites = id, "", "", false
		return alone, true
	}
	for _, h := range s.Hubs {
		if h.ID == id {
			return h, true
		}
	}
	return Hub{}, false
}

// Place is what the VPN uses: the chosen hub, or the person's own connections when there is no hub, see core/alone.go.
func (s State) Place() (Hub, bool) {
	if len(s.Hubs) > 0 {
		return s.Hub(s.Active)
	}
	return s.Hub(core.Alone)
}

// Plan is everything needed to switch the VPN on without the window.
type Plan struct {
	HubID, Revision, Profile, Settings string
}

// Plan gives ErrNoHub when there is nothing to connect to.
func (s *Store) Plan() (Plan, error) {
	st, err := s.State()
	if err != nil {
		return Plan{}, err
	}
	h, ok := st.Place()
	if !ok && st.Hubs != nil && len(st.Hubs) == 0 { // choices that are lost altogether are nobody's decision
		return Plan{}, ErrNothing
	}
	if !ok {
		return Plan{}, ErrNoHub
	}
	last, err := s.Saved(h.ID)
	if err != nil {
		return Plan{}, err
	}
	if last.Profile == nil {
		return Plan{}, ErrNoHub
	}
	settings, err := st.settings(h)
	return Plan{h.ID, last.Revision(), string(last.Profile), settings}, err
}

// Why tells where these choices lead sites, services and programs, see core/why.go. An empty text means the saved ones.
func (s *Store) Why(home, state string, questions []string) (string, error) {
	st, err := s.State()
	if state != "" && err == nil {
		st = State{}
		err = json.Unmarshal([]byte(state), &st)
	}
	if err != nil {
		return "", err
	}
	h, _ := st.Place() // the lists work the same without one
	last, err := s.Saved(h.ID)
	if state != "" && h.ID == core.Alone { // that profile is a part of the choices
		last = Saved{}
		if text := core.OwnProfile(state); text != "" {
			err = json.Unmarshal([]byte(text), &last)
		}
	}
	if err != nil {
		return "", err
	}
	settings, err := st.settings(h)
	return core.Why(home, string(last.Profile), settings, questions), err
}

// settings are the choices in the form that the core takes.
func (st State) settings(h Hub) (string, error) {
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
	guests := map[string]any{}
	if st.Guests.On {
		known := []string{}
		for _, one := range st.Guests.Devices {
			known = append(known, one.Card)
		}
		guests = map[string]any{"port": st.Guests.Port, "password": st.Guests.Password, "known": known}
	}
	hubs := []string{}
	for _, one := range st.Hubs {
		hubs = append(hubs, one.URL)
	}
	settings, err := json.Marshal(map[string]any{
		"server": h.Server, "protocols": h.Protocols, "order": h.Order, "skipped": h.Skipped, "through": h.Through,
		"protocolOrder": h.ProtocolOrder, "protocolSkipped": h.ProtocolSkipped,
		"hubSites": h.HubSites, "onlySites": st.OnlySites, "sites": sites, "inside": st.Inside, "lists": st.Lists, "lan": st.LAN == nil || *st.LAN, "dns": st.DNS, "noAds": st.NoAds,
		"onlyApps": st.OnlyApps, "apps": apps, "proxy": door, "guests": guests, "own": st.Own, "ways": st.Ways, "usage": st.Usage, "services": st.Services,
		"fraud": st.Fraud == nil || *st.Fraud, "allowed": st.Allowed, "hub": h.ID, "hubs": hubs,
		"mtu": st.MTU, "browser": st.Browser, "up": st.Up, "down": st.Down, "pick": st.Pick,
	})
	return string(settings), err
}
