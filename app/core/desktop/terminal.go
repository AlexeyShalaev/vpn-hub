package desktop

import (
	"strings"
	"sync"
	"time"
)

// What only the command line needs, see core/cli.

// withoutWindow is said with "status" and "install" by a program that is not the window.
const withoutWindow = "terminal"

// installFor installs for the command line. An open window does it itself, because only it can open itself again.
func (v *VPN) installFor() error {
	if v.loadedVersion() != "" && time.Since(time.UnixMilli(v.asked.Load())) < windowAsks {
		v.suits.Store(true)
		for range windowTakes {
			time.Sleep(time.Second)
			if v.loadedVersion() == "" {
				return nil
			}
		}
	}
	return v.install()
}

const (
	windowAsks  = 3 * time.Second // it does so every second
	windowTakes = 10
)

// signIn passes the answer of a browser on. A link vpnhub://signin can open only the window. When it was the command
// line that has sent the person to the browser, the window brings the link here. The code in the link is worth
// nothing without the secret that the command line keeps to itself.
type signIn struct {
	mu    sync.Mutex
	link  string
	asked time.Time // by the command line, which does so every second while it waits
}

const signInAsks = 5 * time.Second

func (s *signIn) await() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.asked) > signInAsks { // somebody else has waited for that one
		s.link = ""
	}
	link := s.link
	s.link, s.asked = "", time.Now()
	return link
}

// pass is false when nobody waits.
func (s *signIn) pass(link string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.asked) > signInAsks || !strings.HasPrefix(link, "vpnhub://signin") {
		return false
	}
	s.link = link
	return true
}
