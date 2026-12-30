package cli

import (
	"slices"
	"strings"
	"time"
)

// otherVPN is another VPN that is on on this computer, see core/beside_name.go.
type otherVPN struct {
	ID, Card, Name, Tunnel, Open        string
	System, Clashes, Stops, Work, Moves bool
}

func (o otherVPN) title(c *cli) string {
	if name := strings.TrimSpace(plain(o.Name + " " + o.Tunnel)); name != "" {
		return name
	}
	return c.tr("другой VPN", "another VPN") + " (" + plain(o.Card) + ")"
}

func othersCommand() command {
	return command{
		name: "others", args: "[off|leave|ask <vpn>]", flags: []string{"--yes"}, about: [2]string{"другие VPN на этом компьютере", "other VPNs on this computer"},
		more: [2]string{
			"off выключает тот, который мешает, если это умеет служба. Рабочий VPN выключается только с --yes или вашим согласием. leave оставляет его как есть и больше о нём не спрашивает, ask спрашивает снова. Другие VPN видны, пока включён VPN Hub.",
			"off turns off the one that is in the way, when the service can do that. The VPN of a company goes off only with --yes or when you agree. leave lets it be and asks no more about it, ask asks again. Other VPNs are seen while VPN Hub is on."},
		examples: []string{"vpnhub others", "vpnhub others off wireguard", "vpnhub others leave wireguard"}, run: (*cli).others,
	}
}

// sure asks before something that cannot be taken back. A script has to say --yes.
func (c *cli) sure(ru, en string) error {
	switch {
	case c.has("--yes"):
		return nil
	case !c.Reads:
		return c.misused(c.tr(ru, en) + " " + c.tr("Чтобы согласиться, добавьте --yes", "To agree, add --yes"))
	case c.asks(c.tr(ru, en)):
		return nil
	}
	return c.failed("cancelled", "ничего не изменилось", "nothing has changed")
}

func (c *cli) others(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if len(args) > 0 {
		if !slices.Contains([]string{"off", "leave", "ask"}, args[0]) {
			return c.misused(c.tr("нужно off, leave или ask, например: vpnhub others off wireguard", "off, leave or ask is needed, for example: vpnhub others off wireguard"))
		}
		other, err := c.findOther(a, strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		if args[0] == "off" {
			err = c.otherOff(other)
		} else {
			err = c.edit(byItself, func(state map[string]any) {
				if state["leftVpns"] = without(state["leftVpns"], []string{other.ID}); args[0] == "leave" {
					state["leftVpns"] = append(texts(state["leftVpns"]), other.ID)
				}
			})
		}
		if err != nil {
			return err
		}
		if a, err = c.load(); err != nil {
			return err
		}
	}
	type item struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Clashes bool   `json:"clashes"`
		CanStop bool   `json:"canTurnOff"`
		Work    bool   `json:"work"`
		Left    bool   `json:"left"`
	}
	all, rows := []item{}, [][]string{}
	for _, o := range a.Core.Others {
		next := item{o.ID, o.title(c), o.Clashes, o.Stops && o.Clashes, o.Work, slices.Contains(a.LeftVPNs, o.ID)}
		about := c.tr("работают вместе", "they work together")
		if o.Clashes {
			about = c.tr("мешает", "in the way")
		}
		if next.Left {
			about += c.tr(", оставлен как есть", ", left as it is")
		}
		all, rows = append(all, next), append(rows, []string{next.Name, about})
	}
	if c.json {
		return c.print(map[string]any{"others": all})
	}
	if len(rows) == 0 {
		if a.State == "off" {
			c.note(c.tr("Другие VPN видны, пока включён VPN Hub", "Other VPNs are seen while VPN Hub is on"))
		} else {
			c.note(c.tr("Других VPN сейчас нет", "There is no other VPN now"))
		}
		return nil
	}
	c.table([]string{"VPN", ""}, rows)
	return nil
}

func (c *cli) findOther(a *app, text string) (otherVPN, error) {
	found, names := []otherVPN{}, []string{}
	for _, o := range a.Core.Others {
		names = append(names, o.title(c))
		if o.ID == text || o.Card == text {
			return o, nil
		}
		if strings.Contains(strings.ToLower(o.title(c)), strings.ToLower(text)) { // without a name it is the only one
			found = append(found, o)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(names) == 0 {
		return otherVPN{}, c.failed("no_other_vpn", "других VPN сейчас нет", "there is no other VPN now")
	}
	return otherVPN{}, &problem{misused, "which_vpn", c.tr("какой из них: ", "which of them: ") + strings.Join(names, ", ")}
}

// Tests have no time for it.
var otherLimit = 15 * time.Second

func (c *cli) otherOff(o otherVPN) error {
	if !o.Clashes {
		return c.failed("not_in_the_way", o.title(c)+" не мешает, выключать его незачем", o.title(c)+" is not in the way, there is no need to turn it off")
	}
	if !o.Stops {
		return c.failed("own_program", "выключить "+o.title(c)+" может только его программа", "only its own program can turn "+o.title(c)+" off")
	}
	if o.Work {
		if err := c.sure("Похоже, это рабочий VPN. Пока он выключен, рабочие сайты и программы не откроются. Выключить "+o.title(c)+"?",
			"This looks like the VPN of a company. While it is off, the sites and programs of the company do not open. Turn "+o.title(c)+" off?"); err != nil {
			return err
		}
	}
	if err := c.ask("otherOff", o.Card, nil); err != nil {
		return c.failed("failed", "выключить не получилось: "+o.title(c), "it could not be turned off: "+o.title(c))
	}
	for started := time.Now(); ; time.Sleep(300 * time.Millisecond) {
		a, err := c.load()
		if err != nil {
			return err
		}
		if a.State == "off" || !slices.ContainsFunc(a.Core.Others, func(one otherVPN) bool { return one.ID == o.ID }) {
			return nil
		}
		if time.Since(started) > otherLimit {
			return c.failed("still_on", o.title(c)+" всё ещё включён. Возможно, он включается снова сам", o.title(c)+" is still on. It may turn on again by itself")
		}
	}
}
