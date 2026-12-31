package cli

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// The window does the same in lib/pairing.dart, lib/api.dart, lib/browser.dart and AppModel.add.

// invitation is what a link of the panel holds.
type invitation struct{ url, code string }

// invitationOf understands https://hub.example.com/pair#CODE and vpnhub://pair?url=…&code=….
func invitationOf(text string) (invitation, bool) {
	u, err := url.Parse(strings.TrimSpace(text))
	if err != nil {
		return invitation{}, false
	}
	if u.Scheme == "vpnhub" && u.Host == "pair" {
		places := hubAddresses(u.Query().Get("url"))
		if code := u.Query().Get("code"); code != "" && len(places) > 0 {
			return invitation{places[0], code}, true
		}
		return invitation{}, false
	}
	path, ok := strings.CutSuffix(strings.TrimSuffix(u.Path, "/"), "/pair")
	if !ok || !allowed(u) || u.Fragment == "" {
		return invitation{}, false
	}
	return invitation{u.Scheme + "://" + u.Host + path, u.Fragment}, true
}

// hubAddresses are the places where the hub may live: the site itself first, then the folders of the path.
func hubAddresses(text string) []string {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	u, err := url.Parse(text)
	if err != nil || !allowed(u) || u.User != nil || strings.ContainsAny(text, " \t") ||
		!strings.Contains(u.Hostname(), ".") && u.Hostname() != "localhost" {
		return nil
	}
	out := []string{u.Scheme + "://" + u.Host}
	for part := range strings.SplitSeq(u.Path, "/") {
		if part != "" {
			out = append(out, out[len(out)-1]+"/"+part)
		}
	}
	return out
}

// The keys of the VPN come over this connection. Plain http is only for a hub on this very computer.
func allowed(u *url.URL) bool {
	ip := net.ParseIP(u.Hostname())
	return u.Host != "" && (u.Scheme == "https" || u.Scheme == "http" && ip != nil && ip.IsLoopback())
}

var errNotAHub = errors.New("not a hub")

// api asks a hub. An error has a text for the person, but errNotAHub.
func (c *cli) api(method, address string, body any, token string) (map[string]any, error) {
	ask := client.WebRequest{Method: method, URL: address, Headers: map[string]string{
		"Accept": "application/json", "Accept-Language": c.tr("ru", "en"), "X-Requested-With": "vpnhub",
	}}
	if token != "" {
		ask.Headers["Authorization"] = "Bearer " + token
	}
	if body != nil {
		text, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		ask.Body, ask.Headers["Content-Type"] = string(text), "application/json"
	}
	answer, err := client.Web(ask)
	if errors.Is(err, client.ErrCertificate) {
		return nil, c.failed("certificate", "у хаба недействительный сертификат, подключаться опасно. Проверьте и дату на компьютере",
			"the hub has an invalid certificate, connecting is not safe. Check the date of the computer too")
	}
	if err != nil {
		return nil, c.failed("hub_offline", "хаб не отвечает. Проверьте адрес и интернет", "the hub does not answer. Check the address and your internet")
	}
	var got map[string]any
	isJSON := json.Unmarshal([]byte(answer.Body), &got) == nil && got != nil
	if isJSON && answer.Code >= 200 && answer.Code < 300 {
		return got, nil
	}
	if text, _ := got["message"].(string); text != "" {
		return nil, &problem{failed, "hub_refused", plain(text)}
	}
	if answer.Code >= 500 {
		return nil, c.failed("hub_offline", "хаб сейчас не работает. Попробуйте через пару минут", "the hub is not working right now. Try again in a few minutes")
	}
	return nil, errNotAHub
}

