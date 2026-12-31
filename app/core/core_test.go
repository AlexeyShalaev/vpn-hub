package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/tunnel"
)

const profile = `
mixed-port: 7890
allow-lan: true
external-controller: 0.0.0.0:9090
listeners: [{name: a, type: mixed, port: 7891}]
tun: {enable: true}
script: {code: x}
dns: {enable: true, listen: "0.0.0.0:53", enhanced-mode: fake-ip, nameserver: ["https://1.1.1.1/dns-query#VPN"], direct-nameserver: [system]}
proxies:
  - {name: "Дом · Shadowsocks", type: ss, server: 192.0.2.1, port: 1, cipher: chacha20-ietf-poly1305, password: x}
proxy-groups:
  - {name: VPN, type: select, proxies: [Авто, Дом]}
  - {name: Авто, type: fallback, url: "http://192.0.2.9/", interval: 120, proxies: [Дом]}
  - {name: Дом, type: fallback, url: "http://192.0.2.9/", interval: 120, proxies: ["Дом · Shadowsocks"]}
rules: ["DOMAIN-SUFFIX,bank.example,DIRECT", "MATCH,VPN"]
`

func TestReceivedConfigCannotOpenPortsOrTheTunnel(t *testing.T) {
	cfg, err := parse(t.TempDir(), profile)
	if err != nil {
		t.Fatal(err)
	}
	in := cfg.General.Inbound
	if in.MixedPort != 0 || in.Port != 0 || in.SocksPort != 0 || in.AllowLan || in.Tun.Enable {
		t.Errorf("inbound is open: %+v", in)
	}
	if len(cfg.Listeners) != 0 || cfg.Controller.ExternalController != "" || cfg.DNS.Listen != "" {
		t.Errorf("listeners %v, controller %q, dns %q", cfg.Listeners, cfg.Controller.ExternalController, cfg.DNS.Listen)
	}
	if len(cfg.Rules) != 2 || cfg.Proxies["Дом · Shadowsocks"] == nil {
		t.Errorf("rules or connections are lost: %v", cfg.Rules)
	}
}

const hubProfile = `{"directSites": ["bank.example", "203.0.113.0/24"], "servers": [
 {"id": "s1", "connections": [
  {"proto": "xray", "state": "ready", "core": {"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x"}},
  {"proto": "awg", "state": "paused", "core": null},
  {"proto": "outline", "state": "ready", "core": {"type": "ss", "server": "192.0.2.1", "port": 2, "cipher": "chacha20-ietf-poly1305", "password": "x"}}]},
 {"id": "VPN", "connections": [{"proto": "xray", "state": "ready", "core": {"type": "ss", "server": "192.0.2.2", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x"}}]},
 {"id": "s3", "connections": [{"proto": "xray", "state": "preparing", "core": null}]}]}`

