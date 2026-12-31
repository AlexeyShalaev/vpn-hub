package cli

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// ownFile is a WireGuard file of the person, without its keys.
type ownFile struct {
	ID, Name string
	On       bool
	Networks []string
	Names    []string

	From, Item string // the subscription, and the name in its list

	kind string          // of its connection
	raw  json.RawMessage // with the keys, only for the service
}

func (o *ownFile) UnmarshalJSON(text []byte) error {
	type plainFile ownFile
	err := json.Unmarshal(text, (*plainFile)(o))
	var kind struct{ Core struct{ Type string } }
	_ = json.Unmarshal(text, &kind)
	o.kind = kind.Core.Type
	o.Name, o.raw = plain(o.Name), slices.Clone(text)
	return err
}

// whole files are for all the traffic, so they are cities.
func (o *ownFile) whole() bool { return slices.Contains(o.Networks, "0.0.0.0/0") }

func (o *ownFile) protocol() string {
	if o.kind == "" {
		return "wireguard"
	}
	return o.kind
}

func ownCommands() []command {
	return []command{
		{
			name: "import", args: "<file, key or link>", flags: []string{"--name", "--servers"}, about: [2]string{"добавить файл WireGuard, ключ или подписку", "add a WireGuard file, a key or a subscription"},
			more: [2]string{
				"Хаб для этого не нужен. Подойдёт .conf от WireGuard и AmneziaWG. Через него пойдут только сети из AllowedIPs, остальное как обычно. Файл для всего интернета станет ещё одним городом. Вместо файла можно написать -, тогда он читается со стандартного ввода. Команды из файла (PostUp и другие) не выполняются. Ключ vless://, trojan://, vmess://, ss://, hysteria2:// или vpn:// и ссылку на подписку https:// пишите в кавычках. Они останутся в истории терминала; чтобы не остались, положите их в файл. Из подписки берутся все серверы, если их не больше пяти. Иначе назовите нужные: --servers 'Берлин, Рига' или --servers all.",
				"No hub is needed for this. A .conf of WireGuard or AmneziaWG is fine. Only the networks of AllowedIPs go through it, the rest as usual. A file for the whole internet becomes one more city. Write - instead of the file to read the standard input. Commands in the file (PostUp and others) are never run. Put a vless://, trojan://, vmess://, ss://, hysteria2:// or vpn:// key and the https:// link of a subscription in quotes. They stay in the history of the terminal; put them into a file to avoid that. All servers of a subscription are taken when there are five or fewer. Otherwise name those you need: --servers 'Berlin, Riga' or --servers all."},
			examples: []string{"vpnhub import cluster.conf", "vpnhub import cluster.conf --name Работа", "vpnhub import 'vless://…'", "vpnhub import 'https://…' --servers 'Берлин, Рига'"}, run: (*cli).importOwn,
		},
		{
			name: "own", args: "[on|off|remove|rename|names <file>]", flags: []string{"--yes", "--name"}, about: [2]string{"свои файлы WireGuard и ключи", "WireGuard files and keys of your own"},
			more: [2]string{
				"names показывает и меняет адреса, которые открываются только внутри: их имена узнаёт DNS из файла. Удаление стирает и ключи.",
				"names shows and changes the sites that open only inside: the DNS server of the file answers for them. Removing a file also erases its keys."},
			examples: []string{"vpnhub own", "vpnhub own off Работа", "vpnhub own names Работа cluster.local git.study.example", "vpnhub own rename Работа --name Кластер", "vpnhub own remove Работа"}, run: (*cli).own,
		},
		subsCommand(),
	}
}

// addOwnCities makes a city of every file for the whole internet.
func (a *app) addOwnCities(c *cli) {
	h := a.hub(a.Active)
	if len(a.Hubs) == 0 {
		if a.Alone == nil {
			a.Alone = &hub{}
		}
		h = a.Alone
		h.ID, h.alone, h.Name = client.Alone, true, c.tr("свои подключения", "your own connections")
	}
	if h == nil {
		return
	}
	for _, o := range a.Own {
		if o.On && o.whole() {
			h.servers = append(h.servers, &server{
				ID: o.ID, Name: o.Name, Location: c.tr("своё подключение", "your own connection"), State: "ready", hub: h, own: o,
				Connections: []way{{Proto: o.protocol(), State: "ready"}},
			})
		}
	}
}

