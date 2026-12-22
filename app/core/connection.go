package core

import "strings"

// fields lists what a hub may set for each type of connection (see backend core_config.py). The core knows
// many more types and options: some open ports on the phone, lead into the home network, use files or do not
// encrypt at all. A connection of another type is skipped, an unknown option is dropped.
var fields = map[string]string{
	"wireguard": "ip private-key public-key pre-shared-key allowed-ips persistent-keepalive mtu udp " +
		"remote-dns-resolve dns amnezia-wg-option",
	"vless": "uuid flow udp tls servername client-fingerprint reality-opts.public-key reality-opts.short-id " +
		"network xhttp-opts.path xhttp-opts.mode",
	"hysteria2": "password sni fingerprint obfs obfs-password",
	"ss":        "cipher password udp",
	"openvpn": "proto cipher auth ca cert key tls-auth key-direction mtu udp " +
		"remote-dns-resolve dns",
}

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
	return out, true
}
