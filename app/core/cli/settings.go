package cli

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// takes says who has to hear about a change.
type takes int

const (
	byItself takes = iota // the service or the window looks at it when it is needed
	atOnce                // the running VPN takes it without a new connection
	again                 // the VPN connects again
)

// setting is one of the switches and fields of the window. What it is called here never changes: scripts use it.
type setting struct {
	name  string
	about [2]string
	takes takes
	usual string
	may   []string // the values; or nothing, and then hint says what they look like
	hint  [2]string
	get   func(state map[string]any) string
	set   func(c *cli, state map[string]any, value string)
	clean func(c *cli, value string) (string, bool) // for those with a hint
}

const (
	yes   = "on"
	no    = "off"
	usual = "usual" // as it was before anybody touched it
)

func word(on bool) string {
	if on {
		return yes
	}
	return no
}

// yesNo is a switch that the window saves under this key.
func yesNo(name, key string, usually bool, takes takes, ru, en string) setting {
	return setting{
		name: name, about: [2]string{ru, en}, takes: takes, usual: word(usually), may: []string{yes, no},
		get: func(state map[string]any) string {
			if on, known := state[key].(bool); known {
				return word(on)
			}
			return word(usually)
		},
		set: func(_ *cli, state map[string]any, value string) { state[key] = value == yes },
	}
}

// readyList is a switch for one of the lists that go past the VPN.
func readyList(name, id, ru, en string) setting {
	lists := func(state map[string]any) []string {
		if state["lists"] == nil {
			return []string{"banks", "gov", "ru"} // like _usualLists in lib/model.dart
		}
		return texts(state["lists"])
	}
	return setting{
		name: name, about: [2]string{ru, en}, takes: again, usual: yes, may: []string{yes, no},
		get: func(state map[string]any) string { return word(slices.Contains(lists(state), id)) },
		set: func(_ *cli, state map[string]any, value string) {
			next := slices.DeleteFunc(slices.Clone(lists(state)), func(one string) bool { return one == id })
			if value == yes {
				next = append(next, id)
			}
			state["lists"] = next
		},
	}
}

// number is saved as 0 when nobody has chosen one.
func number(name, key string, low, high int, takes takes, ru, en string) setting {
	return setting{
		name: name, about: [2]string{ru, en}, takes: takes, usual: usual,
		hint: [2]string{fmt.Sprintf("число от %d до %d", low, high), fmt.Sprintf("a number from %d to %d", low, high)},
		get: func(state map[string]any) string {
			if n := whole(state[key]); n >= low && n <= high {
				return strconv.Itoa(n)
			}
			return usual
		},
		clean: func(_ *cli, value string) (string, bool) {
			n, err := strconv.Atoi(value)
			return strconv.Itoa(n), err == nil && n >= low && n <= high
		},
		set: func(_ *cli, state map[string]any, value string) {
			n, _ := strconv.Atoi(value) // "usual" is 0
			state[key] = n
		},
	}
}

// oneOf keeps a word, and nothing for the usual one.
func oneOf(name, key, usually, saved string, takes takes, may []string, ru, en string) setting {
	return setting{
		name: name, about: [2]string{ru, en}, takes: takes, usual: usually, may: may,
		get: func(state map[string]any) string {
			if text, _ := state[key].(string); slices.Contains(may, text) {
				return text
			}
			return usually
		},
		set: func(_ *cli, state map[string]any, value string) {
			if value == usually {
				value = saved
			}
			state[key] = value
		},
	}
}

func proxyIn(state map[string]any) map[string]any {
	proxy, _ := state["proxy"].(map[string]any)
	if proxy == nil {
		proxy = map[string]any{}
		state["proxy"] = proxy
	}
	if password, _ := proxy["password"].(string); password == "" {
		proxy["password"] = rand.Text()[:20]
	}
	if whole(proxy["port"]) == 0 {
		proxy["port"] = usualPort
	}
	return proxy
}

