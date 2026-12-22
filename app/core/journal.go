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
}

const journalSize = 300

var address = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b|\[[0-9a-fA-F:]+\]|\b[0-9a-fA-F]{1,4}(:[0-9a-fA-F]{1,4}){7}\b|[0-9a-fA-F:]*::[0-9a-fA-F:]*`)

// Hide replaces the network addresses in a text.
func Hide(text string) string { return address.ReplaceAllString(text, "(address)") }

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
