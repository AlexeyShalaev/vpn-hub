package desktop

import "os/exec"

// forgetNames makes the Mac ask for the addresses of sites again. It keeps an answer for a moment, and an address that only
// the VPN knows leads nowhere without it: a page opened right after the switch waited for nothing.
func forgetNames() {
	_ = exec.Command("/usr/bin/dscacheutil", "-flushcache").Run()
	_ = exec.Command("/usr/bin/killall", "-HUP", "mDNSResponder").Run()
}
