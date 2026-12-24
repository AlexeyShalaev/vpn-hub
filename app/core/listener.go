package core

import "sync/atomic"

// Listener hears when another connection is in use, or when the one in use stops or starts to work. The widget and the
// notification of a phone name the city, and asking for it all the time would cost battery.
type Listener interface {
	Changed()
}

var hears atomic.Pointer[Listener]

// Listen replaces the listener before.
func Listen(l Listener) { hears.Store(&l) }

func tellListener() {
	if l := hears.Load(); l != nil && *l != nil {
		go (*l).Changed()
	}
}
