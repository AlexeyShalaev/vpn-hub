package cli

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// sub is a subscription: a link to a list of servers. Those that the person has taken from it are files of their own with
// its id. The link opens the keys, so it is never printed.
type sub struct {
	ID, Name, Site, Support  string
	At, Used, Limit, Expires int64 // the times are in seconds
	Gone                     []string

	url string
}

func (s *sub) UnmarshalJSON(text []byte) error {
	type plainSub sub
	err := json.Unmarshal(text, (*plainSub)(s))
	var secret struct{ URL string }
	_ = json.Unmarshal(text, &secret)
	s.Name, s.url = plain(s.Name), secret.URL
	return err
}

// serverList is a list as the core has read it, see own_list.go there.
type serverList struct {
	Title, Site, Support string
	Used, Limit, Expires int64
	List                 []map[string]any
	Skipped              []struct {
		Name string
		Why  struct{ Ru, En string }
	}
	Own           []map[string]any
	Gone, Changed []string
	Error         *struct{ Ru, En string }
}

func textIn(one map[string]any, key string) string {
	text, _ := one[key].(string)
	return text
}

func (l *serverList) names() (names []string) {
	for _, one := range l.List {
		names = append(names, plain(textIn(one, "item")))
	}
	return names
}

const longestOwnName = 40

func subsCommand() command {
	return command{
		name: "subs", args: "[update|servers|rename|remove <name>]", flags: []string{"--servers", "--name", "--yes"}, about: [2]string{"подписки: ссылки на списки серверов", "subscriptions: links to lists of servers"},
		more: [2]string{
			"Подписку добавляет import. update загружает список заново и берёт новые ключи, без названия — у всех подписок. Окно приложения делает это само два раза в день. servers показывает, какие серверы есть в списке, а с --servers меняет выбор: названия через запятую или all. remove стирает ссылку и серверы из неё. Саму ссылку команда не показывает: по ней открываются ключи.",
			"import adds a subscription. update loads the list again and takes new keys, of all subscriptions when there is no name. The window of the app does it by itself twice a day. servers shows the servers of the list, and with --servers it changes the choice: names with commas, or all. remove erases the link and its servers. The link itself is never shown: it opens the keys."},
		examples: []string{"vpnhub import 'https://…'", "vpnhub subs", "vpnhub subs update", "vpnhub subs servers Работа --servers 'Берлин, Рига'", "vpnhub subs remove Работа"}, run: (*cli).subs,
	}
}

type subJSON struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Updated *string  `json:"updated"`
	Used    int64    `json:"usedBytes"`
	Limit   *int64   `json:"limitBytes"`
	Expires *string  `json:"expires"`
	Site    string   `json:"site"`
	Support string   `json:"support"`
	Servers []string `json:"servers"`
	Gone    []string `json:"gone"` // the list has them no more
}

func (a *app) subOf(s *sub) subJSON {
	moment := func(seconds int64) *string {
		if seconds == 0 {
			return nil
		}
		text := time.Unix(seconds, 0).UTC().Format(time.RFC3339)
		return &text
	}
	out := subJSON{s.ID, s.Name, moment(s.At), s.Used, nil, moment(s.Expires), plain(s.Site), plain(s.Support), []string{}, []string{}}
	if s.Limit > 0 {
		out.Limit = &s.Limit
	}
	for _, o := range a.filesOf(s) {
		if out.Servers = append(out.Servers, o.Name); slices.Contains(s.Gone, o.ID) {
			out.Gone = append(out.Gone, o.Name)
		}
	}
	return out
}

func (a *app) filesOf(s *sub) (files []*ownFile) {
	for _, o := range a.Own {
		if o.From == s.ID {
			files = append(files, o)
		}
	}
	return files
}

func (a *app) sub(id string) *sub {
	if i := slices.IndexFunc(a.Subs, func(s *sub) bool { return s.ID == id }); i >= 0 {
		return a.Subs[i]
	}
	return nil
}

