package cli

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/athome"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// The window does the same in lib/screens/copies.dart.

const recoveryKey = "VPNHUB_RECOVERY_KEY"

func copiesCommand() command {
	return command{
		name: "copies", args: "[on|off|now [<hub>]]", about: [2]string{"копии хаба на этом компьютере", "copies of a hub on this computer"},
		more: [2]string{
			"on каждый день сохраняет сюда копию хаба, который стоит на сервере: последние 14, пока открыто приложение. Для этого нужен пароль администратора от панели: команда спросит его сама, а в скрипте возьмёт из переменной VPNHUB_PANEL_PASSWORD. now сохраняет копию сейчас, off больше не сохраняет. Копии зашифрованы ключом восстановления. Поднять хаб из копии: vpnhub home take <файл> или vpnhub setup <адрес сервера> --copy <файл>.",
			"on saves a copy of a hub on a server here every day: the last 14, while the app is open. It takes the password of the panel of its administrator: the command asks for it itself, and in a script it takes it from the variable VPNHUB_PANEL_PASSWORD. now saves a copy at once, off saves no more of them. The copies are closed with the recovery key. To get a hub back from a copy: vpnhub home take <file> or vpnhub setup <address of a server> --copy <file>."},
		examples: []string{"vpnhub copies", "vpnhub copies on", "vpnhub copies now hub.example.com"}, run: (*cli).copies,
	}
}

func isHome(url string) bool { return strings.HasPrefix(url, "http://127.0.0.1:") }

// remote is what athome needs to talk to a hub in the name of this computer.
func remote(h *hub) athome.Remote {
	return athome.Remote{ID: h.ID, Name: h.Name, URL: h.URL, Token: h.Token}
}

