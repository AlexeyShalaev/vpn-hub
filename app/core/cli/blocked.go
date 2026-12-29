package cli

import (
	"slices"
	"strings"
	"time"
)

func blockedCommands() []command {
	return []command{
		{
			name: "blocked", about: [2]string{"что закрыли списки рекламы и мошенников", "what the lists of advertising and fraud have closed"},
			more: [2]string{
				"Помнится только до перезапуска. Включают это vpnhub settings block-ads и block-fraud, открывает сайт vpnhub allow add.",
				"It is remembered only until a restart. vpnhub settings block-ads and block-fraud turn this on and off, vpnhub allow add opens a site."},
			examples: []string{"vpnhub blocked"}, run: (*cli).blocked,
		},
		{
			name: "allow", args: "[add|remove <site>...]", about: [2]string{"сайты, которые открыты, что бы ни говорили списки", "sites that stay open whatever the lists say"},
			more:     [2]string{"Сайт берётся вместе с поддоменами. VPN при этом не переподключается.", "A site comes with its subdomains. The VPN does not connect again for this."},
			examples: []string{"vpnhub allow", "vpnhub allow add example.com", "vpnhub allow remove example.com"}, run: (*cli).allow,
		},
		{
			name: "only", args: "[add|remove <site>...]", about: [2]string{"сайты, которые одни идут через VPN", "the sites that are the only ones in the VPN"},
			more: [2]string{
				"Работает вместе с vpnhub settings only-chosen on: через VPN идёт этот список, остальное напрямую. Пока настройка выключена, список просто хранится.",
				"It works together with vpnhub settings only-chosen on: this list uses the VPN and everything else goes direct. While the setting is off the list is only kept."},
			examples: []string{"vpnhub only", "vpnhub only add example.com", "vpnhub settings only-chosen on"}, run: (*cli).only,
		},
	}
}

func (c *cli) blocked(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	state, err := c.state()
	if err != nil {
		return err
	}
	var closed []struct {
		Site, List string
		Count      int
		At         int64
	}
	if err := c.askJSON("closed", nil, &closed); err != nil {
		return err
	}
	type item struct {
		Site  string `json:"site"`
		List  string `json:"list"` // ads, fraud
		Count int    `json:"count"`
		At    string `json:"at"`
	}
	all, rows := []item{}, [][]string{}
	for _, one := range closed {
		all = append(all, item{plain(one.Site), one.List, one.Count, time.UnixMilli(one.At).UTC().Format(time.RFC3339)})
		list := c.tr("реклама и слежка", "ads and tracking")
		if one.List == "fraud" {
			list = c.tr("мошенники", "fraud")
		}
		rows = append(rows, []string{plain(one.Site), list, time.UnixMilli(one.At).Format("15:04")})
	}
	if c.json {
		return c.print(map[string]any{"ads": state["noAds"] == true, "fraud": state["fraud"] != false, "allowed": texts(state["allowed"]), "closed": all})
	}
	if len(rows) == 0 {
		c.note(c.tr("С запуска ничего не закрыто", "Nothing was closed since the start"))
		return nil
	}
	c.table([]string{c.tr("Сайт", "Site"), c.tr("Список", "List"), c.tr("Когда", "When")}, rows)
	return nil
}

func (c *cli) allow(args []string) error {
	return c.siteList(args, "allow", "allowed", func(map[string]any) takes { return atOnce }, nil)
}

func (c *cli) only(args []string) error {
	needed := func(state map[string]any) takes {
		if state["onlySites"] == true {
			return again
		}
		return byItself
	}
	return c.siteList(args, "only", "vpnSites", needed, func(state map[string]any) {
		if state["onlySites"] != true {
			c.note(c.tr("Сейчас через VPN идёт всё, кроме исключений. Пустить только этот список: vpnhub settings only-chosen on",
				"Everything but the exceptions uses the VPN now. To let only this list use it: vpnhub settings only-chosen on"))
		} else if len(texts(state["vpnSites"])) == 0 {
			c.note(c.tr("Список пуст, поэтому через VPN сейчас не идёт ничего", "The list is empty, so nothing uses the VPN now"))
		}
	})
}

// siteList shows a list of sites of the state, or changes it.
func (c *cli) siteList(args []string, name, key string, needed func(state map[string]any) takes, after func(state map[string]any)) error {
	state, err := c.state()
	if err != nil {
		return err
	}
	if len(args) > 0 {
		if args[0] != "add" && args[0] != "remove" || len(args) == 1 {
			return c.misused(c.tr("например: ", "for example: ") + "vpnhub " + name + " add example.com, vpnhub " + name + " remove example.com")
		}
		sites, err := c.sitesOf(args[1:])
		if err != nil {
			return err
		}
		have, add := texts(state[key]), args[0] == "add"
		sites = slices.DeleteFunc(sites, func(site string) bool { return slices.Contains(have, site) == add })
		if len(sites) > 0 {
			err := c.edit(needed(state), func(state map[string]any) {
				if add {
					state[key] = with(state[key], sites)
				} else {
					state[key] = without(state[key], sites)
				}
			})
			if err != nil {
				return err
			}
			if state, err = c.state(); err != nil {
				return err
			}
		}
	}
	list := texts(state[key])
	if c.json {
		out := map[string]any{"sites": list}
		if name == "only" {
			out["on"] = state["onlySites"] == true
		}
		return c.print(out)
	}
	for _, site := range list {
		c.say(shown(site))
	}
	if len(list) == 0 {
		c.note(c.tr("Список пуст. Добавить: ", "The list is empty. To add a site: ") + strings.Join([]string{"vpnhub", name, "add example.com"}, " "))
	}
	if after != nil {
		after(state)
	}
	return nil
}