// findSub understands the name of a subscription or a part of it.
func (c *cli) findSub(a *app, text string) (*sub, error) {
	names := []string{}
	for _, s := range a.Subs {
		if s.ID == text || strings.EqualFold(s.Name, text) {
			return s, nil
		}
		names = append(names, s.Name)
	}
	found := slices.DeleteFunc(slices.Clone(a.Subs), func(s *sub) bool { return !strings.Contains(strings.ToLower(s.Name), strings.ToLower(text)) })
	switch {
	case len(a.Subs) == 0:
		return nil, &problem{misused, "no_such_subscription", c.tr("подписок ещё нет. Добавить: vpnhub import <ссылка>", "no subscriptions yet. To add one: vpnhub import <link>")}
	case len(found) == 1 && text != "":
		return found[0], nil
	}
	return nil, &problem{misused, "no_such_subscription", c.tr("нет такой подписки: ", "no such subscription: ") + text + ". " + c.tr("Есть: ", "There are: ") + strings.Join(names, ", ")}
}

func (c *cli) subs(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return c.showSubs(a)
	}
	does, name := args[0], strings.Join(args[1:], " ")
	if !slices.Contains([]string{"update", "servers", "rename", "remove"}, does) {
		return c.misused(c.tr("нужно update, servers, rename или remove, например: vpnhub subs update", "update, servers, rename or remove is needed, for example: vpnhub subs update"))
	}
	if does == "update" && name == "" {
		return c.updateSubs(a, a.Subs)
	}
	if name == "" {
		return c.misused(c.tr("какая подписка? Список: vpnhub subs", "which subscription? The list: vpnhub subs"))
	}
	s, err := c.findSub(a, name)
	if err != nil {
		return err
	}
	switch does {
	case "update":
		return c.updateSubs(a, []*sub{s})
	case "servers":
		return c.subServers(a, s)
	case "rename":
		name, err := c.newSubName("")
		if err != nil {
			return err
		}
		err = c.edit(byItself, func(state map[string]any) {
			if one := inList(state, "subs", s.ID); one != nil {
				one["name"] = name
			}
		})
		return c.thenSubs(err)
	}
	if err := c.sure("Удалить «"+s.Name+"» вместе с её серверами?", "Remove “"+s.Name+"” with its servers?"); err != nil {
		return err
	}
	ids, how := []string{}, byItself
	for _, o := range a.filesOf(s) {
		if ids = append(ids, o.ID); a.uses(o) {
			how = again
		}
	}
	err = c.edit(how, func(state map[string]any) {
		drop(state, "own", ids)
		drop(state, "subs", []string{s.ID})
	})
	if err != nil || c.json {
		return c.thenSubs(err)
	}
	c.say(s.Name + c.tr(": удалена вместе с серверами", ": removed with its servers"))
	return nil
}

