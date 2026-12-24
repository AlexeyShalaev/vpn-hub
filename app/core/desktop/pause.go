package desktop

import (
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/hub"
)

// A pause: the VPN is off for some time and comes back by itself. The service waits for the end, because it lives
// without the window. The end is kept in a file, so a service that starts anew goes on waiting or, when the time is
// over, turns the VPN on and closes the internet if the person wants it closed.

type pause struct {
	Until  int64 `json:"until"`  // the moment of the end, in milliseconds
	Uptime int64 `json:"uptime"` // the same moment by the clock that runs since the computer was started
	Length int64 `json:"length"`
}

const (
	pauseFile    = "pause"
	pauseTick    = 300 * time.Millisecond // the clock is looked at so often: the computer may have slept through the end
	longestPause = 24 * time.Hour
)

var wallClock, uptime = time.Now, sinceStart // tests set them

func newPause(length time.Duration) *pause {
	ms := length.Milliseconds()
	return &pause{Until: wallClock().UnixMilli() + ms, Uptime: uptime().Milliseconds() + ms, Length: ms}
}

// left is not more than zero when the pause is over. Whoever sets the clock back does not make it longer: the other
// clock decides then. After a restart of the computer that one knows nothing, and a pause that seems to be longer than it
// ever was is over.
func (p *pause) left() time.Duration {
	left := p.Until - wallClock().UnixMilli()
	if now := uptime().Milliseconds(); now >= p.Uptime-p.Length {
		left = min(left, p.Uptime-now)
	}
	if left > p.Length {
		return 0
	}
	return time.Duration(left) * time.Millisecond
}

// until is the end by the clock that the person sees, which may have been set since the pause began.
func (p *pause) until() int64 {
	real := wallClock().Add(p.left())
	if off := real.UnixMilli() - p.Until; off > -2000 && off < 2000 {
		return p.Until
	}
	return real.Round(time.Second).UnixMilli()
}

// savedPause is nil without one. One that cannot be understood is over.
func savedPause(store *hub.Store) *pause {
	text, err := store.Read(pauseFile)
	if err != nil {
		log.Printf("cannot read the pause: %v", err)
	}
	if text == "" {
		return nil
	}
	p := &pause{}
	if json.Unmarshal([]byte(text), p) != nil {
		return &pause{}
	}
	return p
}

// pauseFor turns the VPN off for some time, or sets another end for the pause that lasts.
func (v *VPN) pauseFor(length time.Duration) error {
	if length < time.Second || length > longestPause {
		return errors.New("a pause lasts from a second to a day")
	}
	if state, _ := v.now(); state == off && !v.isBroken() && !v.closed.Load() && v.pausedNow() == nil {
		return errors.New("the VPN is off")
	}
	next := newPause(length)
	text, _ := json.Marshal(next)
	v.pausing.Lock()
	if err := v.store.Write(pauseFile, string(text)); err != nil { // a restart would forget to turn the VPN on
		v.pausing.Unlock()
		return err
	}
	v.mu.Lock()
	v.wanted, v.paused = false, next
	v.mu.Unlock()
	v.pausing.Unlock()
	log.Printf("a pause of %s", length)
	v.remember(true)
	go v.awaitEnd(next)
	v.wait(v.goOff)
	return nil
}

func (v *VPN) awaitEnd(p *pause) {
	for v.pausedNow() == p {
		if p.left() <= 0 {
			v.comeBack(p)
			return
		}
		time.Sleep(pauseTick)
	}
}

// comeBack ends the pause. The internet is closed first, if it has to be. The file stays until the VPN is on.
func (v *VPN) comeBack(p *pause) {
	v.mu.Lock()
	if v.paused != p { // the person was faster
		v.mu.Unlock()
		return
	}
	v.paused, v.wanted, v.broken = nil, true, true // broken: it tries again and again, see keepFresh
	v.state, v.err = connecting, ""
	v.mu.Unlock()
	log.Print("the pause is over")
	v.fitLock()
	v.jobs <- v.connect
}

// pauseAtStart goes on with the pause of the service before. True when the VPN has to come back now.
func (v *VPN) pauseAtStart() (over bool) {
	p := savedPause(&v.store)
	if p == nil {
		return false
	}
	if p.left() <= 0 {
		return true
	}
	v.paused = p
	go v.awaitEnd(p)
	return false
}

func (v *VPN) pausedNow() *pause {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.paused
}

func (v *VPN) forgetPause() {
	v.pausing.Lock()
	defer v.pausing.Unlock()
	if v.pausedNow() != nil { // a new one
		return
	}
	if err := v.store.Delete(pauseFile); err != nil {
		log.Printf("cannot forget the pause: %v", err)
	}
}

// closeForEnd is for the end of the service: nobody would close the internet when the pause is over. The next start opens
// it again if the pause still lasts.
func (v *VPN) closeForEnd() {
	if st, err := v.store.State(); v.pausedNow() == nil || err != nil || !locks(st) {
		return
	}
	v.mu.Lock()
	v.paused, v.wanted = nil, true // or keepFresh would open it once more
	v.mu.Unlock()
	v.closeNet()
}
