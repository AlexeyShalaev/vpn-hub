// Package hub keeps the hubs of the person: their addresses and tokens, the last answer of each, and the choices.
// Computers and the iPhone use it, Android has the same in Kotlin (Store.kt, HubApi.kt, Plan.kt).
package hub

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

// Store keeps files. `state` is written by the interface (hubs, tokens, choices), `profile-<hub id>` only by Client.
type Store struct {
	Dir string
	// how the files are encrypted; not needed where the system does it or nobody else can read them
	Seal, Unseal func([]byte) ([]byte, error)
	mu           sync.Mutex
}

var storeName = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

func (s *Store) path(name string) (string, error) {
	if !storeName.MatchString(name) {
		return "", fmt.Errorf("bad name: %q", name)
	}
	return filepath.Join(s.Dir, name), nil
}

// Read answers with an empty text only when there is no such file: a failure must not look like "no hubs".
func (s *Store) Read(name string) (string, error) {
	if name == "profile-"+core.Alone { // it is made of the choices, so it is never old
		state, err := s.Read("state")
		if err != nil {
			return "", err
		}
		return core.OwnProfile(state), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path, err := s.path(name)
	if err != nil {
		return "", err
	}
	sealed, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if s.Unseal != nil {
		sealed, err = s.Unseal(sealed)
	}
	return string(sealed), err
}

// Write replaces a file at once: a reader sees the old text or the new one.
func (s *Store) Write(name, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path, err := s.path(name)
	if err != nil {
		return err
	}
	sealed := []byte(text)
	if s.Seal != nil {
		if sealed, err = s.Seal(sealed); err != nil {
			return err
		}
	}
	return core.WriteFile(path, sealed)
}

// Delete is fine with a file that does not exist.
func (s *Store) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path, err := s.path(name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