func (c *cli) thenSubs(err error) error {
	if err != nil {
		return err
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	return c.showSubs(a)
}

// inList is the part of the state with this id, for a change in its place.
func inList(state map[string]any, key, id string) map[string]any {
	list, _ := state[key].([]any)
	for _, one := range list {
		if one, ok := one.(map[string]any); ok && one["id"] == id {
			return one
		}
	}
	return nil
}

// drop takes files or subscriptions out of the state, also where a file was chosen as the city.
func drop(state map[string]any, key string, ids []string) {
	kept := []any{}
	all, _ := state[key].([]any)
	for _, one := range all {
		if known, _ := one.(map[string]any); !slices.Contains(ids, textIn(known, "id")) {
			kept = append(kept, one)
		}
	}
	state[key] = kept
	leaveCities(state, ids)
}

// leaveCities goes back to the automatic choice where one of these cities was chosen. Another one stands first instead of a
// city that did, if there is one. The files that are left must be in the state already.
func leaveCities(state map[string]any, ids []string) {
	first := ""
	if len(citiesIn(state)) > 1 {
		first = "auto"
	}
	hubs, _ := state["hubs"].([]any)
	for _, one := range append(slices.Clone(hubs), state["alone"]) {
		h, _ := one.(map[string]any)
		if h != nil && slices.Contains(ids, textIn(h, "server")) {
			h["server"] = ""
		}
		if h != nil && slices.Contains(ids, textIn(h, "through")) {
			h["through"] = first
		}
	}
	keepAutomatic(state)
}

// keepAutomatic leaves the automatic choice something to take: the person may have left out all the files that work now.
func keepAutomatic(state map[string]any) {
	alone, _ := state["alone"].(map[string]any)
	skipped, _ := alone["skipped"].([]any)
	cities := citiesIn(state)
	if len(cities) > 0 && !slices.ContainsFunc(cities, func(id string) bool { return !slices.Contains(skipped, any(id)) }) {
		alone["skipped"] = []any{}
	}
}

func citiesIn(state map[string]any) (ids []string) {
	files, _ := state["own"].([]any)
	for _, one := range files {
		text, _ := json.Marshal(one)
		if o := (&ownFile{}); json.Unmarshal(text, o) == nil && o.On && o.whole() {
			ids = append(ids, o.ID)
		}
	}
	return ids
}

func (c *cli) newSubName(usual string) (string, error) {
	name := strings.TrimSpace(plain(c.flags["--name"]))
	if name == "" {
		name = usual
	}
	if n := utf8.RuneCountInString(name); n < 1 || n > longestOwnName {
		return "", c.misused(c.tr("нужно название от 1 до 40 знаков: --name Работа", "a name of 1 to 40 signs is needed: --name Work"))
	}
	return name, nil
}

func (c *cli) showSubs(a *app) error {
	if c.json {
		out := []subJSON{}
		for _, s := range a.Subs {
			out = append(out, a.subOf(s))
		}
		return c.print(map[string]any{"subs": out})
	}
	if len(a.Subs) == 0 {
		c.note(c.tr("Подписок нет. Добавить: vpnhub import <ссылка>", "No subscriptions. To add one: vpnhub import <link>"))
		return nil
	}
	rows := [][]string{}
	for _, s := range a.Subs {
		names, traffic, until, at := []string{}, "—", "—", "—"
		for _, o := range a.filesOf(s) {
			if name := o.Name; slices.Contains(s.Gone, o.ID) {
				names = append(names, name+c.tr(" (больше нет в списке)", " (no longer in the list)"))
			} else {
				names = append(names, name)
			}
		}
		if s.Limit > 0 {
			traffic = c.bytes(s.Used) + c.tr(" из ", " of ") + c.bytes(s.Limit)
		} else if s.Used > 0 {
			traffic = c.bytes(s.Used)
		}
		if s.Expires > 0 {
			until = time.Unix(s.Expires, 0).Format("2006-01-02")
		}
		if s.At > 0 {
			at = time.Unix(s.At, 0).Format("2006-01-02 15:04")
		}
		rows = append(rows, []string{s.Name, traffic, until, at, strings.Join(names, ", ")})
	}
	c.table([]string{c.tr("Подписка", "Subscription"), c.tr("Трафик", "Traffic"), c.tr("До", "Until"), c.tr("Обновлена", "Updated"), c.tr("Серверы", "Servers")}, rows)
	return nil
}

// loadServers loads the list behind a link. The files came from it before.
func (c *cli) loadServers(url string, files []*ownFile) (*serverList, error) {
	c.note(c.tr("Загружаем список серверов…", "Loading the list of servers…"))
	raw, list := []json.RawMessage{}, &serverList{}
	for _, o := range files {
		raw = append(raw, o.raw)
	}
	if err := c.askJSON("ownLoad", map[string]any{"url": url, "own": raw}, list); err != nil {
		return nil, err
	}
	if list.Error != nil {
		return nil, &problem{failed, "bad_list", c.tr(list.Error.Ru, list.Error.En)}
	}
	return list, nil
}

// tells writes down what the seller says about the subscription.
func (l *serverList) tells(s map[string]any) {
	s["at"] = time.Now().Unix()
	for key, value := range map[string]any{"used": l.Used, "limit": l.Limit, "expires": l.Expires, "site": l.Site, "support": l.Support, "gone": l.Gone} {
		if value == int64(0) || value == "" || key == "gone" && len(l.Gone) == 0 {
			delete(s, key)
		} else {
			s[key] = value
		}
	}
}

// refreshSub loads a list again and puts the new keys in place of the old ones.
func (c *cli) refreshSub(a *app, s *sub) (*serverList, error) {
	files := a.filesOf(s)
	list, err := c.loadServers(s.url, files)
	if err != nil {
		return nil, err
	}
	changed := slices.ContainsFunc(files, func(o *ownFile) bool { return slices.Contains(list.Changed, o.ID) && a.uses(o) })
	how := byItself
	if changed {
		how = again
	}
	return list, c.edit(how, func(state map[string]any) {
		if one := inList(state, "subs", s.ID); one != nil {
			list.tells(one)
		}
		for _, fresh := range list.Own {
			if file := inList(state, "own", textIn(fresh, "id")); file != nil {
				for _, key := range []string{"core", "item", "networks", "dns"} { // the person may have changed the rest
					file[key] = fresh[key]
				}
			}
		}
	})
}

// uses tells whether the running VPN has something to do with the file.
func (a *app) uses(o *ownFile) bool {
	if a.State == "off" || !o.On {
		return false
	}
	h := a.active()
	return !o.whole() || h != nil && (h.Server == o.ID || h.Through == o.ID || h.alone && (h.Server == "" || h.Through == "auto")) || slices.ContainsFunc(a.Ways, func(w *ownWay) bool { return w.Server == o.ID })
}

func (c *cli) updateSubs(a *app, subs []*sub) error {
	troubles := []string{}
	for _, s := range subs {
		list, err := c.refreshSub(a, s)
		if err != nil {
			troubles = append(troubles, s.Name+": "+err.Error())
			continue
		}
		switch n := len(list.Changed); {
		case n > 0:
			c.say(s.Name + c.tr(": обновлена, новые ключи: ", ": updated, new keys: ") + fmt.Sprint(n))
		default:
			c.say(s.Name + c.tr(": обновлена, ключи прежние", ": updated, the keys are the same"))
		}
	}
	if len(troubles) > 0 {
		return &problem{failed, "not_updated", strings.Join(troubles, "; ")}
	}
	if c.json || len(subs) == 0 {
		return c.thenSubs(nil)
	}
	return nil
}

type listJSON struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Chosen   bool   `json:"chosen"`
}

