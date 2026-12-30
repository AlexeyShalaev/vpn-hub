package core

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
)

var realityLink = "vless://" + someone + "@vpn.example.com:443?security=reality&pbk=" + realityKey + "&sid=10f897e2&sni=www.example.com&type=tcp"

func packed(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }

func TestKeysOfOtherProtocols(t *testing.T) {
	vmess := func(more string) string {
		return "vmess://" + packed(`{"v":"2","ps":"Дом","add":"vpn.example.com","port":"443","id":"`+someone+`","aid":"0"`+more+`}`)
	}
	for link, want := range map[string]map[string]any{
		"trojan://pass%20word@vpn.example.com:443?sni=www.example.com&fp=safari#Дом": {
			"type": "trojan", "password": "pass word", "sni": "www.example.com", "client-fingerprint": "safari", "network": "tcp", "reality-opts": nil,
		},
		"trojan://p@vpn.example.com:443?security=reality&pbk=" + realityKey + "&sid=10&sni=www.example.com&type=grpc&serviceName=x#Дом": {
			"reality-opts": map[string]any{"public-key": realityKey, "short-id": "10", "support-x25519mlkem768": true}, "network": "grpc",
			"client-fingerprint": "firefox",
		},
		"trojan://p@vpn.example.com:443?type=ws&path=/a&host=a.example#Дом": {
			"sni": "a.example", "ws-opts": map[string]any{"path": "/a", "headers": map[string]any{"Host": "a.example"}},
		},
		"ss://" + packed("chacha20-ietf-poly1305:secret") + "@203.0.113.5:8388#Дом": {
			"type": "ss", "cipher": "chacha20-ietf-poly1305", "password": "secret", "port": 8388.0, "server": "203.0.113.5",
		},
		"ss://2022-blake3-aes-128-gcm:" + strings.ReplaceAll(packed(strings.Repeat("k", 16)), "=", "%3D") + "@203.0.113.5:8388/#%D0%94%D0%BE%D0%BC": {
			"cipher": "2022-blake3-aes-128-gcm", "password": packed(strings.Repeat("k", 16)),
		},
		"ss://" + packed("aes-128-gcm:secret@203.0.113.5:8388") + "#Дом": {"cipher": "aes-128-gcm", "password": "secret"},
		"hysteria2://user:secret@vpn.example.com:443?sni=www.example.com&obfs=salamander&obfs-password=o&pinSHA256=" + strings.Repeat("ab", 32) + "#Дом": {
			"type": "hysteria2", "password": "user:secret", "obfs": "salamander", "obfs-password": "o", "fingerprint": strings.Repeat("ab", 32), "ports": nil,
		},
		"hy2://p@vpn.example.com:443?mport=443,20000-30000&mportHopInt=30#Дом": {"port": 443.0, "ports": "443,20000-30000", "hop-interval": "30"},
		"hysteria2://p@vpn.example.com:443,5000-6000#Дом":                      {"port": 443.0, "ports": "443,5000-6000"},
		vmess(`,"net":"ws","path":"/a","host":"a.example","tls":"tls","sni":"a.example"`): {
			"type": "vmess", "uuid": someone, "port": 443.0, "tls": true, "servername": "a.example", "network": "ws", "client-fingerprint": "firefox",
		},
		vmess(`,"net":"tcp","scy":"aes-128-gcm"`): {"cipher": "aes-128-gcm", "tls": false},
	} {
		own, ignored, err := ReadOwn("\n" + link + " ")
		if err != nil {
			t.Error(link, err)
			continue
		}
		if own.Name != "Дом" || !own.Whole() || len(ignored) > 0 {
			t.Error(link, own, ignored)
		}
		for key, value := range want {
			if !reflect.DeepEqual(own.Core[key], value) {
				t.Errorf("%s: %s is %v", link, key, own.Core[key])
			}
		}
		text, _ := json.Marshal(own) // the way through the settings
		var back Own
		if _ = json.Unmarshal(text, &back); !reflect.DeepEqual(back.Core, own.Core) {
			t.Errorf("%v became %v", own.Core, back.Core)
		}
		if _, err := Build(twoServers, asText(map[string]any{"server": "own-abcd", "own": []Own{withID(back, "own-abcd")}})); err != nil {
			t.Error(link, err)
		}
	}
	for link, word := range map[string]string{
		"trojan://p@vpn.example.com:443?type=xhttp":                                                 "type=xhttp",
		"trojan://p@vpn.example.com:443?security=none":                                              "шифрования",
		"trojan://vpn.example.com:443":                                                              "испорчен",
		"ss://" + packed("rc4-md5:secret") + "@203.0.113.5:8388":                                    "rc4-md5",
		"ss://" + packed("aes-128-gcm:secret") + "@203.0.113.5:8388?plugin=obfs-local%3Bobfs%3Dtls": "plugin=obfs-local",
		"ss://nonsense":                            "испорчен",
		vmess(`,"net":"kcp"`):                      "net=kcp",
		vmess(`,"net":"tcp","scy":"none"`):         "none",
		"vmess://nonsense":                         "испорчен",
		"hysteria2://p@vpn.example.com:0":          "испорчен",
		"hysteria2://p@vpn.example.com:443?obfs=x": "испорчен",
		"hy2://p@vpn.example.com:443?mport=9-1":    "испорчен",
	} {
		own, _, err := ReadOwn(link)
		if err == nil || !strings.Contains(textsOf(err)["ru"], word) || own.Core != nil {
			t.Error(link, own, err)
		}
	}
	if _, ignored, err := ReadOwn("hy2://p@vpn.example.com:443?insecure=1"); err != nil || !reflect.DeepEqual(ignored, []string{"allowInsecure"}) {
		t.Error(ignored, err)
	}
}

