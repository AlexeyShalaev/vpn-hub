// Package client is the way to the service of the VPN for programs that a person starts: the helper of the window
// and the command line. The core of the VPN is not in it, so the command line stays small.
package client

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Request is a line that the service gets, Response is one that it answers.
type Request struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Args   json.RawMessage `json:"args"`
}

type Response struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error,omitempty"`
}

// LineLimit is the longest of them.
const LineLimit = 8 << 20

// ErrNoService comes with the reason: errors.Is(err, fs.ErrPermission) means that this account may not use it.
var ErrNoService = errors.New("no service")

// LastPlan is the name that the last change of a plan is kept under, see cli/plan.go.
const LastPlan = "last-plan"

// Revision names the choices of the person as they are saved, so that nobody replaces those that they have not seen.
// The window counts it in the same way, see lib/model.dart.
func Revision(state string) string {
	if state == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(state))
	return hex.EncodeToString(sum[:8])
}

// Edit changes the choices of the person. What this version does not know stays as it is.
func Edit(text string, edit func(state map[string]any)) (string, error) {
	state := map[string]any{}
	if text != "" {
		reader := json.NewDecoder(strings.NewReader(text))
		reader.UseNumber()
		if err := reader.Decode(&state); err != nil {
			return "", err
		}
	}
	edit(state)
	var next strings.Builder
	writer := json.NewEncoder(&next)
	writer.SetEscapeHTML(false)
	err := writer.Encode(state)
	return strings.TrimSpace(next.String()), err
}

// Alone is the place of a computer without a hub, see core.Alone.
const Alone = "own"

// HubIn finds a hub in the state for an edit, or the place without one. It is empty for one that is gone.
func HubIn(state map[string]any, id string) map[string]any {
	if id == Alone {
		if h, ok := state["alone"].(map[string]any); ok {
			return h
		}
		h := map[string]any{"id": Alone}
		state["alone"] = h
		return h
	}
	list, _ := state["hubs"].([]any)
	for _, one := range list {
		if h, ok := one.(map[string]any); ok && h["id"] == id {
			return h
		}
	}
	return map[string]any{}
}

// Choose picks a city, and so its hub. An empty city is the automatic choice.
func Choose(state map[string]any, id, city string) {
	if id != Alone { // that one is in use while there is no hub
		state["active"] = id
	}
	HubIn(state, id)["server"] = city
}

// OpenURL opens a web page in the browser of the person.
func OpenURL(text string) error {
	page, err := WebPage(text)
	if err != nil {
		return err
	}
	return open(page)
}

// WebPage refuses everything but sites and the hub on this computer, which has no certificate: the system would run
// a program or open a file by such an address too.
func WebPage(text string) (string, error) {
	u, err := url.Parse(text)
	if err != nil {
		return "", errNoPage
	}
	place, err := netip.ParseAddr(u.Hostname())
	if here := err == nil && place.IsLoopback(); u.Scheme != "https" && (u.Scheme != "http" || !here) {
		return "", errNoPage
	}
	return u.String(), nil
}

var errNoPage = errors.New("not a web page")

// OpenProgram opens a program with a window for the person, and with the rights of the person.
func OpenProgram(file string) error {
	if _, err := os.Stat(file); err != nil || !filepath.IsAbs(file) {
		return errors.New("no such program")
	}
	return start(file)
}

// Link is the connection to the service. It is opened again after the service was restarted.
type Link struct {
	mu      sync.Mutex
	conn    net.Conn
	next    int
	waiting map[int]chan Response
}

// Ask is one question to the service. Several may wait for their answers at once.
func (l *Link) Ask(method string, args json.RawMessage) (json.RawMessage, error) {
	reply := make(chan Response, 1)
	l.mu.Lock()
	if l.conn == nil {
		conn, err := dial()
		if err != nil {
			l.mu.Unlock()
			return nil, fmt.Errorf("%w: %w", ErrNoService, err)
		}
		l.conn, l.waiting = conn, map[int]chan Response{}
		go l.listen(conn)
	}
	l.next++
	id := l.next
	l.waiting[id] = reply
	text, err := json.Marshal(Request{ID: id, Method: method, Args: args})
	if err == nil {
		_, err = l.conn.Write(append(text, '\n'))
	}
	if err != nil {
		l.conn.Close() // listen answers everybody who waits
	}
	l.mu.Unlock()
	got, ok := <-reply
	if !ok {
		return nil, ErrNoService
	}
	if got.Error != "" {
		return nil, errors.New(got.Error)
	}
	return got.Result, nil
}

// Close ends the connection when somebody has asked. Another question opens it again.
func (l *Link) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn != nil {
		l.conn.Close()
	}
}

func (l *Link) listen(conn net.Conn) {
	lines := bufio.NewScanner(conn)
	lines.Buffer(make([]byte, 64<<10), LineLimit)
	for lines.Scan() {
		var got Response
		if json.Unmarshal(lines.Bytes(), &got) != nil {
			break
		}
		l.mu.Lock()
		reply := l.waiting[got.ID]
		delete(l.waiting, got.ID)
		l.mu.Unlock()
		if reply != nil {
			reply <- got
		}
	}
	conn.Close()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, reply := range l.waiting {
		close(reply)
	}
	l.conn, l.waiting = nil, nil
}
