package core

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/common/convert"
)

// A key of one server is always for the whole internet, so it is a city. The formats are agreed between the programs:
// https://github.com/XTLS/Xray-core/discussions/716 for vless:// and trojan://, https://v2.hysteria.network/docs/developers/URI-Scheme/,
// https://shadowsocks.org/doc/sip002.html, and vmess:// is what v2rayN has begun with.

const vision = "xtls-rprx-vision"

// keyTypes are the connections that come out of such keys, keySchemes how the keys begin.
const keyTypes, keySchemes = "vless trojan vmess ss hysteria2", "vless trojan vmess ss hysteria2 hy2"

func schemeOf(text string) string {
	scheme, _, found := strings.Cut(strings.TrimSpace(text), "://")
	if !found || len(scheme) > 20 {
		return ""
	}
	return strings.ToLower(scheme)
}

func isKey(text string) bool { return in(keySchemes, schemeOf(text)) }

// ReadLink understands one such key. Ignored are the parts that the app does without.
func ReadLink(text string) (own Own, ignored []string, err error) {
	noKey := func(part string) bool { return in("http https", schemeOf(part)) || schemeOf(part) == "" }
	if len(slices.DeleteFunc(strings.Fields(text), noKey)) > 1 {
		return own, nil, wrong("Здесь несколько ключей", "There are several keys here")
	}
	switch scheme := schemeOf(text); scheme {
	case "vless", "trojan":
		return readXray(scheme, text)
	case "vmess", "ss", "hysteria2", "hy2":
		return readOther(scheme, text)
	}
	return own, nil, wrong("Это не ключ", "This is not a key")
}

func brokenKey(scheme string) error {
	return wrong("Ключ "+scheme+":// испорчен. Скопируйте его ещё раз целиком", "The "+scheme+":// key is broken. Copy the whole key once more")
}

// splitKey cuts the name off, because people write anything into it.
func splitKey(text string) (key, name string) {
	key, name, _ = strings.Cut(strings.TrimSpace(text), "#")
	if plain, err := url.PathUnescape(name); err == nil {
		name = plain
	}
	return strings.Join(strings.Fields(key), ""), strings.TrimSpace(name)
}

// browserOf is the browser that a connection looks like. Chrome of the core is old, and Xray refuses the others since 26.9.8,
// see variants.go.
func browserOf(asked string) string {
	if asked = strings.ToLower(asked); slices.Contains(looks, asked) {
		return asked
	}
	return "firefox"
}

// readXray understands vless:// and trojan://, which differ in the secret only.
func readXray(scheme, text string) (own Own, ignored []string, err error) {
	broken := brokenKey(scheme)
	key, name := splitKey(text)
	link, err := url.Parse(key)
	if err != nil {
		return own, nil, broken
	}
	port, _ := strconv.ParseUint(link.Port(), 10, 16)
	user := link.User.Username()
	if port == 0 || !goodHost(link.Hostname()) || user == "" || scheme == "vless" && len(user) > 64 {
		return own, nil, broken
	}
	query := link.Query()
	get := func(key string) string { return strings.TrimSpace(query.Get(key)) }
	core := map[string]any{"type": scheme, "server": link.Hostname(), "port": float64(port), "udp": true, "tls": true}
	secret, site := "uuid", "servername"
	if scheme == "trojan" {
		secret, site = "password", "sni"
	}
	core[secret] = user
	set := func(key, value string) {
		if value != "" {
			core[key] = value
		}
	}
	set(site, get("sni"))
	core["client-fingerprint"] = browserOf(get("fp"))
	if list := get("alpn"); list != "" {
		core["alpn"] = toAny(strings.Split(list, ","))
	}
	if scheme == "vless" && get("encryption") != "none" {
		set("encryption", get("encryption"))
	}
	security := strings.ToLower(get("security"))
	if security == "" && scheme == "trojan" {
		security = "tls" // it has nothing else by itself
	}
	switch security {
	case "reality":
		public, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(get("pbk"), "="))
		if short, bad := hex.DecodeString(get("sid")); err != nil || bad != nil || len(public) != 32 || len(short) > 8 {
			return own, nil, broken
		}
		core["reality-opts"] = map[string]any{
			"public-key": strings.TrimRight(get("pbk"), "="), "short-id": get("sid"), "support-x25519mlkem768": true,
		}
	case "tls":
		set("fingerprint", get("pcs")) // the only certificate that is right
	default:
		return own, nil, wrong("В этом ключе нет шифрования (security), а без него сеть увидит всё, что вы открываете. Попросите ключ с Reality или TLS",
			"This key has no encryption (security), and the network would see everything you open. Ask for a key with Reality or TLS")
	}
	switch flow := get("flow"); {
	case flow == "" || scheme == "trojan":
	case flow == vision || flow == vision+"-udp443":
		core["flow"] = vision
	default:
		return own, nil, unknownPart(scheme, "flow", flow)
	}
	path, host := get("path"), get("host")
	if core[site] == nil {
		set(site, host)
	}
	switch kind := strings.ToLower(get("type")); kind {
	case "", "tcp", "raw":
		if head := strings.ToLower(get("headerType")); head != "" && head != "none" {
			return own, nil, unknownPart(scheme, "headerType", head)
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
		if scheme == "trojan" { // the core has it for VLESS only
			return own, nil, unknownPart(scheme, "type", kind)
		}
		options := map[string]any{"path": path, "reuse-settings": map[string]any{"max-connections": "1"}}
		if mode := get("mode"); mode != "" {
			options["mode"] = mode
		}
		if host != "" {
			options["host"] = host
		}
		core["network"], core["xhttp-opts"] = "xhttp", options
	default:
		return own, nil, unknownPart(scheme, "type", kind)
	}
	ignored = []string{}
	for _, key := range []string{"allowInsecure", "extra"} {
		if isSet(get(key)) {
			ignored = append(ignored, key)
		}
	}
	if own, err = ownCity(name, core); err != nil {
		return own, nil, broken
	}
	return own, ignored, nil
}