type leftOutJSON struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

func (c *cli) leftOut(list *serverList) []leftOutJSON {
	out := []leftOutJSON{}
	for _, one := range list.Skipped {
		out = append(out, leftOutJSON{plain(one.Name), c.tr(one.Why.Ru, one.Why.En)})
	}
	return out
}

func (c *cli) subServers(a *app, s *sub) error {
	list, err := c.refreshSub(a, s)
	if err != nil {
		return err
	}
	if a, err = c.load(); err != nil {
		return err
	}
	if s = a.sub(s.ID); s == nil {
		return c.failed("removed", "подписку только что удалили", "the subscription has just been removed")
	}
	if c.has("--servers") {
		chosen, err := c.chosenIn(list)
		if err == nil {
			err = c.takeServers(a, list, chosen, s.ID, "", "")
		}
		return c.thenSubs(err)
	}
	had, rows, out := []string{}, [][]string{}, []listJSON{}
	for _, o := range a.filesOf(s) {
		had = append(had, o.Item)
	}
	for _, one := range list.List {
		core, _ := one["core"].(map[string]any)
		next, mark := listJSON{plain(textIn(one, "item")), textIn(core, "type"), slices.Contains(had, textIn(one, "item"))}, c.tr("нет", "no")
		if next.Chosen {
			mark = c.tr("да", "yes")
		}
		out, rows = append(out, next), append(rows, []string{next.Name, next.Protocol, mark})
	}
	if c.json {
		return c.print(map[string]any{"servers": out, "skipped": c.leftOut(list)})
	}
	c.table([]string{c.tr("Сервер", "Server"), c.tr("Протокол", "Protocol"), c.tr("Выбран", "Chosen")}, rows)
	for _, one := range c.leftOut(list) {
		c.note(one.Name + ": " + one.Why)
	}
	return nil
}

const fewServers = 5 // of a list, they are taken without a question

// chosenIn gives the servers that the person wants from a list.
func (c *cli) chosenIn(list *serverList) ([]string, error) {
	text, names := strings.TrimSpace(c.flags["--servers"]), list.names()
	if text == "all" || !c.has("--servers") && len(names) <= fewServers {
		return names, nil
	}
	there := c.tr("Есть: ", "There are: ") + strings.Join(names, ", ")
	if text == "" {
		return nil, &problem{misused, "choose_servers", fmt.Sprint(c.tr("серверов в списке: ", "servers in the list: "), len(names), ". ",
			c.tr("Выберите нужные: --servers 'Берлин, Рига' или --servers all", "Choose those you need: --servers 'Berlin, Riga' or --servers all"), ". ", there)}
	}
	chosen := []string{}
	for _, one := range append([]string{text}, strings.Split(text, ",")...) {
		one = strings.ToLower(strings.TrimSpace(one))
		found := slices.DeleteFunc(slices.Clone(names), func(name string) bool { return strings.ToLower(name) != one })
		if len(found) == 0 {
			found = slices.DeleteFunc(slices.Clone(names), func(name string) bool { return one == "" || !strings.Contains(strings.ToLower(name), one) })
		}
		switch {
		case len(found) == 1 && one == strings.ToLower(text): // a name may have a comma
			return found, nil
		case one == strings.ToLower(text) && strings.Contains(text, ",") || one == "":
		case len(found) == 1:
			chosen = append(chosen, found[0])
		case len(found) > 1:
			return nil, &problem{misused, "several_servers", one + ": " + c.tr("подходят несколько: ", "several fit: ") + strings.Join(found, ", ")}
		default:
			return nil, &problem{misused, "no_such_server", c.tr("нет такого сервера: ", "no such server: ") + one + ". " + there}
		}
	}
	return chosen, nil
}

