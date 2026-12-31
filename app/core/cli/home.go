package cli

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/athome"
	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// The window does the same in lib/screens/home_hub.dart.

func homeCommand() command {
	return command{
		name: "home", args: "[start|stop|run|update|open [<page>]|add [<user>@]<address>|key|api <method> <path> [<json>]|take <hub>|<file.vhb>|back|move [<user>@]<address>|cancel [<address>]|remove]",
		flags: []string{"--check", "--key", "--name", "--phone", "--domain", "--yes"}, about: [2]string{"хаб на этом компьютере", "a hub on this computer"},
		more: [2]string{
			"Хаб работает, пока открыто приложение, и виден только с этого компьютера. start скачивает его (около 60 МБ), запускает и подключает к нему этот компьютер. add ставит VPN на ваш сервер с Ubuntu или Debian: пароль от сервера команда спрашивает сама, а в скрипте берёт из переменной VPNHUB_SERVER_PASSWORD. --check только проверяет сервер, --key — файл ключа вместо пароля, --name — название сервера. open открывает панель, api делает в хабе всё, что умеет панель. key показывает ключ, которым открываются его копии. stop выключает хаб, VPN на серверах при этом работает. remove удаляет хаб вместе с данными. run держит хаб без окна приложения, пока не нажать Ctrl+C. take переносит сюда хаб с сервера или из файла копии, back возвращает его на тот же сервер, move ставит его на новый сервер, cancel отменяет переезд. Вместе с хабом переезжают люди, серверы и ключи. Для переезда нужны пароль от панели и ключ восстановления, в скрипте это переменные VPNHUB_PANEL_PASSWORD и VPNHUB_RECOVERY_KEY.",
			"The hub runs while the app is open, and only this computer sees it. start downloads it (about 60 MB), runs it and connects this computer to it. add puts a VPN on your server with Ubuntu or Debian: the command asks for the password of the server itself, and in a script it takes it from the variable VPNHUB_SERVER_PASSWORD. --check only checks the server, --key is the file of a key instead of a password, --name is the name of the server. open opens the panel, api does in the hub everything the panel can. key shows the key that opens its copies. stop turns the hub off, the VPN on the servers goes on working. remove deletes the hub with its data. run keeps the hub without the window of the app until Ctrl+C. take moves a hub here from a server or from the file of a copy, back returns it to the same server, move puts it on a new server, cancel calls a move off. People, servers and keys move with the hub. A move takes the password of the panel and the recovery key, in a script these are the variables VPNHUB_PANEL_PASSWORD and VPNHUB_RECOVERY_KEY."},
		examples: []string{"vpnhub home", "vpnhub home start", "vpnhub home add 203.0.113.7", "vpnhub home open /devices", "vpnhub home api GET /servers", "vpnhub home take hub.example.com", "vpnhub home move 203.0.113.7"}, run: (*cli).home,
	}
}

// Tests replace them.
var doHome, keepHome = athome.Do, func(ctx context.Context, hubs func() []athome.Remote) error {
	h, err := athome.Of()
	if err == nil {
		go h.Daily(ctx, hubs)
		h.Keep(ctx)
	}
	return err
}

func (c *cli) home(args []string) error {
	does := ""
	if len(args) > 0 {
		does, args = args[0], args[1:]
	}
	most := map[string]int{"open": 1, "add": 1, "api": 3, "take": 9, "move": 1, "cancel": 1}[does]
	if len(args) > most {
		return c.nothingMore(args[most:])
	}
	switch does {
	case "":
		return c.showHome()
	case "start", "update":
		return c.startHome(does)
	case "stop":
		if err := c.atHome(map[string]any{"do": "stop"}, nil); err != nil {
			return err
		}
		if _, err := c.homeComes(func(s athome.State) bool { return !s.Kept }); err != nil {
			return err
		}
		return c.showHome()
	case "run":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		if err := c.atHome(map[string]any{"do": "start"}, nil); err != nil {
			return err
		}
		c.say(c.tr("Хаб работает, пока открыта эта команда. Ctrl+C остановит его.", "The hub runs as long as this command does. Ctrl+C stops it."))
		return keepHome(ctx, func() []athome.Remote {
			text := ""
			_ = c.ask("read", "state", &text)
			return athome.Remotes(text)
		})
	case "open":
		var link struct{ URL string }
		if err := c.atHome(map[string]any{"do": "open", "to": strings.Join(args, "")}, &link); err != nil {
			return err
		}
		if c.json {
			return c.print(map[string]string{"url": link.URL})
		}
		return openURL(link.URL)
	case "add":
		if len(args) == 0 {
			return c.misused(c.tr("нужен адрес сервера: vpnhub home add 203.0.113.7", "the address of the server is needed: vpnhub home add 203.0.113.7"))
		}
		return c.addServer(args[0])
	case "key":
		var key struct {
			Key string `json:"key"`
		}
		if err := c.atHome(map[string]any{"do": "key"}, &key); err != nil {
			return err
		}
		if c.json {
			return c.print(key)
		}
		c.say(key.Key)
		return nil
	case "api":
		return c.askHome(args)
	case "take":
		if len(args) == 0 {
			return c.misused(c.tr("нужен хаб или файл копии: vpnhub home take hub.example.com", "a hub or the file of a copy is needed: vpnhub home take hub.example.com"))
		}
		return c.takeHome(strings.Join(args, " "))
	case "back":
		return c.backFromHome()
	case "move":
		if len(args) == 0 {
			return c.misused(c.tr("нужен адрес сервера: vpnhub home move 203.0.113.7", "the address of the server is needed: vpnhub home move 203.0.113.7"))
		}
		return c.moveHome(args[0])
	case "cancel":
		return c.cancelHome(args)
	case "remove":
		if err := c.sure("Удалить хаб с этого компьютера вместе с его данными? VPN на серверах останется, но управлять им будет нечем.",
			"Delete the hub on this computer with its data? The VPN on the servers stays, but nothing will manage it."); err != nil {
			return err
		}
		if err := c.atHome(map[string]any{"do": "remove"}, nil); err != nil {
			return err
		}
		return c.showHome()
	}
	return c.misused(c.tr("так не получится. Примеры: vpnhub help home", "this does not work like that. Examples: vpnhub help home"))
}