func built(t *testing.T, settings string) (groups map[string][]string, rules []string) {
	t.Helper()
	text, err := Build(strings.Replace(hubProfile, `"id": "VPN"`, `"id": "s2"`, 1), settings)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parse(t.TempDir(), text); err != nil {
		t.Fatalf("the core refuses the config: %v", err)
	}
	var out struct {
		Groups []struct {
			Name    string
			Proxies []string
		} `json:"proxy-groups"`
		Rules []string
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	groups = map[string][]string{}
	for _, g := range out.Groups {
		groups[g.Name] = g.Proxies
	}
	if out.Rules[0] != "IP-CIDR,172.19.0.0/30,REJECT,no-resolve" || out.Rules[1] != "IP-CIDR6,::/0,REJECT,no-resolve" {
		t.Error(out.Rules)
	}
	// the lists of ads and of fraud are always asked, see guard_test.go
	return groups, slices.DeleteFunc(out.Rules[2:], func(rule string) bool {
		return rule == "RULE-SET,fraud,REJECT" || rule == "RULE-SET,ads,REJECT" || strings.Contains(rule, "RULE-SET,needs-") // always there
	})
}

func TestAutomaticChoiceUsesEverythingReady(t *testing.T) {
	groups, rules := built(t, `{"sites": ["Мой-Банк.рф"], "hubSites": true, "lan": true}`)
	want := map[string][]string{"VPN": {"auto", "s1", "s2"}, "auto": {"s1", "s2"}, "s1": {"s1/xray", "s1/outline"}, "s2": {"s2/xray"}}
	if !reflect.DeepEqual(groups, want) {
		t.Error(groups)
	}
	if !strings.HasPrefix(rules[0], "DOMAIN-SUFFIX,xn--") || !strings.HasSuffix(rules[0], ".xn--p1ai,DIRECT") {
		t.Error(rules[0])
	}
	if rules[1] != "DOMAIN-SUFFIX,bank.example,DIRECT" || rules[2] != "IP-CIDR,203.0.113.0/24,DIRECT,no-resolve" {
		t.Error(rules)
	}
	if rules[len(rules)-2] != "MATCH,VPN" || rules[len(rules)-1] != "MATCH,REJECT" || len(rules) != 3+len(privateNetworks)+2 {
		t.Error(rules)
	}
}

func TestAutomaticChoiceInTheOrderOfThePerson(t *testing.T) {
	for settings, want := range map[string][]string{
		`{"order": ["s2", "s1"]}`:                        {"s2", "s1"},
		`{"order": ["s2"]}`:                              {"s2", "s1"}, // the hub has added s1 since then
		`{"order": ["gone", "s1", "s2"]}`:                {"s1", "s2"},
		`{"order": ["s2", "s1"], "skipped": ["s2"]}`:     {"s1"},
		`{"order": null, "skipped": null, "server": ""}`: {"s1", "s2"},
	} {
		groups, _ := built(t, settings)
		if !reflect.DeepEqual(groups["auto"], want) || !reflect.DeepEqual(groups["VPN"], append([]string{"auto"}, want...)) {
			t.Errorf("%s: %v", settings, groups)
		}
	}
	// a server that the automatic choice leaves out can still be chosen by hand
	if groups, _ := built(t, `{"server": "s2", "skipped": ["s2"]}`); !reflect.DeepEqual(groups["VPN"], []string{"s2"}) {
		t.Error(groups)
	}
	// and another country never takes the place of the allowed ones
	if _, err := Build(hubProfile, `{"skipped": ["s1", "VPN"]}`); err == nil {
		t.Error("a server that was left out is used")
	}
}

func TestChosenServerAndProtocolAreNeverReplaced(t *testing.T) {
	groups, _ := built(t, `{"server": "s1", "protocols": {"s1": "outline"}}`)
	if !reflect.DeepEqual(groups["VPN"], []string{"s1"}) || !reflect.DeepEqual(groups["s1"], []string{"s1/outline"}) {
		t.Error(groups)
	}
	for _, set := range []string{`{"server": "s3"}`, `{"server": "gone"}`, `{"server": "s1", "protocols": {"s1": "awg"}}`} {
		if _, err := Build(hubProfile, set); err == nil {
			t.Errorf("another server was used for %s", set)
		}
	}
}

func TestProtocolsInTheOrderOfThePerson(t *testing.T) {
	for settings, want := range map[string][]string{
		`{"protocolOrder": {"s1": ["outline", "xray"]}}`:                                       {"s1/outline", "s1/xray"},
		`{"protocolOrder": {"s1": ["outline"]}}`:                                               {"s1/outline", "s1/xray"}, // the hub has added xray since then
		`{"protocolOrder": {"s1": ["gone", "awg", "outline", "xray"]}}`:                        {"s1/outline", "s1/xray"},
		`{"protocolOrder": {"s2": ["outline", "xray"]}, "protocolSkipped": {"s2": ["awg"]}}`:   {"s1/xray", "s1/outline"}, // of another server
		`{"protocolSkipped": {"s1": ["xray"]}}`:                                                {"s1/outline"},
		`{"protocols": {"s1": "xray"}, "protocolSkipped": {"s1": ["xray"]}}`:                   {"s1/xray"}, // chosen by hand
		`{"protocolOrder": null, "protocolSkipped": null}`:                                     {"s1/xray", "s1/outline"},
		`{"server": "s1", "protocolOrder": {"s1": ["outline"]}, "protocolSkipped": {"s1":[]}}`: {"s1/outline", "s1/xray"},
	} {
		if groups, _ := built(t, settings); !reflect.DeepEqual(groups["s1"], want) {
			t.Errorf("%s: %v", settings, groups)
		}
	}
	// a server where only protocols that are turned off are left is not used, and another one does not take its place
	off := `"protocolSkipped": {"s1": ["xray", "outline"]}`
	if groups, _ := built(t, `{`+off+`}`); !reflect.DeepEqual(groups["auto"], []string{"s2"}) {
		t.Error(groups)
	}
	if _, err := Build(hubProfile, `{"server": "s1", `+off+`}`); err == nil {
		t.Error("a protocol that was turned off is used")
	}
	// an own way without a protocol of its own follows the same choice, one with a protocol does not
	for way, want := range map[string][]string{`"server": "s1"`: {"s1/outline"}, `"server": "s1", "proto": "xray"`: {"s1/xray"}} {
		groups, _ := built(t, `{"server": "s2", "protocolSkipped": {"s1": ["xray"]}, "ways": [{"sites": ["wiki.example"], `+way+`}]}`)
		if !reflect.DeepEqual(groups["way:0"], want) {
			t.Errorf("%s: %v", way, groups)
		}
	}
}

func TestOnlyListedSitesUseTheVPN(t *testing.T) {
	_, rules := built(t, `{"onlySites": true, "sites": ["example.com", "garbage"], "hubSites": true}`)
	if !reflect.DeepEqual(rules, []string{"DOMAIN-SUFFIX,example.com,VPN", "DOMAIN-SUFFIX,example.com,REJECT", "MATCH,DIRECT"}) {
		t.Error(rules)
	}
}

func TestReadyListsAndOwnDNS(t *testing.T) {
	_, rules := built(t, `{"lists": ["banks", "gov", "ru", "unknown"], "dns": "tls://dns.example"}`)
	if !reflect.DeepEqual(rules, []string{"RULE-SET,banks,DIRECT", "RULE-SET,gov,DIRECT", "RULE-SET,blocked,VPN", "RULE-SET,blocked,REJECT",
		"RULE-SET,ru,DIRECT", "RULE-SET,networks,DIRECT,no-resolve", "MATCH,VPN", "MATCH,REJECT"}) {
		t.Error(rules)
	}
	for _, dns := range []string{"dns.example", "http://dns.example", "https://", "https://a/b#DIRECT", "::1"} {
		if _, err := Build(hubProfile, `{"dns": "`+dns+`"}`); err == nil {
			t.Errorf("%q accepted", dns)
		}
	}
}

func TestProbeOfADeadServer(t *testing.T) {
	dead := `{"servers": [{"id": "s", "connections": [{"proto": "p", "state": "ready", "core":
		{"type": "ss", "server": "127.0.0.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x"}}]}]}`
	if got := Probe(t.TempDir(), dead, "{}", "s/p"); got != `{"error":"connect"}` {
		t.Error(got)
	}
}

func TestNormalizeSite(t *testing.T) {
	good := map[string]string{
		" https://User@Bank.ru:8443/login?x=1 ": "bank.ru", "*.bank.ru": "bank.ru", "bank.ru.": "bank.ru",
		"рф": "xn--p1ai", "203.0.113.7": "203.0.113.7/32", "203.0.113.7/24": "203.0.113.0/24",
		"http://203.0.113.7:80/a": "203.0.113.7/32", "a_b.example.com": "a_b.example.com",
	}
	for in, want := range good {
		if got, err := NormalizeSite(in); got != want || err != nil {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "ru", "a b.ru", "1.2.3", "0.0.0.0/0", "::/0", "2001:db8::1", "a..ru", "-a.ru", "x,DIRECT", "a.ru,VPN"} {
		if got, err := NormalizeSite(in); err == nil {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}

func TestBrokenConfigIsRefused(t *testing.T) {
	for _, text := range []string{"", ": :", "proxies: []", strings.Replace(profile, "type: ss", "type: nope", 1)} {
		if _, err := parse(t.TempDir(), text); err == nil {
			t.Errorf("accepted: %.40q", text)
		}
	}
}

func TestStatusFollowsTheChoiceDownToTheConnection(t *testing.T) {
	cfg, err := parse(t.TempDir(), profile)
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateProxies(cfg.Proxies, cfg.Providers)
	chain := func() string {
		var out struct{ Chain []string }
		if err := json.Unmarshal([]byte(Status()), &out); err != nil {
			t.Fatal(err)
		}
		return strings.Join(out.Chain, " > ")
	}
	if got := chain(); got != "VPN > Авто > Дом > Дом · Shadowsocks" {
		t.Error(got)
	}
}

func TestDNSServersOfThePhone(t *testing.T) {
	want := []string{"10.0.2.3:53", "[2001:db8::1]:53"}
	if got := dnsServers("10.0.2.3, 2001:db8::1,,junk"); !reflect.DeepEqual(got, want) {
		t.Error(got)
	}
	if got := dnsServers(""); len(got) != 0 {
		t.Error(got)
	}
}

func TestFetchKeepsTheTokenAtOneAddress(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("no token")
		}
		w.Header().Set("ETag", `"r1"`)
		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer server.Close()
	cfg, err := parse(t.TempDir(), profile)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := fetch(cfg.Proxies["DIRECT"].DialContext, fetchTimeout, server.URL, `{"Authorization":"Bearer secret"}`)
	if err != nil {
		t.Fatal(err)
	}
	if answer.Code != http.StatusFound || answer.Etag != `"r1"` || hits != 1 {
		t.Error(answer, hits)
	}
}

// The address of this computer means another one at the end of the VPN, and that one must not see the token.
func TestAHubOfThisComputerIsNotAskedThroughTheVPN(t *testing.T) {
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.Header.Get("Authorization")))
	}))
	defer hub.Close()
	mu.Lock()
	running = true // and no server that could be asked
	mu.Unlock()
	defer func() { mu.Lock(); running = false; mu.Unlock() }()
	for name, by := range map[string]func(string, string) (*Answer, error){"Fetch": Fetch, "FetchHub": FetchHub, "FetchPast": FetchPast} {
		if answer, err := by(hub.URL, `{"Authorization": "token"}`); err != nil || answer.Body != "token" {
			t.Errorf("%s: %+v, %v", name, answer, err)
		}
	}
}