// probe tries one connection of a server.
func (c *cli) probe(s *server, protocol string) (ms *int, trouble *string) {
	text, silent := "", "connect"
	var answer struct {
		MS    *int
		Error *string
	}
	var err error
	if s.own != nil && (s.hub == nil || !s.hub.alone) {
		err = c.ask("ownProbe", s.own.raw, &text)
	} else {
		err = c.ask("probe", map[string]string{"hub": s.hub.ID, "name": s.ID + "/" + protocol}, &text)
	}
	if err != nil || json.Unmarshal([]byte(text), &answer) != nil {
		return nil, &silent
	}
	return answer.MS, answer.Error
}

func (a *app) ownFile(id string) *ownFile {
	for _, o := range a.Own {
		if o.ID == id {
			return o
		}
	}
	return nil
}

// findOwn understands the name of a file or its beginning.
func (c *cli) findOwn(a *app, text string) (*ownFile, error) {
	names, best, found := []string{}, unlike, []*ownFile{}
	for _, o := range a.Own {
		if o.ID == text || strings.EqualFold(o.Name, text) {
			return o, nil
		}
		names = append(names, o.Name)
		fits := closeness(spellings(text), o.Name)
		if fits < best {
			best, found = fits, nil
		}
		if fits == best && fits < unlike {
			found = append(found, o)
		}
	}
	switch {
	case len(found) == 1 && spellings(text)[0] != "":
		return found[0], nil
	case len(a.Own) == 0:
		return nil, &problem{misused, "no_such_file", c.tr("своих файлов ещё нет. Добавить: vpnhub import <файл>", "no files of your own yet. To add one: vpnhub import <file>")}
	case len(found) > 1:
		return nil, &problem{misused, "several_files", c.tr("подходят несколько: ", "several fit: ") + strings.Join(names, ", ")}
	}
	return nil, &problem{misused, "no_such_file", c.tr("нет такого файла: ", "no such file: ") + text + ". " + c.tr("Есть: ", "There are: ") + strings.Join(names, ", ")}
}

type ownJSON struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	On       bool     `json:"on"`
	City     bool     `json:"city"` // for the whole internet
	Networks []string `json:"networks"`
	Names    []string `json:"names"`
	Health   *string  `json:"health"` // ok, down, or null when nothing went there lately
	Sub      *string  `json:"subscription"`
}

func (a *app) ownOf(o *ownFile) ownJSON {
	out := ownJSON{o.ID, o.Name, o.On, o.whole(), o.Networks, append([]string{}, o.Names...), nil, nil}
	if s := a.sub(o.From); s != nil {
		out.Sub = &s.Name
	}
	if health := a.Core.Own[o.ID]; a.State == "on" && health != "" {
		out.Health = &health
	}
	return out
}

func (a *app) ownList() []ownJSON {
	out := []ownJSON{}
	for _, o := range a.Own {
		out = append(out, a.ownOf(o))
	}
	return out
}

func (c *cli) silentOwn(o *ownFile) string {
	text := o.Name + c.tr(": сервер не отвечает", ": the server does not answer")
	if !o.whole() {
		text += c.tr(". Его сети сейчас закрыты, остальное работает", ". Its networks are closed now, the rest works")
	}
	return text
}

func (c *cli) own(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return c.showOwn(a)
	}
	does, args := args[0], args[1:]
	if !slices.Contains([]string{"on", "off", "remove", "rename", "names"}, does) {
		return c.misused(c.tr("нужно on, off, remove, rename или names, например: vpnhub own off Работа", "on, off, remove, rename or names is needed, for example: vpnhub own off Work"))
	}
	if len(args) == 0 {
		return c.misused(c.tr("какой файл? Список: vpnhub own", "which file? The list: vpnhub own"))
	}
	if does == "names" {
		return c.ownNames(a, args[0], args[1:])
	}
	o, err := c.findOwn(a, strings.Join(args, " "))
	if err != nil {
		return err
	}
	if does == "rename" {
		return c.renameOwn(a, o)
	}
	wasOn, rivals := o.On, []string{}
	switch does {
	case "on":
		if rivals, err = c.rivals(a, o); err != nil {
			return err
		}
	case "remove":
		if !c.has("--yes") && c.Reads && !c.asks(c.tr("Удалить «"+o.Name+"» вместе с ключами?", "Remove “"+o.Name+"” with its keys?")) {
			return c.failed("cancelled", "ничего не удалено", "nothing was removed")
		}
	}
	err = c.change(func(state map[string]any) {
		list, _ := state["own"].([]any)
		next := []any{}
		for _, one := range list {
			file, _ := one.(map[string]any)
			id, _ := file["id"].(string)
			if id == o.ID && does == "remove" {
				continue
			}
			if id == o.ID {
				file["on"] = does == "on"
			} else if slices.Contains(rivals, id) {
				file["on"] = false
			}
			next = append(next, one)
		}
		state["own"] = next
		if does != "on" { // the city is gone
			leaveCities(state, []string{o.ID})
		}
		keepAutomatic(state)
	})
	if err != nil {
		return err
	}
	if a.State != "off" && (does == "on") != wasOn {
		if err := c.again(); err != nil {
			return err
		}
	}
	if does != "on" {
		if c.json {
			if a, err = c.load(); err != nil {
				return err
			}
			return c.showOwn(a)
		}
		if does == "remove" {
			c.say(o.Name + c.tr(": удалён вместе с ключами", ": removed with its keys"))
		} else {
			c.say(o.Name + c.tr(": выключен", ": off"))
		}
		return nil
	}
	for _, id := range rivals {
		c.say(a.ownFile(id).Name + c.tr(": выключен", ": off"))
	}
	return c.tellOwn(o.ID, nil)
}

