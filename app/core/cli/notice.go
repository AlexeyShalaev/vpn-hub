package cli

import (
	"slices"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

func noticeCommand() command {
	return command{
		name: "notice", args: "[done]", about: [2]string{"объявления владельца хаба", "announcements of the owner of the hub"},
		more: [2]string{
			"Их видно и в vpnhub status, пока не закончится срок. done закрывает: на этом компьютере их больше не будет.",
			"vpnhub status shows them too, until their time is over. done closes them: this computer does not show them any more."},
		examples: []string{"vpnhub notice", "vpnhub notice done"}, run: (*cli).notice,
	}
}

type notice struct {
	ID, Text  string
	At, Until int64
}

type noticeJSON struct {
	Hub   string `json:"hub"`
	Text  string `json:"text"`
	At    string `json:"at"`
	Until string `json:"until"`
}

// noticed gives the hubs that say something which the person has not closed.
func (a *app) noticed() []*hub {
	now := time.Now().Unix()
	return slices.DeleteFunc(slices.Clone(a.Hubs), func(h *hub) bool {
		return h.notice == nil || h.notice.ID == "" || h.notice.ID == h.Heard || h.notice.Until <= now
	})
}

func (a *app) noticeList() []noticeJSON {
	list := []noticeJSON{}
	for _, h := range a.noticed() {
		at := func(seconds int64) string { return time.Unix(seconds, 0).UTC().Format(time.RFC3339) }
		list = append(list, noticeJSON{h.Name, plain(h.notice.Text), at(h.notice.At), at(h.notice.Until)})
	}
	return list
}

func (c *cli) sayNotices(a *app) {
	list := a.noticeList()
	for _, one := range list {
		c.say(c.tr("Объявление хаба «", "The hub “") + one.Hub + c.tr("»: ", "” says: ") + one.Text)
	}
	if len(list) > 0 {
		c.say(c.tr("Прочитано: vpnhub notice done", "When you have read it: vpnhub notice done"))
	}
}

func (c *cli) notice(args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "done" {
		return c.misused(c.tr("так не получится. Примеры: vpnhub help notice", "this does not work like that. Examples: vpnhub help notice"))
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if err := c.needHub(a); err != nil {
		return err
	}
	if len(args) == 1 {
		if said := a.noticed(); len(said) > 0 {
			err := c.edit(byItself, func(state map[string]any) {
				for _, h := range said {
					client.HubIn(state, h.ID)["heard"] = h.notice.ID
				}
			})
			if err != nil {
				return err
			}
		}
		if a, err = c.load(); err != nil {
			return err
		}
	}
	if c.json {
		return c.print(map[string]any{"notices": a.noticeList()})
	}
	if len(a.noticed()) == 0 {
		c.say(c.tr("Объявлений нет", "There are no announcements"))
	}
	c.sayNotices(a)
	return nil
}
