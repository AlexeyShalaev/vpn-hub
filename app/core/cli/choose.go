package cli

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/programs"
)

func chooseCommands() []command {
	return []command{
		{
			name: "auto", args: "[order|on|off|reset] [<city>...]", about: [2]string{"какие города и в каком порядке берёт «Авто»", "which cities the automatic choice takes, and in which order"},
			more: [2]string{
				"«Авто» берёт первый город сверху, который отвечает. order ставит названные вперёд, остальные идут за ними. off запрещает город, on разрешает снова. reset возвращает порядок хаба. Город из двух слов пишите в кавычках.",
				"The automatic choice takes the first city from the top that answers. order puts the named ones first, the rest follow. off forbids a city, on allows it again. reset brings back the order of the hub. Put a city of two words in quotes."},
			examples: []string{"vpnhub auto", "vpnhub auto order амстердам варшава", "vpnhub auto off вена", "vpnhub auto reset"}, run: (*cli).auto,
		},
		{
			name: "through", args: "[off|auto|<city>]", about: [2]string{"идти в город через ещё один сервер", "reach the city through one more server"},
			more: [2]string{
				"Оператор видит только первый сервер, сайты видят только город. Так медленнее. auto — первый сервер, который отвечает.",
				"The operator sees only the first server, sites see only the city. It is slower. auto is the first server that answers."},
			examples: []string{"vpnhub through", "vpnhub through варшава", "vpnhub through off"}, run: (*cli).entry,
		},
		{
			name: "ways", args: "[add|remove <what>...]", flags: []string{"--to", "--protocol", "--app"}, about: [2]string{"свой город для отдельных сайтов и сервисов", "a city of its own for some sites and services"},
			more: [2]string{
				"Что: сайты, сервис, например spotify, или ai — все ИИ-сервисы сразу. --to называет город или свой файл на весь интернет, --protocol — способ, а --app — программу вместо сайтов. Остальное идёт как обычно. Если город молчит, его сайты идут обычным путём, а если молчит свой файл — закрыты.",
				"What: sites, a service such as spotify, or ai for all AI services at once. --to names the city, or a file of your own for the whole internet, --protocol the protocol, and --app a program instead of sites. Everything else goes as usual. When the city is silent its sites go the usual way, when it is your own file they are closed."},
			examples: []string{"vpnhub ways", "vpnhub ways add youtube --to варшава", "vpnhub ways add example.com example.org --to амстердам --protocol xray", "vpnhub ways add --app firefox --to варшава", "vpnhub ways remove youtube"}, run: (*cli).ways,
		},
	}
}

// ofActive are the servers that the automatic choice may take: those of the hub in use, or the own ones without a hub.
func (a *app) ofActive() []*server {
	h := a.active()
	if h == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(h.servers), func(s *server) bool { return s.beside() })
}

// beside tells of an own server that stands next to those of a hub: only the person chooses it.
func (s *server) beside() bool { return s.own != nil && !s.hub.alone }

func idsOf(servers []*server) []string {
	ids := []string{}
	for _, s := range servers {
		ids = append(ids, s.ID)
	}
	return ids
}

// findHere finds a city of the hub in use.
func (c *cli) findHere(a *app, text string) (*server, error) {
	s, err := c.find(a, text)
	if err == nil && s.hub != a.active() {
		return nil, &problem{misused, "other_hub", s.Name + c.tr(": город другого хаба", ": a city of another hub")}
	}
	return s, err
}

