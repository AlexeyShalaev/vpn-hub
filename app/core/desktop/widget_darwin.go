package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/hub"
)

// The widget on the desktop of a Mac, see app/macos/Widget. macOS keeps it in a sandbox that is open for one address
// alone, and what answers there knows only what the widget draws and what its buttons do. The choices of the person,
// the keys and the names of sites stay behind the other address.

type widgetView struct {
	Look     string       `json:"look"` // off, wait, on, trouble
	Off      bool         `json:"off"`  // trouble may be both
	Text     string       `json:"text"` // the widget has the words, see Words.swift
	Until    int64        `json:"until,omitempty"`
	Pause    int          `json:"pause"` // the length that the button offers, in minutes
	Hub      string       `json:"hub"`
	City     string       `json:"city"`     // the one in use, or the chosen one; empty is "Auto"
	Protocol string       `json:"protocol"` // in use
	Chosen   string       `json:"chosen"`
	Cities   []widgetCity `json:"cities"`
	widgetStyle
}

// widgetStyle is "system" or what was chosen in the app.
type widgetStyle struct {
	Language string `json:"language"`
	Theme    string `json:"theme"`
}

type widgetCity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var widgetPath = "/var/run/vpnhub-widget.sock"

// OpenWidget lets the widget in. Everything else works without it.
func (v *VPN) OpenWidget() {
	listener, err := listen(widgetPath)
	if err != nil {
		log.Printf("no widget: %v", err)
		return
	}
	go func() { _ = serve(listener, v.handleWidget) }()
}

func (v *VPN) handleWidget(method string, args json.RawMessage) (any, error) {
	if method == "look" {
		return v.widget()
	}
	log.Printf("the widget: %q", method)
	switch method {
	case "on": // the widget may be a moment late, so it says what it wants and not "switch"
		if state, _ := v.now(); state == off {
			v.start()
		}
		return nil, nil
	case "off":
		v.stop()
		return nil, nil
	case "pause":
		return nil, v.pauseFor(v.offeredPause())
	case "city":
		var ask struct{ Hub, City string }
		if err := json.Unmarshal(args, &ask); err != nil {
			return nil, err
		}
		return nil, v.choose(ask.Hub, ask.City)
	}
	return nil, fmt.Errorf("not for the widget: %s", method)
}

// offered is what the person has set in the app, or 15 minutes.
func offered(st hub.State) int {
	if st.Pause > 0 && st.Pause <= int(longestPause/time.Minute) {
		return st.Pause
	}
	return 15
}

func (v *VPN) offeredPause() time.Duration {
	st, err := v.store.State()
	if err != nil {
		log.Printf("the usual pause: %v", err)
	}
	return time.Duration(offered(st)) * time.Minute
}

