package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// What has worked where the usual settings did not is kept for each network, in a file of the core. A network is known by
// what the device sees without any permission, see systemPlace, and only the hash of that is written down.

const (
	pickedFile   = "picked.json"
	pickedLasts  = 7 * 24 * time.Hour // then the usual settings are tried first again
	pickedHint   = 60 * 24 * time.Hour
	pickedPlaces = 50
)

// picked is a variant that has worked, see variants.go.
type picked struct {
	Name     string    `json:"name"` // of the connection
	Variant  string    `json:"variant"`
	At       time.Time `json:"at"`
	Failures int       `json:"failures"`
}

// attempt is a variant that has not.
type attempt struct {
	failures int
	until    time.Time // it is left alone
}

type pickBook struct {
	mu     sync.Mutex
	file   string
	places map[string]picked
	// in memory only: a new start of the core, as after every change of the settings, must not begin from the start
	tried map[string]map[string]attempt // place → connection and variant
	turns map[string]time.Time          // the address of a server → when it may be tried again

	answered atomic.Int32 // the network, as a number of networks plus one, where something has worked
	looking  atomic.Bool
	stopped  atomic.Bool // by the phone: only a part of the connections is here
}

var picks = pickBook{places: map[string]picked{}, tried: map[string]map[string]attempt{}, turns: map[string]time.Time{}}

// Picking tells whether the app looks for settings that work in this network.
func Picking() bool { return picks.looking.Load() }

// PickLater is for an iPhone, which holds a few connections at a time: the usual settings of the others come first.
func PickLater(yes bool) { picks.stopped.Store(yes) }

// runs is called by every start of the core. Without the permission of the person everything is forgotten.
func (b *pickBook) runs(home, settingsJSON string) {
	var t Tuning
	_ = json.Unmarshal([]byte(settingsJSON), &t)
	b.mu.Lock()
	defer b.mu.Unlock()
	if file := filepath.Join(home, pickedFile); file != b.file {
		b.file, b.places = file, map[string]picked{}
		if text, err := os.ReadFile(file); err == nil {
			var places map[string]picked
			if json.Unmarshal(text, &places) == nil && places != nil {
				b.places = places
			}
		}
	}
	if t.Pick != nil && !*t.Pick {
		clear(b.places)
		clear(b.tried)
		_ = os.Remove(b.file)
	}
}

func (b *pickBook) save() {
	now, oldest := clock(), ""
	for place, one := range b.places {
		if now.Sub(one.At) > pickedHint {
			delete(b.places, place)
		} else if oldest == "" || one.At.Before(b.places[oldest].At) {
			oldest = place
		}
	}
	if len(b.places) > pickedPlaces {
		delete(b.places, oldest)
	}
	if b.file == "" {
		return
	}
	text, _ := json.Marshal(b.places)
	if err := os.WriteFile(b.file+".new", text, 0o600); err == nil {
		_ = os.Rename(b.file+".new", b.file)
	}
}

// find gives what has worked here. After a week it is only the first thing to try when the usual settings fail.
func (b *pickBook) find(place string) (one picked, fresh bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	one = b.places[place]
	age := clock().Sub(one.At)
	return one, one.Name != "" && age >= 0 && age < pickedLasts
}

func (b *pickBook) found(place, name, id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.places[place] = picked{Name: name, Variant: id, At: clock()}
	b.save()
}

func (b *pickBook) forget(place string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.places, place)
	b.save()
}

// fails counts a failure of what has worked here. The second one is enough to forget it.
func (b *pickBook) fails(place, name, id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	one := b.places[place]
	if one.Name != name || one.Variant != id {
		return
	}
	if one.Failures++; one.Failures > 1 {
		delete(b.places, place)
	} else {
		b.places[place] = one
	}
	b.save()
}

var toldPlace atomic.Value

// NetworkIs tells what a phone knows about its network: the DNS servers, the operator, the addresses of the router. It is
// called before NetworkChanged.
func NetworkIs(what string) { toldPlace.Store(what) }

// placeNow is empty when nothing is known about the network: what has worked there is not remembered.
func placeNow() string {
	told, _ := toldPlace.Load().(string)
	what := joinPlace(told, systemPlace())
	if what == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(kindNow() + " " + what))
	return hex.EncodeToString(sum[:8])
}

// joinPlace leaves out what is not known.
func joinPlace(parts ...string) string {
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}
