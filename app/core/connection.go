package core

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// fields lists what a hub may set for each type of connection (see backend core_config.py). The core knows
// many more types and options: some open ports on the phone, lead into the home network, use files or do not
// encrypt at all. A connection of another type is skipped, an unknown option is dropped.
var fields = map[string]string{
	"wireguard": "ip private-key public-key pre-shared-key allowed-ips persistent-keepalive mtu udp " +
		"remote-dns-resolve dns amnezia-wg-option",
	"vless":     "uuid flow servername encryption xhttp-opts.path xhttp-opts.mode xhttp-opts.reuse-settings xhttp-opts.host " + overTLS,
	"hysteria2": "password sni fingerprint obfs obfs-password ports hop-interval",
	"ss":        "cipher password udp",
	"openvpn": "proto cipher auth ca cert key tls-auth key-direction mtu udp " +
		"remote-dns-resolve dns",
	// only in the keys of the person, see own_link.go
	"trojan": "password sni " + overTLS,
	"vmess": "uuid alterId cipher servername ws-opts.max-early-data ws-opts.early-data-header-name h2-opts.path h2-opts.host " +
		"http-opts.path http-opts.headers " + overTLS,
}

const overTLS = "udp tls alpn client-fingerprint fingerprint reality-opts.public-key reality-opts.short-id " +
	"reality-opts.support-x25519mlkem768 network ws-opts.path ws-opts.headers ws-opts.v2ray-http-upgrade grpc-opts.grpc-service-name"

func cleanConnection(received map[string]any) (map[string]any, bool) {
	kind, _ := received["type"].(string)
	known, ok := fields[kind]
	if !ok {
		return nil, false
	}
	if kind == "vless" && received["tls"] != true {
		return nil, false // without TLS nothing in it is encrypted
	}
	out := map[string]any{}
	for _, name := range strings.Fields("type server port " + known) {
		outer, inner, nested := strings.Cut(name, ".")
		value, ok := received[outer]
		if !ok {
			continue
		}
		if !nested {
			out[outer] = value
			continue
		}
		from, _ := value.(map[string]any)
		if value, ok := from[inner]; ok {
			if out[outer] == nil {
				out[outer] = map[string]any{}
			}
			out[outer].(map[string]any)[inner] = value
		}
	}
	if seconds, ok := out["hop-interval"].(float64); ok { // the hub gives a number, a key may have a range
		out["hop-interval"] = strconv.FormatFloat(seconds, 'f', -1, 64)
	}
	if !sane(out) {
		return nil, false
	}
	if out["network"] == "xhttp" {
		opts, _ := out["xhttp-opts"].(map[string]any)
		if opts == nil {
			opts = map[string]any{}
			out["xhttp-opts"] = opts
		}
		if opts["reuse-settings"] == nil { // an older hub
			opts["reuse-settings"] = map[string]any{"max-connections": "1"}
		}
	}
	if kind == "hysteria2" {
		// or programs wait for each other: every one of them would try a silent server alone, for its whole time
		out["handshake-timeout"] = 5
	}
	if awg, ok := out["amnezia-wg-option"].(map[string]any); ok {
		// Speaks with servers of every version. The older half of the core loses each packet that is as long as a
		// greeting: with some servers a page then freezes for good.
		awg["version"] = 3
		for _, old := range []string{"j1", "j2", "j3", "itime"} { // the new half does not know them
			delete(awg, old)
		}
	}
	return out, true
}

// AEAD ciphers of Shadowsocks. The core also knows old ones that are easy to read, and "none".
var ciphers = regexp.MustCompile(`^(?i:(aes-(128|192|256)-gcm)|(chacha20-ietf-poly1305)|(2022-blake3-.+))$`)

// The numbers that a hub may set for the connections of XHTTP: "3" or "600-900".
var (
	reuse      = "max-concurrency max-connections c-max-reuse-times h-max-request-times h-max-reusable-secs"
	reuseRange = regexp.MustCompile(`^([0-9]{1,6})(?:-([0-9]{1,6}))?$`)
)

const headerSalt = 12 // bytes, HeaderCipherNonceSize of the core

// The size of random data inside a packet of AmneziaWG 2: <r 100>, <rc 10>, <rd 10>.
var randomSize = regexp.MustCompile(`<\s*[a-z]+\s+([0-9]+)\s*>`)

// awg3 are the lines that a file of AmneziaWG has since version 3, and how the core calls them. All but the key and the
// last two are a number or a range.
var awg3 = map[string]string{
	"HeaderProtectionKey": headerKey, "ContentPaddingAddition": "content-padding-addition",
	"RekeyAfterTime": "rekey-after-time", "RekeyTimeout": "rekey-timeout", "RejectAfterTime": "reject-after-time",
	"KeepaliveTimeout": "keepalive-timeout", "MaxHandshakeAttempts": "max-handshake-attempts",
	"RandomTrailers": "random-trailers", "DisableCookies": "disable-cookies",
}

