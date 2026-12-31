package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/athome"
	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// The window does the same in lib/screens/setup.dart.

func setupCommand() command {
	return command{
		name: "setup", args: "[<user>@]<address>[:<port>]", flags: []string{"--check", "--key", "--phone", "--domain", "--name", "--copy", "--yes"}, about: [2]string{"поставить свой хаб на сервер", "put a hub of your own on a server"},
		more: [2]string{
			"Нужен новый сервер с Ubuntu или Debian и доступ из письма хостера. Команда проверит его, поставит Docker, хаб и VPN, получит сертификат и подключит этот компьютер. На сервере это занимает 5–10 минут и идёт само: если прервать команду и запустить её снова, она продолжит с того же места. --check только проверяет и ничего не меняет. --key — файл ключа вместо пароля. --phone — ваш номер, это логин в панель. --domain — свой домен, без него панель откроется по адресу сервера. --name — название сервера. --copy поднимает хаб из файла копии: с людьми, серверами и ключами, вместо нового VPN; понадобится ключ восстановления, в скрипте это переменная VPNHUB_RECOVERY_KEY. --yes соглашается со всем, о чём команда спросила бы. Пароли она спрашивает сама, а в скриптах берёт из переменных VPNHUB_SERVER_PASSWORD (от сервера или файла ключа) и VPNHUB_PANEL_PASSWORD (новый, для панели).",
			"It takes a new server with Ubuntu or Debian and the access from the letter of the hosting company. The command checks it, installs Docker, the hub and a VPN, gets a certificate and connects this computer. On the server that takes 5–10 minutes and goes on by itself: stop the command, run it again, and it continues from the same place. --check only looks and changes nothing. --key is the file of a key instead of a password. --phone is your number, the login of the panel. --domain is a domain of your own, without it the panel opens at the address of the server. --name is the name of the server. --copy brings a hub back from the file of a copy, with its people, servers and keys instead of a new VPN; it takes the recovery key, in a script that is the variable VPNHUB_RECOVERY_KEY. --yes agrees to everything the command would ask. It asks for the passwords itself, and in scripts it takes them from the variables VPNHUB_SERVER_PASSWORD (of the server or of the file with the key) and VPNHUB_PANEL_PASSWORD (a new one, for the panel)."},
		examples: []string{"vpnhub setup 203.0.113.7", "vpnhub setup ubuntu@203.0.113.7 --key ~/.ssh/id_ed25519", "vpnhub setup 203.0.113.7 --check", "vpnhub setup 203.0.113.7 --copy 2026-12-31.vhb"}, run: (*cli).setup,
	}
}

// Tests replace them.
var doSetup, lookAgain = setup.Do, 3 * time.Second

func (c *cli) setup(args []string) error {
	if len(args) == 0 {
		return c.misused(c.tr("нужен адрес сервера: vpnhub setup 203.0.113.7", "the address of the server is needed: vpnhub setup 203.0.113.7"))
	}
	if err := c.nothingMore(args[1:]); err != nil {
		return err
	}
	access, looked, err := c.inspect(args[0], false)
	if err != nil || c.has("--check") {
		return err
	}
	if err := c.mayStart(looked); err != nil {
		return err
	}
	if c.has("--copy") {
		return c.setupFromCopy(access, looked)
	}
	going := false
	if looked.Begun { // the command was stopped, and the server has gone on or is ready
		var now setup.State
		if _, err := c.asked(map[string]any{"do": "state", "access": access}, &now); err != nil {
			return err
		}
		going = now.Running || now.Done
	}
	wish := setup.Wish{Phone: c.flags["--phone"], Domain: c.flags["--domain"], Name: c.flags["--name"], Language: c.tr("ru", "en")}
	if !going {
		if err := c.begin(access, looked, &wish); err != nil {
			return err
		}
	}
	c.note(c.tr("Ставлю. Это 5–10 минут, команду можно прервать: работа на сервере продолжится.", "Installing. It takes 5–10 minutes, and you may stop the command: the work on the server goes on."))
	state, err := c.follow(func(now *setup.State) (*setup.Trouble, error) {
		return c.asked(map[string]any{"do": "state", "access": access}, now)
	})
	if err != nil {
		return err
	}
	c.say(c.tr("Панель: ", "The panel: ") + state.URL)
	if !c.json {
		c.say(c.tr("Ключ восстановления: ", "The recovery key: ") + state.Key + "\n" + c.tr("Сохраните его: с ним и с копией хаб поднимается на любом сервере.", "Keep it: with it and a copy the hub can be set up on any server."))
	}
	if wish.Password == "" { // the first run has asked for it, and that one is gone
		c.say(c.tr("Осталось подключить этот компьютер: ", "This computer has to be connected yet: ") + "vpnhub connect " + state.URL)
		return nil
	}
	var own device
	if err := c.ask("device", nil, &own); err != nil {
		return err
	}
	h, err := c.pair(state.URL, map[string]string{"phone": wish.Phone, "password": wish.Password}, own, "")
	if err != nil {
		return err
	}
	if err := c.addHub(h); err != nil {
		return err
	}
	if err := c.waitKeys(h["id"].(string)); err != nil {
		return err
	}
	mine := athome.Remote{ID: h["id"].(string), Name: hostOf(state.URL), URL: state.URL, Token: h["token"].(string)}
	if c.atHome(map[string]any{"do": "allow", "hub": mine, "password": wish.Password, "language": wish.Language}, nil) == nil {
		c.say(c.tr("Копия хаба будет каждый день сохраняться на этот компьютер. Выключить: vpnhub copies off", "A copy of the hub will be saved on this computer every day. To turn that off: vpnhub copies off"))
	}
	return nil
}