func (c *cli) renameOwn(a *app, o *ownFile) error {
	name := strings.TrimSpace(plain(c.flags["--name"]))
	if n := utf8.RuneCountInString(name); n < 1 || n > 40 {
		return c.misused(c.tr("новое имя от 1 до 40 знаков: --name Кластер", "the new name has 1 to 40 signs: --name Cluster"))
	}
	if slices.ContainsFunc(a.Own, func(other *ownFile) bool { return other != o && strings.EqualFold(other.Name, name) }) {
		return c.failed("name_taken", "файл «"+name+"» уже есть", "there is “"+name+"” already")
	}
	err := c.edit(byItself, func(state map[string]any) {
		list, _ := state["own"].([]any)
		for _, one := range list {
			if file, ok := one.(map[string]any); ok && file["id"] == o.ID {
				file["name"] = name
			}
		}
	})
	if err != nil {
		return err
	}
	if a, err = c.load(); err != nil {
		return err
	}
	return c.showOwn(a)
}

type obstacles struct {
	Clash []struct {
		ID   string
		What []string
	}
	Home []string
}

func (c *cli) obstacles(a *app, o *ownFile) (found obstacles, err error) {
	all, text := []json.RawMessage{o.raw}, ""
	for _, other := range a.Own {
		if other.ID != o.ID {
			all = append(all, other.raw)
		}
	}
	if err = c.ask("ownLook", map[string]any{"own": all, "id": o.ID}, &text); err == nil {
		err = json.Unmarshal([]byte(text), &found)
	}
	return found, err
}

// rivals are the files that have to go off for this one. The person decides.
func (c *cli) rivals(a *app, o *ownFile) ([]string, error) {
	found, err := c.obstacles(a, o)
	if err != nil || len(found.Clash) == 0 {
		return nil, err
	}
	ids, names, what := []string{}, []string{}, []string{}
	for _, one := range found.Clash {
		ids, names, what = append(ids, one.ID), append(names, a.ownFile(one.ID).Name), append(what, one.What...)
	}
	text := strings.Join(what, ", ") + c.tr(" уже идёт через ", " already goes through ") + strings.Join(names, ", ")
	if c.has("--yes") || c.Reads && c.asks(text+". "+c.tr("Выключить и включить «"+o.Name+"»?", "Turn that off and “"+o.Name+"” on?")) {
		return ids, nil
	}
	return nil, &problem{failed, "clash", text + ". " + c.tr("Включить вместо: vpnhub own on --yes ", "To turn this on instead: vpnhub own on --yes ") + quoted(o.Name)}
}

func quoted(name string) string {
	if strings.ContainsAny(name, " '\"()&") {
		return `"` + name + `"`
	}
	return name
}

