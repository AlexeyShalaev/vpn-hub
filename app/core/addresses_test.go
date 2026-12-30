package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWhichAddressOfTheHubIsAsked(t *testing.T) {
	const old, fresh, spare = "https://hub.example.com", "https://new.example.com/vpn", "https://spare.example.org"
	saved := func(address, url string, listed ...string) string {
		text, _ := json.Marshal(map[string]any{"address": address, "url": url, "profile": map[string]any{"addresses": listed}})
		return string(text)
	}
	for name, one := range map[string]struct {
		saved, own, asked, at string
	}{
		"nothing is known yet":         {"", old, old, old},
		"a hub without spare ones":     {`{"etag": "x", "profile": {"servers": []}}`, old, old, old},
		"the main one works":           {saved(old, old, old, spare), old, old + " " + spare, old},
		"the spare one has answered":   {saved(spare, old, old, spare), old, old + " " + spare, spare},
		"it is going to move":          {saved(old, old, fresh, old), old, fresh + " " + old, old},
		"it has moved":                 {saved(fresh, old, fresh, spare), old, fresh + " " + spare, fresh},
		"the new one is still silent":  {saved(old, old, fresh), old, fresh + " " + old, old},
		"the person has typed another": {saved(old, old, old, spare), fresh, fresh + " " + old + " " + spare, fresh},
		"the app follows the move":     {saved(fresh, old, fresh, old), fresh, fresh + " " + old, fresh},
		"nobody can be sent without TLS": {
			saved("http://203.0.113.5", old, "http://203.0.113.5", "https://a:b@evil.example", "x", spare, spare), old, spare + " " + old, old,
		},
		"broken": {`{"profile": {"addresses": "x"}}`, old, old, old},
	} {
		if got := strings.ReplaceAll(HubAddresses(one.saved, one.own), "\n", " "); got != one.asked {
			t.Errorf("%s: asks %s", name, got)
		}
		if got := HubAt(one.saved, one.own); got != one.at {
			t.Errorf("%s: at %s", name, got)
		}
	}
	many := []string{}
	for i := range 20 {
		many = append(many, "https://"+string(rune('a'+i))+".example")
	}
	if got := strings.Count(HubAddresses(saved("", old, many...), old), "\n"); got != mostAddresses {
		t.Error(got)
	}
}

func TestAddressesForTheToken(t *testing.T) {
	for address, want := range map[string]bool{
		"https://hub.example.com": true, "http://127.0.0.1:8000": true,
		"http://hub.example.com": false, "file:///etc/passwd": false, "http://127.0.0.1.example.com": false, "": false,
	} {
		if AllowedAddress(address) != want {
			t.Error(address)
		}
	}
}