func (c *cli) mayStart(looked setup.Look) error {
	if looked.Hub != "" {
		return c.failed("hub_is_there", "подключиться к этому хабу: vpnhub connect "+looked.Hub, "to connect to that hub: vpnhub connect "+looked.Hub)
	}
	if !looked.Ready {
		return c.failed("server_unfit", "на этот сервер хаб не поставить", "a hub cannot be put on this server")
	}
	return nil
}

func (c *cli) setupFromCopy(access setup.Access, looked setup.Look) error {
	file, err := filepath.Abs(c.flags["--copy"])
	if err != nil {
		return err
	}
	key := ""
	if err := c.password(&key, recoveryKey, "Ключ восстановления хаба", "The recovery key of the hub"); err != nil {
		return err
	}
	var opened struct{ Sent string }
	if err := c.atHome(map[string]any{"do": "opens", "copy": file, "key": key}, &opened); err != nil {
		return err
	}
	state, err := c.sendCopy(access, looked, opened.Sent, map[string]any{"copy": file, "key": key})
	if err != nil {
		return err
	}
	c.say(c.tr("Панель: ", "The panel: ") + state.URL)
	a, err := c.load()
	if err != nil {
		return err
	}
	if known, err := c.rejoin(a, state.URL); err != nil || known {
		return err
	}
	c.say(c.tr("Осталось подключить этот компьютер: ", "This computer has to be connected yet: ") + "vpnhub connect " + state.URL)
	return nil
}

// inspect comes in to a server and shows what the check has found there. home: the hub is on this computer.
func (c *cli) inspect(place string, home bool) (access setup.Access, looked setup.Look, err error) {
	access.Host = place
	if user, host, ok := strings.Cut(place, "@"); ok {
		access.User, access.Host = user, host
	}
	if host, port, err := net.SplitHostPort(access.Host); err == nil {
		access.Host = host
		if access.Port, err = strconv.Atoi(port); err != nil {
			return access, looked, c.misused(c.tr("непонятный порт: ", "what port is this: ") + port)
		}
	}
	what := &access.Password
	if file := c.flags["--key"]; file != "" {
		text, err := os.ReadFile(file)
		if err != nil {
			return access, looked, c.misused(c.tr("не удалось прочитать ключ: ", "could not read the key: ") + file)
		}
		access.Key, what = string(text), &access.Passphrase
		*what = c.Env("VPNHUB_SERVER_PASSWORD")
	} else if err := c.password(what, "VPNHUB_SERVER_PASSWORD", "Пароль от сервера", "The password of the server"); err != nil {
		return access, looked, err
	}

	c.note(c.tr("Проверяю сервер…", "Checking the server…"))
	looked, trouble, err := c.checkServer(&access, home)
	if trouble != nil && (trouble.ID == "key_locked" || trouble.ID == "wrong_passphrase") && c.Secret != nil && c.Reads {
		if err := c.password(what, "", "Пароль от ключа", "The password of the key"); err != nil {
			return access, looked, err
		}
		looked, trouble, err = c.checkServer(&access, home)
	}
	if trouble != nil && trouble.ID == "password_expired" && c.Secret != nil && c.Reads {
		c.note(c.words(trouble.Text))
		access.Fingerprint = trouble.Fingerprint
		fresh := ""
		if err := c.password(&fresh, "", "Новый пароль от сервера", "The new password of the server"); err != nil {
			return access, looked, err
		}
		if trouble, err = c.asked(map[string]any{"do": "renew", "access": access, "fresh": fresh}, &struct{}{}); err == nil && trouble == nil {
			access.Password = fresh
			looked, trouble, err = c.checkServer(&access, home)
		}
	}
	if err != nil {
		return access, looked, err
	}
	if trouble != nil {
		return access, looked, c.inWords(trouble)
	}
	if c.json && c.has("--check") {
		return access, looked, c.print(looked)
	}
	marks := map[string]string{"ok": "✓", "fix": "✓", "ask": "?", "stop": "✗"}
	for _, one := range looked.Findings {
		c.say(marks[one.Level] + " " + c.words(one.Title) + ". " + c.words(one.Text))
	}
	return access, looked, nil
}

