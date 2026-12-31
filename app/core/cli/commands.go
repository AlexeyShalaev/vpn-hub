package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

func commands() []command {
	return slices.Concat([]command{
		{
			name: "status", about: [2]string{"работает ли VPN и через какой город", "whether the VPN works, and through which city"},
			more: [2]string{
				"Просто vpnhub делает то же самое. Код выхода 0 — VPN работает, 3 — выключен или не работает.",
				"Just vpnhub does the same. The exit code is 0 when the VPN works and 3 when it is off or does not work."},
			examples: []string{"vpnhub", "vpnhub status --json"}, run: (*cli).showStatus,
		},
		{
			name: "on", flags: []string{"--timeout"}, about: [2]string{"включить и дождаться, пока интернет пойдёт через VPN", "turn it on and wait until the internet goes through it"},
			more:     [2]string{"Ждёт до 45 секунд, другой срок — в --timeout.", "It waits for up to 45 seconds, --timeout sets another limit."},
			examples: []string{"vpnhub on", "vpnhub on --timeout 90"}, run: (*cli).turnOn,
		},
		{name: "off", about: [2]string{"выключить", "turn it off"}, examples: []string{"vpnhub off"}, run: (*cli).turnOff},
		{
			name: "pause", args: "[<time>]", about: [2]string{"выключить на время, потом VPN включится сам", "turn it off for some time, then the VPN comes back by itself"},
			more: [2]string{
				"Время — 15m, 1h или 1h30m, от минуты до суток. Без него — 15 минут. Ещё одна пауза ставит новое время. Включить раньше: vpnhub on, не включать: vpnhub off.",
				"The time is 15m, 1h or 1h30m, from a minute to a day. Without it, 15 minutes. One more pause sets another time. To turn it on earlier: vpnhub on, to keep it off: vpnhub off."},
			examples: []string{"vpnhub pause 15m", "vpnhub pause 1h"}, run: (*cli).pause,
		},
		{
			name: "toggle", flags: []string{"--timeout"}, about: [2]string{"включить, если выключен, и наоборот", "turn it on when it is off, and the other way round"},
			examples: []string{"vpnhub toggle"}, run: (*cli).toggle,
		},
		{
			name: "cities", about: [2]string{"все города с задержкой", "all cities with their delay"},
			more: [2]string{
				"Звёздочка стоит у города, через который идёт интернет. Задержки известны, пока VPN включён; vpnhub check измерит их и без него.",
				"The star marks the city that the internet goes through. The delays are known while the VPN is on; vpnhub check measures them without it too."},
			examples: []string{"vpnhub cities", "vpnhub cities --json"}, run: (*cli).cities,
		},
		{
			name: "city", args: "[<name>|auto]", flags: []string{"--timeout"}, about: [2]string{"выбрать город", "choose a city"},
			more: [2]string{
				"Город можно написать по-русски или латиницей, хватит и начала. auto — первый город, который отвечает. Включённый VPN переключится сразу, выключенный останется выключенным.",
				"A city may be written in Russian or in Latin letters, and its beginning is enough. auto is the first city that answers. A VPN that is on switches at once, one that is off stays off."},
			examples: []string{"vpnhub city amsterdam", "vpnhub city варш", "vpnhub city auto"}, run: (*cli).city,
		},
		protocolCommand(),
	}, chooseCommands(), []command{
		{
			name: "direct", args: "[add|remove <site>...]", about: [2]string{"сайты, которые идут мимо VPN", "sites that go past the VPN"},
			more: [2]string{
				"Сайт берётся вместе с поддоменами. Подойдёт и ссылка, адрес или подсеть. remove возвращает в VPN и сайт из готового списка, например российский.",
				"A site comes with its subdomains. A link, an address or a network is fine too. remove also takes a site of a ready-made list back into the VPN, a Russian one for example."},
			examples: []string{"vpnhub direct", "vpnhub direct add example.com", "vpnhub direct remove example.com"}, run: (*cli).direct,
		},
		programsCommand(),
	}, needCommands(), blockedCommands(), []command{
		whyCommand(), compareCommand(),
		settingsCommand(), proxyCommand(), guestsCommand(), sharedCommand(), othersCommand(),
		{
			name: "check", args: "[<site>]", about: [2]string{"проверить соединение или путь одного сайта", "check the connection, or the way of one site"},
			more: [2]string{
				"Без сайта пробует каждый способ подключения, это занимает до минуты. С сайтом открывает его и говорит, каким путём он идёт. Код выхода 0 — работает, 1 — нет.",
				"Without a site it tries every way to connect, which takes up to a minute. With a site it opens the site and tells which way it goes. The exit code is 0 when it works and 1 when it does not."},
			examples: []string{"vpnhub check", "vpnhub check github.com"}, run: (*cli).check,
		},
		{
			name: "connect", args: "<link|address>", flags: []string{"--code", "--yes"}, about: [2]string{"подключить хаб", "connect a hub"},
			more: [2]string{
				"Ссылка и код есть в панели: «Мой VPN» → «Добавить устройство» → «Приложение VPN Hub». По одному адресу хаба откроется браузер, войдите там.",
				`The link and the code are in the panel: "My VPN" → "Add a device" → "VPN Hub app". With only the address of the hub a browser opens, sign in there.`},
			examples: []string{"vpnhub connect hub.example.com", "vpnhub connect hub.example.com --code ABCD2345", "vpnhub connect 'https://hub.example.com/pair#ABCD2345' --yes"}, run: (*cli).connect,
		},
		hubsCommand(), noticeCommand(), askCommand(),
		{
			name: "run", args: "-- <command>", flags: []string{"--yes"}, about: [2]string{"выполнить одну команду через VPN, мимо всех исключений", "run one command through the VPN, whatever goes past it"},
			more: [2]string{
				"VPN должен быть включён. Команда получает адрес прокси в http_proxy, https_proxy и all_proxy. Их понимают git (по https), curl, wget, pip, npm, cargo, go. Не понимают ssh, ping, dig и большинство программ с окнами: они пойдут как обычно. Код выхода — от самой команды.",
				"The VPN has to be on. The command gets the address of a proxy in http_proxy, https_proxy and all_proxy. git (over https), curl, wget, pip, npm, cargo and go understand them. ssh, ping, dig and most programs with windows do not: they go their usual way. The exit code is the one of the command."},
			examples: []string{"vpnhub run -- git clone https://github.com/golang/example", "vpnhub run curl https://example.com"}, run: (*cli).through,
		},
		{
			name: "logs", flags: []string{"--follow"}, about: [2]string{"последние события", "the last events"},
			more:     [2]string{"Паролей, ключей и посещённых сайтов в них нет. С -f показывает новые, пока не нажать Ctrl+C.", "There are no passwords, keys or visited sites in them. With -f it shows new ones until Ctrl+C."},
			examples: []string{"vpnhub logs", "vpnhub logs -f"}, run: (*cli).logs,
		},
		ownCommands()[0], ownCommands()[1], ownCommands()[2],
		backupCommand(), moveCommand(), setupCommand(), homeCommand(), copiesCommand(), hostersCommand(),
	}, planCommands(), aiCommands(), []command{
		{
			name: "update", flags: []string{"--check"}, about: [2]string{"поставить новую версию приложения", "install a new version of the app"},
			more:     [2]string{"--check только говорит, есть ли новая версия.", "--check only tells whether there is a new version."},
			examples: []string{"vpnhub update", "vpnhub update --check"}, run: (*cli).update,
		},
		{name: "version", about: [2]string{"версия", "the version"}, examples: []string{"vpnhub version"}, run: (*cli).showVersion},
		{
			name: "completion", args: "<shell>", about: [2]string{"дополнение команд и городов по Tab", "completion of commands and cities with Tab"},
			more: [2]string{
				"Оболочка — zsh, bash, fish или powershell. Добавьте строку в файл настроек своей оболочки:\n" + completionLines,
				"The shell is zsh, bash, fish or powershell. Add the line to the settings file of your shell:\n" + completionLines},
			examples: []string{"vpnhub completion zsh"}, run: (*cli).completion,
		},
		{name: "help", args: "[<command>]", about: [2]string{"эта справка", "this help"}, run: (*cli).help},
	})
}