// settings are in the order of the window. TestTheTerminalKnowsEveryChoiceOfTheWindow compares them with lib/model.dart.
func settings() []setting {
	hotkey := "ctrl+alt+v"
	if system == "windows" {
		hotkey = "ctrl+alt+shift+v"
	}
	return []setting{
		yesNo("autostart", "autoStart", true, byItself, "включать VPN вместе с компьютером, если он был включён", "turn the VPN on with the computer when it was on before"),
		yesNo("lock", "lock", false, byItself, "без VPN интернета нет: пока он включён, но не работает, программы не выходят в интернет", "no internet without the VPN: while it is on and does not work, no program gets out"),
		yesNo("home-network", "lan", true, again, "принтер, телевизор и роутер доступны при включённом VPN", "the printer, the television and the router stay reachable while the VPN is on"),
		yesNo("block-ads", "noAds", false, atOnce, "закрывать рекламу и слежку", "close advertising and tracking"),
		yesNo("block-fraud", "fraud", true, atOnce, "закрывать сайты мошенников, если у хаба есть их список", "close sites of fraud when the hub has the list"),
		yesNo("only-chosen", "onlySites", false, again, "через VPN идут только сайты из vpnhub only, остальные напрямую", "only the sites of vpnhub only use the VPN, all others go direct"),
		yesNo("only-programs", "onlyApps", false, again, "через VPN идут только программы из vpnhub programs, остальные напрямую", "only the programs of vpnhub programs use the VPN, all others go direct"),
		readyList("direct-russian", "ru", "российские сайты идут напрямую", "Russian sites go direct"),
		readyList("direct-banks", "banks", "российские банки идут напрямую", "Russian banks go direct"),
		readyList("direct-government", "gov", "госуслуги и госсайты идут напрямую", "Russian government sites go direct"),
		{
			name: "direct-hub", about: [2]string{"сайты из списка хаба идут напрямую", "sites of the list of the hub go direct"}, takes: again, usual: yes, may: []string{yes, no},
			get: func(state map[string]any) string {
				on, known := activeIn(state)["hubSites"].(bool)
				return word(on || !known)
			},
			set: func(_ *cli, state map[string]any, value string) { activeIn(state)["hubSites"] = value == yes },
		},
		yesNo("count-traffic", "usage", false, atOnce, "считать, какой сервис сколько занял. Числа остаются на компьютере, off стирает их", "count what takes the traffic. The numbers stay on the computer, off erases them"),
		{
			name: "dns", about: [2]string{"свой DNS-сервер. Запросы всегда идут через VPN", "a DNS server of your own. The requests always use the VPN"}, takes: again, usual: usual,
			hint: [2]string{"адрес: 9.9.9.9, tls://dns.example.com или https://dns.example.com/dns-query", "an address: 9.9.9.9, tls://dns.example.com or https://dns.example.com/dns-query"},
			get: func(state map[string]any) string {
				if text, _ := state["dns"].(string); text != "" {
					return text
				}
				return usual
			},
			clean: func(c *cli, value string) (string, bool) {
				var clean *string
				if err := c.ask("dns", value, &clean); err != nil || clean == nil {
					return "", false
				}
				return *clean, true
			},
			set: func(_ *cli, state map[string]any, value string) {
				if value == usual {
					value = ""
				}
				state["dns"] = value
			},
		},
		yesNo("find-settings", "pick", true, again, "подбирать настройки, если обычные в этой сети не проходят", "find other settings where the usual ones do not get through"),
		number("packet-size", "mtu", 1000, 1500, again, "размер пакета для AmneziaWG и OpenVPN", "the size of a packet for AmneziaWG and OpenVPN"),
		oneOf("looks-like", "browser", usual, "", again, []string{usual, "chrome", "firefox", "safari", "random"}, "на какой браузер похож Xray", "the browser that Xray looks like"),
		number("download-mbit", "down", 1, 10000, again, "скорость скачивания для Hysteria2, Мбит/с", "the download speed for Hysteria2, Mbit/s"),
		number("upload-mbit", "up", 1, 10000, again, "скорость отправки для Hysteria2, Мбит/с", "the upload speed for Hysteria2, Mbit/s"),
		{
			name: "proxy", about: [2]string{"прокси для программ на этом компьютере", "a proxy for programs on this computer"}, takes: again, usual: no, may: []string{yes, no},
			get: func(state map[string]any) string {
				proxy, _ := state["proxy"].(map[string]any)
				on, _ := proxy["on"].(bool)
				return word(on)
			},
			set: func(_ *cli, state map[string]any, value string) { proxyIn(state)["on"] = value == yes },
		},
		{
			name: "proxy-port", about: [2]string{"порт этого прокси", "the port of this proxy"}, takes: again, usual: strconv.Itoa(usualPort),
			hint: [2]string{"число от 1024 до 65535", "a number from 1024 to 65535"},
			get: func(state map[string]any) string {
				proxy, _ := state["proxy"].(map[string]any)
				if n := whole(proxy["port"]); n > 0 {
					return strconv.Itoa(n)
				}
				return strconv.Itoa(usualPort)
			},
			clean: func(_ *cli, value string) (string, bool) {
				n, err := strconv.Atoi(value)
				return strconv.Itoa(n), err == nil && n >= 1024 && n <= 65535
			},
			set: func(_ *cli, state map[string]any, value string) { proxyIn(state)["port"], _ = strconv.Atoi(value) },
		},
		yesNo("reports", "reports", true, byItself, "сообщать хабу, какие его серверы не отвечают. Сайтов там нет", "tell the hub which of its servers do not answer. Never sites"),
		yesNo("auto-update", "autoUpdate", true, byItself, "обновлять приложение автоматически", "install new versions of the app by itself"),
		number("own-pause", "pause", 1, 24*60, byItself, "своя длина паузы в окне, в минутах", "your own length of a pause in the window, in minutes"),
		{
			name: "hotkey", about: [2]string{"клавиши, которые включают и выключают VPN, пока открыто приложение", "the keys that turn the VPN on and off while the app is open"}, usual: hotkey,
			hint: [2]string{"например ctrl+alt+v, или off", "such as ctrl+alt+v, or off"},
			get: func(state map[string]any) string {
				if keys, known := state["hotkey"].(string); known && keys == "" {
					return no
				} else if goodHotkey(keys) {
					return keys
				}
				return hotkey
			},
			clean: func(_ *cli, value string) (string, bool) {
				value = strings.ToLower(value)
				return value, value == no || goodHotkey(value)
			},
			set: func(_ *cli, state map[string]any, value string) {
				if value == no {
					value = ""
				}
				state["hotkey"] = value
			},
		},
		oneOf("theme", "theme", "system", "system", byItself, []string{"system", "light", "dark"}, "вид окна", "the look of the window"),
		oneOf("language", "language", "system", "system", byItself, []string{"system", "ru", "en"}, "язык окна", "the language of the window"),
	}
}