// tellOwn checks a file that has just been turned on and tells about it.
func (c *cli) tellOwn(id string, ignored []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	o := a.ownFile(id)
	if o == nil {
		return c.failed("removed", "файл только что удалили", "the file has just been removed")
	}
	found, err := c.obstacles(a, o)
	if err != nil {
		return err
	}
	answers := false
	if o.On {
		c.note(c.tr("Проверяем сервер…", "Checking the server…"))
		ms, _ := c.probe(&server{own: o}, o.protocol())
		answers = ms != nil
	}
	if c.json {
		out := struct {
			ownJSON
			Answers bool     `json:"answers"`
			Home    []string `json:"sameAsHome"`
			Ignored []string `json:"ignored"`
		}{a.ownOf(o), answers, found.Home, append([]string{}, ignored...)}
		return c.print(out)
	}
	switch {
	case !o.On:
	case o.whole() && a.State == "off" && len(a.Hubs) == 0 && len(a.Alone.servers) == 1:
		c.say(o.Name + c.tr(": добавлен. Включить VPN: vpnhub on", ": added. To turn the VPN on: vpnhub on"))
	case o.whole():
		c.say(o.Name + c.tr(": ещё один город. Выбрать его: vpnhub city ", ": one more city. To choose it: vpnhub city ") + quoted(o.Name))
	default:
		c.say(o.Name + c.tr(": включён, через него идут ", ": on, it is the way to ") + strings.Join(append(slices.Clone(o.Networks), o.Names...), ", "))
	}
	if o.On && answers {
		c.say(c.tr("Сервер отвечает", "The server answers"))
	} else if o.On {
		c.say(c.tr("Сервер не отвечает. Проверьте, что этот же файл не включён в другой программе или на другом устройстве",
			"The server does not answer. Check that the same file is not on in another program or on another device"))
	}
	if o.On && !o.whole() && len(a.places()) == 0 {
		c.say(c.nothingYet(a))
	} else if o.On && !o.whole() && a.State == "off" {
		c.say(c.tr("VPN выключен, а файл работает вместе с ним: vpnhub on", "The VPN is off, and the file works together with it: vpnhub on"))
	}
	if len(found.Home) > 0 {
		c.say(c.tr("Эти адреса есть и в сети, где сейчас компьютер, туда они и пойдут: ", "The network around the computer has these addresses too, and they go there: ") + strings.Join(found.Home, ", "))
	}
	if len(ignored) > 0 {
		c.say(c.tr("Пропущено, приложению это не нужно: ", "Left out, the app has no use for it: ") + strings.Join(ignored, ", "))
	}
	return nil
}

func (c *cli) showOwn(a *app) error {
	if c.json {
		return c.print(map[string]any{"own": a.ownList()})
	}
	if len(a.Own) == 0 {
		c.note(c.tr("Своих файлов WireGuard нет. Добавить: vpnhub import <файл>", "No WireGuard files of your own. To add one: vpnhub import <file>"))
		return nil
	}
	rows := [][]string{}
	for _, o := range a.Own {
		where, about := strings.Join(append(slices.Clone(o.Networks), o.Names...), ", "), c.tr("включён", "on")
		if o.whole() {
			where = c.tr("весь интернет, это город", "the whole internet, it is a city")
		}
		switch {
		case !o.On:
			about = c.tr("выключен", "off")
		case a.State == "on" && a.Core.Own[o.ID] == "down":
			about = c.tr("сервер не отвечает", "the server does not answer")
		case a.State == "off":
			about = c.tr("включён, ждёт VPN", "on, waits for the VPN")
		}
		rows = append(rows, []string{o.Name, about, where})
	}
	c.table([]string{c.tr("Файл", "File"), c.tr("Состояние", "State"), c.tr("Что идёт через него", "What goes through it")}, rows)
	return nil
}

// ownNames shows the sites inside a file, or puts others in their place.
func (c *cli) ownNames(a *app, name string, sites []string) error {
	o, err := c.findOwn(a, name)
	if err != nil {
		return err
	}
	clean := []string{}
	for _, text := range sites {
		var one *string
		if err := c.ask("ownName", text, &one); err != nil {
			return err
		}
		if one == nil {
			return c.misused(c.tr("это не похоже на имя внутри сети: ", "this does not look like a name inside a network: ") + text)
		}
		if !slices.Contains(clean, *one) {
			clean = append(clean, *one)
		}
	}
	if len(sites) > 0 {
		err := c.change(func(state map[string]any) {
			list, _ := state["own"].([]any)
			for _, one := range list {
				if file, ok := one.(map[string]any); ok && file["id"] == o.ID {
					file["names"] = clean
				}
			}
		})
		if err != nil {
			return err
		}
		if o.On && a.State != "off" {
			if err := c.again(); err != nil {
				return err
			}
		}
		o.Names = clean
	}
	if c.json {
		return c.print(a.ownOf(o))
	}
	for _, one := range o.Names {
		c.say(one)
	}
	if len(o.Names) == 0 {
		c.note(c.tr("Имён нет, файл открывают только по адресам. Добавить: vpnhub own names ", "No names, the file opens only by addresses. To add some: vpnhub own names ") + quoted(o.Name) + " cluster.local")
	}
	return nil
}

