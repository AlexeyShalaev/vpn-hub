package desktop

import (
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
)

// New versions are also installed without a click. An installation stops the VPN for some seconds, so it waits
// for a moment when nothing goes through it: a call or a film must not break off.
var (
	// A test build does not wait so long, see trial/itself_test.go.
	autoFirst = "20m" // after the start
	autoQuiet = "3m"  // nothing goes through the VPN for so long
)

const (
	quietBytes = 1 << 20 // a voice call takes twice as much in three minutes
	askEvery   = 12 * time.Hour
	askAgain   = time.Hour // nobody has answered
	tryAgain   = 24 * time.Hour
	windowGone = time.Minute // a window asks for the status every second
)

const triedFile = "tried"

func (v *VPN) keepNew() {
	first, err := time.ParseDuration(autoFirst)
	tick, e := time.ParseDuration(autoQuiet)
	if err != nil || e != nil {
		return
	}
	v.forgetTry()
	time.Sleep(first)
	var next time.Time
	before := traffic(v.status())
	for {
		started := time.Now().Round(0) // by the clock: the computer may have slept meanwhile
		time.Sleep(tick)
		now := traffic(v.status())
		quiet := now >= before && now-before < quietBytes && time.Now().Round(0).Sub(started) < 2*tick
		before = now
		if !v.updatesItself() {
			v.suits.Store(false)
			continue
		}
		if v.installs(quiet) || time.Now().Before(next) {
			continue
		}
		next = time.Now().Round(0).Add(v.loadNew())
		before = traffic(v.status())
	}
}

func (v *VPN) updatesItself() bool {
	st, err := v.store.State()
	return err == nil && (st.AutoUpdate == nil || *st.AutoUpdate)
}

// loadNew loads a newer version when there is one, and tells when to look again.
func (v *VPN) loadNew() time.Duration {
	build, _, err := v.offer()
	if err != nil && !errors.Is(err, release.ErrOld) {
		return askAgain
	}
	if err == nil && !v.triedLately(build.Version) {
		_ = v.update() // it has written to the log what is wrong
	}
	return askEvery
}

// installs is false when nothing is loaded. In a quiet moment the window installs, because only it can open itself
// again, see AppModel.installQuietly. Without a window the service does it.
func (v *VPN) installs(quiet bool) bool {
	version := v.loadedVersion()
	// nothing goes through a paused VPN, but the person needs the internet
	suits := version != "" && quiet && v.pausedNow() == nil && !v.triedLately(version)
	v.suits.Store(suits)
	if suits && time.Since(time.UnixMilli(v.asked.Load())) > windowGone {
		if err := v.install(); err != nil {
			log.Printf("version %s is not installed: %v", version, err)
		}
	}
	return version != ""
}

func (v *VPN) loadedVersion() string {
	v.updating.Lock()
	defer v.updating.Unlock()
	if v.ready == "" {
		return ""
	}
	return v.readyVersion
}

// triedLately keeps an installer that does not work from stopping the VPN again and again.
func (v *VPN) triedLately(version string) bool {
	text, _ := v.store.Read(triedFile)
	tried, at, _ := strings.Cut(text, " ")
	seconds, _ := strconv.ParseInt(at, 10, 64)
	return tried == version && time.Since(time.Unix(seconds, 0)) < tryAgain
}

func (v *VPN) rememberTry(version string) {
	if err := v.store.Write(triedFile, version+" "+strconv.FormatInt(time.Now().Unix(), 10)); err != nil {
		log.Printf("cannot remember the installation: %v", err)
	}
}

// forgetTry is for the start: when this is the version that was tried, its installer works.
func (v *VPN) forgetTry() {
	if text, _ := v.store.Read(triedFile); strings.HasPrefix(text, v.Version+" ") {
		_ = v.store.Delete(triedFile)
	}
}

// traffic is how much has gone through the VPN since it is on, in bytes.
func traffic(status string) int64 {
	var now struct {
		Core struct{ UpTotal, DownTotal int64 }
	}
	_ = json.Unmarshal([]byte(status), &now)
	return now.Core.UpTotal + now.Core.DownTotal
}