var hotkeyKey = regexp.MustCompile(`^([a-z0-9]|f[1-9]|f1[0-2])$`)

// goodHotkey is the same as in lib/hotkey.dart.
func goodHotkey(keys string) bool {
	parts := strings.Split(keys, "+")
	key, helpers := parts[len(parts)-1], parts[:len(parts)-1]
	seen := map[string]bool{}
	for _, one := range helpers {
		if seen[one] || !slices.Contains([]string{"ctrl", "alt", "shift", "meta"}, one) {
			return false
		}
		seen[one] = true
	}
	return hotkeyKey.MatchString(key) && (len(helpers) > 1 || len(helpers) == 1 && len(key) > 1)
}

func settingsCommand() command {
	return command{
		name: "settings", args: "[<setting>] [<value>|usual]", about: [2]string{"все настройки окна: посмотреть и поменять", "all settings of the window: see and change them"},
		more: [2]string{
			"Без имени показывает все настройки, с именем — одну. Значение usual возвращает обычное. Включённый VPN применит новое сам.",
			"Without a name it shows all settings, with a name one of them. The value usual brings back the usual one. A VPN that is on takes the change by itself."},
		examples: []string{"vpnhub settings", "vpnhub settings block-ads on", "vpnhub settings dns 9.9.9.9", "vpnhub settings dns usual"}, run: (*cli).settings,
	}
}

