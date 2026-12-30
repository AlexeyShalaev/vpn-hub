//go:build darwin

// Package iphone is the part of the app below the interface on an iPhone. It is bound to Swift with gomobile.
//
// Two programs use it, and they share one folder: the app, and the extension that holds the VPN and works without the
// app. Whatever the interface asks goes to the extension while the VPN is on, see Runner/Vpn.swift.
package iphone

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/hub"
)

// For the settings of the VPN interface.
const (
	Shift6 = core.TunnelAddress6Shift
	MTU    = core.TunnelMTU
)

// Address, DNS and Address6 are chosen in Prepare.
func Address() string { return core.TunAddress() }

func DNS() string { return core.TunDNS() }

func Address6() string { return core.TunAddress6() }

const (
	tick         = 5 * time.Second
	refreshEvery = time.Hour
	retryEvery   = 5 * time.Minute  // while the hub has nothing to connect to
	lookEvery    = 30 * time.Second // whether the moment is quiet
	nextSetAfter = 15 * time.Second // without an answer from any connection of the current set
	allSetsAgain = 2 * time.Minute  // the same when every set has been tried: most likely the network has no internet
)

// Files of the store besides the ones of the hub package.
const (
	whyFile     = "why"     // the VPN went off by itself because of this, for the interface
	journalFile = "journal" // of the last run
	memoryFile  = "memory"  // the least that was left, it outlives an extension that the system has ended
)

// Phone is the app or its extension.
type Phone struct {
	store *hub.Store
	hubs  hub.Client
	dir   string

	work sync.Mutex // held while the core starts or stops

	mu       sync.Mutex
	on       bool
	why      string // see Vpn.error in HubVpnService.kt
	since    int64
	hubID    string
	revision string // of the profile that the core runs
	card     string // the network card under the VPN, empty without a network
	servers  []string
	round    int
	sets     int
	leave    chan struct{}
	later    bool // a newer profile waits for a quiet moment, see core.CanWait
}

// Open is the first call. The folder belongs to both programs, system is the name and version of iOS.
func Open(dir, version, system string) (*Phone, error) {
	store := &hub.Store{Dir: filepath.Join(dir, "store")}
	if err := os.MkdirAll(store.Dir, 0o700); err != nil {
		return nil, err
	}
	return &Phone{store: store, hubs: hub.Client{Store: store, Version: version, OS: system}, dir: dir}, nil
}

func (p *Phone) home() string { return filepath.Join(p.dir, "core") }

// Prepare is called by the extension before the system makes the interface: a profile that cannot be used is no reason
// to cut the internet off.
func (p *Phone) Prepare(card string) error {
	core.SaveMemory()
	core.ChooseTunnelAddress()
	p.mu.Lock()
	p.card, p.servers, p.round = card, networkDNS(card), 0
	p.mu.Unlock()
	core.OnMobile(isMobile(card))
	p.tellPlace()
	plan, err := p.plan()
	if err == nil {
		err = core.Check(p.home(), plan.Profile, plan.Settings)
	}
	if err != nil {
		p.off(reason(err))
	}
	return err
}

func reason(err error) string {
	if errors.Is(err, hub.ErrNoHub) {
		return "no_hub"
	}
	return "no_server"
}