// takeServers saves the chosen servers of a list as files. Those of the subscription that are no longer chosen go away. With
// a url the subscription is new, and without an id the list has no link at all.
func (c *cli) takeServers(a *app, list *serverList, chosen []string, id, name, url string) error {
	had, leave, how := []string{}, []string{}, byItself
	for _, o := range a.Own {
		if id == "" || o.From != id {
			continue
		}
		if had = append(had, plain(o.Item)); slices.Contains(list.names(), plain(o.Item)) && !slices.Contains(chosen, plain(o.Item)) {
			if leave = append(leave, o.ID); a.uses(o) {
				how = again
			}
		}
	}
	come, taken := []any{}, []string{}
	for _, o := range a.Own {
		taken = append(taken, strings.ToLower(o.Name))
	}
	for i, item := range list.names() {
		if !slices.Contains(chosen, item) || slices.Contains(had, item) {
			continue
		}
		file, free := list.List[i], item
		for n := 2; slices.Contains(taken, strings.ToLower(free)); n++ {
			free = fmt.Sprint(item, " ", n)
		}
		taken = append(taken, strings.ToLower(free))
		file["id"], file["name"], file["on"], file["from"] = "own-"+strings.ToLower(rand.Text()[:10]), free, true, id
		if id == "" {
			delete(file, "from")
			delete(file, "item")
		}
		come = append(come, file)
	}
	if h := a.active(); len(come) > 0 && h != nil && h.alone && h.Server == "" {
		how = again // the automatic choice takes them
	}
	return c.edit(how, func(state map[string]any) {
		if url != "" && inList(state, "subs", id) == nil {
			subs, _ := state["subs"].([]any)
			next := map[string]any{"id": id, "name": name, "url": url}
			list.tells(next)
			state["subs"] = append(subs, next)
		}
		own, _ := state["own"].([]any)
		state["own"] = append(own, come...)
		drop(state, "own", leave)
	})
}

// importList adds a subscription by its link, or the servers of a list that has none.
func (c *cli) importList(url string, list *serverList) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	id, name := "", ""
	if url != "" {
		if i := slices.IndexFunc(a.Subs, func(s *sub) bool { return s.url == url }); i >= 0 {
			return c.failed("known", "эта подписка уже есть: "+a.Subs[i].Name+". Её серверы: vpnhub subs servers "+quoted(a.Subs[i].Name),
				"you have this subscription already: "+a.Subs[i].Name+". Its servers: vpnhub subs servers "+quoted(a.Subs[i].Name))
		}
		if list, err = c.loadServers(url, nil); err != nil {
			return err
		}
		if name, err = c.newSubName(plain(list.Title)); err != nil {
			return err
		}
		id = "sub-" + strings.ToLower(rand.Text()[:10])
	}
	chosen, err := c.chosenIn(list)
	if err != nil {
		return err
	}
	if err := c.takeServers(a, list, chosen, id, name, url); err != nil {
		return err
	}
	if c.json {
		if a, err = c.load(); err != nil {
			return err
		}
		out := map[string]any{"sub": nil, "own": a.ownList(), "skipped": c.leftOut(list)}
		if s := a.sub(id); s != nil {
			out["sub"] = a.subOf(s)
		}
		return c.print(out)
	}
	if len(chosen) == 0 {
		c.say(c.tr("Подходящих серверов в списке нет", "The list has no servers that fit"))
	} else if len(a.places()) == 0 {
		c.say(c.tr("Серверы добавлены: ", "The servers are added: ") + strings.Join(chosen, ", ") + c.tr(". Включить VPN: vpnhub on", ". To turn the VPN on: vpnhub on"))
	} else {
		c.say(c.tr("Новые города: ", "New cities: ") + strings.Join(chosen, ", ") + c.tr(". Выбрать: vpnhub city ", ". To choose one: vpnhub city ") + quoted(chosen[0]))
	}
	for _, one := range c.leftOut(list) {
		c.say(c.tr("Пропущен ", "Left out: ") + one.Name + ": " + one.Why)
	}
	return nil
}
