package core

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Tuning helps in networks where the usual settings of a connection do not work. Zero values change nothing.
type Tuning struct {
	MTU     int64  `json:"mtu"`     // the largest packet of WireGuard and OpenVPN
	Browser string `json:"browser"` // the browser that Xray looks like
	Up      int64  `json:"up"`      // the speed of the internet here in Mbit/s, for Hysteria2
	Down    int64  `json:"down"`
	Pick    *bool  `json:"pick"` // the app may try other values by itself, see variants.go; yes when absent
}

const (
	minMTU   = 1000
	maxMTU   = 1500 // of a network
	maxSpeed = 10000
)

// The others that the core knows are old and send no ML-KEM, and Xray refuses them since 26.9.8.
const browsers = "chrome firefox safari random"

// look is the browser that the person has chosen, empty for the usual one.
func (t Tuning) look() string {
	if in(browsers, t.Browser) {
		return t.Browser
	}
	return ""
}

// tune changes one connection. The Hub knows its server better, so a value never goes above the one it gave.
// A number out of range is left out: settings from a file must not stop the VPN, on a phone with 32 bits neither.
func (t Tuning) tune(conn map[string]any) {
	speed := func(name string, mbits int64) {
		if mbits > 0 && mbits <= maxSpeed {
			conn[name] = fmt.Sprint(mbits, " Mbps")
		}
	}
	switch conn["type"] {
	case "wireguard", "openvpn":
		if given, ok := conn["mtu"].(float64); t.MTU >= minMTU && (!ok || given > float64(t.MTU)) {
			conn["mtu"] = min(t.MTU, maxMTU)
		}
	case "vless", "trojan", "vmess":
		if look := t.look(); look != "" && conn["client-fingerprint"] != nil {
			conn["client-fingerprint"] = look
		}
	case "hysteria2":
		speed("up", t.Up)
		speed("down", t.Down)
	}
}

func in(words, word string) bool {
	for _, known := range strings.Fields(words) {
		if known == word {
			return true
		}
	}
	return false
}

// tuningOf leaves only the tuning in the settings, for a check of one connection.
func tuningOf(settingsJSON string) string {
	var t Tuning
	_ = json.Unmarshal([]byte(settingsJSON), &t) // without it the connection is checked as the Hub gave it
	text, _ := json.Marshal(t)
	return string(text)
}