func TestFetchNeedsTheVPN(t *testing.T) {
	if _, err := Fetch("https://hub.example.com", "{}"); err == nil {
		t.Error("loaded with the VPN off")
	}
}

func TestHubCannotUseOtherTypesOrOptions(t *testing.T) {
	bad := []string{
		`{"type": "easytier", "listeners": ["tcp://0.0.0.0:11010"], "proxy-networks": ["192.168.1.0/24"]}`,
		`{"type": "direct"}`,
		`{"type": "vless", "server": "192.0.2.1", "port": 1, "uuid": "x", "tls": false}`,
		`{"server": "192.0.2.1"}`,
	}
	for _, text := range bad {
		var received map[string]any
		if err := json.Unmarshal([]byte(text), &received); err != nil {
			t.Fatal(err)
		}
		if got, ok := cleanConnection(received); ok {
			t.Errorf("accepted: %v", got)
		}
	}
	got, ok := cleanConnection(map[string]any{
		"type": "vless", "server": "192.0.2.1", "tls": true, "interface-name": "wlan0", "dialer-proxy": "DIRECT",
		"reality-opts": map[string]any{"public-key": "k", "other": 1}, "xhttp-opts": "junk",
	})
	want := map[string]any{
		"type": "vless", "server": "192.0.2.1", "tls": true, "reality-opts": map[string]any{"public-key": "k"},
	}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Error(got)
	}
}