// plan gives what to run now, with as many connections as fit into the memory.
func (p *Phone) plan() (hub.Plan, error) {
	plan, err := p.store.Plan()
	if err != nil {
		return plan, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if plan.Settings, err = ownSettings(plan.Settings); err != nil {
		return plan, err
	}
	plan.Profile, p.sets, err = fit(plan.Profile, plan.Settings, p.round)
	return plan, err
}

// Start is called by the extension when the interface is there.
func (p *Phone) Start() error {
	if err := p.connect(false); err != nil {
		p.off("failed")
		return err
	}
	leave := make(chan struct{})
	p.mu.Lock()
	p.leave = leave
	p.mu.Unlock()
	go p.keep(leave)
	return nil
}

// connect starts the core, or replaces what it runs when again is true.
func (p *Phone) connect(again bool) error {
	p.work.Lock()
	defer p.work.Unlock()
	if again && !p.isOn() { // switched off in the meantime
		return nil
	}
	plan, err := p.plan()
	if err != nil {
		return err
	}
	fd, err := tunnel()
	if err != nil {
		return err
	}
	p.mu.Lock()
	servers := p.servers
	p.mu.Unlock()
	if err := core.StartTunnel(p.home(), plan.Profile, plan.Settings, fd, servers); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.on {
		p.since = time.Now().UnixMilli()
	}
	p.on, p.why, p.hubID, p.revision, p.later = true, "", plan.HubID, plan.Revision, false
	_ = p.store.Delete(whyFile)
	return nil
}

// again applies new choices or a new profile. When they cannot be used, the interface stays, so that nothing goes past
// the VPN until the person decides.
func (p *Phone) again() {
	if err := p.connect(true); err != nil {
		core.Note("cannot connect again: " + err.Error())
		p.mu.Lock()
		p.why = reason(err)
		p.mu.Unlock()
	}
}

// Stop is called by the extension when the VPN goes off.
func (p *Phone) Stop() {
	p.mu.Lock()
	if p.leave != nil {
		close(p.leave)
		p.leave = nil
	}
	p.mu.Unlock()
	p.work.Lock()
	defer p.work.Unlock()
	core.Stop()
	p.off("")
}

func (p *Phone) off(why string) {
	p.mu.Lock()
	p.on, p.why = false, why
	p.mu.Unlock()
	_ = p.store.Write(whyFile, why)
	_ = p.store.Write(journalFile, core.Journal())
}

func (p *Phone) isOn() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.on
}

// NetworkChanged tells that the phone uses another network card now, or none.
func (p *Phone) NetworkChanged(card string) {
	p.mu.Lock()
	servers := p.servers
	if card != "" {
		servers = networkDNS(card)
	}
	moved := !slices.Equal(servers, p.servers)
	p.card, p.servers = card, servers
	p.mu.Unlock()
	if card == "" || !p.isOn() {
		return
	}
	core.OnMobile(isMobile(card))
	p.tellPlace()
	if moved {
		p.again() // the DNS servers are a part of the config
	}
	core.NetworkChanged("")
}

// tellPlace lets the core tell this network from others: iOS gives the name of a Wi-Fi network only to an app that knows
// where the phone is, and the operator to nobody.
func (p *Phone) tellPlace() {
	p.mu.Lock()
	defer p.mu.Unlock()
	core.NetworkIs(strings.Join(p.servers, " "))
}

// isMobile knows the cards of mobile internet on an iPhone: pdp_ip0 and so on.
func isMobile(card string) bool { return strings.HasPrefix(card, "pdp_ip") }

// keep does what has to happen without the app.
func (p *Phone) keep(leave chan struct{}) {
	asked, works := time.Now().Round(0).Add(tick-refreshEvery), time.Now().Round(0) // clocks that go on while the phone sleeps
	least, tried, network := uint64(1<<62), 0, ""
	soon := hub.SoonAfter // until the next question while no server answers
	var looked time.Time  // at a newer profile that waits
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-leave:
			return
		case <-ticker.C:
		}
		now := time.Now().Round(0)
		if left := memoryLeft(); left > 0 && left+1<<20 < least {
			least = left
			_ = p.store.Write(memoryFile, fmt.Sprintf("%s: %.1f MB of memory were left", now.Format("02.01 15:04:05"), float64(left)/(1<<20)))
		}
		p.mu.Lock()
		why, sets, card, later := p.why, p.sets, p.card, p.later
		p.mu.Unlock()
		health, patience := core.Health(), nextSetAfter
		if health == "ok" || card != network {
			tried, network = 0, card
		}
		if tried >= sets {
			patience = allSetsAgain
		}
		core.PickLater(sets > 1 && tried < sets)                               // the usual settings of every set come first
		if health != "down" || card == "" || core.Listed() || core.Picking() { // other connections would not help
			works = now
		} else if sets > 1 && now.Sub(works) > patience {
			works = now
			tried++
			p.mu.Lock()
			p.round++
			p.mu.Unlock()
			core.Note("no answer, the next connections")
			p.again()
		}
		wait, silent := refreshEvery, card != "" && hub.Lost()
		if why != "" {
			wait = retryEvery
		}
		if silent {
			wait = soon
		} else {
			soon = hub.SoonAfter
		}
		if later && (silent || now.Sub(looked) >= lookEvery) {
			looked = now
			p.apply(hub.Same)
		}
		if now.Sub(asked) >= wait || p.hubs.News() {
			if asked = now; silent {
				soon = min(2*soon, retryEvery)
			}
			if st, err := p.store.State(); err == nil {
				p.refresh(st.Active)
			}
		}
	}
}

