package cli

import (
	"cmp"
	"strings"
)

func whyCommand() command {
	return command{
		name: "why", args: "<site>...", about: [2]string{"каким путём идёт сайт и почему", "which way a site goes, and why"},
		more: [2]string{
			"Отвечает по вашим настройкам и ничего не открывает. Подойдёт и сервис, например youtube. Как сайт открывается на самом деле, скажет vpnhub check.",
			"It answers from your settings and opens nothing. A service will do too, youtube for example. vpnhub check tells how a site really opens."},
		examples: []string{"vpnhub why example.com", "vpnhub why youtube 203.0.113.7"}, run: (*cli).why,
	}
}

// reason is an answer of core.Why.
type reason struct {
	What, Site, Way, Rule, By string
	Auto                      bool
}

// reasons asks what the saved choices do, or those of another state that is not saved.
func (c *cli) reasons(state string, what []string) (map[string]reason, error) {
	list, out := []reason{}, map[string]reason{}
	err := c.askJSON("why", map[string]any{"state": state, "what": what}, &list)
	for _, one := range list {
		out[one.What] = one
	}
	return out, err
}

type reasonJSON struct {
	Site string    `json:"site"`
	Way  string    `json:"way"` // vpn, direct, blocked, city, own
	City *cityJSON `json:"city"`
	Own  *string   `json:"own"`
	Rule string    `json:"rule"`
	By   *string   `json:"by"`
}

func (a *app) reasonOf(r reason) reasonJSON {
	out := reasonJSON{Site: cmp.Or(r.Site, r.What), Way: r.Way, Rule: r.Rule}
	if r.By != "" {
		by := shown(plain(r.By))
		out.By = &by
	}
	if r.Way == "vpn" || r.Way == "direct" || r.Way == "blocked" {
		return out
	}
	server, _, _ := strings.Cut(r.Way, "/")
	if o := a.ownFile(server); o != nil || strings.HasPrefix(server, "own-") {
		if out.Way = "own"; o != nil {
			out.Own = &o.Name
		}
		return out
	}
	if out.Way, out.City = "city", cityOf(a.active().server(server)); out.City == nil {
		out.City = &cityJSON{ID: server}
	}
	return out
}

func (c *cli) whereText(one reasonJSON) string {
	where := map[string]string{"vpn": c.tr("через VPN", "through the VPN"), "direct": c.tr("напрямую", "direct"), "blocked": c.tr("закрыт", "blocked")}[one.Way]
	switch {
	case one.City != nil:
		where = c.tr("через город ", "through the city ") + cmp.Or(one.City.Name, one.City.ID)
	case one.Own != nil:
		where = c.tr("через свой файл ", "through your own file ") + *one.Own
	case one.Way == "own":
		where = c.tr("никуда: файла, через который он шёл, больше нет", "nowhere: the file that it went through is gone")
	}
	return where
}

func (c *cli) reasonText(a *app, r reason) string {
	one, by, why := a.reasonOf(r), shown(plain(r.By)), ""
	switch r.Rule {
	case "own":
		why = by + c.tr(" внутри этого файла", " is inside that file")
	case "fraud":
		why = c.tr("он в списке мошенников", "it is in the list of fraud sites")
	case "ads":
		why = c.tr("это реклама или слежка", "it is advertising or tracking")
	case "way":
		why = c.tr("так выбрано для ", "chosen for ") + by
	case "program":
		why = c.tr("так выбрано для программ", "chosen for programs")
	case "service":
		if about := (service{}); c.askJSON("service", r.By, &about) == nil && about.Name != "" {
			by = plain(about.Name)
		}
		if why = c.tr("так выбрано для ", "chosen for ") + by; r.Auto {
			why = by + c.tr(" выбирает путь сам", " finds its way itself")
		}
	case "inside":
		why = by + c.tr(" всегда идёт через VPN, так вы решили", " always uses the VPN, you have decided so")
	case "only":
		why = by + c.tr(" в списке vpnhub only", " is in the list of vpnhub only")
	case "site":
		why = by + c.tr(" в списке vpnhub direct", " is in the list of vpnhub direct")
	case "hub":
		why = by + c.tr(" в списке хаба", " is in the list of the hub")
	case "home":
		why = c.tr("это домашняя сеть", "it is the home network")
	case "list":
		why = c.tr("готовый список: ", "a ready-made list: ") + c.listName(r.By)
	default:
		why = c.tr("отдельного правила нет, так идёт всё остальное", "there is no rule for it, all the rest goes like that")
	}
	return one.Site + ": " + c.whereText(one) + ". " + upper(why)
}

// upper begins a sentence. A name of a site stays as it is.
func upper(text string) string {
	first, _, _ := strings.Cut(text, " ")
	if strings.Contains(first, ".") {
		return text
	}
	signs := []rune(text)
	return strings.ToUpper(string(signs[:1])) + string(signs[1:])
}

func (c *cli) why(args []string) error {
	if len(args) == 0 {
		return c.misused(c.tr("какой сайт? Например: vpnhub why example.com", "which site? For example: vpnhub why example.com"))
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	found, err := c.reasons("", args)
	if err != nil {
		return err
	}
	all := []reasonJSON{}
	for _, what := range args {
		one, known := found[what]
		if !known {
			return c.misused(c.tr("это не похоже на сайт: ", "this does not look like a site: ") + what)
		}
		all = append(all, a.reasonOf(one))
		c.say(c.reasonText(a, one))
	}
	if c.json {
		return c.print(map[string]any{"sites": all, "onlyPrograms": a.OnlyApps})
	}
	if a.OnlyApps {
		c.note(c.tr("Это для отмеченных программ, остальные идут напрямую: vpnhub programs", "This is about the marked programs, all others go direct: vpnhub programs"))
	}
	return nil
}