func TestXHTTPSharesOneConnectionWithAnyHub(t *testing.T) {
	for given, want := range map[string]any{
		`{"path": "/x"}`: map[string]any{"max-connections": "1"}, // an older hub
		`{"path": "/x", "reuse-settings": {"max-connections": "3"}}`: map[string]any{"max-connections": "3"},
	} {
		var received map[string]any
		text := `{"type": "vless", "server": "192.0.2.1", "port": 1, "tls": true, "network": "xhttp", "xhttp-opts": ` + given + `}`
		if err := json.Unmarshal([]byte(text), &received); err != nil {
			t.Fatal(err)
		}
		got, ok := cleanConnection(received)
		if !ok || !reflect.DeepEqual(got["xhttp-opts"], map[string]any{"path": "/x", "reuse-settings": want}) {
			t.Error(got)
		}
	}
}

func TestValuesThatWouldCrashOrOpenTheVPN(t *testing.T) {
	xhttp := `{"type": "vless", "server": "192.0.2.1", "port": 1, "tls": true, "network": "xhttp", "xhttp-opts": {"path": "/x", "reuse-settings": %s}}`
	wireguard := `{"type": "wireguard", "server": "192.0.2.1", "port": 1, "mtu": 1280, "amnezia-wg-option": %s}`
	for text, want := range map[string]bool{
		`{"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "none", "password": "x"}`:                    false,
		`{"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "rc4-md5", "password": "x"}`:                 false,
		`{"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "chacha20-ietf-poly1305", "password": "x"}`:  true,
		`{"type": "ss", "server": "192.0.2.1", "port": 1, "cipher": "2022-blake3-aes-128-gcm", "password": "x"}`: true,
		`{"type": "openvpn", "server": "192.0.2.1", "port": 1, "cipher": "none"}`:                                false,
		`{"type": "openvpn", "server": "192.0.2.1", "port": 1, "cipher": "AES-256-GCM", "mtu": 9e15}`:            false,
		fmt.Sprintf(xhttp, `{"max-connections": "1", "h-max-reusable-secs": "1800-3000"}`):                       true,
		fmt.Sprintf(xhttp, `{}`):                                    true,
		fmt.Sprintf(xhttp, `[]`):                                    false,
		fmt.Sprintf(xhttp, `{"max-connections": 1}`):                false,
		fmt.Sprintf(xhttp, `{"max-connections": "many"}`):           false,
		fmt.Sprintf(xhttp, `{"max-connections": "3-1"}`):            false,
		fmt.Sprintf(xhttp, `{"max-connections": "99999999999999"}`): false,
		fmt.Sprintf(xhttp, `{"download-settings": "1"}`):            false,
		`{"type": "vless", "server": "192.0.2.1", "port": 1, "tls": true, "reality-opts": {"support-x25519mlkem768": true}}`:  true,
		`{"type": "vless", "server": "192.0.2.1", "port": 1, "tls": true, "reality-opts": {"support-x25519mlkem768": "yes"}}`: false,
		fmt.Sprintf(wireguard, `{}`): true,
		fmt.Sprintf(wireguard, `[]`): false,
		fmt.Sprintf(wireguard, `{"jc": 4, "jmin": 10, "jmax": 50, "s1": 70, "s4": 12, "h1": "5-9", "i1": "<b 0xc7000000010><rc 8><t><r 100>"}`): true,
		fmt.Sprintf(wireguard, `{"jc": 1000000000000000000}`):        false,
		fmt.Sprintf(wireguard, `{"jc": -1}`):                         false,
		fmt.Sprintf(wireguard, `{"jc": "4"}`):                        false,
		fmt.Sprintf(wireguard, `{"jc": 4, "jmin": 50, "jmax": 10}`):  false,
		fmt.Sprintf(wireguard, `{"s1": 1e9}`):                        false,
		fmt.Sprintf(wireguard, `{"i1": "<r 99999999999999999999>"}`): false,
		fmt.Sprintf(wireguard, `{"i1": "<r 100000000>"}`):            false,
	} {
		var received map[string]any
		if err := json.Unmarshal([]byte(text), &received); err != nil {
			t.Fatal(text, err)
		}
		if _, got := cleanConnection(received); got != want {
			t.Errorf("%s: %v", text, got)
		}
	}
}

