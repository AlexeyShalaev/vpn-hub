// Package desktop is the part of the app that keeps the VPN on a computer. It runs as a system service, so
// the VPN works with the window closed and nobody needs the rights of an administrator after the setup.
package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/hub"
	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
)

const (
	off        = "off"
	connecting = "connecting"
	on         = "on"
)

const (
	refreshEvery = time.Hour
	retryEvery   = 5 * time.Minute  // while the hub has nothing to connect to
	lookEvery    = 30 * time.Second // whether the moment is quiet
	firstRetry   = 5 * time.Second  // after a reconnect failed, then longer and longer
	stuckAfter   = 90 * time.Second // switching takes a few seconds, on a slow computer up to twenty
)

// VPN is the switch, the same as HubVpnService on Android.
type VPN struct {
	Version string
	store   hub.Store
	home    string
	// everything that starts or stops the core runs in one goroutine, one after another
	jobs chan func()

	mu       sync.Mutex
	state    string
	err      string // why it is off or closed although nobody switched it off: no_hub, no_server, failed
	since    int64
	hubID    string
	wanted   bool   // what the person asked for last
	revision string // of the profile that the core runs
	broken   bool   // it was on and could not be connected again
	paused   *pause // see pause.go
	due      bool   // a pause has ended while there was no service
	later    bool   // a newer profile waits for a quiet moment, see core.CanWait

	pausing sync.Mutex // whoever changes the file of the pause

	locking sync.Mutex // see lock.go
	closed  atomic.Bool

	reachable atomic.Bool // the firewall lets the devices at home in

	updating     sync.Mutex   // see update.go
	ready        string       // the checked installer
	readyVersion string       // and what it brings
	loaded       atomic.Int64 // percent, -1 when nothing is loading
	suits        atomic.Bool  // the moment is good to install it, see auto.go
	asked        atomic.Int64 // when a window asked for the status, in milliseconds

	saving sync.Mutex
	signIn signIn
}

// Open prepares the service to keep its files in dir.
func Open(dir, version string) (*VPN, error) {
	v := &VPN{
		Version: version, store: storeIn(dir), home: filepath.Join(dir, "core"),
		jobs: make(chan func(), 64), state: off,
	}
	if err := os.MkdirAll(v.store.Dir, 0o700); err != nil {
		return nil, err
	}
	v.loaded.Store(-1)
	v.due = v.pauseAtStart()
	v.lockAtStart()
	time.AfterFunc(10*time.Minute, v.forgetInstaller)
	go func() {
		for job := range v.jobs {
			late := time.AfterFunc(stuckAfter, startAgain)
			job()
			late.Stop()
		}
	}()
	go v.keepFresh()
	go v.keepNew()
	return v, nil
}

// startAgain ends a service that hangs: the computer would have no internet until a restart. The system starts
// the service again, and the VPN with it.
func startAgain() {
	text := make([]byte, 1<<20)
	log.Print("the service hangs, it starts again")
	for line := range strings.Lines(string(text[:runtime.Stack(text, true)])) { // the log cuts long entries
		log.Print(line)
	}
	os.Exit(3)
}

// Resume switches the VPN on again after a restart of the computer or of the service.
func (v *VPN) Resume() {
	st, err := v.store.State()
	if err != nil || v.pausedNow() != nil {
		return
	}
	if !v.closed.Load() && !v.due { // closed without the VPN would be no internet at all
		if st.AutoStart != nil && !*st.AutoStart {
			return
		}
		if text, err := v.store.Read("on"); err != nil || text == "" {
			return
		}
	}
	v.setWanted(true)
	if extra := v.crashes() - 3; extra > 0 {
		rest := min(crashRest<<min(extra-1, 10), longestRest)
		log.Printf("the VPN stops the service again and again, it stays off for %v", rest)
		v.shutDown("failed")
		if !v.restsOff(rest) {
			return
		}
	}
	if v.due {
		v.mu.Lock()
		v.broken = true // nobody looks at the window: it tries again and again, see keepFresh
		v.mu.Unlock()
	}
	// right after the start of the computer there may be no network yet
	for range 60 {
		if !v.isWanted() {
			return
		}
		v.wait(v.connect)
		if state, why := v.now(); state == on || why == "no_hub" {
			return
		}
		time.Sleep(5 * time.Second)
	}
	v.mu.Lock()
	v.broken = v.broken || v.state == off && v.err == "failed" // from here on keepFresh goes on trying
	v.mu.Unlock()
}

