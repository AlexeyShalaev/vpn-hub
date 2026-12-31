package core

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The journal keeps the last events in memory for the report that a person may send to the owner of the hub.
// It never names the sites that were visited, and the addresses of servers are hidden.
var journal struct {
	mu    sync.Mutex
	lines []string
	names map[string]bool // of servers
}

const journalSize = 300

var address = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b|\[[0-9a-fA-F:]+\]|\b[0-9a-fA-F]{1,4}(:[0-9a-fA-F]{1,4}){7}\b|[0-9a-fA-F:]*::[0-9a-fA-F:]*`)

var hostName = regexp.MustCompile(`[\p{L}\d_-]+(\.[\p{L}\d_-]+)+`)

// Hide replaces the network addresses in a text, and the names of the servers that were in use.
func Hide(text string) string {
	text = address.ReplaceAllString(text, "(address)")
	journal.mu.Lock()
	defer journal.mu.Unlock()
	if len(journal.names) == 0 {
		return text
	}
	return hostName.ReplaceAllStringFunc(text, func(name string) string {
		if journal.names[strings.ToLower(name)] {
			return "(address)"
		}
		return name
	})
}

// hideNames is told of the connections before they are used: their errors say where they were going.
func hideNames(connections []any) {
	journal.mu.Lock()
	defer journal.mu.Unlock()
	if journal.names == nil {
		journal.names = map[string]bool{}
	}
	var look func(key string, value any)
	look = func(key string, value any) {
		switch value := value.(type) {
		case map[string]any:
			for key, inner := range value {
				look(strings.ToLower(key), inner)
			}
		case []any:
			for _, one := range value {
				look(key, one)
			}
		case string:
			if in("server servername sni host", key) && !isAddress(value) {
				journal.names[strings.ToLower(value)] = true
			}
		}
	}
	look("", connections)
}

func note(format string, args ...any) {
	line := time.Now().Format("02.01 15:04:05 ") + Hide(fmt.Sprintf(format, args...))
	journal.mu.Lock()
	defer journal.mu.Unlock()
	if len(journal.lines) == journalSize {
		journal.lines = journal.lines[1:]
	}
	journal.lines = append(journal.lines, line)
}

// Journal gives the events since the start of the app, the oldest first.
func Journal() string {
	journal.mu.Lock()
	defer journal.mu.Unlock()
	return strings.Join(journal.lines, "\n")
}