func TestDeadChoiceIsNotHiddenByAnotherServer(t *testing.T) {
	health := func(settings string) string {
		text, err := Build(strings.Replace(hubProfile, `"id": "VPN"`, `"id": "s2"`, 1), settings)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := parse(t.TempDir(), text)
		if err != nil {
			t.Fatal(err)
		}
		// s1 never answers; the DIRECT connection stands in for a living s2
		cfg.Proxies["s2/xray"] = cfg.Proxies["DIRECT"]
		tunnel.UpdateProxies(cfg.Proxies, cfg.Providers)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		for _, name := range []string{"s1/xray", "s2/xray"} {
			_, _ = cfg.Proxies[name].URLTest(ctx, checkURL, nil)
		}
		var out struct {
			Health string
			Delays map[string]int
		}
		if err := json.Unmarshal([]byte(Status()), &out); err != nil {
			t.Fatal(err)
		}
		return out.Health
	}
	if got := health(`{"server": "s1", "protocols": {"s1": "xray"}}`); got != "down" {
		t.Error(got)
	}
}

func TestProgramsOfAComputer(t *testing.T) {
	_, rules := built(t, `{"apps": ["chrome.exe", "Яндекс Музыка.exe", "a,b.exe"]}`)
	if want := []string{"PROCESS-NAME,chrome.exe,DIRECT", "PROCESS-NAME,Яндекс Музыка.exe,DIRECT", "MATCH,VPN", "MATCH,REJECT"}; !reflect.DeepEqual(rules, want) {
		t.Error(rules)
	}
	_, rules = built(t, `{"onlyApps": true, "apps": ["chrome.exe", "b.exe"]}`)
	if want := []string{"NOT,((OR,((PROCESS-NAME,chrome.exe),(PROCESS-NAME,b.exe)))),DIRECT", "MATCH,VPN", "MATCH,REJECT"}; !reflect.DeepEqual(rules, want) {
		t.Error(rules)
	}
	_, rules = built(t, `{"apps": ["/Applications/Firefox.app", "/Applications/Safari.app"]}`)
	if want := []string{`PROCESS-PATH-REGEX,^/Applications/Firefox\.app/,DIRECT`, `PROCESS-PATH-REGEX,^/Applications/Safari\.app/,DIRECT`,
		"PROCESS-NAME,com.apple.WebKit.Networking,DIRECT", "MATCH,VPN", "MATCH,REJECT"}; !reflect.DeepEqual(rules, want) {
		t.Error(rules)
	}
	if _, rules = built(t, `{"onlyApps": true}`); len(rules) != 2 {
		t.Error("nothing is marked, so everything uses the VPN:", rules)
	}
}