// After a few crashes in a row the computer gets a rest, longer and longer: a person who does not look at the window
// must not stay without the VPN for good, and the one whose Windows falls with it needs the time to turn it off.
var crashRest, longestRest = 5 * time.Minute, 6 * time.Hour

// restsOff waits while the VPN is off and still wanted. It gives false when the person has decided something meanwhile.
func (v *VPN) restsOff(rest time.Duration) bool {
	for started := time.Now(); time.Since(started) < rest; time.Sleep(min(time.Second, rest)) {
		if state, _ := v.now(); state != off || !v.isWanted() {
			return false
		}
	}
	state, _ := v.now()
	return state == off && v.isWanted()
}

// crashes counts the starts of the service with the VPN on, since it last worked for a minute.
func (v *VPN) crashes() int {
	text, _ := v.store.Read(startsFile)
	count, _ := strconv.Atoi(text)
	count++
	if err := v.store.Write(startsFile, strconv.Itoa(count)); err != nil {
		log.Printf("cannot count the starts: %v", err)
	}
	return count
}

const startsFile = "starts"

// Close stops the VPN because the service ends. The next start switches it on again. What is closed stays closed.
func (v *VPN) Close() {
	v.closeForEnd()
	v.wait(core.Stop)
	_ = v.store.Delete(startsFile)
}

func (v *VPN) start() {
	v.mu.Lock()
	v.wanted, v.paused = true, nil
	if v.state == off {
		v.state, v.err = connecting, ""
	}
	v.mu.Unlock()
	v.fitLock()
	v.forgetPause()
	v.jobs <- v.connect
}

func (v *VPN) stop() {
	v.mu.Lock()
	v.wanted, v.paused = false, nil
	v.mu.Unlock()
	v.forgetPause()
	v.jobs <- v.goOff
}

func (v *VPN) goOff() {
	if !v.isWanted() { // first of all, or the window would see the internet closed for a moment
		v.openNet()
	}
	v.shutDown("")
}

// restart applies new choices, but never turns on what the person has just turned off.
func (v *VPN) restart() {
	v.jobs <- func() {
		if state, _ := v.now(); state != off {
			v.connect()
		}
	}
}

func (v *VPN) wait(job func()) {
	done := make(chan struct{})
	v.jobs <- func() { defer close(done); job() }
	<-done
}

func (v *VPN) connect() {
	if !v.isWanted() {
		return
	}
	defer func() {
		if e := recover(); e != nil {
			log.Printf("unexpected: %v", e)
			v.shutDown("failed")
		}
	}()
	p, err := v.store.Plan()
	if state, _ := v.now(); state == on && errors.Is(err, hub.ErrNothing) { // or it would go on with a key that is gone
		v.mu.Lock()
		v.wanted = false
		v.mu.Unlock()
		v.goOff()
		return
	}
	if errors.Is(err, hub.ErrNoHub) {
		v.unusable("no_hub")
		return
	}
	if err != nil { // the storage failed for a moment, a working connection is worth more
		log.Printf("cannot read the choices: %v", err)
		if state, _ := v.now(); state != on {
			v.shutDown("failed")
		}
		return
	}
	if err := core.Check(v.home, p.Profile, p.Settings); err != nil { // before the working connection is replaced
		log.Printf("the profile cannot be used: %v", err)
		if coreGone(p.Settings) {
			v.shutDown("no_server")
			return
		}
		v.unusable("no_server")
		return
	}
	v.openFor(p)
	if err := v.startCore(p); err != nil {
		v.shutDown("failed")
		return
	}
	v.mu.Lock()
	if v.state != on {
		v.since = time.Now().UnixMilli()
	}
	v.state, v.err, v.hubID, v.revision, v.broken = on, "", p.HubID, p.Revision, false
	v.later = false
	v.mu.Unlock()
	v.remember(true)
	v.forgetPause()
	v.client().RefreshLists(v.home) // of another hub
}

// Tests have no VPN and replace these.
var (
	coreStatus, coreConnections, coreProbe, coreOpens = core.Status, core.Connections, core.Probe, core.OpensThrough
	corePast, coreCanWait, coreGone                   = core.OpensPast, core.CanWait, core.Gone

	startDesktop = core.StartDesktop
	awaitOldCard = core.AwaitOldCard
	startPauses  = []time.Duration{time.Second, 3 * time.Second}
)