const completionLines = `  zsh          ~/.zshrc                  autoload -Uz compinit && compinit; source <(vpnhub completion zsh)
  bash         ~/.bashrc                 eval "$(vpnhub completion bash)"
  fish         ~/.config/fish/config.fish    vpnhub completion fish | source
  PowerShell   $PROFILE                  vpnhub completion powershell | Out-String | Invoke-Expression`

type commandJSON struct {
	Name     string   `json:"name"`
	Args     string   `json:"args"`
	Options  []string `json:"options"`
	About    string   `json:"about"`
	More     string   `json:"more"`
	Examples []string `json:"examples"`
}

func (c *cli) help(args []string) error {
	var text strings.Builder
	if len(args) == 0 {
		text.WriteString(c.tr("VPN Hub в терминале. Команды:\n\n", "VPN Hub in the terminal. Commands:\n\n"))
		for _, one := range commands() {
			line := "vpnhub " + one.name + c.arguments(one)
			if len([]rune(line)) > 37 { // the meaning stays in its column
				line += "\n" + strings.Repeat(" ", 39)
			}
			fmt.Fprintf(&text, "  %-37s %s\n", line, c.tr(one.about[0], one.about[1]))
		}
		text.WriteString(c.tr(
			"\nК любой команде можно добавить --json: ответ для скрипта. Подробнее: vpnhub help <команда>\nКоды выхода: 0 — получилось, 1 — не получилось, 2 — ошибка в команде, 3 — VPN не работает (только status).\n",
			"\nAny command takes --json: an answer for a script. More: vpnhub help <command>\nExit codes: 0 done, 1 failed, 2 a mistake in the command, 3 the VPN does not work (only status).\n"))
	} else {
		i := slices.IndexFunc(commands(), func(one command) bool { return one.name == args[0] })
		if i < 0 {
			return c.misused(c.tr("нет такой команды: ", "no such command: ") + args[0])
		}
		one := commands()[i]
		about := []rune(c.tr(one.about[0], one.about[1]))
		fmt.Fprintf(&text, "vpnhub %s%s\n\n%s.\n", one.name, c.arguments(one), strings.ToUpper(string(about[:1]))+string(about[1:]))
		if more := c.tr(one.more[0], one.more[1]); more != "" {
			text.WriteString(more + "\n")
		}
		if len(one.examples) > 0 {
			text.WriteString(c.tr("\nПримеры:\n", "\nExamples:\n") + "  " + strings.Join(one.examples, "\n  ") + "\n")
		}
	}
	if c.json {
		list := []commandJSON{}
		for _, one := range commands() {
			if len(args) == 0 || one.name == args[0] {
				list = append(list, commandJSON{one.name, one.args, append([]string{}, one.flags...), c.tr(one.about[0], one.about[1]), c.tr(one.more[0], one.more[1]), append([]string{}, one.examples...)})
			}
		}
		return c.print(map[string]any{"help": text.String(), "commands": list})
	}
	_, err := io.WriteString(c.Out, text.String())
	return err
}