func withID(own Own, id string) Own {
	own.ID, own.On = id, true
	return own
}

// The person gets a list, whatever way it is written, and hears which servers were left out.
func TestListsOfServers(t *testing.T) {
	keys := "#profile-title: base64:" + packed("Мой VPN\nбыстрый") + "\n" + realityLink + "#Берлин\n" +
		"trojan://p@b.example.com:443#Берлин\n" + "tuic://x@c.example.com:443#Осло\n\nhttps://seller.example/help\n"
	file := "[Interface]\nPrivateKey = " + packed(strings.Repeat("a", 32)) + "\nAddress = 10.8.0.2/32\n[Peer]\nPublicKey = " +
		packed(strings.Repeat("b", 32)) + "\nEndpoint = 203.0.113.7:51820\nAllowedIPs = 0.0.0.0/0\n"
	clash := `
proxies:
  - {name: Берлин, type: trojan, server: b.example.com, port: 443, password: p, skip-cert-verify: false}
  - {name: Рига, type: wireguard, server: 203.0.113.7, port: 51820, ip: 10.8.0.2, private-key: ` + packed(strings.Repeat("a", 32)) +
		`, public-key: ` + packed(strings.Repeat("b", 32)) + `, amnezia-wg-option: {jc: 4, jmin: 40, jmax: 70, s1: 20, s2: 30, h1: 5, h2: 6, h3: 7, h4: 8}}
  - {name: Осло, type: tuic, server: c.example.com, port: 443}
  - {name: Рим, type: vless, server: c.example.com, port: 443, uuid: ` + someone + `}
proxy-groups: []
`
	xray := `[{"remarks": "Берлин", "outbounds": [{"protocol": "vless", "settings": {"vnext": [{"address": "vpn.example.com", "port": 443, "users": [{"id": "` +
		someone + `", "encryption": "none"}]}]}, "streamSettings": {"network": "tcp", "security": "tls", "tlsSettings": {"serverName": "www.example.com"}}}]},
		{"remarks": "Осло", "outbounds": [{"protocol": "loopback"}]},
		{"type": "amneziawg", "servers": [{"name": "Рига", "config": "` + base64.RawURLEncoding.EncodeToString([]byte(file)) + `"}]}]`
	for name, one := range map[string]struct{ text, title, names, left string }{
		"lines":       {keys, "Мой VPN", "Берлин|Берлин 2", "Осло"},
		"base64":      {packed(keys), "Мой VPN", "Берлин|Берлин 2", "Осло"},
		"Clash":       {clash, "", "Берлин|Рига", "Осло|Рим"},
		"Xray":        {xray, "", "Берлин|Рига", "Осло"},
		"AmneziaWG":   {"awg://" + base64.RawURLEncoding.EncodeToString([]byte(file)) + "#Рига\n" + realityLink + "#Берлин", "", "Рига|Берлин", ""},
		"one of them": {realityLink + "#Берлин\ntuic://x@c.example.com:443#Осло", "", "Берлин", "Осло"},
	} {
		var got ownList
		if err := json.Unmarshal([]byte(OwnFile(one.text)), &got); err != nil {
			t.Fatal(name, err)
		}
		names, left := []string{}, []string{}
		for _, own := range got.List {
			if names = append(names, own.Name); own.Item != own.Name || !own.Whole() {
				t.Error(name, own)
			}
			if _, ok := own.connection(); !ok {
				t.Error(name, "cannot be used:", own)
			}
		}
		for _, out := range got.Skipped {
			if left = append(left, out.Name); out.Why["ru"] == "" || out.Why["en"] == "" {
				t.Error(name, out)
			}
		}
		if got.Title != one.title || strings.Join(names, "|") != one.names || strings.Join(left, "|") != one.left {
			t.Errorf("%s: %q, %v, without %v", name, got.Title, names, got.Skipped)
		}
	}
	for text, word := range map[string]string{
		"<!doctype html><html>": "WireGuard", "tuic://x@c.example.com:443#Осло": "WireGuard", "hello": "WireGuard", "{}": "WireGuard",
	} {
		if got := OwnFile(text); !strings.Contains(got, `"error"`) || !strings.Contains(got, word) {
			t.Error(text, got)
		}
	}
	if got := OwnFile(" https://seller.example/sub/abc\n"); got != `{"link":"https://seller.example/sub/abc"}` {
		t.Error(got)
	}
}

