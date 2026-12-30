package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

func needCommands() []command {
	return []command{
		{
			name: "need", args: "[<service|site>] [vpn|direct|auto|usual|check]", about: [2]string{"какому сервису нужен VPN, а какому нет", "which service needs the VPN and which does not"},
			more: [2]string{
				"Сервис — это youtube, spotify или любой его сайт, с ним меняются все его адреса. auto — напрямую в тех сетях, где он открывается без VPN, и через VPN в остальных. usual убирает выбор. check проверяет, открывается ли сервис в этой сети без VPN, это до 30 секунд. Проверка идёт мимо VPN, поэтому провайдер увидит имя сайта. VPN при этом не переподключается.",
				"A service is youtube, spotify or any site of it, and all its addresses go along. auto goes direct in the networks where it opens without the VPN and through the VPN in all others. usual takes the choice away. check finds out whether it opens in this network without the VPN, which takes up to 30 seconds. The check goes past the VPN, so the provider sees the name of the site. The VPN does not connect again for any of this."},
			examples: []string{"vpnhub need", "vpnhub need youtube", "vpnhub need youtube check", "vpnhub need youtube auto"}, run: (*cli).need,
		},
		{
			name: "traffic", args: "[<days>|forget]", about: [2]string{"какой сервис сколько занял", "how much every service has taken"},
			more: [2]string{
				"Без числа — за 30 дней, больше не хранится. Счёт включает vpnhub settings count-traffic on. Числа остаются на этом компьютере, forget стирает их.",
				"Without a number it is about 30 days, nothing older is kept. vpnhub settings count-traffic on turns the counting on. The numbers stay on this computer, forget erases them."},
			examples: []string{"vpnhub traffic", "vpnhub traffic 7", "vpnhub traffic forget"}, run: (*cli).traffic,
		},
		{
			name: "advice", args: "[yes|later|never]", about: [2]string{"совет приложения, чему VPN не нужен", "the advice of the app about what may do without the VPN"},
			more: [2]string{
				"Приложение находит сервис, который занимает много, если счёт включён и окно запущено. yes пускает его напрямую там, где он открывается без VPN, later отвечает «не сейчас», never просит больше не советовать про него.",
				"The app finds a service that takes much while the counting is on and the window runs. yes lets it go direct where it opens without the VPN, later says not now, never asks for no more advice about it."},
			examples: []string{"vpnhub advice", "vpnhub advice yes"}, run: (*cli).advice,
		},
		{
			name: "connections", about: [2]string{"что открыто сейчас и каким путём", "what is open now, and which way it goes"},
			more:     [2]string{"Одна строка на сайт: имя, путь и байты. Нигде не запоминается.", "One line for each site: the name, the way and the bytes. It is kept nowhere."},
			examples: []string{"vpnhub connections"}, run: (*cli).open,
		},
	}
}

var needWays = []string{"vpn", "direct", "auto"}

type service struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Name  string   `json:"name"`
	Sites []string `json:"sites"`
}

type needJSON struct {
	service
	Way  *string   `json:"way"` // what the person has chosen, or null
	Now  *string   `json:"now"` // where that leads in this network: vpn or direct
	Past *pastJSON `json:"withoutVpn"`
}

// pastJSON is what the check without the VPN has found in this network.
type pastJSON struct {
	Result string  `json:"result"` // opens, closed, refuses, unsure
	Why    *string `json:"why"`
	At     string  `json:"at"`
}

type past struct{ Result, Why, At string }

func (p past) json() *pastJSON {
	out := &pastJSON{Result: p.Result, At: p.At}
	if p.Why != "" {
		out.Why = &p.Why
	}
	return out
}

// askJSON is for the methods that answer with JSON in a text.
func (c *cli) askJSON(method string, args, result any) error {
	text := ""
	if err := c.ask(method, args, &text); err != nil || text == "" {
		return err
	}
	return json.Unmarshal([]byte(text), result)
}

func (c *cli) needOf(a *app, known map[string]past, about service) needJSON {
	out := needJSON{service: about}
	if found, ok := known[about.ID]; ok {
		out.Past = found.json()
	}
	if way := a.Services[about.ID]; slices.Contains(needWays, way) {
		now := way
		if out.Way = &way; way == "auto" {
			if now = "vpn"; known[about.ID].Result == "opens" {
				now = "direct"
			}
		}
		out.Now = &now
	}
	return out
}

