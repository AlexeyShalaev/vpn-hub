package core

import (
	"encoding/base64"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const someone = "6a2f4d0e-6d3b-4f0e-9c51-0d3f3a1f6c11"

var realityKey = base64.RawURLEncoding.EncodeToString([]byte("\x09" + strings.Repeat("\x00", 31)))

func TestReadLink(t *testing.T) {
	reality := "vless://" + someone + "@vpn.example.com:443?security=reality&pbk=" + realityKey + "&sid=10f897e2&sni=www.example.com&fp=safari"
	for link, want := range map[string]map[string]any{
		reality + "&type=tcp&flow=xtls-rprx-vision&encryption=none#%D0%94%D0%BE%D0%BC": {
			"network": "tcp", "flow": vision, "client-fingerprint": "safari", "servername": "www.example.com",
			"reality-opts": map[string]any{"public-key": realityKey, "short-id": "10f897e2", "support-x25519mlkem768": true},
		},
		strings.Replace(reality, "fp=safari", "fp=random&flow=xtls-rprx-vision-udp443", 1) + "#Дом": {
			"network": "tcp", "flow": vision, "client-fingerprint": "firefox",
		},
		reality + "&type=xhttp&path=%2Ffiles&mode=auto&host=a.example#100% Дом": {
			"network": "xhttp", "xhttp-opts": map[string]any{"path": "/files", "mode": "auto", "host": "a.example", "reuse-settings": map[string]any{"max-connections": "1"}},
		},
		"VLESS://" + someone + "@203.0.113.7:8443?security=tls&type=ws&path=/a&host=a.example&alpn=h2,http/1.1#Дом": {
			"network": "ws", "servername": "a.example", "alpn": []any{"h2", "http/1.1"},
			"ws-opts": map[string]any{"path": "/a", "headers": map[string]any{"Host": "a.example"}},
		},
		"vless://" + someone + "@203.0.113.7:8443?security=tls&sni=a.example&type=grpc&serviceName=x#Дом": {
			"network": "grpc", "grpc-opts": map[string]any{"grpc-service-name": "x"},
		},
	} {
		own, ignored, err := ReadOwn(" " + link + "\n")
		if err != nil {
			t.Error(link, err)
			continue
		}
		if !strings.HasSuffix(own.Name, "Дом") || !own.Whole() || len(ignored) > 0 {
			t.Error(link, own, ignored)
		}
		for key, value := range want {
			if !reflect.DeepEqual(own.Core[key], value) {
				t.Errorf("%s: %s is %v", link, key, own.Core[key])
			}
		}
		if _, ok := own.connection(); !ok {
			t.Error("this connection cannot be used:", own.Core)
		}
	}
	if _, ignored, err := ReadOwn(reality + "&allowInsecure=1&extra=%7B%7D"); err != nil || !reflect.DeepEqual(ignored, []string{"allowInsecure", "extra"}) {
		t.Error(ignored, err)
	}
	for link, word := range map[string]string{
		"vless://" + someone + "@203.0.113.7:443?type=tcp":       "шифрования",
		"vless://" + someone + "@203.0.113.7:443?security=none":  "шифрования",
		reality + "&type=kcp":                                    "type=kcp",
		reality + "&headerType=http":                             "headerType=http",
		reality + "&flow=xtls-rprx-direct":                       "flow=xtls-rprx-direct",
		reality + "&encryption=nonsense":                         "испорчен",
		reality + "\n" + reality:                                 "несколько",
		"vless://" + someone + "@203.0.113.7?security=tls":       "испорчен",
		"vless://203.0.113.7:443?security=tls":                   "испорчен",
		"vless://":                                               "испорчен",
		strings.Replace(reality, realityKey, realityKey[:20], 1): "испорчен",
		strings.Replace(reality, "10f897e2", "xyz", 1):           "испорчен",
	} {
		own, _, err := ReadOwn(link)
		var texts wrongFile
		if !errors.As(err, &texts) || !strings.Contains(texts[0], word) || own.Core != nil {
			t.Error(link, own, err)
		}
	}
}

func TestLinkAsTheCity(t *testing.T) {
	own, _, err := ReadOwn("vless://" + someone + "@vpn.example.com:443?security=reality&pbk=" + realityKey + "&sid=10f8&sni=www.example.com")
	if err != nil {
		t.Fatal(err)
	}
	own.ID, own.On = "own-abcd", true
	groups, rules := built(t, asText(map[string]any{"own": []Own{own}}))
	if groups["own-abcd"] != nil || strings.Contains(strings.Join(rules, " "), "own-") {
		t.Error("the automatic choice takes it:", groups, rules)
	}
	groups, _ = built(t, asText(map[string]any{"own": []Own{own}, "server": "own-abcd"}))
	if !reflect.DeepEqual(groups["VPN"], []string{"own-abcd"}) || !reflect.DeepEqual(groups["own-abcd"], []string{"own-abcd/vless"}) {
		t.Error("not the city:", groups)
	}
	text, err := Build(twoServers, asText(map[string]any{"own": []Own{own}, "server": "own-abcd"}))
	if err != nil || !strings.Contains(text, `"variants"`) {
		t.Error("it has no other settings to try", err)
	}
	groups, rules = built(t, asText(map[string]any{"own": []Own{own}, "ways": []Way{{Server: "own-abcd", Sites: []string{"site.example"}}}}))
	if !strings.Contains(strings.Join(rules, " "), "site.example") || !strings.Contains(strings.Join(rules, " "), "own-abcd") {
		t.Error("no way for a site:", groups, rules)
	}
	own.Networks = []string{"10.0.0.0/8"} // cannot come from a key
	if _, ok := own.connection(); ok {
		t.Error("a key of Xray for one network")
	}
}
