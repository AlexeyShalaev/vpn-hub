// Package desktop is the part of the app that keeps the VPN on a computer. It runs as a system service, so
// the VPN works with the window closed and nobody needs the rights of an administrator after the setup.
package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

// store keeps encrypted files. `state` is written by the window (hubs, tokens, choices), `profile-<hub id>`
// only by hub.go.
type store struct {
	mu  sync.Mutex
	dir string
}

var storeName = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

func (s *store) path(name string) (string, error) {
	if !storeName.MatchString(name) {
		return "", fmt.Errorf("bad name: %q", name)
	}
	return filepath.Join(s.dir, name), nil
}

// read answers with an empty text only when there is no such file: a failure must not look like "no hubs".
func (s *store) read(name string) (string, error) {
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
	open, err := unseal(sealed)
	return string(open), err
}

func (s *store) write(name, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path, err := s.path(name)
	if err != nil {
		return err
	}
	sealed, err := seal([]byte(text))
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".part", sealed, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".part", path)
}

func (s *store) delete(name string) error {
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