func (c *cli) wayWord(need needJSON) string {
	direct, vpn := c.tr("напрямую", "direct"), c.tr("через VPN", "through the VPN")
	switch {
	case need.Way == nil:
		return c.tr("как обычно", "as usual")
	case *need.Way == "auto" && *need.Now == "direct":
		return c.tr("само, сейчас ", "by itself, now ") + direct
	case *need.Way == "auto":
		return c.tr("само, сейчас ", "by itself, now ") + vpn
	case *need.Way == "direct":
		return direct
	}
	return vpn
}

func (c *cli) pastWord(p *pastJSON) string {
	switch {
	case p == nil:
		return c.tr("ещё не проверяли", "not checked yet")
	case p.Result == "opens":
		return c.tr("открывается", "opens")
	case p.Result == "refuses":
		return c.tr("открывается, но не пускает", "opens, but does not let you in")
	case p.Why != nil && (*p.Why == "frozen" || *p.Why == "slow"):
		return c.tr("открывается, но замирает", "opens, but stands still")
	case p.Result == "closed":
		return c.tr("не открывается", "does not open")
	case p.Why != nil && *p.Why == "network":
		return c.tr("не получилось проверить, сеть не отвечает", "the check did not work, the network does not answer")
	}
	return c.tr("точно не понять", "hard to tell")
}

func (c *cli) need(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	known := map[string]past{}
	if err := c.askJSON("openedPast", nil, &known); err != nil {
		return err
	}
	if len(args) == 0 {
		all, rows := []needJSON{}, [][]string{}
		for _, id := range slices.Sorted(maps.Keys(a.Services)) {
			about := service{ID: id, Kind: "site", Name: id, Sites: []string{}}
			if err := c.askJSON("service", id, &about); err != nil {
				return err
			}
			one := c.needOf(a, known, about)
			all, rows = append(all, one), append(rows, []string{about.Name, about.ID, c.wayWord(one)})
		}
		if c.json {
			return c.print(map[string]any{"needs": all})
		}
		if len(all) == 0 {
			c.note(c.tr("Пока ничего не выбрано. Например: vpnhub need youtube direct", "Nothing is chosen yet. For example: vpnhub need youtube direct"))
			return nil
		}
		c.table([]string{c.tr("Сервис", "Service"), c.tr("В командах", "In commands"), c.tr("Путь", "Way")}, rows)
		return nil
	}
	about := service{Sites: []string{}}
	if err := c.askJSON("service", strings.ToLower(args[0]), &about); err != nil {
		return err
	}
	if about.ID == "" {
		return &problem{misused, "no_such_service", c.tr("нет такого сервиса: ", "no such service: ") + args[0] + ". " + c.tr("Напишите его сайт, например example.com", "Write its site, such as example.com")}
	}
	if len(args) > 1 {
		if err := c.nothingMore(args[2:]); err != nil {
			return err
		}
		switch way := strings.ToLower(args[1]); {
		case way == "check":
			c.note(c.tr("Открываем без VPN, это до 30 секунд…", "Opening it without the VPN, this takes up to 30 seconds…"))
			found := past{}
			if err := c.askJSON("opensPast", about.ID, &found); err != nil {
				return err
			}
			known[about.ID] = found
		case way != usual && !slices.Contains(needWays, way):
			return c.misused(c.tr("путь — vpn, direct, auto, usual или check: ", "the way is vpn, direct, auto, usual or check: ") + args[1])
		case way != usual && slices.Contains([]string{"cdn"}, about.Kind):
			return &problem{failed, "shared_network", about.Name + c.tr(": через эту сеть работают сайты всех, отдельного пути у неё не бывает", ": this network carries the sites of everybody and cannot have a way of its own")}
		case way != a.Services[about.ID] && (way != usual || a.Services[about.ID] != ""):
			if err := c.edit(atOnce, func(state map[string]any) { chooseNeed(state, about.ID, way) }); err != nil {
				return err
			}
			c.shareSoon()
			if a, err = c.load(); err != nil {
				return err
			}
		}
	}
	one := c.needOf(a, known, about)
	if c.json {
		return c.print(one)
	}
	c.say(about.Name + ": " + c.wayWord(one) + c.tr(". Без VPN в этой сети: ", ". Without the VPN in this network: ") + c.pastWord(one.Past))
	way, err := c.ownWayOf(a, about.Sites[0])
	if err == nil && way != nil {
		c.say(c.tr("Но свой путь важнее. ", "But a way of its own comes first. ") + c.wayLine(a, way))
	}
	return err
}

