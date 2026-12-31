package cli

import (
	"cmp"
	"slices"
	"strings"
	"sync"
)

// A site may open through one city and not through another: some do not serve people from a country, others know the
// addresses of a server. Nobody finds that out by changing the city and trying again.

func compareCommand() command {
	return command{
		name: "compare", args: "<service|site>", about: [2]string{"где сайт открывается: без VPN и через каждый город", "where a site opens: without the VPN and through every city"},
		more: [2]string{
			"Открывает сайт всеми путями сразу, это до минуты. Правила и выбранный город не меняются. Одна проверка идёт мимо VPN, поэтому провайдер увидит имя сайта. Код выхода 0 — где-нибудь открывается, 1 — нигде.",
			"It opens the site every way at once, which takes up to a minute. The rules and the chosen city stay as they are. One check goes past the VPN, so the provider sees the name of the site. The exit code is 0 when it opens somewhere and 1 when it opens nowhere."},
		examples: []string{"vpnhub compare example.com", "vpnhub compare youtube"}, run: (*cli).compare,
	}
}

// compared is what one way has shown.
type compared struct {
	City     *cityJSON `json:"city"` // null for the way without the VPN
	Protocol *string   `json:"protocol"`
	Result   string    `json:"result"` // opens, closed, refuses, unsure
	Why      *string   `json:"why"`
	MS       *int      `json:"ms"`
}

const atATime = 6 // cities

func (c *cli) compare(args []string) error {
	if len(args) != 1 {
		return c.misused(c.tr("какой сайт? Например: vpnhub compare example.com", "which site? For example: vpnhub compare example.com"))
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if err := c.needPlace(a); err != nil {
		return err
	}
	about := service{}
	if err := c.askJSON("service", strings.ToLower(args[0]), &about); err != nil {
		return err
	}
	if about.ID == "" || about.Kind == "cdn" {
		return c.misused(c.tr("это не похоже на сайт или сервис: ", "this does not look like a site or a service: ") + args[0])
	}
	h := a.active()
	if h == nil {
		h = a.places()[0]
	}
	c.note(c.tr("Открываем без VPN и через каждый город, это до минуты…", "Opening it without the VPN and through every city, this takes up to a minute…"))
	servers := slices.DeleteFunc(slices.Clone(h.servers), func(s *server) bool { return s.beside() || !s.ready() })
	found, slots := make([]compared, len(servers)+1), make(chan struct{}, atATime)
	var all sync.WaitGroup
	all.Go(func() { found[0] = c.opens("opensPast", about.ID) })
	for i, s := range servers {
		all.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			one := compared{Result: "unsure"}
			for _, way := range s.Connections {
				if way.State != "ready" || !h.uses(s.ID, way.Proto) {
					continue
				}
				one = c.opens("opensThrough", map[string]string{"hub": h.ID, "name": s.ID + "/" + way.Proto, "what": about.ID})
				if one.Protocol = &way.Proto; one.Why == nil || *one.Why != "network" { // else another one may get through
					break
				}
			}
			one.City = cityOf(s)
			found[i+1] = one
		})
	}
	all.Wait()
	cities := found[1:]
	slices.SortStableFunc(cities, func(x, y compared) int {
		rank := func(one compared) int {
			return slices.Index([]string{"opens", "unsure", "refuses", "closed"}, one.Result)
		}
		if by := cmp.Compare(rank(x), rank(y)); by != 0 || x.MS == nil || y.MS == nil {
			return by
		}
		return cmp.Compare(*x.MS, *y.MS)
	})
	opens := func(one compared) bool { return one.Result == "opens" }
	if !slices.ContainsFunc(found, opens) {
		c.exit = failed
	}
	if c.json {
		return c.print(map[string]any{"id": about.ID, "name": plain(about.Name), "withoutVpn": found[0], "cities": cities})
	}
	rows := [][]string{}
	for _, one := range found {
		name, says := c.tr("Без VPN", "Without the VPN"), c.pastWord(&pastJSON{Result: one.Result, Why: one.Why})
		if one.City != nil {
			if name = one.City.Name; one.Why != nil && *one.Why == "network" || one.Protocol == nil {
				says = c.tr("город не отвечает", "the city does not answer")
			}
		}
		if opens(one) && one.MS != nil {
			says += ", " + c.ms(*one.MS)
		}
		rows = append(rows, []string{name, says})
	}
	c.say(plain(about.Name) + ":")
	c.table([]string{c.tr("Путь", "Way"), c.tr("Итог", "Result")}, rows)
	switch {
	case opens(found[0]):
		c.note(c.tr("VPN ему в этой сети не нужен: vpnhub need ", "It does not need the VPN in this network: vpnhub need ") + about.ID + " auto")
	case len(cities) > 0 && opens(cities[0]):
		c.note(c.tr("Закрепить за ним город: vpnhub ways add ", "To give it this city: vpnhub ways add ") + about.ID + " --to " + quoted(cities[0].City.Name))
	}
	return nil
}

func (c *cli) opens(method string, ask any) compared {
	var got struct {
		past
		MS int
	}
	if err := c.askJSON(method, ask, &got); err != nil || got.Result == "" {
		return compared{Result: "unsure"}
	}
	about := got.past.json()
	out := compared{Result: about.Result, Why: about.Why}
	if got.MS > 0 {
		out.MS = &got.MS
	}
	return out
}