func (c *cli) arguments(one command) string {
	if one.args == "" {
		return ""
	}
	words := strings.NewReplacer("<name>", "<город>", "<site>", "<сайт>", "<link|address>", "<ссылка|адрес>", "<command>", "<команда>", "<shell>", "<оболочка>", "<file>", "<файл>", "<file or key>", "<файл или ключ>", "<time>", "<время>",
		"<setting>", "<настройка>", "<value>", "<значение>", "<service|site>", "<сервис|сайт>", "<days>", "<дней>", "<city>", "<город>", "<what>", "<что>", "<protocol>", "<способ>",
		"<program>", "<программа>", "<vpn>", "<vpn>", "<hub|service>", "<хаб|сервис>", "<hub>", "<хаб>", "<message>", "<сообщение>")
	return " " + c.tr(words.Replace(one.args), one.args)
}

func (c *cli) nothingMore(args []string) error {
	if len(args) > 0 {
		return c.misused(c.tr("лишнее в команде: ", "too much in the command: ") + strings.Join(args, " "))
	}
	return nil
}

// --- the switch ---

type cityJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

func cityOf(s *server) *cityJSON {
	if s == nil {
		return nil
	}
	return &cityJSON{s.ID, s.Name, s.Location}
}

type hubJSON struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func hubOf(h *hub) *hubJSON {
	if h == nil || h.alone {
		return nil
	}
	return &hubJSON{h.Name, h.URL}
}

type statusJSON struct {
	State      string       `json:"state"`
	Working    bool         `json:"working"`
	Problem    *string      `json:"problem"`
	City       *cityJSON    `json:"city"`
	Chosen     *cityJSON    `json:"chosen"`
	Through    *cityJSON    `json:"through"`
	Protocol   *string      `json:"protocol"`
	DelayMS    *int         `json:"delayMs"`
	Hub        *hubJSON     `json:"hub"`
	Since      *string      `json:"since"`
	Paused     *string      `json:"pausedUntil"`
	Downloaded int64        `json:"downloadedBytes"`
	Uploaded   int64        `json:"uploadedBytes"`
	Closed     bool         `json:"internetClosed"`
	Picking    bool         `json:"lookingForSettings"`
	Picked     *string      `json:"foundSettings"`
	Own        []ownJSON    `json:"own"`
	Ways       []wayJSON    `json:"ways"`
	Notices    []noticeJSON `json:"notices"`
}

// tell prints the VPN as it is now: one line, or the same object for every command that changes it.
func (c *cli) tell(a *app) error {
	now := c.view(a)
	if !c.json {
		c.say(c.colored(now))
		return nil
	}
	out := statusJSON{
		State: now.state, Working: now.working, Chosen: cityOf(a.chosen()), Hub: hubOf(a.active()),
		Downloaded: a.Core.DownTotal, Uploaded: a.Core.UpTotal, Closed: now.closed, Own: a.ownList(), Ways: a.wayList(), Notices: a.noticeList(),
	}
	if now.problem != "" {
		out.Problem = &now.problem
	}
	if a.Pause > 0 {
		until := time.UnixMilli(a.Pause).UTC().Format(time.RFC3339)
		out.Paused = &until
	}
	if a.State == "on" {
		out.Picking = a.Core.Picking
		if a.Core.Picked != "" {
			out.Picked = &a.Core.Picked
		}
		since := time.UnixMilli(a.Since).UTC().Format(time.RFC3339)
		out.Since, out.Hub = &since, hubOf(a.hub(a.status.Hub))
		if s, protocol := a.inUse(); s != nil {
			out.City, out.Protocol, out.Through = cityOf(s), &protocol, cityOf(a.first())
			if ms := a.Core.Delays[s.ID+"/"+protocol]; ms > 0 {
				out.DelayMS = &ms
			}
		}
	}
	return c.print(out)
}

func (c *cli) colored(now view) string {
	switch {
	case now.working && now.problem == "":
		return c.paint(green, "● ") + now.all()
	case now.problem != "" || now.closed || now.state == "connecting":
		return c.paint(yellow, "● ") + now.all()
	}
	return c.paint(grey, "○ ") + now.all()
}

func (c *cli) showStatus(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if !c.view(a).working {
		c.exit = notOn
	}
	if err := c.tell(a); err != nil {
		return err
	}
	for _, o := range a.Own {
		if a.State == "on" && a.Core.Own[o.ID] == "down" && (!o.whole() || a.chosen() != nil && a.chosen().own == o) {
			c.say(c.silentOwn(o))
		}
	}
	if a.State == "on" && !c.json {
		for _, w := range a.Ways {
			c.say(c.wayLine(a, w))
		}
	}
	if !c.json {
		c.sayNotices(a)
	}
	return nil
}