const longestFile = 4 << 20 // a list of servers may be long

func (c *cli) importOwn(args []string) error {
	if len(args) != 1 {
		return c.misused(c.tr("нужен один файл, например: vpnhub import cluster.conf", "one file is needed, for example: vpnhub import cluster.conf"))
	}
	name, in := strings.TrimSpace(plain(c.flags["--name"])), c.In
	key := strings.Contains(args[0], "://")
	if key {
		in = strings.NewReader(args[0])
	} else if args[0] == "-" {
		if name == "" {
			key = true // or the name is inside
		}
	} else {
		file, err := os.Open(args[0])
		if err != nil {
			return &problem{failed, "no_such_file", c.tr("не получилось открыть файл: ", "cannot open the file: ") + err.Error()}
		}
		defer file.Close()
		in = file
		if name == "" {
			name = strings.TrimSuffix(plain(filepath.Base(args[0])), filepath.Ext(args[0]))
		}
	}
	text, err := io.ReadAll(io.LimitReader(in, longestFile+1))
	if err != nil || len(text) > longestFile || !utf8.Valid(text) {
		return c.failed("bad_file", "это не файл WireGuard и не ключ", "this is neither a WireGuard file nor a key")
	}
	if utf8.RuneCountInString(name) > 40 {
		return c.misused(c.tr("имя длиннее 40 знаков, дайте другое: --name", "the name is longer than 40 signs, give another one: --name"))
	}
	answer, found := "", struct {
		Link    string
		List    []map[string]any
		Own     map[string]any
		Ignored []string
		Error   *struct{ Ru, En string }
	}{}
	if err := c.ask("own", string(text), &answer); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(answer), &found); err != nil {
		return err
	}
	if found.Error != nil {
		return &problem{failed, "bad_file", c.tr(found.Error.Ru, found.Error.En)}
	}
	if found.Link != "" {
		return c.importList(found.Link, nil)
	}
	if found.List != nil {
		list := &serverList{}
		if err := json.Unmarshal([]byte(answer), list); err != nil {
			return err
		}
		return c.importList("", list)
	}
	if c.has("--servers") {
		return c.misused(c.tr("--servers нужен только списку серверов, а здесь одно подключение", "--servers is only for a list of servers, and this is one connection"))
	}
	if key && name == "" {
		inside, _ := found.Own["name"].(string)
		if name = strings.TrimSpace(plain(inside)); name == "" || utf8.RuneCountInString(name) > 40 {
			return c.misused(c.tr("внутри нет подходящего имени, дайте своё: --name", "there is no fitting name inside, give one: --name"))
		}
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(a.Own, func(o *ownFile) bool { return strings.EqualFold(o.Name, name) }) {
		return c.failed("name_taken", "файл «"+name+"» уже есть. Дайте другое имя: --name, или удалите прежний: vpnhub own remove "+quoted(name),
			"there is “"+name+"” already. Give another name: --name, or remove the old one: vpnhub own remove "+quoted(name))
	}
	found.Own["id"], found.Own["name"], found.Own["on"] = "own-"+strings.ToLower(rand.Text()[:10]), name, true
	raw, _ := json.Marshal(found.Own)
	o := &ownFile{}
	if err := json.Unmarshal(raw, o); err != nil {
		return err
	}
	way, err := c.obstacles(a, o)
	if err != nil {
		return err
	}
	if len(way.Clash) > 0 {
		found.Own["on"] = false
	}
	if err := c.change(func(state map[string]any) {
		list, _ := state["own"].([]any)
		state["own"] = append(list, found.Own)
	}); err != nil {
		return err
	}
	if len(way.Clash) > 0 {
		c.say(name + c.tr(": добавлен, но выключен. ", ": added, but it is off. ") + strings.Join(way.Clash[0].What, ", ") +
			c.tr(" уже идёт через ", " already goes through ") + a.ownFile(way.Clash[0].ID).Name + c.tr(". Включить вместо него: vpnhub own on ", ". To turn it on instead: vpnhub own on ") + quoted(name))
	} else if a.State != "off" && a.uses(o) {
		if err := c.again(); err != nil {
			return err
		}
	}
	return c.tellOwn(o.ID, found.Ignored)
}