func (p *Phone) refresh(hubID string) string {
	result := p.hubs.Refresh(hubID)
	if result == hub.Offline || !p.isOn() {
		return result
	}
	st, err := p.store.State()
	if err != nil || st.Active != hubID {
		return result
	}
	p.apply(result)
	return result
}

// apply connects again when the profile that the core runs is not the saved one any more. A change that touches nothing in
// use waits for a quiet moment.
func (p *Phone) apply(result string) {
	plan, err := p.plan()
	p.mu.Lock()
	must := result == hub.Revoked || p.why != ""
	fresh := err == nil && plan.Revision != p.revision
	p.mu.Unlock()
	later := !must && fresh && core.CanWait(plan.Profile, plan.Settings)
	p.mu.Lock()
	p.later = later
	p.mu.Unlock()
	if must || fresh && !later {
		p.again()
	}
}

// Call answers a request of the interface with JSON. The methods are the ones of lib/native.dart.
func (p *Phone) Call(method, args string) (string, error) {
	result, err := p.call(method, args)
	if err != nil {
		return "", err
	}
	text, err := json.Marshal(result)
	return string(text), err
}

func (p *Phone) call(method, args string) (any, error) {
	text := ""
	_ = json.Unmarshal([]byte(args), &text) // most methods take one text, "probe" takes an object
	switch method {
	case "read":
		value, err := p.store.Read(text)
		if value == "" {
			return nil, err
		}
		return value, err
	case "save":
		return nil, p.store.Write("state", text)
	case "forget":
		return nil, p.store.Delete("profile-" + text)
	case "refresh":
		return p.refresh(text), nil
	case "restart":
		p.again()
		return nil, nil
	case "guard":
		if p.isOn() {
			plan, err := p.plan()
			if err != nil {
				return nil, err
			}
			core.CountUsage(p.home(), plan.Settings)
			core.Guard(p.home(), plan.Settings)
		} else if st, err := p.store.State(); err == nil && !st.Usage {
			core.CountUsage(p.home(), "{}") // it deletes the file; only the extension counts
		}
		return nil, nil
	case "used":
		var days int
		if err := json.Unmarshal([]byte(args), &days); err != nil {
			return nil, err
		}
		return core.Usage(p.home(), days), nil
	case "forgetUsed":
		core.ForgetUsage(p.home())
		return nil, nil
	case "opensPast": // a service or a site, see core/past.go
		return core.OpensPast(p.home(), text), nil
	case "service":
		return core.AboutService(text), nil
	case "services":
		return core.FindServices(text), nil
	case "openedPast":
		return core.OpenedPast(p.home()), nil
	case "closed":
		return core.Closed(), nil
	case "starting": // the app forgets why the VPN was off
		return nil, p.store.Delete(whyFile)
	case "status":
		return p.status(), nil
	case "journal":
		last, _ := p.store.Read(journalFile)
		if p.isOn() {
			last = ""
		}
		memory, _ := p.store.Read(memoryFile)
		return last + "\n" + core.Journal() + "\n" + memory, nil
	case "connections":
		if !p.isOn() {
			return "[]", nil
		}
		return core.Connections(), nil
	case "probe":
		var ask struct{ Hub, Name string }
		if err := json.Unmarshal([]byte(args), &ask); err != nil {
			return nil, err
		}
		last, err := p.store.Saved(ask.Hub)
		if err != nil {
			return nil, err
		}
		chosen, err := p.store.State()
		if err != nil {
			return nil, err
		}
		tuning, _ := json.Marshal(chosen.Tuning)
		return core.Probe(filepath.Join(p.dir, "probe"), string(last.Profile), string(tuning), ask.Name), nil
	case "site":
		if clean, err := core.NormalizeSite(text); err == nil {
			return clean, nil
		}
		return nil, nil
	case "dns":
		if clean, err := core.NormalizeDNS(text); err == nil {
			return clean, nil
		}
		return nil, nil
	}
	return nil, fmt.Errorf("no such method: %s", method)
}

// status is off in the app. It asks the extension while the VPN is on, see Vpn.swift.
func (p *Phone) status() string {
	p.mu.Lock()
	out := map[string]any{"state": "off", "error": p.why, "since": p.since, "hub": p.hubID, "core": map[string]any{}}
	on := p.on
	p.mu.Unlock()
	if on {
		out["state"], out["core"] = "on", json.RawMessage(core.Status())
	} else {
		out["error"], _ = p.store.Read(whyFile)
	}
	text, _ := json.Marshal(out)
	return string(text)
}
