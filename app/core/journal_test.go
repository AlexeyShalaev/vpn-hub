package core

import (
	"strings"
	"testing"
)

func TestJournal(t *testing.T) {
	for range journalSize {
		note("old")
	}
	note("s1/awg2: dial tcp 203.0.113.7:443: i/o timeout, [2001:db8::1]:443 at 10:20:30")
	lines := strings.Split(Journal(), "\n")
	last := lines[len(lines)-1]
	if len(lines) != journalSize || !strings.HasSuffix(last, "dial tcp (address):443: i/o timeout, (address):443 at 10:20:30") {
		t.Error(len(lines), last)
	}
}