func (v *VPN) widget() (widgetView, error) {
	out := widgetView{Cities: []widgetCity{}}
	text, err := v.store.Read("state")
	if err != nil {
		return out, err
	}
	var st hub.State
	if text != "" {
		if err := json.Unmarshal([]byte(text), &st); err != nil {
			return out, err
		}
		_ = json.Unmarshal([]byte(text), &out.widgetStyle)
	}
	v.mu.Lock()
	state, why, used := v.state, v.err, v.hubID
	v.mu.Unlock()

	out.Pause = offered(st)
	active, _ := st.Place()
	out.Off, out.Hub, out.Chosen = state == off, active.ID, active.Server
	out.Cities, err = v.cities(st, active)
	if err != nil {
		return out, err
	}
	out.City = nameOf(out.Cities, active.Server)

	var now struct {
		Health, Beside string
		Listed         bool
		Picking        bool
		Chain          []string
	}
	if state == on {
		if err := json.Unmarshal([]byte(coreStatus()), &now); err != nil {
			return out, err
		}
	}
	works := now.Health == "ok"
	if len(now.Chain) > 0 && works {
		id, protocol, _ := strings.Cut(now.Chain[len(now.Chain)-1], "/")
		cities := out.Cities
		if used != active.ID { // it may still run the hub that was chosen before
			before, _ := st.Hub(used)
			if cities, err = v.cities(st, before); err != nil {
				return out, err
			}
		}
		if name := nameOf(cities, id); name != "" {
			out.City, out.Protocol = name, protocol
		}
	}

	// the same order as in SwitchView, lib/screens/home.dart
	say := func(look, text string) { out.Look, out.Text = look, text }
	p := v.pausedNow()
	switch {
	case state == off && v.closed.Load():
		say("trouble", "closed")
	case state == off && p != nil:
		out.Until = p.until()
		say("off", "paused")
	case active.ID == "":
		say("off", "no_hub")
	case state == off && why == "no_hub" && active.ID != core.Alone:
		say("off", "disconnected")
	case state == off && why != "" && why != "no_hub":
		say("off", why) // no_server, failed
	case state == off:
		say("off", "off")
	case state == on && why == "no_hub" && !(works && used != active.ID):
		say("trouble", "disconnected")
	case now.Beside == "names" || now.Beside == "theirs":
		say("trouble", "other_vpn")
	case now.Picking: // also while it works a little
		say("trouble", "picking")
	case works:
		say("on", "on")
	case state == on && why == "no_server":
		say("trouble", "no_internet")
	case now.Health == "down" && now.Beside == "both":
		say("trouble", "other_vpn")
	case now.Health == "down" && now.Listed:
		say("trouble", "listed")
	case now.Health == "down":
		say("trouble", "no_answer")
	default:
		say("wait", "connecting")
	}
	return out, nil
}

// cities are the ones that can be used now, and the chosen one also when it cannot.
func (v *VPN) cities(st hub.State, h hub.Hub) ([]widgetCity, error) {
	out := []widgetCity{}
	if h.ID == "" {
		return out, nil
	}
	last, err := v.store.Saved(h.ID)
	if err != nil {
		return out, err
	}
	var profile struct{ Servers []json.RawMessage }
	_ = json.Unmarshal(last.Profile, &profile) // there may be none yet
	for _, text := range profile.Servers {
		var s struct{ ID, Name, State string }
		// a newer hub may describe one in a way that this version does not know
		if json.Unmarshal(text, &s) == nil && (s.State == "ready" || s.ID == h.Server) {
			out = append(out, widgetCity{s.ID, s.Name})
		}
	}
	for _, own := range st.Own {
		if own.On && own.Whole() && h.ID != core.Alone { // there they are the servers
			out = append(out, widgetCity{own.ID, own.Name})
		}
	}
	return out, nil
}

func nameOf(cities []widgetCity, id string) string {
	for _, c := range cities {
		if c.ID == id {
			return c.Name
		}
	}
	return ""
}

// choose is a tap on a city, an empty one is "Auto". An open window sees the change like one of the terminal.
func (v *VPN) choose(hubID, city string) error {
	if err := v.saveCity(hubID, city); err != nil {
		return err
	}
	v.fitLock()
	v.restart()
	return nil
}

func (v *VPN) saveCity(hubID, city string) error {
	v.saving.Lock()
	defer v.saving.Unlock()
	st, err := v.store.State()
	if err != nil {
		return err
	}
	h, ok := st.Hub(hubID)
	if !ok {
		return errors.New("no such hub")
	}
	cities, err := v.cities(st, h)
	if err != nil {
		return err
	}
	if city != "" && !slices.ContainsFunc(cities, func(c widgetCity) bool { return c.ID == city }) {
		return errors.New("no such city")
	}
	text, err := v.store.Read("state")
	if err != nil {
		return err
	}
	next, err := client.Edit(text, func(state map[string]any) {
		client.Choose(state, hubID, city)
	})
	if err != nil {
		return err
	}
	return v.store.Write("state", next)
}