// startCore tries more than once: Windows sometimes refuses to make the network interface, right after an
// installation or when the one before is still on its way out, and does it a moment later.
func (v *VPN) startCore(p hub.Plan) error {
	err := startDesktop(v.home, p.Profile, p.Settings)
	for _, pause := range startPauses {
		if err == nil || !v.isWanted() {
			break
		}
		log.Printf("cannot start, one more try: %v", err)
		time.Sleep(pause)
		awaitOldCard()
		err = startDesktop(v.home, p.Profile, p.Settings)
	}
	if err != nil {
		log.Printf("cannot start: %v", err)
	}
	return err
}

// unusable means that the hub has nothing to connect to. A running VPN stays closed and waits, so that
// nothing goes past it until the person decides.
func (v *VPN) unusable(why string) {
	if state, _ := v.now(); state != on {
		v.shutDown(why)
		return
	}
	v.mu.Lock()
	v.err = why
	v.mu.Unlock()
}

func (v *VPN) shutDown(why string) {
	core.Stop()
	forgetNames()
	v.mu.Lock()
	v.broken = why == "failed" && (v.broken || v.state == on)
	v.state, v.err = off, why
	v.mu.Unlock()
	if why == "" && v.pausedNow() == nil {
		v.remember(false)
	}
}

func (v *VPN) remember(isOn bool) {
	var err error
	if isOn {
		err = v.store.Write("on", "1")
	} else {
		err = v.store.Delete("on")
	}
	if err != nil {
		log.Printf("cannot remember the switch: %v", err)
	}
}

func (v *VPN) keepFresh() {
	var last, lastTry, lastLook time.Time
	pause, counted, soon := firstRetry, true, hub.SoonAfter // soon: until the next question while no server answers
	for range time.Tick(5 * time.Second) {
		if !v.isWanted() {
			v.openNet() // when it did not work at once
		}
		state, why := v.now()
		if state == on {
			pause = firstRetry
			if counted && v.worksFor(time.Minute) {
				counted = v.store.Delete(startsFile) != nil
			}
		} else if v.isBroken() && time.Since(lastTry) >= pause {
			v.wait(func() {
				if v.isBroken() {
					v.connect()
				}
			})
			lastTry, pause = time.Now(), min(2*pause, retryEvery)
			continue
		}
		if state == on && core.DNSMoved() {
			log.Print("another network with other DNS servers, the VPN starts again")
			v.restart()
		}
		if v.isLater() && (time.Since(lastLook) >= lookEvery || hub.Lost()) {
			lastLook = time.Now()
			v.apply(v.chosen(), hub.Same)
		}
		if state != on && !(v.closed.Load() && why == "no_server") {
			continue
		}
		wait, silent := refreshEvery, hub.Lost()
		if why != "" {
			wait = retryEvery
		}
		if silent {
			wait = soon
		} else {
			soon = hub.SoonAfter
		}
		if time.Since(last) < wait && !v.client().News() {
			continue
		}
		if last = time.Now(); silent {
			soon = min(2*soon, retryEvery)
		}
		hubID := v.chosen()
		if result := v.refresh(hubID); result != hub.Offline {
			v.apply(hubID, result)
		}
	}
}

func (v *VPN) refresh(hubID string) string {
	result := v.client().Refresh(hubID)
	if result != hub.Offline {
		v.client().RefreshLists(v.home)
	}
	return result
}

func (v *VPN) client() hub.Client {
	return hub.Client{Store: &v.store, Version: v.Version, OS: osVersion()}
}

// openFor lets the devices at home reach the proxy for them, see core/guests.go.
func (v *VPN) openFor(p hub.Plan) {
	if !core.WantsGuests(p.Settings) || !v.reachable.CompareAndSwap(false, true) {
		return
	}
	if err := letIn(); err != nil {
		log.Printf("devices at home may not reach this computer: %v", err)
		v.reachable.Store(false)
	}
}

// guard applies the choices about ads, fraud, allowed names, counting, whole services and guests without a new start of the
// VPN.
func (v *VPN) guard() error {
	p, err := v.store.Plan()
	if err == nil {
		core.CountUsage(v.home, p.Settings) // also while the VPN is off: without the permission the file goes away
		v.openFor(p)
		core.LetGuests(v.home, p.Settings) // and this remembers the network where the person has asked for it
	}
	if state, _ := v.now(); state != off {
		if err != nil {
			return err
		}
		core.Guard(v.home, p.Settings)
	}
	v.client().RefreshLists(v.home)
	return nil
}

