package core

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
)

const longestKey = 1 << 20 // bytes of a key, and of what is packed in it

// amneziaKey finds the file of WireGuard or AmneziaWG in a key of the program AmneziaVPN: vpn:// and packed JSON. The
// settings of Xray come out as a vless:// key. The rest
// of the key, also a password of the server, is not kept.
func amneziaKey(text string) (file, name string, err error) {
	key := struct {
		Containers       []map[string]json.RawMessage
		DefaultContainer string
		Description      string
		DNS1, DNS2       string
		UserName         string
		Password         string
		APIConfig        json.RawMessage `json:"api_config"`
		APIKey           string          `json:"api_key"`
	}{}
	if !json.Valid(unpackKey(text)) || json.Unmarshal(unpackKey(text), &key) != nil {
		return "", "", wrong("Ключ vpn:// испорчен. Скопируйте его ещё раз целиком", "The vpn:// key is broken. Copy the whole key once more")
	}
	kind := func(container map[string]json.RawMessage) (name string) {
		_ = json.Unmarshal(container["container"], &name)
		return name
	}
	slices.SortStableFunc(key.Containers, func(a, b map[string]json.RawMessage) int { // the one that was used goes first
		first := func(c map[string]json.RawMessage) int {
			if kind(c) == key.DefaultContainer {
				return 0
			}
			return 1
		}
		return first(a) - first(b)
	})
	others := false
	for _, container := range key.Containers {
		for _, protocol := range slices.Sorted(maps.Keys(container)) {
			var settings struct {
				Last string `json:"last_config"`
			}
			if json.Unmarshal(container[protocol], &settings) != nil || settings.Last == "" {
				continue
			}
			var last struct{ Config string }
			if in("awg wireguard", protocol) && json.Unmarshal([]byte(settings.Last), &last) == nil && last.Config != "" {
				return strings.NewReplacer("$PRIMARY_DNS", key.DNS1, "$SECONDARY_DNS", key.DNS2).Replace(last.Config), key.Description, nil
			}
			if link := xrayLink(settings.Last); protocol == "xray" && link != "" {
				return link, key.Description, nil
			}
			others = true
		}
	}
	switch {
	case others:
		return "", "", wrong("В этом ключе нет AmneziaWG, WireGuard и Xray, а другие протоколы Amnezia приложение пока не добавляет. Создайте в AmneziaVPN ключ для AmneziaWG",
			"This key has no AmneziaWG, WireGuard or Xray, and the app does not take the other protocols of Amnezia yet. Make a key for AmneziaWG in AmneziaVPN")
	case len(key.APIConfig) > 0 || key.APIKey != "":
		return "", "", wrong("Это ключ подписки Amnezia, он работает только в самой программе AmneziaVPN", "This is a key of an Amnezia subscription, it works only in AmneziaVPN itself")
	case key.UserName != "" || key.Password != "":
		return "", "", wrong("Это ключ с полным доступом к серверу, готового подключения в нём нет. Создайте в AmneziaVPN ключ для одного подключения: «Поделиться», протокол AmneziaWG",
			"This key gives full access to a server and has no connection in it. Make a key for one connection in AmneziaVPN: Share, protocol AmneziaWG")
	}
	return "", "", wrong("В этом ключе нет подключения. Создайте в AmneziaVPN ключ для AmneziaWG", "This key has no connection in it. Make a key for AmneziaWG in AmneziaVPN")
}

// unpackKey gives the JSON of a key: base64 of the length in four bytes and a zlib stream, or of the JSON itself.
func unpackKey(text string) []byte {
	text = strings.Join(strings.Fields(text), "")[len("vpn://"):]
	if len(text) > longestKey {
		return nil
	}
	text = strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimRight(text, "="))
	packed, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || len(packed) < 4 {
		return nil
	}
	stream, err := zlib.NewReader(bytes.NewReader(packed[4:]))
	if err != nil {
		return packed
	}
	plain, err := io.ReadAll(io.LimitReader(stream, longestKey+1))
	if err != nil || len(plain) > longestKey {
		return nil
	}
	return plain
}