func (c *cli) connect(args []string) error {
	if len(args) == 0 {
		return c.misused(c.tr("нужна ссылка из панели или адрес хаба: vpnhub connect hub.example.com", "a link of the panel or the address of the hub is needed: vpnhub connect hub.example.com"))
	}
	if err := c.nothingMore(args[1:]); err != nil {
		return err
	}
	var own device
	if err := c.ask("device", nil, &own); err != nil { // before the code is spent
		return err
	}
	var h map[string]any
	from, linked := invitationOf(args[0])
	if linked {
		who, err := c.api(http.MethodPost, from.url+"/api/v1/client/pair/preview", map[string]string{"code": from.code}, "")
		if err != nil {
			return c.explained(err)
		}
		user, _ := who["userName"].(string)
		// a link can come from anybody
		about := c.tr("Хаб: ", "The hub: ") + hostOf(from.url) + c.tr("\nУчётная запись: ", "\nThe account: ") + plain(user)
		if !c.has("--yes") {
			if !c.Reads {
				return c.misused(c.tr("чтобы подключить без вопроса, добавьте --yes", "add --yes to connect without a question"))
			}
			c.note(about + c.tr("\nИнтернет этого компьютера пойдёт через его серверы. Подключайте, только если доверяете владельцу.", "\nThe internet of this computer will go through its servers. Connect it only if you trust its owner."))
			if !c.asks(c.tr("Подключить?", "Connect it?")) {
				return c.failed("refused", "не подключён", "not connected")
			}
		}
		if h, err = c.pair(from.url, map[string]string{"code": from.code}, own, user); err != nil {
			return err
		}
	} else {
		place, browser, err := c.findHub(args[0])
		if err != nil {
			return err
		}
		proof := map[string]string{"code": strings.TrimSpace(c.flags["--code"])}
		if proof["code"] == "" {
			if !c.Reads {
				return c.misused(c.tr("без вопросов хаб подключается по коду из панели: --code ABCD2345", "without questions a hub is connected with a code of the panel: --code ABCD2345"))
			}
			if browser && c.hasBrowser() {
				if proof, err = c.signIn(place, own); err != nil {
					return err
				}
			} else if proof["code"], err = c.codeFromPerson(); err != nil {
				return err
			}
		}
		if h, err = c.pair(place, proof, own, ""); err != nil {
			return err
		}
	}
	if err := c.addHub(h); err != nil {
		// or the hub would keep a device that nobody uses
		_, _ = c.api(http.MethodDelete, h["url"].(string)+"/api/v1/client/device", nil, h["token"].(string))
		return err
	}
	return c.waitKeys(h["id"].(string))
}

// explained turns errNotAHub into words.
func (c *cli) explained(err error) error {
	if errors.Is(err, errNotAHub) {
		return c.failed("not_a_hub", "по этому адресу нет VPN Hub или он старой версии. Нужна версия 0.18 или новее", "there is no VPN Hub at this address, or it is too old. Version 0.18 or newer is needed")
	}
	return err
}

func (c *cli) findHub(typed string) (place string, browser bool, err error) {
	places := hubAddresses(typed)
	if len(places) == 0 {
		return "", false, c.misused(c.tr("это не похоже на адрес хаба: ", "this does not look like the address of a hub: ") + typed)
	}
	err = errNotAHub
	for _, one := range places {
		info, e := c.api(http.MethodGet, one+"/api/v1/client/info", nil, "")
		if e == nil && info["app"] == "vpn-hub" {
			ways, _ := info["login"].([]any)
			return one, slices.Contains(ways, any("browser")), nil
		}
		if e != nil && !errors.Is(e, errNotAHub) && errors.Is(err, errNotAHub) {
			err = e
		}
	}
	return "", false, c.explained(err)
}

func (c *cli) codeFromPerson() (string, error) {
	c.note(c.tr("Возьмите код в панели: «Мой VPN» → «Добавить устройство» → «Приложение VPN Hub».", `Take the code in the panel: "My VPN" → "Add a device" → "VPN Hub app".`))
	_, _ = c.Err.Write([]byte(c.tr("Код: ", "The code: ")))
	code := strings.ReplaceAll(c.answer(), " ", "")
	if code == "" {
		return "", c.failed("refused", "без кода не подключить", "it cannot be connected without a code")
	}
	return code, nil
}

