package cli

import (
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

func hubsCommand() command {
	return command{
		name: "hubs", args: "[use|rename|remove|refresh <hub>]", flags: []string{"--name", "--yes"}, about: [2]string{"подключённые хабы", "the hubs that are connected"},
		more: [2]string{
			"use переводит VPN на другой хаб. rename меняет название, оно видно только здесь. refresh спрашивает у хаба, что нового. remove отключает этот компьютер от хаба и стирает ключи: чтобы вернуться, понадобится новый код.",
			"use moves the VPN to another hub. rename changes the name, which is seen only here. refresh asks the hub for news. remove disconnects this computer from the hub and erases the keys: to come back you need a new code."},
		examples: []string{"vpnhub hubs", "vpnhub hubs use hub.example.com", "vpnhub hubs rename hub.example.com --name Дом", "vpnhub hubs refresh", "vpnhub hubs remove Дом"}, run: (*cli).hubs,
	}
}

// findHubHere finds a connected hub. Without a name it is the only one, or the active one.
func (c *cli) findHubHere(a *app, text string) (*hub, error) {
	if text == "" {
		if h := a.active(); h != nil {
			return h, nil
		}
		return a.Hubs[0], nil
	}
	found, names := []*hub{}, []string{}
	for _, h := range a.Hubs {
		if h.ID == text || strings.EqualFold(h.Name, text) || strings.EqualFold(hostOf(h.URL), text) || h.URL == text {
			return h, nil
		}
		names = append(names, h.Name)
		if strings.HasPrefix(strings.ToLower(h.Name), strings.ToLower(text)) {
			found = append(found, h)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return nil, &problem{misused, "no_such_hub", c.tr("нет такого хаба: ", "no such hub: ") + text + ". " + c.tr("Есть: ", "There are: ") + strings.Join(names, ", ")}
}

func (c *cli) hubs(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if len(args) > 0 {
		if err := c.needHub(a); err != nil {
			return err
		}
		does, text := args[0], strings.Join(args[1:], " ")
		if !slices.Contains([]string{"use", "rename", "remove", "refresh"}, does) || text == "" && does != "refresh" {
			return c.misused(c.tr("так не получится. Примеры: vpnhub help hubs", "this does not work like that. Examples: vpnhub help hubs"))
		}
		h, err := c.findHubHere(a, text)
		if err != nil {
			return err
		}
		switch does {
		case "use":
			if a.Active != h.ID {
				err = c.edit(again, func(state map[string]any) { state["active"] = h.ID })
			}
		case "rename":
			name := strings.TrimSpace(plain(c.flags["--name"]))
			if n := utf8.RuneCountInString(name); n < 1 || n > 40 {
				return c.misused(c.tr("новое название от 1 до 40 знаков: --name Дом", "the new name has 1 to 40 signs: --name Home"))
			}
			err = c.edit(byItself, func(state map[string]any) { client.HubIn(state, h.ID)["name"] = name })
		case "refresh":
			for _, one := range a.Hubs {
				if text != "" && one != h {
					continue
				}
				result := ""
				if err := c.ask("refresh", one.ID, &result); err != nil {
					return err
				}
				if result == "offline" {
					return c.failed("hub_offline", one.Name+": хаб не отвечает", one.Name+": the hub does not answer")
				}
			}
		case "remove":
			err = c.removeHub(a, h)
		}
		if err != nil {
			return err
		}
		if a, err = c.load(); err != nil {
			return err
		}
	}
	type item struct {
		ID      string  `json:"id"`
		Name    string  `json:"name"`
		URL     string  `json:"url"`
		Account *string `json:"account"`
		Active  bool    `json:"active"`
		Revoked bool    `json:"disconnected"` // the hub has disconnected this computer
	}
	all, rows := []item{}, [][]string{}
	for _, h := range a.Hubs {
		next, mark, about := item{ID: h.ID, Name: h.Name, URL: h.URL, Active: h.ID == a.Active, Revoked: h.revoked}, "", ""
		if h.User != "" {
			next.Account = &h.User
		}
		if next.Active {
			mark = "*"
		}
		if h.revoked {
			about = c.tr("отключил этот компьютер", "has disconnected this computer")
		}
		all, rows = append(all, next), append(rows, []string{mark, h.Name, h.URL, plain(h.User), about})
	}
	if c.json {
		return c.print(map[string]any{"hubs": all})
	}
	if len(all) == 0 {
		c.note(c.tr("Хабов нет. Подключить: vpnhub connect <ссылка|адрес>", "No hubs. To connect one: vpnhub connect <link|address>"))
		return nil
	}
	c.table([]string{"", c.tr("Хаб", "Hub"), c.tr("Адрес", "Address"), c.tr("Учётная запись", "Account"), ""}, rows)
	return nil
}

// removeHub does what AppModel.remove does.
func (c *cli) removeHub(a *app, h *hub) error {
	if err := c.sure("Ключи хаба «"+h.Name+"» сотрутся с компьютера и снимутся с серверов. Чтобы вернуться, нужен новый код. Отключить?",
		"The keys of the hub “"+h.Name+"” are erased from the computer and removed from the servers. To come back you need a new code. Disconnect?"); err != nil {
		return err
	}
	told := h.revoked
	if !told {
		_, err := c.api(http.MethodDelete, h.URL+"/api/v1/client/device", nil, h.Token)
		told = err == nil // whatever happened there, here the hub goes away
	}
	if inUse := a.status.Hub == h.ID; a.State != "off" && inUse || a.State == "off" && (a.Lock != "" || a.Pause > 0) && a.Active == h.ID {
		if err := c.ask("stop", "wait", nil); err != nil {
			return err
		}
	}
	err := c.change(func(state map[string]any) {
		list, _ := state["hubs"].([]any)
		list = slices.DeleteFunc(slices.Clone(list), func(one any) bool {
			saved, _ := one.(map[string]any)
			return saved["id"] == h.ID
		})
		if state["hubs"] = list; state["active"] == h.ID {
			state["active"] = ""
			if len(list) > 0 {
				first, _ := list[0].(map[string]any)
				state["active"] = first["id"]
			}
		}
	})
	if err != nil {
		return err
	}
	if !told {
		c.note(c.tr("Здесь стёрто, но хаб не ответил. Удалите этот компьютер и в его панели", "Erased here, but the hub did not answer. Delete this computer in its panel too"))
	}
	return c.ask("forget", h.ID, nil)
}