// begin asks for everything that is needed and hands the work over to the server.
func (c *cli) begin(access setup.Access, looked setup.Look, wish *setup.Wish) error {
	if err := c.agree(looked, wish); err != nil {
		return err
	}
	if err := c.login(wish); err != nil {
		return err
	}
	if trouble, err := c.asked(map[string]any{"do": "start", "access": access, "wish": wish}, &looked); err != nil {
		return err
	} else if trouble != nil {
		return c.inWords(trouble)
	} else if !looked.Started {
		return c.failed("changed", "сервер изменился, пока вы отвечали. Запустите команду ещё раз", "the server has changed while you were answering. Run the command again")
	}
	return nil
}

// login asks for the phone and the password of the first administrator.
func (c *cli) login(wish *setup.Wish) error {
	if wish.Phone == "" {
		if !c.Reads {
			return c.misused(c.tr("нужен телефон, это логин в панель: --phone +79001234567", "a phone number is needed, it is the login of the panel: --phone +12025550123"))
		}
		c.note(c.tr("Придумайте вход в панель. Телефон — это логин, сообщений на него не приходит.", "Think of a login for the panel. The phone number is the login, nothing is sent to it."))
		_, _ = fmt.Fprint(c.Err, c.tr("Ваш телефон: ", "Your phone number: "))
		wish.Phone = c.answer()
	}
	return c.password(&wish.Password, "VPNHUB_PANEL_PASSWORD", "Новый пароль для панели", "A new password for the panel")
}

// agree asks about each thing that is done only with a yes.
func (c *cli) agree(looked setup.Look, wish *setup.Wish) error {
	for _, one := range looked.Findings {
		if one.Level == "ask" {
			if err := c.sure(one.Title.Ru+". "+one.Text.Ru+" Продолжить?", one.Title.En+". "+one.Text.En+" Go on?"); err != nil {
				return err
			}
			wish.Agreed = append(wish.Agreed, one.Agree)
		}
	}
	return nil
}

// follow shows the steps until the hub works.
func (c *cli) follow(look func(*setup.State) (*setup.Trouble, error)) (state setup.State, err error) {
	shown, lost := []string{}, 0
	for {
		state = setup.State{}
		trouble, err := look(&state)
		if err != nil {
			return state, err
		}
		if trouble != nil && state.Steps == nil { // the connection and not the work: that is told with the steps
			if lost++; lost == 10 || trouble.ID == "stranger" {
				return state, c.inWords(trouble)
			}
		} else {
			lost = 0
			for _, one := range state.Steps {
				if one.State == "ok" && !slices.Contains(shown, one.ID) {
					shown = append(shown, one.ID)
					c.note("✓ " + c.words(one.Title))
				}
			}
			if !state.Running {
				break
			}
		}
		time.Sleep(lookAgain)
	}
	if !state.Done {
		if state.Trouble == nil {
			return state, c.failed("unknown", "установка не закончилась", "the installation has not ended")
		}
		return state, c.inWords(state.Trouble)
	}
	return state, nil
}

// password takes a password from a variable, or from the person.
func (c *cli) password(into *string, variable, ru, en string) error {
	if variable != "" {
		if *into = c.Env(variable); *into != "" {
			return nil
		}
	}
	if !c.Reads || c.Secret == nil {
		return c.misused(c.tr(ru+": в скрипте он берётся из переменной ", en+": in a script it comes from the variable ") + variable)
	}
	_, _ = fmt.Fprint(c.Err, c.tr(ru, en)+": ")
	text, err := c.Secret()
	_, _ = fmt.Fprintln(c.Err)
	*into = strings.TrimSpace(text)
	return err
}

func (c *cli) checkServer(access *setup.Access, home bool) (setup.Look, *setup.Trouble, error) {
	var out setup.Look
	trouble, err := c.asked(map[string]any{"do": "look", "access": access, "home": home}, &out)
	access.Fingerprint = out.Fingerprint
	return out, trouble, err
}

// asked is what the window asks too. A trouble has words for the person.
func (c *cli) asked(ask map[string]any, into any) (*setup.Trouble, error) {
	text, err := json.Marshal(ask)
	if err != nil {
		return nil, err
	}
	said, err := doSetup(context.Background(), string(text))
	if err != nil {
		return nil, err
	}
	return heard(said, into)
}

// heard reads an answer of setup or of athome.
func heard(said string, into any) (*setup.Trouble, error) {
	var trouble struct{ Trouble *setup.Trouble }
	if err := json.Unmarshal([]byte(said), &trouble); err != nil {
		return nil, err
	}
	return trouble.Trouble, json.Unmarshal([]byte(said), into)
}

func (c *cli) words(w setup.Words) string { return c.tr(w.Ru, w.En) }

func (c *cli) inWords(t *setup.Trouble) error {
	text := c.words(t.Title) + ". " + c.words(t.Text)
	for i, one := range t.Steps {
		text += fmt.Sprintf("\n%d. %s", i+1, c.words(one))
	}
	if t.Said != "" {
		text += "\n" + plain(t.Said)
	}
	return &problem{failed, t.ID, text}
}