// hasBrowser is false over SSH: the browser would open in front of somebody else, or nowhere.
func (c *cli) hasBrowser() bool {
	if c.Env("SSH_CONNECTION") != "" || c.Env("SSH_TTY") != "" {
		return false
	}
	return runtime.GOOS != "linux" || c.Env("DISPLAY") != "" || c.Env("WAYLAND_DISPLAY") != ""
}

// Tests replace it.
var openURL = client.OpenURL

const signInLimit = 10 * time.Minute

// signIn opens the page of the hub in the browser. Its answer comes to the window, which hands it over to the service.
// The code in it works only together with the secret that never leaves this program.
func (c *cli) signIn(place string, own device) (map[string]string, error) {
	random := make([]byte, 32)
	_, _ = rand.Read(random)
	secret := base64.RawURLEncoding.EncodeToString(random)
	sum := sha256.Sum256([]byte(secret))
	page := place + "/connect#" + url.Values{
		"challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "name": {own.Name}, "platform": {platform()},
	}.Encode()
	link := ""
	if err := c.ask("awaitSignIn", nil, &link); err != nil { // from now on the window knows who waits
		return nil, err
	}
	c.note(c.tr("Открываем браузер. Войдите на странице хаба и нажмите «Подключить», здесь всё продолжится само.\nБез браузера — с кодом из панели: vpnhub connect ", "Opening the browser. Sign in on the page of the hub and press \"Connect\", it goes on here by itself.\nWithout a browser, with a code of the panel: vpnhub connect ") + hostOf(place) + " --code ABCD2345")
	go func() { _ = openURL(page) }() // Linux may come back only when the browser is closed
	for started := time.Now(); time.Since(started) < signInLimit; time.Sleep(time.Second) {
		if err := c.ask("awaitSignIn", nil, &link); err != nil {
			return nil, err
		}
		u, err := url.Parse(link)
		if link == "" || err != nil {
			continue
		}
		// a page that sends the person on to sign in at another hub must not get the code of that hub
		from, err := url.Parse(u.Query().Get("url"))
		here, _ := url.Parse(place)
		if err != nil || from.Scheme != here.Scheme || from.Host != here.Host {
			return nil, c.failed("another_hub", "панель открылась по другому адресу. Если это ваш хаб, подключите его по тому адресу", "the panel opened at another address. If it is your hub, connect it by that address")
		}
		if code := u.Query().Get("code"); code != "" {
			return map[string]string{"code": code, "verifier": secret}, nil
		}
	}
	return nil, c.failed("timeout", "вход в браузере не завершён за 10 минут", "the sign-in in the browser was not finished in 10 minutes")
}

func platform() string {
	if runtime.GOOS == "darwin" {
		return "mac"
	}
	return runtime.GOOS
}

// pair gives the hub as the state keeps it.
func (c *cli) pair(place string, proof map[string]string, own device, user string) (map[string]any, error) {
	body := map[string]string{"platform": platform(), "name": own.Name, "appVersion": own.Version, "osVersion": own.OS}
	for name, value := range proof {
		body[name] = value
	}
	way := "pair"
	if proof["password"] != "" {
		way = "login"
	}
	answer, err := c.api(http.MethodPost, place+"/api/v1/client/"+way, body, "")
	if err != nil {
		return nil, c.explained(err)
	}
	token, _ := answer["token"].(string)
	if token == "" {
		return nil, c.explained(errNotAHub)
	}
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	return map[string]any{
		"id": hex.EncodeToString(id), "url": place, "name": hostOf(place), "token": token, "user": user,
		"hubSites": true, "server": "", "protocols": map[string]any{}, "order": []any{}, "skipped": []any{}, "through": "",
		"protocolOrder": map[string]any{}, "protocolSkipped": map[string]any{},
	}, nil
}

func hostOf(place string) string {
	u, err := url.Parse(place)
	if err != nil {
		return place
	}
	return u.Host
}