func TestLoadList(t *testing.T) {
	body, code := "", http.StatusOK
	seller := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/short" {
			http.Redirect(w, r, "/sub/secret", http.StatusFound)
			return
		}
		if r.Header.Get("User-Agent") != "VPNHub/1" || r.URL.Path != "/sub/secret" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Profile-Title", "base64:"+packed("Мой VPN"))
		w.Header().Set("Subscription-Userinfo", "upload=100; download=900; total=10737418240; expire=1900000000")
		w.Header().Set("Support-Url", "https://seller.example/help")
		w.Header().Set("Profile-Web-Page-Url", "javascript:alert(1)")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	defer seller.Close()
	load := func(path string, own ...Own) (got struct {
		renewal
		Error map[string]string
	}) {
		t.Helper()
		text := LoadOwn(asText(map[string]any{"url": seller.URL + path, "own": own}))
		if err := json.Unmarshal([]byte(text), &got); err != nil {
			t.Fatal(text, err)
		}
		return got
	}
	if got := load("/sub/secret"); !strings.Contains(got.Error["ru"], "сертификат") {
		t.Error("a certificate that nobody knows:", got)
	}
	defer func() { loadPage = FetchHub }()
	loadPage = func(url, headers string) (*Answer, error) {
		client := seller.Client()
		client.CheckRedirect = noRedirect
		return ask(client, 5*time.Second, url, headers)
	}

	body = packed(realityLink + "#Берлин\ntrojan://p@b.example.com:443#Рига\n")
	got := load("/short")
	if got.Title != "Мой VPN" || got.Used != 1000 || got.Limit != 10737418240 || got.Expires != 1900000000 ||
		got.Support != "https://seller.example/help" || got.Site != "" || len(got.List) != 2 {
		t.Fatalf("%+v", got)
	}
	berlin, riga := withID(got.List[0], "own-berlin"), withID(got.List[1], "own-riga")
	berlin.Name = "Мой Берлин"

	// one key is new, the other server has another name, and a third one has come
	body = packed(strings.Replace(realityLink, "sid=10f897e2", "sid=aabb", 1) + "#Берлин\ntrojan://p@b.example.com:443#Латвия\nss://" +
		packed("aes-128-gcm:s") + "@203.0.113.5:1#Осло")
	got = load("/sub/secret", berlin, riga)
	if len(got.List) != 3 || len(got.Gone) > 0 || !reflect.DeepEqual(got.Changed, []string{"own-berlin"}) {
		t.Fatalf("%+v", got)
	}
	if now := got.Own[0]; now.Name != "Мой Берлин" || now.ID != "own-berlin" || !now.On || now.Core["reality-opts"].(map[string]any)["short-id"] != "aabb" {
		t.Error(now)
	}
	if now := got.Own[1]; now.Item != "Латвия" || now.Name != "Рига" {
		t.Error(now)
	}
	body = packed("trojan://p@b.example.com:443#Рига\n" + realityLink + "x#Осло") // Berlin is gone
	berlin = elsewhere(berlin)
	if got = load("/sub/secret", berlin, riga); !reflect.DeepEqual(got.Gone, []string{"own-berlin"}) ||
		!reflect.DeepEqual(got.Own[0].Core, berlin.Core) || len(got.Changed) > 0 {
		t.Errorf("%+v", got)
	}

	body = "<html>"
	if got := load("/sub/secret"); !strings.Contains(got.Error["ru"], "страница") {
		t.Error(got.Error)
	}
	if code = http.StatusForbidden; !strings.Contains(load("/sub/secret").Error["ru"], "403") {
		t.Error("the refusal is not told")
	}
	for link, word := range map[string]string{"http://seller.example/sub": "http://", "https://127.0.0.1:1/": "не открывается", "https://": "испорчена"} {
		if got := LoadOwn(asText(map[string]any{"url": link})); !strings.Contains(got, word) {
			t.Error(link, got)
		}
	}
}

