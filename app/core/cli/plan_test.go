package cli

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func TestTheWordsOfAPlan(t *testing.T) {
	for line, want := range map[string][]string{
		"need youtube direct":                 {"need", "youtube", "direct"},
		`ways add  a.example --to "New York"`: {"ways", "add", "a.example", "--to", "New York"},
		`programs add 'Some App'`:             {"programs", "add", "Some App"},
		`settings dns ""`:                     {"settings", "dns", ""},
		`one"two three"`:                      {"onetwo three"},
	} {
		if got, whole := wordsOf(line); !slices.Equal(got, want) || !whole {
			t.Errorf("%s: %q", line, got)
		}
	}
	if _, whole := wordsOf(`ways add "a`); whole {
		t.Error("an open quote")
	}
}

func TestOnlyThePlanIsTakenBack(t *testing.T) {
	for name, one := range map[string][4]string{ // before, after, now, and what has to come out
		"nothing else":     {`{"noAds": false, "sites": ["a"]}`, `{"noAds": true, "sites": ["b", "a"]}`, `{"noAds": true, "sites": ["b", "a"]}`, `{"noAds": false, "sites": ["a"]}`},
		"a later site":     {`{"sites": ["a"]}`, `{"sites": ["b"]}`, `{"sites": ["c", "b"]}`, `{"sites": ["c", "a"]}`},
		"a later choice":   {`{"mtu": 1300}`, `{"mtu": 1400}`, `{"mtu": 1200}`, `{"mtu": 1200}`},
		"something new":    {`{}`, `{"services": {"youtube": "direct"}, "ways": [{"id": "w1", "sites": ["a"]}]}`, `{"services": {"youtube": "direct", "steam": "vpn"}, "ways": [{"id": "w2"}, {"id": "w1", "sites": ["a"]}]}`, `{"services": {"steam": "vpn"}, "ways": [{"id": "w2"}]}`},
		"something gone":   {`{"services": {"youtube": "direct"}, "ways": [{"id": "w1"}]}`, `{"services": {}, "ways": []}`, `{"services": {}, "ways": [], "dns": "x"}`, `{"services": {"youtube": "direct"}, "ways": [{"id": "w1"}], "dns": "x"}`},
		"a city":           {`{"hubs": [{"id": "h1", "server": ""}]}`, `{"hubs": [{"id": "h1", "server": "s1"}]}`, `{"hubs": [{"id": "h1", "server": "s1", "token": "new"}, {"id": "h2"}]}`, `{"hubs": [{"id": "h1", "server": "", "token": "new"}, {"id": "h2"}]}`},
		"a hub that left":  {`{"hubs": [{"id": "h1", "server": ""}]}`, `{"hubs": [{"id": "h1", "server": "s1"}]}`, `{"hubs": []}`, `{"hubs": []}`},
		"part of an entry": {`{"ways": [{"id": "w1", "sites": ["a", "b"]}]}`, `{"ways": [{"id": "w1", "sites": ["a"]}]}`, `{"ways": [{"id": "w1", "sites": ["a", "c"]}]}`, `{"ways": [{"id": "w1", "sites": ["a", "c", "b"]}]}`},
	} {
		now := decoded(one[2])
		revert(now, any(decoded(one[0])), any(decoded(one[1])))
		if !reflect.DeepEqual(now, decoded(one[3])) {
			text, _ := json.Marshal(now)
			t.Errorf("%s: %s, want %s", name, text, one[3])
		}
	}
}
