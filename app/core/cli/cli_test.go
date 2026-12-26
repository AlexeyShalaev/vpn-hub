package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestWhatCountsAsALinkOfThePanel(t *testing.T) {
	for text, want := range map[string]invitation{
		"https://hub.example.com/pair#ABCD":                             {"https://hub.example.com", "ABCD"},
		"https://hub.example.com/vpn/pair#ABCD":                         {"https://hub.example.com/vpn", "ABCD"},
		"vpnhub://pair?url=https%3A%2F%2Fhub.example.com&code=ABCD":     {"https://hub.example.com", "ABCD"},
		"http://127.0.0.1:8080/pair#ABCD":                               {"http://127.0.0.1:8080", "ABCD"},
		"http://hub.example.com/pair#ABCD":                              {},
		"https://hub.example.com/pair":                                  {},
		"https://hub.example.com":                                       {},
		"vpnhub://pair?url=http%3A%2F%2Fhub.example.com&code=ABCD":      {},
		"vpnhub://signin?url=https%3A%2F%2Fhub.example.com&code=ABCDEF": {},
	} {
		if got, ok := invitationOf(text); got != want || ok != (want.code != "") {
			t.Error(text, got, ok)
		}
	}
	for text, want := range map[string][]string{
		"hub.example.com":                 {"https://hub.example.com"},
		"https://hub.example.com/a/b/":    {"https://hub.example.com", "https://hub.example.com/a", "https://hub.example.com/a/b"},
		"https://me:word@hub.example.com": nil, "http://hub.example.com": nil, "hub": nil, "two words.com": nil,
	} {
		if got := hubAddresses(text); !slices.Equal(got, want) {
			t.Error(text, got)
		}
	}
}

func TestTheLanguageOfTheSystem(t *testing.T) {
	for _, one := range [][3]string{{"", "ru_RU.UTF-8", "ru"}, {"en_US.UTF-8", "ru_RU.UTF-8", "en"}, {"C", "", "en"}} {
		if got := languageOf(func(name string) string { return map[string]string{"LC_ALL": one[0], "LANG": one[1]}[name] }); got != one[2] {
			t.Error(one, got)
		}
	}
}

func TestTheEnvironmentOfAProgram(t *testing.T) {
	got := proxyEnv([]string{"HOME=/home/me", "HTTPS_PROXY=http://other", "no_proxy=corp.example"}, 11080, "word")
	want := "http://vpnhub:word@127.0.0.1:11080"
	for _, one := range []string{"HOME=/home/me", "no_proxy=corp.example", "http_proxy=" + want, "HTTPS_PROXY=" + want, "ALL_PROXY=" + want} {
		if !slices.Contains(got, one) {
			t.Error("no", one, "in", got)
		}
	}
	if len(got) != 8 {
		t.Error(got)
	}
}

func TestATable(t *testing.T) {
	rows := [][]string{{"*", "Амстердам", "45 мс"}, {"", "Oslo", ""}}
	for terminal, want := range map[bool]string{
		true:  "   Город      Задержка\n*  Амстердам  45 мс\n   Oslo\n",
		false: "*\tАмстердам\t45 мс\n\tOslo\t\n",
	} {
		var out strings.Builder
		c := &cli{IO: IO{Out: &out, Terminal: terminal}}
		c.table([]string{"", "Город", "Задержка"}, rows)
		if out.String() != want {
			t.Errorf("%q", out.String())
		}
	}
}

func TestTheNameOfTheOtherVPN(t *testing.T) {
	c := &cli{IO: IO{Language: "ru"}}
	for text, want := range map[string]string{
		`{}`: "другой VPN",
		`{"others": [{"name": "", "clashes": true}]}`:                                                       "другой VPN",
		`{"others": [{"name": "Check Point"}, {"name": "WireGuard", "tunnel": "office", "clashes": true}]}`: "WireGuard office",
	} {
		a := &app{}
		if err := json.Unmarshal([]byte(`{"state": "on", "core": {"beside": "theirs", "others": []}}`), &a.status); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(text), &a.Core); err != nil {
			t.Fatal(err)
		}
		if got := c.rival(a); got != want {
			t.Errorf("%s: %q", text, got)
		}
	}
}