func elsewhere(own Own) Own {
	own.Core = map[string]any{"type": "vless", "server": "old.example.com", "port": 443.0}
	return own
}

// A file of AmneziaWG 3.1 works with a server that hides the headers and adds tails of any length.
func TestAmnezia3AtWork(t *testing.T) {
	key, numbers := strings.Repeat("k", 32), "Jc = 3\nJmin = 10\nJmax = 50\nS1 = 30\nS2 = 40\nS3 = 20\nS4 = 12\nH1 = 1\nH2 = 2\nH3 = 3\nH4 = 4\n"
	server := strings.ToLower(strings.ReplaceAll(numbers, " ", "")) + "header_protection_key=" + hex.EncodeToString([]byte(key)) +
		"\ncontent_padding_addition=10-40\nrandom_trailers=1\n"
	place := openClusterWith(t, server, numbers+"HeaderProtectionKey = "+packed(key)+
		"\nContentPaddingAddition = 10-40\nRekeyAfterTime = 100 - 130\nRekeyTimeout = 0\nRandomTrailers = on\nDisableCookies = off\n")
	file := strings.Replace(place.file, "PersistentKeepalive = 25", "PersistentKeepalive = 22-30", 1)
	own := ownOf(t, file, "own-abcd")
	options := own.Core["amnezia-wg-option"].(map[string]any)
	if options["header-protection-key"] != packed(key) || options["rekey-after-time"] != "100-130" || options["random-trailers"] != true ||
		options["rekey-timeout"] != nil || options["disable-cookies"] != nil || own.Core["persistent-keepalive"] != 22.0 {
		t.Fatal(own.Core)
	}
	r := runOwn(t, map[string]any{"own": []Own{own}, "lan": true, "apps": []string{}})
	if got := r.open("10.66.0.5"); got != "inside 10.66.0.5" {
		t.Fatal("the address inside:", got)
	}
	if got := ownHealth(tunnel.Proxies())["own-abcd"]; got != "ok" {
		t.Error("health:", got)
	}
	if got := ProbeOwn(asText(own)); !strings.Contains(got, "ms") {
		t.Error("the check:", got)
	}
	inHex := strings.Replace(file, packed(key), hex.EncodeToString([]byte(key)), 1)
	inHex = strings.Replace(inHex, "[Interface]\n", "[Device]\nRandomTrailers = true\n[Interface]\n", 1)
	if again, ignored, err := ReadOwn(inHex); err != nil || asText(again.Core) != asText(own.Core) || !reflect.DeepEqual(ignored, []string{"PostUp"}) {
		t.Error(again.Core, ignored, err)
	}
	for from, to := range map[string]string{
		"RandomTrailers = on": "RandomTrailers = maybe", "ContentPaddingAddition = 10-40": "ContentPaddingAddition = 40-10",
		"S1 = 30": "S1 = 5", packed(key): packed("short"),
	} {
		if own, _, err := ReadOwn(strings.Replace(file, from, to, 1)); err == nil {
			t.Error(to, own.Core)
		}
	}
}

// Where every packet has a tail, a silent server is still noticed.
func TestSilentServerWithTails(t *testing.T) {
	way, start := &road{greeting: 178, tails: true}, time.Now().Add(-time.Minute)
	for second, want := range []int{1, 1, 1, 1, 1, 2, 2} {
		if way.sent(200, start.Add(time.Duration(second)*time.Second)); way.greets != want {
			t.Error("after", second, "seconds:", way.greets)
		}
	}
	way.heard = start
	if way.sent(100, start.Add(20*time.Second)); way.greets != 2 || way.health() != "ok" {
		t.Error(way.greets, way.health())
	}
	for second := 25; second < 40; second += 5 {
		way.sent(300, start.Add(time.Duration(second)*time.Second))
	}
	if way.health() != "down" {
		t.Error(way.greets, way.health())
	}
}