// atHome asks what the window asks too.
func (c *cli) atHome(ask map[string]any, into any) error {
	text, err := json.Marshal(ask)
	if err != nil {
		return err
	}
	said, err := doHome(context.Background(), string(text))
	if err != nil {
		return err
	}
	if into == nil {
		into = &struct{}{}
	}
	if slices.Contains([]any{"state", "added", "moving"}, ask["do"]) { // the trouble is a part of these
		return json.Unmarshal([]byte(said), into)
	}
	if trouble, err := heard(said, into); err != nil {
		return err
	} else if trouble != nil {
		return c.inWords(trouble)
	}
	return nil
}

func (c *cli) showHome() error {
	var s athome.State
	if err := c.atHome(map[string]any{"do": "state"}, &s); err != nil {
		return err
	}
	if c.json {
		return c.print(s)
	}
	if p := s.Place; p != nil {
		switch {
		case p.To != "":
			c.say(c.tr("Хаб переехал: ", "The hub has moved: ") + p.To + c.tr(". Если того сервера больше нет, хаб можно включить здесь: vpnhub home start --yes", ". If that server is gone, the hub can be turned on here: vpnhub home start --yes"))
			return nil
		case p.Host != "" && !p.Back:
			c.say(c.tr("Хаб переезжает на ", "The hub is moving to ") + p.Host + c.tr(". Продолжить: vpnhub home move ", ". To go on: vpnhub home move ") + p.Host + c.tr(", отменить: vpnhub home cancel ", ", to call it off: vpnhub home cancel ") + p.Host)
			return nil
		case p.Host != "" || p.Comes:
			c.say(c.tr("Хаб переезжает. Если переезд прервался, отмените его: vpnhub home cancel", "The hub is moving. If that was cut off, call it off: vpnhub home cancel"))
			return nil
		}
	}
	switch s.Stage {
	case "none":
		c.say(c.tr("Хаба на этом компьютере нет. Поставить: vpnhub home start", "There is no hub on this computer. To get one: vpnhub home start"))
	case "ready":
		c.say(c.tr("Хаб работает: ", "The hub runs: ") + s.URL + c.tr(", версия ", ", version ") + s.Version)
	case "off":
		c.say(c.tr("Хаб выключен. Включить: vpnhub home start", "The hub is off. To turn it on: vpnhub home start"))
	case "trouble":
		return c.inWords(s.Trouble)
	default:
		c.say(c.tr("Хаб запускается…", "The hub is starting…"))
	}
	if s.Trouble != nil {
		c.say(c.words(s.Trouble.Title) + ". " + c.words(s.Trouble.Text))
	}
	if s.Newer != "" {
		c.say(c.tr("Есть новая версия ", "There is a new version, ") + s.Newer + ": vpnhub home update")
	}
	return nil
}