// apply reconnects a running VPN when the profile it runs is not the saved one any more. A change that touches nothing
// in use waits for a quiet moment.
func (v *VPN) apply(hubID, result string) {
	v.jobs <- func() {
		state, why := v.now()
		if state != on && !v.closed.Load() || v.chosen() != hubID {
			return
		}
		p, err := v.store.Plan()
		switch {
		case result == hub.Revoked || why != "":
			log.Print("the hub has news about the keys, the VPN starts again")
		case err != nil || p.Revision == v.runs():
			v.setLater(false)
			return
		case coreCanWait(p.Profile, p.Settings):
			if v.setLater(true) {
				log.Print("the servers have changed, but nothing that is in use: this waits for a quiet moment")
			}
			return
		default:
			log.Print("the servers have changed, the VPN starts again")
		}
		v.connect()
	}
}

func (v *VPN) isLater() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.later && v.state == on
}

func (v *VPN) setLater(later bool) (changed bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	changed, v.later = v.later != later, later
	return changed
}

func (v *VPN) now() (state, why string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.state, v.err
}

// isBroken tells that the person still waits for the VPN, which was on before a reconnect failed.
func (v *VPN) isBroken() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.broken && v.wanted && v.state == off
}

func (v *VPN) worksFor(enough time.Duration) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.state == on && time.Now().UnixMilli()-v.since > enough.Milliseconds()
}

// chosen is the hub that the VPN should use. It still runs the one before when this one has nothing ready.
func (v *VPN) chosen() string {
	if st, err := v.store.State(); err == nil {
		if place, ok := st.Place(); ok {
			return place.ID
		}
		if st.Active != "" {
			return st.Active
		}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.hubID
}

func (v *VPN) runs() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.revision
}

func (v *VPN) isWanted() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.wanted
}

func (v *VPN) setWanted(wanted bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.wanted = wanted
}

func (v *VPN) status() string {
	v.mu.Lock()
	out := map[string]any{"state": v.state, "error": v.err, "since": v.since, "hub": v.hubID, "core": map[string]any{}}
	v.mu.Unlock()
	if percent := v.loaded.Load(); percent >= 0 {
		out["update"] = percent
	}
	if p := v.pausedNow(); p != nil {
		out["pause"] = p.until()
	}
	if v.suits.Load() {
		out["install"] = true
	}
	if v.closed.Load() {
		out["lock"] = "closed"
		if lockError() != nil {
			out["lock"] = "failed"
		}
	}
	if text, err := v.store.Read("state"); err == nil {
		out["saved"] = client.Revision(text)
	}
	if out["state"] == on {
		out["core"] = json.RawMessage(coreStatus())
	}
	text, _ := json.Marshal(out)
	return string(text)
}

// save keeps the choices of the person. The window and the command line may change them at the same time. The one
// that has not seen the last change gets false: it reads the choices and makes its own change again.
func (v *VPN) save(args json.RawMessage) (bool, error) {
	v.saving.Lock()
	defer v.saving.Unlock()
	text := ""
	if json.Unmarshal(args, &text) == nil { // the window of a version before 0.11
		return true, v.store.Write("state", text)
	}
	var ask struct{ State, After string }
	if err := json.Unmarshal(args, &ask); err != nil || ask.State == "" {
		return false, errors.Join(errors.New("nothing to save"), err)
	}
	now, err := v.store.Read("state")
	if err != nil || client.Revision(now) != ask.After {
		return false, err
	}
	return true, v.store.Write("state", ask.State)
}

// The command line says this with "start", "restart" and "stop": it goes on when that is done.
const untilDone = "wait"

// Without the window and the service "vpnhub-service open" says this with "stop".
const openAnyway = "open"

// whoSays is for the log: a VPN that goes off must not be a riddle.
func whoSays(text string) string {
	switch text {
	case untilDone:
		return "the command line"
	case openAnyway:
		return "vpnhub-service open"
	}
	return "the window"
}

func (v *VPN) until(what string) {
	if what == untilDone {
		v.wait(func() {})
	}
}