func (c *cli) auto(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if err := c.needPlace(a); err != nil {
		return err
	}
	h := a.active()
	if h == nil {
		return c.failed("no_hub", "хаб не выбран: vpnhub city auto", "no hub is chosen: vpnhub city auto")
	}
	if len(args) > 0 {
		action, all, named := args[0], idsOf(a.ofActive()), []string{}
		if !slices.Contains([]string{"order", "on", "off", "reset"}, action) || (action == "reset") != (len(args) == 1) {
			return c.misused(c.tr("так не получится. Примеры: vpnhub help auto", "this does not work like that. Examples: vpnhub help auto"))
		}
		for _, text := range args[1:] {
			s, err := c.findHere(a, text)
			if err != nil {
				return err
			}
			if s.beside() {
				return &problem{misused, "own_file", s.Name + c.tr(": пока есть хаб, свои файлы «Авто» не берёт", ": while there is a hub, the automatic choice never takes your own files")}
			}
			named = append(named, s.ID)
		}
		order, skipped := h.Order, slices.Clone(h.Skipped)
		switch action {
		case "order":
			order = firstOf(named, firstOf(h.Order, all))
		case "on":
			skipped = slices.DeleteFunc(skipped, func(id string) bool { return slices.Contains(named, id) })
		case "off":
			if skipped = firstOf(nil, slices.Concat(skipped, named)); !slices.ContainsFunc(all, func(id string) bool { return !slices.Contains(skipped, id) }) {
				return c.failed("last_city", "нужен хотя бы один город", "at least one city is needed")
			}
		case "reset":
			order, skipped = nil, nil
		}
		if !slices.Equal(order, h.Order) || !slices.Equal(skipped, h.Skipped) {
			needed := byItself
			if h.Server == "" && a.status.Hub == h.ID {
				needed = again
			}
			err := c.edit(needed, func(state map[string]any) {
				saved := client.HubIn(state, h.ID)
				saved["order"], saved["skipped"] = append([]string{}, order...), append([]string{}, skipped...)
			})
			if err != nil {
				return err
			}
			if a, err = c.load(); err != nil {
				return err
			}
			if h = a.active(); h == nil {
				return c.needPlace(a)
			}
		}
	}
	type one struct {
		cityJSON
		On    bool `json:"on"`
		Ready bool `json:"ready"`
	}
	all, rows, servers := []one{}, [][]string{}, a.ofActive()
	for _, id := range firstOf(h.Order, idsOf(servers)) {
		s := h.server(id)
		next := one{*cityOf(s), !slices.Contains(h.Skipped, id), s.ready()}
		about := ""
		if !next.On {
			about = c.tr("выключен", "off")
		} else if !next.Ready {
			about = c.reason(s.State, s.Reason)
		}
		all, rows = append(all, next), append(rows, []string{s.Name, s.Location, about})
	}
	if c.json {
		return c.print(map[string]any{"chosen": h.Server == "", "cities": all})
	}
	c.table([]string{c.tr("Город", "City"), c.tr("Где", "Where"), ""}, rows)
	if h.Server != "" {
		c.note(c.tr("Сейчас выбран один город. Вернуть «Авто»: vpnhub city auto", "One city is chosen now. Back to the automatic choice: vpnhub city auto"))
	}
	return nil
}

func (c *cli) entry(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if err := c.needPlace(a); err != nil {
		return err
	}
	h := a.active()
	if h == nil {
		return c.failed("no_hub", "хаб не выбран: vpnhub city auto", "no hub is chosen: vpnhub city auto")
	}
	if text := strings.Join(args, " "); text != "" {
		next := ""
		switch {
		case isAuto(text):
			next = "auto"
		case strings.ToLower(text) != no:
			s, err := c.findHere(a, text)
			if err != nil {
				return err
			}
			if s.beside() || s.ID == h.Server {
				return &problem{misused, "not_first", s.Name + c.tr(": этот сервер не может стоять первым", ": this server cannot stand first")}
			}
			if !s.ready() {
				return &problem{failed, "city_not_ready", s.Name + ": " + c.reason(s.State, s.Reason)}
			}
			next = s.ID
		}
		if next != "" && len(slices.DeleteFunc(a.ofActive(), func(s *server) bool { return !s.ready() || s.ID == h.Server })) < 1 {
			return c.failed("one_server", "для этого нужны два готовых сервера", "this needs two servers that are ready")
		}
		if next != h.Through {
			needed := byItself
			if a.status.Hub == h.ID {
				needed = again
			}
			err := c.edit(needed, func(state map[string]any) { client.HubIn(state, h.ID)["through"] = next })
			if err != nil {
				return err
			}
			if needed == again && a.State != "off" {
				if _, err := c.waitWorking(45 * time.Second); err != nil {
					return err
				}
			}
			h.Through = next
		}
	}
	way := h.Through
	if way != "" && way == h.Server {
		way = "auto" // one server never stands at both ends
	}
	if c.json {
		return c.print(map[string]any{"on": way != "", "auto": way == "auto", "city": cityOf(h.server(way))})
	}
	switch s := h.server(way); {
	case way == "":
		c.say(no)
	case s != nil:
		c.say(s.Name)
	default:
		c.say(way)
	}
	return nil
}