// addHub saves the new hub in the place of an older connection to the same one, whose choices it takes over. A VPN
// that is on stays with its hub: the new one has no keys yet.
func (c *cli) addHub(h map[string]any) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	older := []*hub{}
	for _, old := range a.Hubs {
		if old.URL == h["url"] || slices.Contains(old.addresses, h["url"].(string)) {
			older = append(older, old)
		}
	}
	inUse := func(old *hub) bool { return old.ID == a.status.Hub }
	busy := a.State != "off" && !slices.ContainsFunc(older, inUse)
	err = c.change(func(state map[string]any) {
		if len(older) > 0 {
			before := client.HubIn(state, older[0].ID)
			for _, what := range []string{"name", "heard", "server", "protocols", "protocolOrder", "protocolSkipped", "order", "skipped", "through", "hubSites"} {
				if value, ok := before[what]; ok {
					h[what] = value
				}
			}
		} else if len(a.Hubs) == 0 && a.chosen() != nil { // the own server stays the chosen one
			h["server"] = a.chosen().ID
		}
		list, _ := state["hubs"].([]any)
		list = slices.DeleteFunc(slices.Clone(list), func(one any) bool {
			old, _ := one.(map[string]any)
			return slices.ContainsFunc(older, func(gone *hub) bool { return gone.ID == old["id"] })
		})
		state["hubs"] = append(list, h)
		if active, _ := state["active"].(string); !busy || active == "" {
			state["active"] = h["id"]
		}
		if state["lists"] == nil { // what a new window starts with, see AppModel
			state["lists"], state["ruApps"] = []string{"banks", "gov", "ru"}, true
		}
	})
	if err != nil {
		return err
	}
	if a.State != "off" && slices.ContainsFunc(older, inUse) {
		_ = c.ask("stop", "wait", nil)
	}
	for _, old := range older {
		if !old.revoked {
			_, _ = c.api(http.MethodDelete, old.at+"/api/v1/client/device", nil, old.Token) // whatever comes of it, here it is gone
		}
		_ = c.ask("forget", old.ID, nil)
	}
	return nil
}

// Tests have no time for it.
var askKeys, keysLimit = 3 * time.Second, 2 * time.Minute

// waitKeys waits until the hub has made keys for this computer. That takes from seconds to a minute.
func (c *cli) waitKeys(id string) error {
	c.note(c.tr("Хаб подключён и создаёт ключи для этого компьютера…", "The hub is connected and creates keys for this computer…"))
	h := &hub{}
	for started := time.Now(); ; time.Sleep(askKeys) {
		if err := c.ask("refresh", id, nil); err != nil {
			return err
		}
		a, err := c.load()
		if err != nil {
			return err
		}
		if h = a.hub(id); h == nil {
			return c.failed("removed", "хаб отключили", "the hub was disconnected")
		}
		preparing := slices.ContainsFunc(h.servers, func(s *server) bool { return s.State == "preparing" })
		if h.servers != nil && !preparing || time.Since(started) > keysLimit {
			break
		}
	}
	type one struct {
		cityJSON
		Ready bool `json:"ready"`
	}
	all, ready := []one{}, []string{}
	for _, s := range h.servers {
		all = append(all, one{*cityOf(s), s.ready()})
		if s.ready() {
			ready = append(ready, s.Name)
		}
	}
	if c.json {
		return c.print(map[string]any{"hub": hubOf(h), "cities": all})
	}
	switch {
	case len(ready) > 0:
		c.say(c.tr("Готово. Города: ", "Done. The cities: ") + strings.Join(ready, ", ") + c.tr(". Включить VPN: vpnhub on", ". To turn the VPN on: vpnhub on"))
	case len(all) == 0:
		c.say(c.tr("Хаб подключён, но городов пока нет. Попросите владельца открыть доступ, они появятся сами", "The hub is connected, but there are no cities yet. Ask its owner for access, they will appear by themselves"))
	default:
		c.say(c.tr("Хаб подключён, но готовых городов пока нет. Что с ними: vpnhub cities", "The hub is connected, but no city is ready yet. To see why: vpnhub cities"))
	}
	return nil
}