// Handle answers a request of the window or of the command line. The methods are the ones of lib/native.dart.
func (v *VPN) Handle(method string, args json.RawMessage) (any, error) {
	text := ""
	_ = json.Unmarshal(args, &text) // most methods take one text, "probe" takes an object
	switch method {
	case "device":
		name, _ := os.Hostname()
		return map[string]string{"name": name, "os": osVersion(), "version": v.Version}, nil
	case "read":
		if text != "state" && len(text) < 8 {
			return nil, errors.New("no such file")
		}
		value, err := v.store.Read(text)
		if value == "" {
			return nil, err
		}
		return value, err
	case "save":
		done, err := v.save(args)
		v.fitLock()
		return done, err
	case "forget":
		core.ForgetLists(v.home, text)
		return nil, v.store.Delete("profile-" + text)
	case "refresh":
		result := v.refresh(text)
		if result != hub.Offline {
			v.apply(text, result)
		}
		return result, nil
	case "start":
		log.Printf("on, says %s", whoSays(text))
		v.start()
		v.until(text)
		return true, nil
	case "restart":
		log.Printf("new choices, says %s", whoSays(text))
		v.restart()
		v.until(text)
		return nil, nil
	case "guard":
		return nil, v.guard()
	case "guestsHere": // also in this network
		core.GuestsHere()
		return nil, nil
	case "closed":
		return core.Closed(), nil
	case "pause":
		var seconds int64
		if err := json.Unmarshal(args, &seconds); err != nil {
			return nil, err
		}
		return nil, v.pauseFor(time.Duration(seconds) * time.Second)
	case "stop":
		log.Printf("off, says %s", whoSays(text))
		v.stop()
		v.until(text)
		return nil, nil
	case "offer":
		build, _, err := v.offer()
		if errors.Is(err, release.ErrOld) {
			return "", nil
		}
		return build.Version, err
	case "update":
		return nil, v.update()
	case "install":
		if text == withoutWindow {
			return nil, v.installFor()
		}
		return nil, v.install()
	case "status":
		if text != withoutWindow {
			v.asked.Store(time.Now().UnixMilli())
		}
		return v.status(), nil
	case "awaitSignIn":
		return v.signIn.await(), nil
	case "signIn":
		return v.signIn.pass(text), nil
	case "journal":
		text := lastLines(filepath.Join(filepath.Dir(v.home), logName))
		return core.Hide(strings.ToValidUTF8(text, "")) + "\n" + core.Journal(), nil
	case "connections":
		if state, _ := v.now(); state != on {
			return "[]", nil
		}
		return coreConnections(), nil
	case "used":
		var days int
		if err := json.Unmarshal(args, &days); err != nil {
			return nil, err
		}
		return core.Usage(v.home, days), nil
	case "forgetUsed":
		core.ForgetUsage(v.home)
		return nil, nil
	case "opensPast": // a service or a site, see core/past.go
		return corePast(v.home, text), nil
	case "service":
		return core.AboutService(text), nil
	case "services":
		return core.FindServices(text), nil
	case "openedPast":
		return core.OpenedPast(v.home), nil
	case "probe", "opensThrough": // the second one opens a site or a service through this connection
		var ask struct{ Hub, Name, What string }
		if err := json.Unmarshal(args, &ask); err != nil {
			return nil, err
		}
		last, err := v.store.Saved(ask.Hub)
		if err != nil {
			return nil, err
		}
		chosen, err := v.store.State()
		if err != nil {
			return nil, err
		}
		tuning, _ := json.Marshal(chosen.Tuning)
		home := filepath.Join(filepath.Dir(v.home), "probe")
		if method == "opensThrough" {
			return coreOpens(home, string(last.Profile), string(tuning), ask.Name, ask.What), nil
		}
		return coreProbe(home, string(last.Profile), string(tuning), ask.Name), nil
	case "site":
		if clean, err := core.NormalizeSite(text); err == nil {
			return clean, nil
		}
		return nil, nil
	case "own", "ownName", "ownLook", "ownProbe", "ownLoad", "ownMerge":
		return own(method, text, args), nil
	case "letIn": // another device at home comes with connections and settings, see core/move
		return nil, letIn()
	case "otherOff": // the card of another VPN, see core/beside_name.go
		return nil, core.TurnOffOther(text)
	case "led":
		return core.LedSites(text), nil
	case "list": // the ready-made list that leads a site past the VPN
		var ask struct {
			Site  string
			Lists []string
		}
		if err := json.Unmarshal(args, &ask); err != nil {
			return nil, err
		}
		return core.ReadyList(ask.Site, ask.Lists), nil
	case "why": // what the saved choices do, or others that nobody has saved yet
		var ask struct {
			State string
			What  []string
		}
		if err := json.Unmarshal(args, &ask); err != nil {
			return nil, err
		}
		return v.store.Why(v.home, ask.State, ask.What)
	case "keepPlan": // the last change of an assistant, so that it can be taken back; "read" gives it
		if text == "" {
			return nil, v.store.Delete(client.LastPlan)
		}
		return nil, v.store.Write(client.LastPlan, text)
	case "dns":
		if clean, err := core.NormalizeDNS(text); err == nil {
			return clean, nil
		}
		return nil, nil
	}
	return nil, fmt.Errorf("no such method: %s", method)
}