// chooseNeed is AppModel.need: the other devices of the person hear about it through the hub.
func chooseNeed(state map[string]any, id, way string) {
	needs, _ := state["services"].(map[string]any)
	if needs == nil {
		needs = map[string]any{}
		state["services"] = needs
	}
	if delete(needs, id); way != usual {
		needs[id] = way
	}
	touch(state, id)
}

const keptDays = 30 // the same as usageDays in core/usage.go

func (c *cli) traffic(args []string) error {
	days := keptDays
	if len(args) > 0 {
		if err := c.nothingMore(args[1:]); err != nil {
			return err
		}
		if args[0] == "forget" {
			if err := c.ask("forgetUsed", nil, nil); err != nil {
				return err
			}
			if err := c.edit(byItself, func(state map[string]any) { delete(state, "advice") }); err != nil {
				return err
			}
			if c.json {
				return c.print(map[string]any{"forgotten": true})
			}
			c.say(c.tr("Числа стёрты", "The numbers are erased"))
			return nil
		}
		n, err := strconv.Atoi(args[0])
		if err != nil || n < 1 || n > keptDays {
			return c.misused(c.tr("число дней — от 1 до 30: ", "the number of days is from 1 to 30: ") + args[0])
		}
		days = n
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	type item struct {
		ID     string `json:"id"`
		Kind   string `json:"kind"`
		Name   string `json:"name"`
		VPN    int64  `json:"vpnBytes"`
		Direct int64  `json:"directBytes"`
	}
	var used struct {
		From  string
		Items []struct {
			ID, Kind, Name string
			VPN, Direct    int64
		}
	}
	if err := c.askJSON("used", days, &used); err != nil {
		return err
	}
	all, rows := []item{}, [][]string{}
	for _, one := range used.Items {
		name := one.Name
		switch one.Kind {
		case "noname":
			name = c.tr("адреса без имени", "addresses without a name")
		case "rest":
			name = c.tr("остальное", "the rest")
		}
		all = append(all, item{one.ID, one.Kind, plain(one.Name), one.VPN, one.Direct})
		rows = append(rows, []string{plain(name), c.bytes(one.VPN), c.bytes(one.Direct)})
	}
	if c.json {
		out := map[string]any{"counting": a.Usage, "days": days, "from": nil, "items": all}
		if used.From != "" {
			out["from"] = used.From
		}
		return c.print(out)
	}
	if !a.Usage {
		c.note(c.tr("Счёт выключен. Включить: vpnhub settings count-traffic on", "The counting is off. To turn it on: vpnhub settings count-traffic on"))
	}
	if len(rows) == 0 {
		c.note(c.tr("Пока пусто", "Nothing yet"))
		return nil
	}
	c.table([]string{c.tr("Сервис", "Service"), c.tr("Через VPN", "VPN"), c.tr("Напрямую", "Direct")}, rows)
	return nil
}

func (c *cli) bytes(n int64) string {
	units := []string{c.tr("Б", "B"), c.tr("КБ", "KB"), c.tr("МБ", "MB"), c.tr("ГБ", "GB"), c.tr("ТБ", "TB")}
	size, i := float64(n), 0
	for ; size >= 1024 && i < len(units)-1; i++ {
		size /= 1024
	}
	if i == 0 || size >= 10 {
		return fmt.Sprintf("%.0f %s", size, units[i])
	}
	return fmt.Sprintf("%.1f %s", size, units[i])
}

const adviceStays = 3 * 24 * time.Hour // see Advice.stays in lib/needs.dart

func (c *cli) advice(args []string) error {
	state, err := c.state()
	if err != nil {
		return err
	}
	saved, _ := state["advice"].(map[string]any)
	id, _ := saved["id"].(string)
	name, _ := saved["name"].(string)
	at := time.UnixMilli(int64(whole(saved["at"])))
	waits := id != "" && state["usage"] == true && saved["answered"] != true && needsIn(state)[id] == "" && time.Since(at).Abs() < adviceStays
	if len(args) > 0 {
		if err := c.nothingMore(args[1:]); err != nil {
			return err
		}
		if !slices.Contains([]string{"yes", "later", "never"}, args[0]) {
			return c.misused(c.tr("ответ — yes, later или never", "the answer is yes, later or never"))
		}
		if !waits {
			return c.failed("no_advice", "совета сейчас нет", "there is no advice now")
		}
		err := c.edit(atOnce, func(state map[string]any) {
			if saved, _ := state["advice"].(map[string]any); saved != nil {
				saved["answered"] = true
			}
			switch args[0] {
			case "yes":
				chooseNeed(state, id, "auto")
			case "never":
				state["quiet"] = append(without(state["quiet"], []string{id}), id)
			}
		})
		if err != nil {
			return err
		}
		if args[0] == "yes" {
			c.shareSoon()
		}
		if state, err = c.state(); err != nil {
			return err
		}
		waits = false
	}
	if c.json {
		out := map[string]any{"advice": nil, "quiet": texts(state["quiet"])}
		if waits {
			out["advice"] = map[string]any{"id": id, "name": plain(name), "vpnBytes": whole(saved["vpn"]), "allBytes": whole(saved["all"]), "at": at.UTC().Format(time.RFC3339)}
		}
		return c.print(out)
	}
	switch {
	case waits:
		c.say(plain(name) + c.tr(" занял ", " took ") + c.bytes(int64(whole(saved["vpn"]))) + c.tr(" из ", " of ") + c.bytes(int64(whole(saved["all"]))) +
			c.tr(". Проверить, открывается ли он без VPN: vpnhub need "+id+" check. Согласиться: vpnhub advice yes", ". To check whether it opens without the VPN: vpnhub need "+id+" check. To agree: vpnhub advice yes"))
	case len(args) > 0:
		c.say(c.tr("Хорошо", "All right"))
	default:
		c.say(c.tr("Совета сейчас нет", "There is no advice now"))
	}
	return nil
}

// open is one line for each site and way: a page opens many connections.
func (c *cli) open(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	list := []connection{}
	if err := c.askJSON("connections", nil, &list); err != nil {
		return err
	}
	type item struct {
		Site     string    `json:"site"`
		Way      string    `json:"way"` // vpn, direct, own, blocked
		City     *cityJSON `json:"city"`
		Protocol *string   `json:"protocol"`
		Own      *string   `json:"own"`
		Bytes    int64     `json:"bytes"`
		key      string
		text     string
	}
	all := []*item{}
	for _, one := range list {
		key := one.Site + " " + one.Way
		if i := slices.IndexFunc(all, func(have *item) bool { return have.key == key }); i >= 0 {
			all[i].Bytes += one.Bytes
			continue
		}
		next := &item{Site: plain(one.Site), Bytes: one.Bytes, key: key}
		switch server, protocol, _ := strings.Cut(one.Way, "/"); {
		case one.Way == "DIRECT":
			next.Way, next.text = "direct", c.tr("напрямую", "direct")
		case one.Way == "REJECT":
			next.Way, next.text = "blocked", c.tr("закрыт", "blocked")
		case a.ownFile(one.Way) != nil:
			next.Way, next.Own = "own", &a.ownFile(one.Way).Name
			next.text = *next.Own
		default:
			next.Way, next.Protocol, next.text = "vpn", &protocol, "VPN"
			if next.City = cityOf(a.hub(a.status.Hub).server(server)); next.City != nil {
				next.text += ", " + next.City.Name
			}
		}
		all = append(all, next)
	}
	if c.json {
		return c.print(map[string]any{"connections": all})
	}
	if a.State != "on" {
		c.note(c.tr("Открытые сайты видны, пока VPN включён", "Open sites are known while the VPN is on"))
		return nil
	}
	rows := [][]string{}
	for _, one := range all {
		rows = append(rows, []string{one.Site, one.text, c.bytes(one.Bytes)})
	}
	c.table([]string{c.tr("Сайт", "Site"), c.tr("Путь", "Way"), c.tr("Объём", "Size")}, rows)
	return nil
}