// homeComes waits for a state of the hub and tells how far it is.
func (c *cli) homeComes(good func(athome.State) bool) (s athome.State, err error) {
	names := map[string]string{
		"file": c.tr("Скачиваю хаб…", "Downloading the hub…"), "unpack": c.tr("Распаковываю…", "Unpacking…"),
		"make": c.tr("Создаю базу данных…", "Making the database…"), "copy": c.tr("Сохраняю копию данных…", "Saving a copy of the data…"),
		"base": c.tr("Запускаю…", "Starting…"),
	}
	told, alone := "", 0
	for {
		s = athome.State{}
		if err := c.atHome(map[string]any{"do": "state"}, &s); err != nil {
			return s, err
		}
		switch {
		case good(s):
			return s, nil
		case s.Stage == "trouble" && s.Kept:
			return s, c.inWords(s.Trouble)
		case s.Kept:
			alone = 0
		default:
			if alone++; alone == 10 {
				return s, c.failed("nobody_keeps", "хаб работает, пока открыто приложение VPN Hub. Откройте его или выполните vpnhub home run",
					"the hub runs while the app VPN Hub is open. Open it, or run vpnhub home run")
			}
		}
		if name := names[s.Step]; name != "" && s.Kept && name != told {
			told = name
			c.note(name)
		}
		time.Sleep(lookAgain / 3)
	}
}

func (c *cli) startHome(does string) error {
	var before athome.State
	if err := c.atHome(map[string]any{"do": "state"}, &before); err != nil {
		return err
	}
	if err := c.atHome(map[string]any{"do": does, "sure": c.has("--yes")}, nil); err != nil {
		return err
	}
	s, err := c.homeComes(func(s athome.State) bool {
		// an update begins with the old version, that is still ready
		return s.Stage == "ready" && (does != "update" || before.Newer == "" || s.Version == before.Newer || s.Trouble != nil)
	})
	if err != nil {
		return err
	}
	if s.Trouble != nil {
		return c.inWords(s.Trouble)
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(a.Hubs, func(h *hub) bool { return h.URL == s.URL }) {
		return c.showHome()
	}
	c.note(c.tr("Подключаю этот компьютер…", "Connecting this computer…"))
	var own device
	if err := c.ask("device", nil, &own); err != nil {
		return err
	}
	var code struct{ Code string }
	if err := c.homeAPI("POST", "/client/pairings", map[string]string{"name": own.Name}, &code); err != nil {
		return err
	}
	h, err := c.pair(s.URL, map[string]string{"code": code.Code}, own, "")
	if err != nil {
		return err
	}
	h["name"] = c.tr("На этом компьютере", "On this computer")
	if err := c.addHub(h); err != nil {
		return err
	}
	return c.showHome()
}

// homeAPI asks the hub in the name of its owner.
func (c *cli) homeAPI(method, path string, body, into any) error {
	ask := map[string]any{"do": "ask", "method": method, "path": path, "language": c.tr("ru", "en")}
	if body != nil {
		ask["body"] = body
	}
	var answer athome.Answer
	if err := c.atHome(ask, &answer); err != nil {
		return err
	}
	if answer.Code >= 400 {
		var said struct{ Message string }
		_ = json.Unmarshal(answer.Body, &said)
		if said.Message == "" {
			said.Message = c.tr("хаб отказал: ", "the hub refused: ") + method + " " + path
		}
		return &problem{failed, "hub_refused", plain(said.Message)}
	}
	return json.Unmarshal(answer.Body, into)
}

func (c *cli) askHome(args []string) error {
	if len(args) < 2 || !strings.HasPrefix(args[1], "/") {
		return c.misused(c.tr("нужны метод и путь: vpnhub home api GET /servers", "a method and a path are needed: vpnhub home api GET /servers"))
	}
	var body any
	if len(args) == 3 {
		if !json.Valid([]byte(args[2])) {
			return c.misused(c.tr("третьим должен быть JSON", "the third one has to be JSON"))
		}
		body = json.RawMessage(args[2])
	}
	var answer json.RawMessage
	if err := c.homeAPI(strings.ToUpper(args[0]), args[1], body, &answer); err != nil {
		return err
	}
	return c.print(answer)
}

func (c *cli) addServer(place string) error {
	access, looked, err := c.inspect(place, true)
	if err != nil || c.has("--check") {
		return err
	}
	if !looked.Ready {
		return c.failed("server_unfit", "на этот сервер VPN не поставить", "a VPN cannot be put on this server")
	}
	wish := setup.Wish{Name: c.flags["--name"], Language: c.tr("ru", "en")}
	if err := c.agree(looked, &wish); err != nil {
		return err
	}
	if err := c.atHome(map[string]any{"do": "add", "access": access, "wish": wish}, nil); err != nil {
		return err
	}
	c.note(c.tr("Ставлю VPN. Это 3–7 минут, не закрывайте команду.", "Installing the VPN. It takes 3–7 minutes, keep the command open."))
	state, err := c.follow(func(now *setup.State) (*setup.Trouble, error) {
		return nil, c.atHome(map[string]any{"do": "added"}, now)
	})
	if err != nil {
		return err
	}
	if c.json {
		return c.print(state)
	}
	c.say(c.tr("VPN на сервере готов.", "The VPN on the server is ready."))
	return nil
}