func (c *cli) turnOn(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	limit, err := c.limit(45 * time.Second)
	if err != nil {
		return err
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if len(a.places()) == 0 {
		return &problem{failed, "no_hub", c.view(a).text}
	}
	if a.State == "off" {
		c.note(c.tr("Включаем…", "Turning on…"))
		if err := c.ask("start", "wait", nil); err != nil {
			return err
		}
	}
	if a, err = c.waitWorking(limit); err != nil {
		return err
	}
	return c.tell(a)
}

func (c *cli) turnOff(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	if err := c.ask("stop", "wait", nil); err != nil {
		return err
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if a.State != "off" {
		return c.failed("on_again", "VPN снова включили", "The VPN was turned on again")
	}
	return c.tell(a)
}

func (c *cli) pause(args []string) error {
	length := 15 * time.Minute
	if len(args) > 0 {
		var err error
		if length, err = time.ParseDuration(args[0]); err != nil || length < time.Minute || length > 24*time.Hour {
			return c.misused(c.tr("время паузы — от минуты до суток, например 15m или 1h: ", "a pause lasts from a minute to a day, such as 15m or 1h: ") + args[0])
		}
		if err := c.nothingMore(args[1:]); err != nil {
			return err
		}
	}
	now, err := c.status()
	if err != nil {
		return err
	}
	if now.State == "off" && now.Pause == 0 && now.Lock == "" {
		return c.failed("off", "VPN и так выключен", "The VPN is off already")
	}
	if err := c.ask("pause", int64(length.Seconds()), nil); err != nil {
		return err
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	return c.tell(a)
}

func (c *cli) toggle(args []string) error {
	now, err := c.status()
	if err != nil {
		return err
	}
	if now.State == "off" {
		return c.turnOn(args)
	}
	return c.turnOff(args)
}

// --- cities ---

func (c *cli) ms(n int) string { return fmt.Sprint(n) + c.tr(" мс", " ms") }

func (c *cli) reason(state, reason string) string {
	switch {
	case state == "ready":
		return c.tr("готов", "ready")
	case state == "preparing" && reason == "updating":
		return c.tr("обновляется на сервере", "being updated on the server")
	case state == "preparing" && reason == "retrying":
		return c.tr("сервер пока не отвечает хабу", "the server does not answer the hub yet")
	case state == "preparing":
		return c.tr("хаб создаёт ключи", "the hub is creating keys")
	case state == "paused":
		return c.tr("на паузе, включает владелец хаба", "paused by the owner of the hub")
	case state == "suspended":
		return c.tr("трафик на этот месяц закончился", "no traffic left for this month")
	case reason == "config_limit":
		return c.tr("на сервере нет свободных мест", "no free places on the server")
	case reason == "protected":
		return c.tr("владелец закрыл сервер для новых устройств", "closed for new devices by the owner")
	}
	return c.tr("не работает на сервере", "not working on the server")
}

func (c *cli) needHub(a *app) error {
	if len(a.Hubs) == 0 {
		return c.failed("no_hub", "хаб ещё не подключён. Подключите его: vpnhub connect <ссылка|адрес>", "no hub is connected yet. Connect one: vpnhub connect <link|address>")
	}
	return nil
}

// needPlace wants anything that carries the whole internet: a hub or a connection of one's own.
func (c *cli) needPlace(a *app) error {
	if len(a.places()) == 0 {
		return &problem{failed, "no_hub", c.nothingYet(a)}
	}
	return nil
}

func (c *cli) nothingYet(a *app) string {
	if i := slices.IndexFunc(a.Own, (*ownFile).whole); i >= 0 {
		return c.tr("Свой сервер выключен. Включите его: vpnhub own on ", "Your own server is off. Turn it on: vpnhub own on ") + quoted(a.Own[i].Name)
	}
	first := ""
	if len(a.Own) > 0 {
		first = c.tr("Свой файл ведёт только в свои сети, а VPN нужен сервер для всего интернета. ", "Your file leads only to its own networks, and the VPN needs a server for the whole internet. ")
	}
	return first + c.tr("Подключите хаб: vpnhub connect. Или добавьте свой ключ либо подписку: vpnhub import",
		"Connect a hub: vpnhub connect. Or add a key or a subscription of your own: vpnhub import")
}

func (c *cli) cities(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if err := c.needPlace(a); err != nil {
		return err
	}
	type one struct {
		cityJSON
		Hub     *hubJSON `json:"hub"`
		Ready   bool     `json:"ready"`
		State   string   `json:"state"`
		Reason  *string  `json:"reason"`
		DelayMS *int     `json:"delayMs"`
		InUse   bool     `json:"inUse"`
		Chosen  bool     `json:"chosen"`
	}
	all, rows := []one{}, [][]string{}
	now, _ := a.inUse()
	for _, h := range a.places() {
		for _, s := range h.servers {
			next := one{cityJSON: *cityOf(s), Hub: hubOf(h), Ready: s.ready(), State: s.State, InUse: s == now, Chosen: s == a.chosen()}
			if s.Reason != "" {
				next.Reason = &s.Reason
			}
			mark, about := "", ""
			if s == now {
				mark = "*"
			}
			switch ms := a.delay(s); {
			case !s.ready():
				about = c.reason(s.State, s.Reason)
			case ms != nil && *ms == 0:
				about = c.tr("не отвечает", "no answer")
			case ms != nil:
				about, next.DelayMS = c.ms(*ms), ms
			}
			all = append(all, next)
			row := []string{mark, s.Name, s.Location, about}
			if len(a.Hubs) > 1 {
				row = append(row, h.Name)
			}
			rows = append(rows, row)
		}
	}
	if c.json {
		return c.print(map[string]any{"auto": a.active() != nil && a.active().Server == "", "cities": all})
	}
	if len(all) == 0 {
		c.say(c.tr("Городов пока нет: попросите владельца хаба открыть доступ", "No cities yet: ask the owner of the hub for access"))
		return nil
	}
	head := []string{"", c.tr("Город", "City"), c.tr("Где", "Where"), c.tr("Задержка", "Delay")}
	if len(a.Hubs) > 1 {
		head = append(head, c.tr("Хаб", "Hub"))
	}
	c.table(head, rows)
	if chosen := a.chosen(); chosen != nil {
		c.note(c.tr("Выбран город: ", "Chosen: ") + chosen.Name + c.tr(". Вернуть автоматический выбор: vpnhub city auto", ". Back to the automatic choice: vpnhub city auto"))
	} else if a.State != "on" {
		c.note(c.tr("Выбрано «Авто». Задержки видны, пока VPN включён, или измерьте их: vpnhub check", "The choice is automatic. The delays are known while the VPN is on, or measure them: vpnhub check"))
	}
	return nil
}

func (c *cli) city(args []string) error {
	limit, err := c.limit(45 * time.Second)
	if err != nil {
		return err
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if err := c.needPlace(a); err != nil {
		return err
	}
	if len(args) == 0 {
		if c.json {
			return c.tell(a)
		}
		if s := a.chosen(); s != nil {
			c.say(s.Name)
		} else {
			c.say("auto")
		}
		return nil
	}
	h, id, name := a.active(), "", c.tr("«Авто»", "automatic")
	if text := strings.Join(args, " "); !isAuto(text) {
		s, err := c.find(a, text)
		if err != nil {
			return err
		}
		if !s.ready() {
			return &problem{failed, "city_not_ready", s.Name + ": " + c.reason(s.State, s.Reason) + ". " + c.tr("Выберите другой: vpnhub cities", "Choose another one: vpnhub cities")}
		}
		h, id, name = s.hub, s.ID, s.Name
	}
	if h == nil {
		h = a.places()[0]
	}
	if a.active() != h || h.Server != id {
		if err := c.change(func(state map[string]any) { client.Choose(state, h.ID, id) }); err != nil {
			return err
		}
		if a.State != "off" {
			c.note(c.tr("Переключаем: ", "Switching: ") + name + "…")
			if err := c.again(); err != nil {
				return err
			}
		}
	}
	if a.State == "off" {
		if a, err = c.load(); err != nil {
			return err
		}
		if c.json {
			return c.tell(a)
		}
		c.say(c.tr("Выбран город: ", "The city is chosen: ") + name + c.tr(". VPN выключен, включить: vpnhub on", ". The VPN is off, to turn it on: vpnhub on"))
		return nil
	}
	if a, err = c.waitWorking(limit); err != nil {
		return err
	}
	return c.tell(a)
}

// --- sites past the VPN ---

func (c *cli) direct(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return c.showDirect(a)
	}
	if args[0] != "add" && args[0] != "remove" {
		return c.misused(c.tr("нужно add или remove, например: vpnhub direct add example.com", "add or remove is needed, for example: vpnhub direct add example.com"))
	}
	if len(args) == 1 {
		return c.misused(c.tr("какой сайт? Например: vpnhub direct ", "which site? For example: vpnhub direct ") + args[0] + " example.com")
	}
	sites, err := c.sitesOf(args[1:])
	if err != nil {
		return err
	}
	if a.OnlySites {
		return c.failed("only_chosen", "сейчас через VPN идут только выбранные сайты, остальные и так напрямую. Их список: vpnhub only. Пустить через VPN всё: vpnhub settings only-chosen off",
			"only the chosen sites use the VPN now, all others go direct anyway. Their list: vpnhub only. To let everything use the VPN: vpnhub settings only-chosen off")
	}
	add := args[0] == "add"
	named := func(site string) bool { return slices.Contains(sites, site) }
	own, inside := slices.DeleteFunc(slices.Clone(a.Sites), named), slices.DeleteFunc(slices.Clone(a.Inside), named)
	changed, back, causes := []string{}, []string{}, map[string]string{}
	for _, site := range sites {
		listed, taken := slices.Contains(a.Sites, site), slices.Contains(a.Inside, site)
		if add {
			causes[site] = covers(inside, site)
			if !listed || taken {
				changed = append(changed, site)
			}
			continue
		}
		if causes[site], err = c.leadsPast(a, own, site); err != nil {
			return err
		}
		if causes[site] != "" && covers(a.Inside, site) == "" {
			back = append(back, site)
		}
		if listed || slices.Contains(back, site) {
			changed = append(changed, site)
		}
	}
	if len(changed) > 0 {
		err := c.change(func(state map[string]any) {
			edit := func(key string, gone, first []string) {
				list, _ := state[key].([]any)
				next := []any{}
				for _, site := range first {
					next = append(next, site)
				}
				for _, old := range list {
					if site, _ := old.(string); !slices.Contains(gone, site) && !slices.Contains(first, site) {
						next = append(next, old)
					}
				}
				state[key] = next
			}
			if add {
				edit("sites", nil, sites)
				edit("inside", sites, nil)
			} else {
				edit("sites", sites, nil)
				edit("inside", nil, back)
			}
		})
		if err != nil {
			return err
		}
		if a.State != "off" {
			if err := c.again(); err != nil {
				return err
			}
		}
	}
	if c.json {
		if a, err = c.load(); err != nil {
			return err
		}
		return c.showDirect(a)
	}
	for _, site := range sites {
		name, is, cause := shown(site), slices.Contains(changed, site), causes[site]
		way, err := c.ownWayOf(a, site)
		if err != nil {
			return err
		}
		switch {
		case way != nil && add:
			c.say(name + c.tr(": в списке, но у него свой путь, он важнее. ", ": is in the list, but it has a way of its own, which comes first. ") + c.wayLine(a, way))
		case add && cause != "":
			c.say(name + c.tr(": в списке, но идёт через VPN из-за "+cause+". Пустить напрямую и его: ", ": is in the list but uses the VPN because of "+cause+". To let that go direct too: ") + "vpnhub direct add " + cause)
		case add && is:
			c.say(name + c.tr(": теперь мимо VPN", ": now goes past the VPN"))
		case add:
			c.say(name + c.tr(": уже шёл мимо VPN", ": went past the VPN already"))
		case slices.Contains(back, site):
			c.say(name + c.tr(": теперь через VPN. Остальное напрямую, как и было: ", ": now uses the VPN. The rest goes direct as before: ") + cause)
		case covers(a.Inside, site) != "":
			c.say(name + c.tr(": идёт через VPN", ": uses the VPN"))
		case is:
			c.say(name + c.tr(": больше не в списке", ": is not in the list any more"))
		default:
			c.say(name + c.tr(": в списке и не было", ": was not in the list"))
		}
	}
	return nil
}

func shown(site string) string { return strings.TrimSuffix(site, "/32") }

// covers gives the site of the list that a rule for would also take this one.
func covers(list []string, site string) string {
	address, err := netip.ParsePrefix(site)
	for _, one := range list {
		network, e := netip.ParsePrefix(one)
		if one == site || strings.HasSuffix(site, "."+one) || err == nil && e == nil && network.Bits() <= address.Bits() && network.Contains(address.Addr()) {
			return shown(one)
		}
	}
	return ""
}

// leadsPast tells what leads a site past the VPN besides its own line in the list. Empty when nothing does.
func (c *cli) leadsPast(a *app, own []string, site string) (string, error) {
	if cause := covers(own, site); cause != "" {
		return cause, nil
	}
	if h := a.active(); h != nil && h.HubSites && covers(h.sites, site) != "" {
		return c.tr("список хаба", "the list of the hub"), nil
	}
	id := ""
	err := c.ask("list", map[string]any{"site": site, "lists": a.Lists}, &id)
	return c.listName(id), err
}

func (c *cli) listName(id string) string {
	switch id {
	case "banks":
		return c.tr("российские банки", "Russian banks")
	case "gov":
		return c.tr("госуслуги и госсайты", "government sites")
	case "ru":
		return c.tr("российские сайты", "Russian sites")
	}
	return id
}

func (c *cli) showDirect(a *app) error {
	ofHub := 0
	if h := a.active(); h != nil && h.HubSites {
		ofHub = len(h.sites)
	}
	list := a.Sites
	if a.OnlySites {
		list = a.VPNSites
	}
	if c.json {
		return c.print(map[string]any{
			"onlyChosenInVpn": a.OnlySites, "sites": append([]string{}, a.Sites...), "vpnSites": append([]string{}, a.VPNSites...),
			"inside": append([]string{}, a.Inside...), "lists": append([]string{}, a.Lists...), "hubSites": ofHub,
		})
	}
	if a.OnlySites {
		c.note(c.tr("Через VPN идут только эти сайты, все остальные напрямую:", "Only these sites use the VPN, all others go direct:"))
	}
	for _, site := range list {
		c.say(shown(site))
	}
	if a.OnlySites {
		return nil
	}
	ready := []string{}
	for _, id := range a.Lists {
		if (id == "banks" || id == "gov") && slices.Contains(a.Lists, "ru") {
			continue // Russian sites are these too
		}
		ready = append(ready, c.listName(id))
	}
	if ofHub > 0 {
		ready = append(ready, c.tr("список хаба", "the list of the hub")+fmt.Sprintf(" (%d)", ofHub))
	}
	if len(list) == 0 {
		c.note(c.tr("Своих сайтов в списке нет. Добавить: vpnhub direct add example.com", "No sites of your own. To add one: vpnhub direct add example.com"))
	}
	if len(ready) > 0 {
		c.note(c.tr("Кроме них напрямую идут: ", "Direct besides them: ") + strings.Join(ready, ", "))
	}
	if len(a.Inside) > 0 {
		taken := []string{}
		for _, site := range a.Inside {
			taken = append(taken, shown(site))
		}
		c.note(c.tr("Всё равно через VPN: ", "In the VPN anyway: ") + strings.Join(taken, ", "))
	}
	return nil
}

// --- checks ---

func (c *cli) check(args []string) error {
	if len(args) > 1 {
		return c.nothingMore(args[1:])
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if len(args) == 1 {
		return c.checkSite(a, args[0])
	}
	if err := c.needPlace(a); err != nil {
		return err
	}
	h := a.active()
	if h == nil {
		h = a.places()[0]
	}
	c.note(c.tr("Пробуем каждый способ подключения, это занимает до минуты…", "Trying every way to connect, this takes up to a minute…"))
	ways, hubAnswers := c.tryAll(h)
	works := slices.ContainsFunc(ways, func(w tried) bool { return w.usable })
	if !works {
		c.exit = failed
	}
	if c.json {
		out := map[string]any{"works": works, "hubAnswers": hubAnswers, "hub": hubOf(h), "connections": append([]tried{}, ways...)}
		if h.alone {
			out["hubAnswers"] = nil
		}
		return c.print(out)
	}
	rows := [][]string{}
	for _, way := range ways {
		about := c.reason("", "")
		switch {
		case way.MS != nil:
			about = c.tr("работает, ", "works, ") + c.ms(*way.MS)
		case way.Problem != nil && *way.Problem == "frozen":
			about = c.tr("подключается, но данные не идут", "connects, but no data comes")
		case way.Problem != nil && *way.Problem == "connect":
			about = c.tr("не отвечает", "no answer")
		case way.Problem != nil:
			about = c.reason(*way.Problem, "")
		}
		rows = append(rows, []string{way.City.Name, protocolName(way.Protocol), about})
	}
	c.table([]string{c.tr("Город", "City"), c.tr("Способ", "Way"), c.tr("Итог", "Result")}, rows)
	if !hubAnswers && !h.alone {
		c.say(c.tr("Хаб не отвечает. VPN работает и без него", "The hub does not answer. The VPN works without it"))
	}
	switch any := slices.ContainsFunc(ways, func(w tried) bool { return w.MS != nil }); {
	case works:
		c.say(c.tr("VPN работает", "The VPN works"))
	case any:
		c.say(c.tr("То, что вы выбрали, не отвечает, а другое работает: vpnhub city auto", "What you chose does not answer, but something else works: vpnhub city auto"))
	case len(ways) == 0:
		c.say(c.tr("Готовых серверов пока нет", "No server is ready yet"))
	default:
		c.say(c.tr("Ни один способ не сработал. Попробуйте другую сеть, например раздайте интернет с телефона", "Nothing worked. Try another network, for example the one of your phone"))
	}
	return nil
}

// tried is one way to connect after the check.
type tried struct {
	City     *cityJSON `json:"city"`
	Protocol string    `json:"protocol"`
	MS       *int      `json:"ms"`
	Problem  *string   `json:"problem"`
	server   *server
	untried  bool // it is not ready
	usable   bool // the person lets the VPN use it
}

// tryAll tries every way to connect of a place, and the hub itself.
func (c *cli) tryAll(h *hub) (ways []tried, hubAnswers bool) {
	found := make([][]tried, len(h.servers))
	var all sync.WaitGroup
	if !h.alone {
		all.Go(func() { _, err := c.api(http.MethodGet, h.at+"/api/v1/client/info", nil, ""); hubAnswers = err == nil })
	}
	for i, s := range h.servers {
		all.Go(func() { // the ways of one server in turn: they compete for the same line
			for _, way := range s.Connections {
				next := tried{City: cityOf(s), Protocol: way.Proto, server: s}
				if way.State != "ready" {
					next.Problem, next.untried = &way.State, true
					found[i] = append(found[i], next)
					continue
				}
				next.MS, next.Problem = c.probe(s, way.Proto)
				chosen := h.Server == s.ID || h.Server == "" && !s.beside() && !slices.Contains(h.Skipped, s.ID)
				next.usable = next.MS != nil && chosen && h.uses(s.ID, way.Proto)
				found[i] = append(found[i], next)
			}
		})
	}
	all.Wait()
	return slices.Concat(found...), hubAnswers
}

func protocolName(id string) string {
	names := map[string]string{
		"xray": "Xray Reality", "xray_xhttp": "Xray XHTTP", "hysteria2": "Hysteria2", "awg": "AmneziaWG",
		"awg_legacy": "AmneziaWG Legacy", "outline": "Outline", "openvpn": "OpenVPN",
	}
	if name, ok := names[id]; ok {
		return name
	}
	return id
}

type connection struct {
	ID, Site, Way string
	Bytes         int64
}

// checkSite opens the site like any other program would, and looks which way that went.
func (c *cli) checkSite(a *app, text string) error {
	var clean *string
	if err := c.ask("site", text, &clean); err != nil {
		return err
	}
	if clean == nil || strings.Contains(shown(*clean), "/") {
		return c.misused(c.tr("это не похоже на сайт: ", "this does not look like a site: ") + text)
	}
	site := shown(*clean)
	before := map[string]bool{}
	for _, one := range c.connections() {
		before[one.ID] = true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	started := time.Now()
	way := make(chan string, 1)
	go func() { // a refused connection is closed at once
		for ctx.Err() == nil {
			for _, one := range c.connections() {
				if !before[one.ID] && (one.Site == site || strings.HasSuffix(site, "."+one.Site)) {
					way <- one.Way
					return
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		way <- ""
	}()
	opens := opensSite(ctx, site)
	ms := int(time.Since(started).Milliseconds())
	out := struct {
		Site     string    `json:"site"`
		Opens    bool      `json:"opens"`
		MS       *int      `json:"ms"`
		Way      string    `json:"way"`
		City     *cityJSON `json:"city"`
		Protocol *string   `json:"protocol"`
		Own      *string   `json:"own"`
	}{Site: site, Opens: opens == nil, Way: "direct"}
	if out.Opens {
		out.MS = &ms
	}
	answer := out.Site + ": "
	if a.State == "off" {
		if answer += c.tr("напрямую, VPN выключен", "direct, the VPN is off"); c.view(a).closed {
			answer += ". " + c.view(a).lock
		}
	} else {
		seen := ""
		select {
		case seen = <-way:
		case <-time.After(time.Second):
		}
		list := ""
		if opens != nil {
			if list = c.closedBy(site, started); list != "" {
				seen = "REJECT" // it was closed too fast to be seen
			}
		}
		switch server, protocol, _ := strings.Cut(seen, "/"); {
		case seen == "DIRECT":
			answer += c.tr("напрямую, мимо VPN", "direct, past the VPN")
		case seen == "REJECT":
			out.Way = "blocked"
			if list == "fraud" {
				answer += c.tr("закрыт, он есть в списке мошенников", "blocked, it is in the list of fraud sites")
				break
			}
			if way, _ := c.ownWayOf(a, site); way != nil && list == "" {
				answer += c.wayLine(a, way)
				break
			}
			answer += c.tr("закрыт, это реклама или слежка", "blocked, it is advertising or tracking")
		case a.ownFile(seen) != nil:
			out.Way, out.Own = "own", &a.ownFile(seen).Name
			answer += c.tr("через свой файл ", "through your own file ") + a.ownFile(seen).Name
		case seen == "":
			out.Way = "unknown"
			answer += c.tr("путь не виден", "the way cannot be seen")
		default:
			out.Way, out.Protocol, out.City = "vpn", &protocol, cityOf(a.hub(a.status.Hub).server(server))
			answer += c.tr("через VPN", "through the VPN")
			if out.City != nil {
				answer += ", " + out.City.Name
			}
		}
	}
	if !out.Opens {
		c.exit = failed
	}
	if c.json {
		return c.print(out)
	}
	if out.Opens {
		answer += c.tr(". Открывается за ", ". It opens in ") + c.ms(ms)
	} else if out.Way != "blocked" {
		answer += c.tr(". Не открывается", ". It does not open")
	}
	c.say(answer)
	return nil
}

// closedBy gives the list that has closed a site since then: "ads", "fraud" or nothing.
func (c *cli) closedBy(site string, since time.Time) string {
	text, closed := "", []struct {
		Site, List string
		At         int64
	}{}
	if c.ask("closed", nil, &text) != nil || json.Unmarshal([]byte(text), &closed) != nil {
		return ""
	}
	for _, one := range closed {
		if one.At >= since.UnixMilli() && (one.Site == site || strings.HasSuffix(site, "."+one.Site)) {
			return one.List
		}
	}
	return ""
}

func (c *cli) connections() (list []connection) {
	text := ""
	if c.ask("connections", nil, &text) == nil {
		_ = json.Unmarshal([]byte(text), &list)
	}
	return list
}

// opensSite takes any answer of the site itself for a success. Tests replace it.
var opensSite = func(ctx context.Context, site string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+site+"/", nil)
	if err != nil {
		return err
	}
	straight := http.Client{
		Transport:     &http.Transport{DialContext: (&net.Dialer{}).DialContext}, // no proxy from the environment
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	answer, err := straight.Do(request)
	if err != nil {
		return err
	}
	time.AfterFunc(2*time.Second, func() { answer.Body.Close() }) // open for as long as somebody looks for it
	return nil
}

// --- the rest ---

func (c *cli) logs(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	read := func() ([]string, error) {
		text := ""
		err := c.ask("journal", nil, &text)
		lines := []string{}
		for line := range strings.Lines(text) {
			if line = strings.TrimRight(line, "\r\n"); line != "" {
				lines = append(lines, line)
			}
		}
		return lines, err
	}
	lines, err := read()
	if err != nil {
		return err
	}
	if c.json && !c.has("--follow") {
		return c.print(map[string]any{"lines": lines})
	}
	show := func(line string) error {
		if c.json {
			return c.print(map[string]string{"line": line})
		}
		_, err := fmt.Fprintln(c.Out, line)
		return err
	}
	for _, line := range lines {
		if err := show(line); err != nil {
			return nil // nobody reads any more: "vpnhub logs | head"
		}
	}
	for c.has("--follow") {
		time.Sleep(time.Second)
		next, err := read()
		if errors.Is(err, client.ErrNoService) {
			continue // it starts again, after an update for example
		}
		if err != nil {
			return err
		}
		seen := map[string]int{}
		for _, line := range lines {
			seen[line]++
		}
		for i, line := range next {
			if seen[line]--; seen[line] < 0 && i > 0 { // the first one may be cut
				if err := show(line); err != nil {
					return nil
				}
			}
		}
		lines = next
	}
	return nil
}

type device struct{ Name, OS, Version string }

func (c *cli) update(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	var own device
	if err := c.ask("device", nil, &own); err != nil {
		return err
	}
	offered := ""
	if err := c.ask("offer", nil, &offered); err != nil {
		if errors.Is(err, client.ErrNoService) {
			return err
		}
		return c.failed("offline", "не получилось узнать о новой версии. Проверьте интернет и попробуйте ещё раз", "cannot find out about a new version. Check the internet and try again")
	}
	if offered == "" {
		if c.json {
			return c.print(map[string]any{"version": own.Version, "available": nil, "installing": false})
		}
		c.say(c.tr("Новее ничего нет, у вас ", "There is nothing newer, you have ") + own.Version)
		return nil
	}
	if c.has("--check") {
		if c.json {
			return c.print(map[string]any{"version": own.Version, "available": offered, "installing": false})
		}
		c.say(c.tr("Есть версия "+offered+", у вас "+own.Version+". Поставить: vpnhub update", "Version "+offered+" is out, you have "+own.Version+". To install it: vpnhub update"))
		return nil
	}
	c.note(c.tr("Загружаем ", "Loading ") + offered + "…")
	loaded, stop := make(chan struct{}), func() {}
	if c.Terminal && !c.json {
		stop = c.showLoading(loaded)
	}
	err := c.ask("update", nil, nil)
	close(loaded)
	stop()
	if err == nil {
		err = c.ask("install", "terminal", nil)
	}
	if err != nil {
		return &problem{failed, "failed", c.tr("обновить не получилось. Подробности: vpnhub logs", "the update failed. Details: vpnhub logs")}
	}
	if c.json {
		return c.print(map[string]any{"version": own.Version, "available": offered, "installing": true})
	}
	c.say(c.tr("Ставится "+offered+". VPN прервётся меньше чем на минуту. Проверить: vpnhub version",
		"Installing "+offered+". The VPN pauses for less than a minute. To check: vpnhub version"))
	return nil
}

func (c *cli) showLoading(loaded chan struct{}) (stop func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-loaded:
				fmt.Fprint(c.Err, "\r      \r")
				return
			case <-time.After(500 * time.Millisecond):
				if now, err := c.status(); err == nil && now.Update != nil {
					fmt.Fprintf(c.Err, "\r%3d%% ", *now.Update)
				}
			}
		}
	}()
	return func() { <-done }
}

func (c *cli) showVersion(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	var service device
	err := c.ask("device", nil, &service)
	if c.json {
		out := map[string]any{"version": c.version, "service": nil, "system": runtime.GOOS + "/" + runtime.GOARCH}
		if err == nil {
			out["service"] = service.Version
		}
		return c.print(out)
	}
	c.say("vpnhub " + c.version)
	if err != nil {
		c.note(c.tr("Служба VPN Hub не отвечает", "The VPN Hub service does not answer"))
	} else if service.Version != c.version {
		c.say(c.tr("служба ", "service ") + service.Version)
	}
	return nil
}