func isSet(value string) bool { return value != "" && value != "0" && value != "false" }

// readOther leaves the format to the core and looks at what it makes of the key.
func readOther(scheme, text string) (own Own, ignored []string, err error) {
	broken := brokenKey(scheme)
	key, name := splitKey(text)
	query := url.Values{}
	if _, asked, found := strings.Cut(key, "?"); found {
		query, _ = url.ParseQuery(asked)
	}
	if plugin := query.Get("plugin"); plugin != "" && scheme == "ss" {
		plugin, _, _ = strings.Cut(plugin, ";")
		return own, nil, unknownPart(scheme, "plugin", plugin)
	}
	if scheme == "ss" && !strings.Contains(key, "@") { // all of it is packed, and the core does not expect the = at the end
		key = strings.Replace(strings.TrimRight(key, "=/"), "=", "", 2)
	}
	found, err := convert.ConvertsV2Ray([]byte(key))
	if err != nil || len(found) != 1 {
		return own, nil, broken
	}
	core := found[0]
	if scheme == "vmess" {
		if name == "" {
			name, _ = core["name"].(string)
		}
		network, _ := core["network"].(string)
		if !in("tcp ws grpc h2 http", network) && network != "" {
			return own, nil, unknownPart(scheme, "net", network)
		}
	}
	if core["type"] == "hysteria2" {
		if ports := query.Get("mport"); ports != "" {
			core["ports"] = ports
		}
		if every := query.Get("mportHopInt"); every != "" {
			core["hop-interval"] = every
		}
		scheme = "hysteria2"
	}
	ignored = []string{}
	if core["skip-cert-verify"] == true {
		ignored = append(ignored, "allowInsecure")
	}
	if own, err = ownCity(name, core); err != nil {
		if plain := core["type"] == "vmess" && core["tls"] != true; plain || core["type"] == "ss" {
			return own, nil, wrong("В этом ключе старое или выключенное шифрование: "+fmt.Sprint(core["cipher"])+". Попросите ключ с современным, например aes-128-gcm",
				"This key has old encryption or none: "+fmt.Sprint(core["cipher"])+". Ask for a key with a modern one, such as aes-128-gcm")
		}
		return own, nil, broken
	}
	return own, ignored, nil
}

var errNoCity = fmt.Errorf("no such connection")

// ownCity makes a file for the whole internet out of a connection as the core has it. What the core does not take is an
// error: it would keep the whole VPN from starting.
func ownCity(name string, core map[string]any) (own Own, err error) {
	core = plainValues(core)
	if core["tls"] == true || core["type"] == "trojan" {
		look, _ := core["client-fingerprint"].(string)
		core["client-fingerprint"] = browserOf(look)
	}
	own = Own{Name: strings.TrimSpace(name), Networks: []string{everything}, Names: []string{}, DNS: []string{}}
	if own.Core, err = onlyKnown(core); err != nil {
		return Own{}, err
	}
	conn, ok := own.connection()
	if !ok {
		return Own{}, errNoCity
	}
	if own.protocol() != "wireguard" {
		conn["name"] = "try"
		proxy, err := adapter.ParseProxy(conn)
		if err != nil {
			return Own{}, errNoCity
		}
		_ = proxy.Close()
	}
	return own, nil
}

// onlyKnown leaves out what the app has no use for, before it is saved.
func onlyKnown(core map[string]any) (map[string]any, error) {
	known := map[string]bool{"type": true, "server": true, "port": true}
	kind, _ := core["type"].(string)
	for _, name := range strings.Fields(fields[kind]) {
		outer, _, _ := strings.Cut(name, ".")
		known[outer] = true
	}
	out := map[string]any{}
	for name, value := range core {
		if known[name] {
			out[name] = value
		}
	}
	if len(known) == 3 {
		return nil, errNoCity
	}
	return out, nil
}

// plainValues gives the values as JSON has them, the numbers as numbers, and nothing that is empty.
func plainValues(core map[string]any) map[string]any {
	text, _ := json.Marshal(core)
	out := map[string]any{}
	_ = json.Unmarshal(text, &out)
	for name, value := range out {
		text, isText := value.(string)
		if isText && text == "" {
			delete(out, name)
		} else if isText && in("port alterId", name) {
			number, err := strconv.ParseUint(text, 10, 16)
			if err != nil {
				delete(out, name)
				continue
			}
			out[name] = float64(number)
		}
	}
	// These may be a range, so they are texts here, and other programs write a single one as a number.
	asText := func(values map[string]any, names string) {
		for _, name := range strings.Fields(names) {
			if number, ok := values[name].(float64); ok {
				values[name] = strconv.FormatFloat(number, 'f', -1, 64)
			}
		}
	}
	asText(out, "ports hop-interval")
	if awg, ok := out["amnezia-wg-option"].(map[string]any); ok {
		asText(awg, "h1 h2 h3 h4 "+strings.Join(slices.Collect(maps.Values(awg3)), " "))
	}
	return out
}

func unknownPart(scheme, name, value string) error {
	if len(value) > 20 {
		value = value[:20] + "…"
	}
	return wrong("Такие ключи "+scheme+":// приложение не умеет: "+name+"="+value, "The app cannot use such "+scheme+":// keys: "+name+"="+value)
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