var readySets = []string{"youtube", "telegram", "ai"}

func (c *cli) ways(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if len(args) > 0 {
		switch {
		case args[0] == "add" && (len(args) > 1 || c.has("--app")) && c.has("--to"):
			err = c.addWay(a, args[1:])
		case args[0] == "remove" && len(args) > 1 && !c.has("--to") && !c.has("--protocol") && !c.has("--app"):
			err = c.removeWays(a, args[1:])
		default:
			err = c.misused(c.tr("так не получится. Например: vpnhub ways add youtube --to варшава, vpnhub ways remove youtube",
				"this does not work like that. For example: vpnhub ways add youtube --to warsaw, vpnhub ways remove youtube"))
		}
		if err != nil {
			return err
		}
		if a, err = c.load(); err != nil {
			return err
		}
	}
	if c.json {
		return c.print(map[string]any{"ways": a.wayList()})
	}
	for _, w := range a.Ways {
		c.say(c.wayLine(a, w))
	}
	if len(a.Ways) == 0 {
		c.note(c.tr("Всё идёт обычным путём. Например: vpnhub ways add youtube --to варшава", "Everything goes the usual way. For example: vpnhub ways add youtube --to warsaw"))
	}
	return nil
}

// waysIn gives the ways as they are saved, with what this version does not know.
func waysIn(state map[string]any) []map[string]any {
	list, _ := state["ways"].([]any)
	out := []map[string]any{}
	for _, one := range list {
		if way, ok := one.(map[string]any); ok {
			out = append(out, way)
		}
	}
	return out
}

// leadElsewhere takes the sites out of all ways, and the ways that are empty then. The same as _take in lib/ways.dart.
func leadElsewhere(ways []map[string]any, sites []string) []map[string]any {
	return slices.DeleteFunc(ways, func(way map[string]any) bool {
		before := texts(way["sites"])
		if len(before) == 0 {
			return false
		}
		left := without(way["sites"], sites)
		way["sites"] = left
		return len(left) == 0
	})
}