func (c *cli) copies(args []string) error {
	if len(args) > 0 {
		does := map[string]string{"on": "allow", "off": "forbid", "now": "take"}[args[0]]
		if does == "" {
			return c.misused(c.tr("нужно on, off или now, например: vpnhub copies on", "on, off or now is needed, for example: vpnhub copies on"))
		}
		a, err := c.load()
		if err != nil {
			return err
		}
		if err := c.needHub(a); err != nil {
			return err
		}
		h, err := c.findHubHere(a, strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		if isHome(h.URL) {
			return c.failed("at_home", "этот хаб и так на этом компьютере, его копии он делает сам", "this hub is on this computer already, and it makes its copies itself")
		}
		ask := map[string]any{"do": does, "hub": remote(h), "language": c.tr("ru", "en")}
		if does == "allow" {
			password := ""
			if err := c.password(&password, "VPNHUB_PANEL_PASSWORD", "Ваш пароль от панели", "Your password of the panel"); err != nil {
				return err
			}
			ask["password"] = password
		}
		if err := c.atHome(ask, nil); err != nil {
			return err
		}
	}
	var kept athome.Copies
	if err := c.atHome(map[string]any{"do": "copies"}, &kept); err != nil {
		return err
	}
	if c.json {
		return c.print(kept)
	}
	if len(kept.Hubs) == 0 {
		c.say(c.tr("Копии не сохраняются. Включить: vpnhub copies on", "No copies are saved. To turn it on: vpnhub copies on"))
	}
	for _, one := range kept.Hubs {
		when := c.tr("копии ещё нет", "no copy yet")
		if one.At > 0 {
			when = c.tr("последняя копия ", "the last copy ") + time.Unix(one.At, 0).Format("2006-01-02 15:04")
		}
		c.say(plain(one.Name) + ": " + c.tr("каждый день, ", "every day, ") + when)
		if one.Trouble != nil {
			c.say("  " + c.words(one.Trouble.Title) + ". " + plain(c.words(one.Trouble.Text)))
		}
	}
	for _, one := range kept.Files {
		c.say(one.Path)
	}
	return nil
}

// homeEntry is the hub of this computer among those that are connected.
func (a *app) homeEntry() *hub {
	if i := slices.IndexFunc(a.Hubs, func(h *hub) bool { return isHome(h.URL) }); i >= 0 {
		return a.Hubs[i]
	}
	return nil
}

// takeHome moves a hub to this computer: from the server, or from the file of a copy.
func (c *cli) takeHome(what string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	ask := map[string]any{"do": "here", "language": c.tr("ru", "en")}
	var from *hub
	if strings.HasSuffix(strings.ToLower(what), ".vhb") {
		if ask["copy"], err = filepath.Abs(what); err != nil {
			return err
		}
	} else {
		if err := c.needHub(a); err != nil {
			return err
		}
		if from, err = c.findHubHere(a, what); err != nil {
			return err
		}
		if isHome(from.URL) {
			return c.failed("at_home", "этот хаб уже на этом компьютере", "this hub is on this computer already")
		}
		if err := c.sure("Хаб «"+from.Name+"» переедет на этот компьютер. Панель на сервере выключится, VPN продолжит работать. Перенести?",
			"The hub “"+from.Name+"” will move to this computer. The panel on the server turns off, the VPN goes on working. Move it?"); err != nil {
			return err
		}
		var own device
		if err := c.ask("device", nil, &own); err != nil {
			return err
		}
		password := ""
		if err := c.password(&password, "VPNHUB_PANEL_PASSWORD", "Ваш пароль от панели", "Your password of the panel"); err != nil {
			return err
		}
		ask["hub"], ask["password"], ask["name"] = remote(from), password, own.Name
	}
	key := ""
	if err := c.password(&key, recoveryKey, "Ключ восстановления хаба", "The recovery key of the hub"); err != nil {
		return err
	}
	ask["key"] = key
	err = c.atHome(ask, nil)
	if told := (*problem)(nil); errors.As(err, &told) && told.id == "taken" {
		if err := c.sure("На этом компьютере уже есть хаб. Тот, что переезжает, займёт его место, вместе с серверами и ключами. Продолжить?",
			"There is a hub on this computer already. The one that moves takes its place, with its servers and keys. Go on?"); err != nil {
			return err
		}
		ask["sure"] = true
		err = c.atHome(ask, nil)
	}
	if err != nil {
		return err
	}
	c.note(c.tr("Переношу. Это несколько минут, не закрывайте команду.", "Moving. It takes a few minutes, keep the command open."))
	state, err := c.follow(c.moving)
	if err != nil {
		return err
	}
	if from == nil {
		if known, err := c.rejoin(a, state.URL); err != nil {
			return err
		} else if !known {
			return c.startHome("start") // which connects this computer
		}
	} else if err := c.readdress(from, state.URL); err != nil {
		return err
	}
	return c.showHome()
}

func (c *cli) moving(now *setup.State) (*setup.Trouble, error) {
	return nil, c.atHome(map[string]any{"do": "moving"}, now)
}

// backFromHome returns the hub to the server that it came from.
func (c *cli) backFromHome() error {
	a, err := c.load()
	if err != nil {
		return err
	}
	h := a.homeEntry()
	if h == nil {
		return c.failed("no_hub", "этот компьютер не подключён к своему хабу: vpnhub home start", "this computer is not connected to its hub: vpnhub home start")
	}
	if err := c.sure("Хаб вернётся на сервер, а здесь выключится. Вернуть?", "The hub goes back to the server and turns off here. Move it back?"); err != nil {
		return err
	}
	password := ""
	if err := c.password(&password, "VPNHUB_PANEL_PASSWORD", "Ваш пароль от панели", "Your password of the panel"); err != nil {
		return err
	}
	if err := c.atHome(map[string]any{"do": "back", "hub": remote(h), "password": password, "language": c.tr("ru", "en")}, nil); err != nil {
		return err
	}
	state, err := c.follow(c.moving)
	if err != nil {
		return err
	}
	if err := c.readdress(h, state.URL); err != nil {
		return err
	}
	return c.showHome()
}

// moveHome puts the hub of this computer on a server. Run again, it goes on from the same place.
func (c *cli) moveHome(place string) error {
	var s athome.State
	if err := c.atHome(map[string]any{"do": "state"}, &s); err != nil {
		return err
	}
	on := s.Place != nil && s.Place.Host != "" && !s.Place.Back
	switch {
	case s.Stage == "none":
		return c.failed("no_hub", "хаба на этом компьютере нет", "there is no hub on this computer")
	case s.Place != nil && s.Place.To != "":
		return c.failed("moved", "хаб уже на сервере: "+s.Place.To, "the hub is on a server already: "+s.Place.To)
	}
	access, looked, err := c.inspect(place, false)
	if err != nil || c.has("--check") {
		return err
	}
	if on && !strings.EqualFold(s.Place.Host, access.Host) {
		return c.failed("leaving", "хаб уже переезжает на "+s.Place.Host+". Отменить: vpnhub home cancel", "the hub is moving to "+s.Place.Host+" already. To call it off: vpnhub home cancel")
	}
	url, sent := looked.Hub, looked.Sent
	if url == "" || !on || sent != s.Place.Sent { // it was not ready there when the command was stopped
		if err := c.mayStart(looked); err != nil {
			return err
		}
		if !on {
			if err := c.sure("Хаб переедет на "+access.Host+", а здесь выключится: с этой минуты и до конца переезда в нём ничего не изменить. VPN продолжит работать. Перенести?",
				"The hub will move to "+access.Host+" and turn off here: from now on and until the end nothing can be changed in it. The VPN goes on working. Move it?"); err != nil {
				return err
			}
		}
		begun := ""
		if on {
			begun = s.Place.Sent
		}
		state, err := c.sendCopy(access, looked, begun, nil)
		if err != nil {
			return err
		}
		url, sent = state.URL, state.Sent
	}
	if err := c.atHome(map[string]any{"do": "gone", "url": url, "sent": sent}, nil); err != nil {
		return err
	}
	c.say(c.tr("Хаб переехал. Панель: ", "The hub has moved. The panel: ") + url)
	a, err := c.load()
	if err != nil {
		return err
	}
	if h := a.homeEntry(); h != nil {
		return c.readdress(h, url)
	}
	return nil
}

// sendCopy puts a hub on a server with everything of the one here, or of a copy that extra tells about. sent is the name of
// what has been sent there already, or empty.
func (c *cli) sendCopy(access setup.Access, looked setup.Look, sent string, extra map[string]any) (state setup.State, err error) {
	look := func(now *setup.State) (*setup.Trouble, error) {
		return c.asked(map[string]any{"do": "state", "access": access}, now)
	}
	if looked.Begun && sent != "" && looked.Sent == sent { // the command was stopped, and the server has gone on or is ready
		if _, err := look(&state); err != nil {
			return state, err
		}
	}
	if !state.Running && !state.Done {
		wish := setup.Wish{Phone: c.flags["--phone"], Domain: c.flags["--domain"], Language: c.tr("ru", "en")}
		if err := c.agree(looked, &wish); err != nil {
			return state, err
		}
		ask := map[string]any{"do": "away", "access": access, "wish": &wish}
		for name, value := range extra {
			ask[name] = value
		}
		err := c.atHome(ask, &looked)
		if told := (*problem)(nil); errors.As(err, &told) && told.id == "login" {
			if err := c.login(&wish); err != nil {
				return state, err
			}
			err = c.atHome(ask, &looked)
		}
		if err != nil {
			return state, err
		}
		if !looked.Started {
			return state, c.failed("changed", "сервер изменился, пока вы отвечали. Запустите команду ещё раз", "the server has changed while you were answering. Run the command again")
		}
	}
	c.note(c.tr("Ставлю. Это 5–10 минут, команду можно прервать: работа на сервере продолжится.", "Installing. It takes 5–10 minutes, and you may stop the command: the work on the server goes on."))
	return c.follow(look)
}

// cancelHome calls a move off: the hub goes on where it was.
func (c *cli) cancelHome(args []string) error {
	var s athome.State
	if err := c.atHome(map[string]any{"do": "state"}, &s); err != nil {
		return err
	}
	if s.Place == nil || !s.Place.Comes && s.Place.Host == "" {
		return c.failed("no_move", "хаб никуда не переезжает", "the hub is not moving anywhere")
	}
	ask := map[string]any{"do": "stay", "language": c.tr("ru", "en")}
	a, err := c.load()
	if err != nil {
		return err
	}
	for _, h := range a.Hubs {
		if h.URL == s.Place.From || s.Place.Back && isHome(h.URL) {
			ask["hub"] = remote(h)
		}
	}
	comes, asked := s.Place.Comes, s.Place.Comes || s.Place.Back || len(args) > 0
	if len(args) > 0 && !comes && !s.Place.Back { // the server may be ready already, so it is asked
		access, _, err := c.inspect(args[0], false)
		if err != nil {
			return err
		}
		ask["access"] = access
	}
	if asked {
		err = c.atHome(ask, nil)
		told := (*problem)(nil)
		if err == nil {
			return c.stayed(a)
		}
		if !errors.As(err, &told) || slices.Contains([]string{"leaving", "elsewhere", "moved_already", "place"}, told.id) {
			return err
		}
		c.note(told.text)
	}
	switch host := s.Place.Host; {
	case comes:
		err = c.sure("Хаб на сервере может остаться выключенным: тогда включите его сами, в его панели. Отменить переезд?",
			"The hub on the server may stay off: turn it on yourself then, in its panel. Call the move off?")
	case asked:
		err = c.sure("Хаб на сервере "+host+", может быть, уже работает. Двум хабам нельзя управлять одними серверами. Включить хаб здесь?",
			"The hub on the server "+host+" may be at work already. Two hubs must not manage the same servers. Turn the hub on here?")
	default:
		err = c.sure("Сервер "+host+" никто не спросит, работает ли хаб уже там: для этого добавьте его адрес, vpnhub home cancel "+host+". Двум хабам нельзя управлять одними серверами. Включить хаб здесь?",
			"Nobody will ask the server "+host+" whether the hub works there already: add its address for that, vpnhub home cancel "+host+". Two hubs must not manage the same servers. Turn the hub on here?")
	}
	if err != nil {
		return err
	}
	ask["sure"] = true
	if err := c.atHome(ask, nil); err != nil {
		return err
	}
	return c.stayed(a)
}

// stayed shows where the hub is after all: the server may have told that it is there.
func (c *cli) stayed(a *app) error {
	var s athome.State
	if err := c.atHome(map[string]any{"do": "state"}, &s); err != nil {
		return err
	}
	if h := a.homeEntry(); h != nil && s.Place != nil && s.Place.To != "" {
		if err := c.readdress(h, s.Place.To); err != nil {
			return err
		}
	}
	return c.showHome()
}

// readdress leads this computer to the same hub at another place.
func (c *cli) readdress(h *hub, to string) error {
	err := c.edit(byItself, func(state map[string]any) {
		saved := client.HubIn(state, h.ID)
		if name := saved["name"]; name == hostOf(h.URL) || name == "На этом компьютере" || name == "On this computer" { // nobody has given it a name
			if saved["name"] = hostOf(to); isHome(to) {
				saved["name"] = c.tr("На этом компьютере", "On this computer")
			}
		}
		saved["url"] = to
	})
	if err != nil {
		return err
	}
	return c.ask("refresh", h.ID, nil)
}

// rejoin finds a connection of this computer that a hub from a copy knows.
func (c *cli) rejoin(a *app, to string) (bool, error) {
	for _, h := range a.Hubs {
		if profile, err := c.api(http.MethodGet, to+"/api/v1/client/profile", nil, h.Token); err == nil && profile["servers"] != nil {
			return true, c.readdress(h, to)
		}
	}
	return false, nil
}