func TestProgramsOfLinux(t *testing.T) {
	_, rules := built(t, `{"apps": ["/", "/usr/", "/home/anna/", "/usr/bin/", "/usr/local/bin/", "/opt/chat/", "/usr/bin/chat"]}`)
	if want := []string{"PROCESS-PATH-REGEX,^/opt/chat/,DIRECT", "PROCESS-PATH,/usr/bin/chat,DIRECT", `PROCESS-PATH-REGEX,^/usr/bin/chat\s,DIRECT`,
		"MATCH,VPN", "MATCH,REJECT"}; !reflect.DeepEqual(rules, want) {
		t.Error(rules)
	}
}

func TestTheHubOfThisComputerReachesItsServersPastTheVPN(t *testing.T) {
	if _, rules := built(t, `{"hubs": ["https://hub.example.com"]}`); len(rules) != 2 {
		t.Error("the hub is somewhere else: ", rules)
	}
	_, rules := built(t, `{"hubs": ["https://hub.example.com", "http://127.0.0.1:20000"], "onlyApps": true, "apps": ["chrome.exe"]}`)
	if len(rules) != 4 || rules[0] != hubAtHome {
		t.Fatal(rules)
	}
	way := regexp.MustCompile(strings.TrimSuffix(strings.TrimPrefix(hubAtHome, "PROCESS-PATH-REGEX,"), ",DIRECT"))
	for path, want := range map[string]bool{
		`C:\Users\Юлия\AppData\Local\VPN Hub\Hub\program-0.36.0\python\python.exe`:                 true,
		"/Users/anna/Library/Application Support/VPN Hub/Hub/program-0.36.0/python/bin/python3.15": true,
		"/home/anna/.local/share/vpn-hub/hub/program-0.36.0/python/bin/python3.15":                 true,
		"/usr/bin/python3.15":                 false,
		`C:\Program Files\VPN Hub\vpnhub.exe`: false,
	} {
		if way.MatchString(path) != want {
			t.Error(path)
		}
	}
}

