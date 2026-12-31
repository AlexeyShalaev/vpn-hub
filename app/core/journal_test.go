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

func TestTheJournalDoesNotNameServers(t *testing.T) {
	own := ownKey(t, "own-abcd", "vpn.example.net")
	if _, err := Build(profileIn(t, asText(map[string]any{"own": []Own{own}})), "{}"); err != nil {
		t.Fatal(err)
	}
	got := Hide("own-abcd/vless: VPN.example.net:443 connect error: lookup vpn.example.net: no such host, not vpn.example.net.org, curl.exe")
	if want := "own-abcd/vless: (address):443 connect error: lookup (address): no such host, not vpn.example.net.org, curl.exe"; got != want {
		t.Error(got)
	}
}
