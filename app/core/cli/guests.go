package cli

import (
	"crypto/rand"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The window does the same in lib/screens/guests.dart, and core/guests.go lets them in.

const guestsPort = 11090 // the same as in lib/guests.dart

// guest is a device at home that has come to the door lately.
type guest struct {
	Card string `json:"card"`
	At   string `json:"at"`
	In   bool   `json:"in"`
}

type guestsNow struct {
	State string // open, busy, elsewhere, alone
	At    string
	Came  []guest
}

func guestsCommand() command {
	return command{
		name: "guests", args: "[on|off|password|new-password|here|let <address> [<name>]|forget <name>]",
		about: [2]string{"раздать VPN приставке, телевизору или гостю без приложения", "share the VPN with a console, a television or a guest without the app"},
		more: [2]string{
			"На устройстве в той же домашней сети укажите прокси: адрес и порт из этой команды, имя vpnhub и пароль. password показывает его, new-password меняет. Если для пароля там нет места, подключитесь без него: устройство появится в списке, и let пустит его по адресу. forget закрывает ему вход. Работает, пока на компьютере включён VPN, и только в сети, где раздачу включили; here разрешает её и в этой. Игры по сети идут мимо прокси.",
			"Set a proxy on a device in the same home network: the address and the port from this command, the name vpnhub and the password. password shows it, new-password changes it. When there is no place for a password, connect without one: the device appears in the list, and let opens the door for its address. forget closes it again. It works while the VPN of this computer is on, and only in the network where it was turned on; here allows it in this one too. Games over the network do not use a proxy."},
		examples: []string{"vpnhub guests on", "vpnhub guests password", "vpnhub guests let 192.168.1.35 PlayStation", "vpnhub guests forget PlayStation"}, run: (*cli).guests,
	}
}

func guestsIn(state map[string]any) map[string]any {
	guests, _ := state["guests"].(map[string]any)
	if guests == nil {
		guests = map[string]any{}
		state["guests"] = guests
	}
	if password, _ := guests["password"].(string); password == "" {
		guests["password"] = easyPassword()
	}
	if whole(guests["port"]) == 0 {
		guests["port"] = guestsPort
	}
	return guests
}

// easyPassword is typed with the buttons of a console: ten signs that nobody takes for others.
func easyPassword() string {
	const signs = "abcdefghjkmnpqrstuvwxyz23456789"
	out := ""
	for len(out) < 10 {
		var one [1]byte
		_, _ = rand.Read(one[:])
		if at := int(one[0]); at < len(signs)*8 {
			out += string(signs[at%len(signs)])
		}
	}
	return out
}

func (c *cli) guests(args []string) error {
	what, rest := "", []string{}
	if len(args) > 0 {
		what, rest = args[0], args[1:]
	}
	switch what {
	case "", yes, no, "new-password", "password", "here":
		if err := c.nothingMore(rest); err != nil {
			return err
		}
	case "let", "forget":
		if len(rest) == 0 {
			return c.misused(c.tr("не хватает устройства. Кто приходил, покажет vpnhub guests", "a device is missing. vpnhub guests shows who has come"))
		}
	default:
		return c.misused(c.tr("такого действия нет. Примеры: vpnhub help guests", "there is no such action. Examples: vpnhub help guests"))
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	switch what {
	case yes, no:
		err = c.edit(atOnce, func(state map[string]any) { guestsIn(state)["on"] = what == yes })
	case "new-password":
		err = c.edit(atOnce, func(state map[string]any) { guestsIn(state)["password"] = easyPassword() })
	case "password":
		if a.Guests.Password == "" {
			return c.failed("no_password", "пароля ещё нет. Включите раздачу: vpnhub guests on", "there is no password yet. Turn it on: vpnhub guests on")
		}
		if c.json {
			return c.print(map[string]any{"user": "vpnhub", "password": a.Guests.Password})
		}
		c.say(a.Guests.Password)
		return nil
	case "here":
		err = c.ask("guestsHere", nil, nil)
	case "let":
		err = c.letIn(a, rest[0], strings.Join(rest[1:], " "))
	case "forget":
		err = c.forgetGuest(a, strings.Join(rest, " "))
	}
	if err != nil {
		return err
	}
	if what != "" {
		if a, err = c.load(); err != nil {
			return err
		}
	}
	return c.showGuests(a)
}

func (c *cli) letIn(a *app, at, name string) error {
	came := []guest{}
	if a.Core.Guests != nil {
		came = a.Core.Guests.Came
	}
	i := slices.IndexFunc(came, func(one guest) bool { return one.At == at })
	if i < 0 {
		return c.failed("nobody_there", at+" не приходил. Подключитесь с этого устройства без пароля и повторите", at+" has not come. Connect from that device without a password and try again")
	}
	card := came[i].Card
	if card == "" {
		return c.failed("no_card", "система не говорит, что это за устройство. Нужен пароль: vpnhub guests password", "the system does not tell which device this is. It needs the password: vpnhub guests password")
	}
	if name == "" {
		name = at
	}
	return c.edit(atOnce, func(state map[string]any) {
		guests := guestsIn(state)
		guests["devices"] = append(devicesWithout(guests, func(one map[string]any) bool { return one["card"] == card }), map[string]any{"card": card, "name": name})
	})
}

func (c *cli) forgetGuest(a *app, name string) error {
	is := func(one map[string]any) bool {
		known, _ := one["name"].(string)
		return strings.EqualFold(known, name) || one["card"] == name
	}
	if !slices.ContainsFunc(a.Guests.Devices, func(one guestDevice) bool { return is(map[string]any{"name": one.Name, "card": one.Card}) }) {
		return c.failed("no_such_device", "такого устройства в списке нет", "there is no such device in the list")
	}
	return c.edit(atOnce, func(state map[string]any) {
		guests := guestsIn(state)
		guests["devices"] = devicesWithout(guests, is)
	})
}

func devicesWithout(guests map[string]any, leaves func(one map[string]any) bool) []any {
	all, _ := guests["devices"].([]any)
	return slices.DeleteFunc(slices.Clone(all), func(one any) bool {
		device, ok := one.(map[string]any)
		return !ok || leaves(device)
	})
}

func (c *cli) showGuests(a *app) error {
	port := a.Guests.Port
	if port == 0 {
		port = guestsPort
	}
	now := a.Core.Guests
	if now == nil || !a.Guests.On {
		now = &guestsNow{}
	}
	names := map[string]string{}
	for _, one := range a.Guests.Devices {
		names[one.Card] = one.Name
	}
	if c.json {
		var state, at *string
		if now.State != "" {
			state = &now.State
		}
		if now.At != "" {
			at = &now.At
		}
		return c.print(map[string]any{
			"on": a.Guests.On, "state": state, "address": at, "port": port, "user": "vpnhub",
			"devices": append([]guestDevice{}, a.Guests.Devices...), "came": append([]guest{}, now.Came...),
		})
	}
	if !a.Guests.On {
		c.say(c.tr("Раздача VPN выключена", "Sharing the VPN is off"))
		return nil
	}
	switch now.State {
	case "open":
		c.say(fmt.Sprintf(c.tr("%s, порт %d, имя vpnhub. Пароль: vpnhub guests password", "%s, port %d, the name is vpnhub. The password: vpnhub guests password"), now.At, port))
	case "busy":
		c.say(fmt.Sprintf(c.tr("Порт %d занят другой программой. Выберите другой: vpnhub settings guests-port %d", "Another program holds the port %d. Choose another one: vpnhub settings guests-port %d"), port, port+1))
	case "elsewhere":
		c.say(c.tr("Компьютер в другой сети, и здесь раздача закрыта. Разрешить и здесь: vpnhub guests here", "The computer is in another network, and sharing is closed here. To allow it here too: vpnhub guests here"))
	case "alone":
		c.say(c.tr("Компьютер не подключён к домашней сети", "The computer is not in a home network"))
	default:
		c.say(c.tr("Раздача начнётся, когда включится VPN", "Sharing begins when the VPN is on"))
	}
	for _, one := range a.Guests.Devices {
		c.say(c.tr("Без пароля: ", "Without a password: ") + one.Name)
	}
	for _, one := range now.Came {
		switch name, known := names[one.Card]; {
		case known:
			c.say(c.tr("Сейчас пользуется: ", "Uses it now: ") + name)
		case one.In:
			c.say(c.tr("Сейчас пользуется: ", "Uses it now: ") + one.At)
		default:
			c.say(fmt.Sprintf(c.tr("Просится без пароля: %[1]s. Пустить: vpnhub guests let %[1]s", "Asks to come in without a password: %[1]s. To let it in: vpnhub guests let %[1]s"), one.At))
		}
	}
	return nil
}

func guestSettings() []setting {
	return []setting{
		{
			name: "guests", about: [2]string{"раздавать VPN приставке, телевизору и гостям без приложения", "share the VPN with consoles, televisions and guests without the app"}, takes: atOnce, usual: no, may: []string{yes, no},
			get: func(state map[string]any) string {
				guests, _ := state["guests"].(map[string]any)
				on, _ := guests["on"].(bool)
				return word(on)
			},
			set: func(_ *cli, state map[string]any, value string) { guestsIn(state)["on"] = value == yes },
		},
		portOf("guests-port", "guests", guestsPort, atOnce, guestsIn, "порт для них", "the port for them"),
	}
}

func portOf(name, key string, usually int, takes takes, in func(state map[string]any) map[string]any, ru, en string) setting {
	return setting{
		name: name, about: [2]string{ru, en}, takes: takes, usual: strconv.Itoa(usually),
		hint: [2]string{"число от 1024 до 65535", "a number from 1024 to 65535"},
		get: func(state map[string]any) string {
			part, _ := state[key].(map[string]any)
			if n := whole(part["port"]); n > 0 {
				return strconv.Itoa(n)
			}
			return strconv.Itoa(usually)
		},
		clean: func(_ *cli, value string) (string, bool) {
			n, err := strconv.Atoi(value)
			return strconv.Itoa(n), err == nil && n >= 1024 && n <= 65535
		},
		set: func(_ *cli, state map[string]any, value string) { in(state)["port"], _ = strconv.Atoi(value) },
	}
}