const headerKey, awg3Switches = "header-protection-key", "random-trailers disable-cookies"

var awg3Range = regexp.MustCompile(`^([0-9]{1,5})(?:-([0-9]{1,5}))?$`)

// saneRange tells whether it is a number, or two with the smaller one first, and gives that one.
func saneRange(pattern *regexp.Regexp, value any) (low int, ok bool) {
	text, _ := value.(string)
	numbers := pattern.FindStringSubmatch(text)
	if numbers == nil {
		return 0, false
	}
	low, _ = strconv.Atoi(numbers[1])
	high, err := strconv.Atoi(numbers[2])
	return low, err != nil || low <= high
}

// The ports that a connection of Hysteria2 changes: 443,20000-30000.
var portList = regexp.MustCompile(`^[0-9]{1,5}(-[0-9]{1,5})?(,[0-9]{1,5}(-[0-9]{1,5})?){0,31}$`)

func sanePorts(value any) bool {
	text, _ := value.(string)
	if !portList.MatchString(text) {
		return false
	}
	for _, part := range strings.Split(text, ",") {
		first, last, _ := strings.Cut(part, "-")
		low, err := strconv.ParseUint(first, 10, 16)
		if high, bad := strconv.ParseUint(last, 10, 16); err != nil || low == 0 || last != "" && (bad != nil || high < low) {
			return false
		}
	}
	return true
}

// sane stops values that would crash the core or leave the traffic open. The core meets most of them only when
// the connection starts, and a crash there would come back after every restart.
func sane(conn map[string]any) bool {
	within := func(value any, low, high float64) bool {
		n, ok := value.(float64)
		return value == nil || (ok && n >= low && n <= high)
	}
	if !within(conn["mtu"], 576, 1500) || !within(conn["persistent-keepalive"], 0, 65535) {
		return false
	}
	switch cipher, _ := conn["cipher"].(string); conn["type"] {
	case "ss":
		if !ciphers.MatchString(cipher) {
			return false
		}
	case "openvpn":
		if cipher == "" || strings.EqualFold(cipher, "none") {
			return false
		}
	case "vmess": // it encrypts by itself, but the person may have switched that off
		if conn["tls"] != true && !in("auto aes-128-gcm chacha20-poly1305", strings.ToLower(cipher)) || !within(conn["alterId"], 0, 65535) {
			return false
		}
	case "hysteria2":
		if conn["ports"] != nil && !sanePorts(conn["ports"]) {
			return false
		}
		if _, ok := saneRange(reuseRange, conn["hop-interval"]); conn["hop-interval"] != nil && !ok {
			return false
		}
	}
	if opts, _ := conn["reality-opts"].(map[string]any); opts["support-x25519mlkem768"] != nil {
		if _, ok := opts["support-x25519mlkem768"].(bool); !ok {
			return false
		}
	}
	if opts, _ := conn["xhttp-opts"].(map[string]any); opts["reuse-settings"] != nil {
		settings, ok := opts["reuse-settings"].(map[string]any)
		if !ok {
			return false
		}
		for name, value := range settings {
			if _, ok := saneRange(reuseRange, value); !ok || !in(reuse, name) {
				return false
			}
		}
	}
	options, given := conn["amnezia-wg-option"]
	if !given {
		return true
	}
	awg, ok := options.(map[string]any)
	if !ok {
		return false
	}
	for name, value := range awg {
		switch {
		case name == "jc":
			ok = within(value, 0, 128)
		case name == "jmin" || name == "jmax" || (len(name) == 2 && name[0] == 's'):
			ok = within(value, 0, 1500)
		case len(name) == 2 && strings.Contains("hij", name[:1]):
			text, isText := value.(string)
			ok = isText && len(text) < 16<<10
			for _, size := range randomSize.FindAllStringSubmatch(text, -1) {
				n, err := strconv.Atoi(size[1])
				ok = ok && err == nil && n <= 1500
			}
		case name == headerKey:
			ok = keyFits(value)
			for _, padding := range []string{"s1", "s2", "s3", "s4"} { // it takes a part of them
				size, _ := awg[padding].(float64)
				ok = ok && size >= headerSalt
			}
		case in(awg3Switches, name):
			_, ok = value.(bool)
		case slices.Contains(slices.Collect(maps.Values(awg3)), name):
			_, ok = saneRange(awg3Range, value)
		default: // "version" and "itime"
			ok = within(value, 0, 1<<31)
		}
		if !ok {
			return false
		}
	}
	low, _ := awg["jmin"].(float64)
	high, _ := awg["jmax"].(float64)
	return low <= high
}
