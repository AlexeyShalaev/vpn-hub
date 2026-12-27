package core

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/metacubex/mihomo/adapter"
)

// A key of Xray, vless://, is always for the whole internet, so it is a city. The format is agreed between the programs:
// https://github.com/XTLS/Xray-core/discussions/716

const vision = "xtls-rprx-vision"

// ReadLink understands one such key. Ignored are the parts that the app does without.
func ReadLink(text string) (own Own, ignored []string, err error) {
	if len(strings.Fields(text)) > 1 && strings.Count(strings.ToLower(text), "vless://") > 1 {
		return own, nil, wrong("Здесь несколько ключей. Добавляйте по одному", "There are several keys here. Add them one by one")
	}
	broken := wrong("Ключ vless:// испорчен. Скопируйте его ещё раз целиком", "The vless:// key is broken. Copy the whole key once more")
	text, name, _ := strings.Cut(strings.TrimSpace(text), "#") // people write anything into the name
	link, err := url.Parse(strings.Join(strings.Fields(text), ""))
	if err != nil {
		return own, nil, broken
	}
	port, _ := strconv.ParseUint(link.Port(), 10, 16)
	user := link.User.Username()
	if port == 0 || !goodHost(link.Hostname()) || user == "" || len(user) > 64 {
		return own, nil, broken
	}
	if plain, err := url.PathUnescape(name); err == nil {
		name = plain
	}
	query := link.Query()
	get := func(key string) string { return strings.TrimSpace(query.Get(key)) }
	core := map[string]any{"type": "vless", "server": link.Hostname(), "port": float64(port), "uuid": user, "udp": true, "tls": true}
	set := func(key, value string) {
		if value != "" {
			core[key] = value
		}
	}
	set("servername", get("sni"))
	// Chrome of the core is old, and Xray refuses the others since 26.9.8, see variants.go
	if core["client-fingerprint"] = "firefox"; slices.Contains(looks, strings.ToLower(get("fp"))) {
		core["client-fingerprint"] = strings.ToLower(get("fp"))
	}
	if list := get("alpn"); list != "" {
		core["alpn"] = toAny(strings.Split(list, ","))
	}
	if get("encryption") != "none" {
		set("encryption", get("encryption"))
	}
	switch strings.ToLower(get("security")) {
	case "reality":
		public, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(get("pbk"), "="))
		if short, bad := hex.DecodeString(get("sid")); err != nil || bad != nil || len(public) != 32 || len(short) > 8 {
			return own, nil, broken
		}
		core["reality-opts"] = map[string]any{
			"public-key": strings.TrimRight(get("pbk"), "="), "short-id": get("sid"), "support-x25519mlkem768": true,
		}
	case "tls":
	default:
		return own, nil, wrong("В этом ключе нет шифрования (security), а без него сеть увидит всё, что вы открываете. Попросите ключ с Reality или TLS",
			"This key has no encryption (security), and the network would see everything you open. Ask for a key with Reality or TLS")
	}
	switch flow := get("flow"); flow {
	case "":
	case vision, vision + "-udp443":
		core["flow"] = vision
	default:
		return own, nil, unknownPart("flow", flow)
	}
	path, host := get("path"), get("host")
	if core["servername"] == nil {
		set("servername", host)
	}
	switch kind := strings.ToLower(get("type")); kind {
	case "", "tcp", "raw":
		if head := strings.ToLower(get("headerType")); head != "" && head != "none" {
			return own, nil, unknownPart("headerType", head)
		}
		core["network"] = "tcp"
	case "ws", "httpupgrade":
		options := map[string]any{"path": path}
		if host != "" {
			options["headers"] = map[string]any{"Host": host}
		}
		if kind == "httpupgrade" {
			options["v2ray-http-upgrade"] = true
		}
		core["network"], core["ws-opts"] = "ws", options
	case "grpc":
		core["network"], core["grpc-opts"] = "grpc", map[string]any{"grpc-service-name": get("serviceName")}
	case "xhttp", "splithttp":
		options := map[string]any{"path": path, "reuse-settings": map[string]any{"max-connections": "1"}}
		if mode := get("mode"); mode != "" {
			options["mode"] = mode
		}
		if host != "" {
			options["host"] = host
		}
		core["network"], core["xhttp-opts"] = "xhttp", options
	default:
		return own, nil, unknownPart("type", kind)
	}
	ignored = []string{}
	for _, key := range []string{"allowInsecure", "extra"} {
		if value := get(key); value != "" && value != "0" && value != "false" {
			ignored = append(ignored, key)
		}
	}
	own = Own{Name: strings.TrimSpace(name), Networks: []string{everything}, Names: []string{}, DNS: []string{}, Core: core}
	conn, ok := own.connection()
	if ok {
		conn["name"] = "try" // what the core does not take would keep the whole VPN from starting
		proxy, err := adapter.ParseProxy(conn)
		if ok = err == nil; ok {
			_ = proxy.Close()
		}
	}
	if !ok {
		return Own{}, nil, broken
	}
	return own, ignored, nil
}

func unknownPart(name, value string) error {
	if len(value) > 20 {
		value = value[:20] + "…"
	}
	return wrong("Такие ключи vless:// приложение не умеет: "+name+"="+value, "The app cannot use such vless:// keys: "+name+"="+value)
}

func toAny(list []string) (out []any) {
	for _, one := range list {
		out = append(out, strings.TrimSpace(one))
	}
	return out
}

// xrayLink turns the settings of Xray in a key of AmneziaVPN into a vless:// key. It is empty when they are for something else.
func xrayLink(last string) string {
	type user struct{ ID, Flow, Encryption string }
	type opts struct{ Path, Host, Mode, ServiceName string }
	var settings struct {
		Outbounds []struct {
			Protocol string
			Settings struct {
				Vnext []struct {
					Address string
					Port    int
					Users   []user
				}
			}
			StreamSettings struct {
				Network, Security string
				RealitySettings   struct{ PublicKey, ShortID, ServerName, Fingerprint string }
				TLSSettings       struct{ ServerName, Fingerprint string }
				XHTTPSettings     opts
				WSSettings        opts
				GRPCSettings      opts
			}
		}
	}
	if json.Unmarshal([]byte(last), &settings) != nil {
		return ""
	}
	for _, out := range settings.Outbounds {
		if out.Protocol != "vless" || len(out.Settings.Vnext) == 0 || len(out.Settings.Vnext[0].Users) == 0 {
			continue
		}
		server, stream := out.Settings.Vnext[0], out.StreamSettings
		query := url.Values{}
		for key, value := range map[string]string{
			"type": stream.Network, "security": stream.Security, "flow": server.Users[0].Flow, "encryption": server.Users[0].Encryption,
			"pbk": stream.RealitySettings.PublicKey, "sid": stream.RealitySettings.ShortID,
			"sni": stream.RealitySettings.ServerName + stream.TLSSettings.ServerName, // only one of them is there
			"fp":  stream.RealitySettings.Fingerprint + stream.TLSSettings.Fingerprint,
		} {
			query.Set(key, value)
		}
		way := map[string]opts{"xhttp": stream.XHTTPSettings, "ws": stream.WSSettings, "grpc": stream.GRPCSettings}[stream.Network]
		for key, value := range map[string]string{"path": way.Path, "host": way.Host, "mode": way.Mode, "serviceName": way.ServiceName} {
			query.Set(key, value)
		}
		link := url.URL{
			Scheme: "vless", User: url.User(server.Users[0].ID), RawQuery: query.Encode(),
			Host: net.JoinHostPort(server.Address, fmt.Sprint(server.Port)),
		}
		return link.String()
	}
	return ""
}