type settingJSON struct {
	Name   string   `json:"name"`
	Value  string   `json:"value"`
	Usual  string   `json:"usual"`
	Values []string `json:"values"` // null when any text of the kind in "about" fits
	About  string   `json:"about"`
}

func (c *cli) settingJSON(one setting, state map[string]any) settingJSON {
	about := c.tr(one.about[0], one.about[1])
	if one.may == nil {
		about += ". " + c.tr("Значение: ", "The value: ") + c.tr(one.hint[0], one.hint[1])
	}
	return settingJSON{one.name, one.get(state), one.usual, one.may, about}
}

func (c *cli) settings(args []string) error {
	state, err := c.state()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		all, rows := []settingJSON{}, [][]string{}
		for _, one := range settings() {
			shown := c.settingJSON(one, state)
			all, rows = append(all, shown), append(rows, []string{one.name, shown.Value, c.tr(one.about[0], one.about[1])})
		}
		if c.json {
			return c.print(map[string]any{"settings": all})
		}
		c.table([]string{c.tr("Настройка", "Setting"), c.tr("Сейчас", "Now"), ""}, rows)
		return nil
	}
	i := slices.IndexFunc(settings(), func(one setting) bool { return one.name == strings.ToLower(args[0]) })
	if i < 0 {
		return &problem{misused, "no_such_setting", c.tr("нет такой настройки: ", "no such setting: ") + args[0] + ". " + c.tr("Все настройки: ", "All settings: ") + "vpnhub settings"}
	}
	one := settings()[i]
	if len(args) == 1 {
		if c.json {
			return c.print(c.settingJSON(one, state))
		}
		c.say(one.get(state))
		return nil
	}
	if err := c.nothingMore(args[2:]); err != nil {
		return err
	}
	if one.name == "direct-hub" && len(activeIn(state)) == 0 {
		return c.failed("no_hub", "хаб ещё не подключён", "no hub is connected yet")
	}
	value, err := c.valueOf(one, args[1])
	if err != nil {
		return err
	}
	if value != one.get(state) {
		err = c.edit(one.takes, func(state map[string]any) {
			one.set(c, state, value)
			if one.name == "count-traffic" && value == no {
				delete(state, "advice") // without the counting nothing of it stays
			}
		})
		if err != nil {
			return err
		}
		if state, err = c.state(); err != nil {
			return err
		}
	}
	if c.json {
		return c.print(c.settingJSON(one, state))
	}
	c.say(one.name + ": " + one.get(state))
	return nil
}

// valueOf understands what the person has typed for this setting.
func (c *cli) valueOf(one setting, text string) (string, error) {
	low := strings.ToLower(text)
	if low == usual {
		return one.usual, nil
	}
	if one.may != nil {
		if len(one.may) == 2 && one.may[0] == yes {
			low = map[string]string{"true": yes, "yes": yes, "1": yes, "вкл": yes, "да": yes, "false": no, "no": no, "0": no, "выкл": no, "нет": no}[low] + map[string]string{yes: yes, no: no}[low]
		}
		if slices.Contains(one.may, low) {
			return low, nil
		}
		return "", c.misused(one.name + c.tr(": подойдёт ", ": the value is ") + strings.Join(one.may, ", "))
	}
	if value, fits := one.clean(c, text); fits {
		return value, nil
	}
	return "", c.misused(one.name + c.tr(": подойдёт ", ": the value is ") + c.tr(one.hint[0], one.hint[1]))
}