func (c *cli) addWay(a *app, what []string) error {
	target, err := c.targetOf(a, c.flags["--to"])
	if err != nil {
		return err
	}
	protocol := ""
	if text := c.flags["--protocol"]; text != "" && !isAuto(text) {
		if target.own != nil {
			return c.misused(c.tr("у своего файла способ один", "a file of your own has only one protocol"))
		}
		if protocol, err = c.findProtocol(target, text); err != nil {
			return err
		}
	}
	sets, typed, whole := []string{}, []string{}, []service{}
	for _, one := range what {
		if slices.Contains(readySets, strings.ToLower(one)) {
			sets = append(sets, strings.ToLower(one))
			continue
		}
		about, err := c.serviceCalled(one)
		if err != nil {
			return err
		}
		if about.ID != "" {
			whole = append(whole, about)
		} else {
			typed = append(typed, one)
		}
	}
	sites, err := c.sitesOf(typed)
	if err != nil {
		return err
	}
	moving := slices.Clone(sites)
	for _, one := range whole {
		moving = append(moving, one.Sites...)
	}
	program := programs.Program{}
	if text, given := c.flags["--app"]; given {
		all, err := Installed()
		if err != nil {
			return err
		}
		if program, err = c.findProgram(all, text); err != nil {
			return err
		}
	}
	return c.edit(again, func(state map[string]any) {
		ways := leadElsewhere(waysIn(state), moving)
		next := func(way map[string]any) {
			for key, usually := range map[string]any{"id": "way-" + strings.ToLower(rand.Text()[:10]), "sites": []string{}, "app": "", "title": "", "set": "", "server": target.ID, "proto": protocol, "name": target.Name} {
				if _, given := way[key]; !given {
					way[key] = usually
				}
			}
			ways = append(ways, way)
		}
		for _, set := range sets {
			ways = slices.DeleteFunc(ways, func(way map[string]any) bool { return way["set"] == set })
			next(map[string]any{"set": set})
		}
		if program.ID != "" {
			ways = slices.DeleteFunc(ways, func(way map[string]any) bool { return way["app"] == program.ID })
			next(map[string]any{"app": program.ID, "title": plain(program.Name)})
		}
		for _, one := range whole {
			next(map[string]any{"sites": one.Sites, "title": plain(one.Name)})
		}
		if len(sites) > 0 {
			// one line for one place, like a person would do it in the window
			i := slices.IndexFunc(ways, func(way map[string]any) bool {
				title, _ := way["title"].(string) // of a whole service
				return title == "" && len(texts(way["sites"])) > 0 && way["server"] == target.ID && way["proto"] == protocol
			})
			if i >= 0 {
				ways[i]["sites"] = append(texts(ways[i]["sites"]), sites...)
			} else {
				next(map[string]any{"sites": sites})
			}
		}
		state["ways"] = ways
		if target.own != nil { // a file that is off leads nowhere
			own, _ := state["own"].([]any)
			for _, one := range own {
				if file, ok := one.(map[string]any); ok && file["id"] == target.ID {
					file["on"] = true
				}
			}
			keepAutomatic(state)
		}
	})
}

// serviceCalled finds a service by its name in commands. It is empty for a site, and for a network that carries sites of
// everybody.
func (c *cli) serviceCalled(text string) (about service, err error) {
	if text == "" || strings.ContainsAny(text, "./:") {
		return about, nil
	}
	if err = c.askJSON("service", strings.ToLower(text), &about); about.Kind == "cdn" || about.Kind == "site" {
		return service{}, err
	}
	return about, err
}

// targetOf is a city of the hub, or a file for the whole internet, also one that is off.
func (c *cli) targetOf(a *app, text string) (*server, error) {
	s, trouble := c.findHere(a, text)
	if trouble != nil {
		if o, err := c.findOwn(a, text); err == nil && o.whole() {
			return &server{ID: o.ID, Name: o.Name, State: "ready", own: o}, nil
		}
		return nil, trouble
	}
	if !s.ready() {
		return nil, &problem{failed, "city_not_ready", s.Name + ": " + c.reason(s.State, s.Reason)}
	}
	return s, nil
}

func (c *cli) removeWays(a *app, what []string) error {
	typed, names := []string{}, map[string]string{}
	for _, text := range what {
		about, err := c.serviceCalled(text)
		if err != nil {
			return err
		}
		names[text] = cmp.Or(plain(about.Name), text)
	}
	gone := func(way *ownWay, text string) bool {
		return strings.EqualFold(way.Set, text) || way.App != "" && way.App == text || way.Title != "" && strings.EqualFold(way.Title, names[text])
	}
	for _, text := range what {
		if text != "" && !slices.ContainsFunc(a.Ways, func(way *ownWay) bool { return gone(way, text) }) {
			typed = append(typed, text)
		}
	}
	sites, err := c.sitesOf(typed)
	if err != nil {
		return err
	}
	for _, site := range sites {
		if !slices.ContainsFunc(a.Ways, func(way *ownWay) bool { return slices.Contains(way.Sites, site) }) {
			return &problem{failed, "no_such_way", shown(site) + c.tr(": своего пути нет", ": it has no way of its own")}
		}
	}
	return c.edit(again, func(state map[string]any) {
		ways := leadElsewhere(waysIn(state), sites)
		state["ways"] = slices.DeleteFunc(ways, func(way map[string]any) bool {
			text, _ := json.Marshal(way)
			var known ownWay
			return json.Unmarshal(text, &known) == nil && slices.ContainsFunc(what, func(one string) bool { return one != "" && gone(&known, one) })
		})
	})
}