func TestDNSOfTheNetwork(t *testing.T) {
	report := `DNS configuration

resolver #1
  nameserver[0] : 172.19.0.2
  if_index : 20 (utun4)

DNS configuration (for scoped queries)

resolver #1
  nameserver[0] : 192.168.1.1
  nameserver[1] : fe80::1%en0
  nameserver[2] : 9.9.9.9
  if_index : 12 (en0)

resolver #2
  nameserver[0] : 10.0.0.1
  if_index : 13 (en1)
`
	if got := strings.Join(scopedDNS(report, "en0"), " "); got != "192.168.1.1 9.9.9.9" {
		t.Error(got)
	}
	if got := scopedDNS(report, "en7"); len(got) != 0 {
		t.Error(got)
	}
}

func TestAmneziaUsesTheSoundHalfOfTheCore(t *testing.T) {
	conn, ok := cleanConnection(map[string]any{
		"type": "wireguard", "server": "192.0.2.1", "port": 1.0, "ip": "10.8.0.2",
		"private-key": "6O5PJyCRzxH2AW2YJfVUDdJfTYYVcGbYQRIKNkjW00c=", "public-key": "6O5PJyCRzxH2AW2YJfVUDdJfTYYVcGbYQRIKNkjW00c=",
		"amnezia-wg-option": map[string]any{"s1": 86.0, "h1": "5-9", "i1": "<r 10>", "version": 2.0, "itime": 5.0, "j1": "<r 10>"},
	})
	if want := (map[string]any{"s1": 86.0, "h1": "5-9", "i1": "<r 10>", "version": 3}); !ok || !reflect.DeepEqual(conn["amnezia-wg-option"], want) {
		t.Fatal(ok, conn)
	}
	conn["name"] = "x"
	proxy, err := adapter.ParseProxy(conn)
	if err != nil {
		t.Fatal(err)
	}
	_ = proxy.Close()
}

// The hub writes the interval as a number, a key or a list of a seller may have a range there.
func TestSparePortsOfHysteria(t *testing.T) {
	for given, want := range map[any]any{30.0: "30", "30": "30", "10-60": "10-60", nil: nil} {
		received := map[string]any{"type": "hysteria2", "server": "203.0.113.5", "port": 443.0, "password": "p", "ports": "20000-20999"}
		if given != nil {
			received["hop-interval"] = given
		}
		conn, ok := cleanConnection(received)
		if !ok || conn["ports"] != "20000-20999" || conn["hop-interval"] != want {
			t.Fatal(given, conn, ok)
		}
		conn["name"] = "one"
		proxy, err := adapter.ParseProxy(conn)
		if err != nil {
			t.Fatal(given, err)
		}
		_ = proxy.Close()
	}
	for _, wrong := range []any{true, -1.0, "60-10", "soon"} {
		if conn, ok := cleanConnection(map[string]any{"type": "hysteria2", "hop-interval": wrong}); ok {
			t.Error(wrong, conn)
		}
	}
}
