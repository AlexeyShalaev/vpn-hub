package cli

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

func hostersCommand() command {
	return command{
		name: "hosters", args: "[<country>]", flags: []string{"--pay"}, about: [2]string{"где взять сервер для своего хаба", "where to rent a server for a hub of your own"},
		more: [2]string{
			"Без страны перечисляет страны, со страной — хостеров, у которых там есть серверы, и чем им платят. Страну можно назвать словом или кодом: nl. --pay оставляет тех, кто берёт такую оплату: ru_card, sbp, ru_wallet, crypto, card, paypal, bank, local, несколько через запятую. Цен здесь нет, они меняются каждый день: смотрите на сайте хостера. Для семьи хватает самого дешёвого сервера с 1–2 ГБ памяти и Ubuntu 24.04.",
			"Without a country it lists the countries, with one the hosting companies that have servers there, and how they are paid. A country can be a name or a code: nl. --pay keeps the companies that take such a payment: ru_card, sbp, ru_wallet, crypto, card, paypal, bank, local, several with commas. There are no prices here, they change every day: look at the site of the company. The cheapest server with 1–2 GB of memory and Ubuntu 24.04 is enough for a family."},
		examples: []string{"vpnhub hosters", "vpnhub hosters nl --pay sbp,ru_card"}, run: (*cli).hosters,
	}
}

func (c *cli) hosters(args []string) error {
	pay := []string{}
	for _, one := range strings.Split(c.flags["--pay"], ",") {
		if one = strings.TrimSpace(one); one == "" {
			continue
		}
		if !slices.ContainsFunc(setup.Payments, func(p setup.Payment) bool { return p.ID == one }) {
			ids := []string{}
			for _, p := range setup.Payments {
				ids = append(ids, p.ID)
			}
			return c.misused(c.tr("такой оплаты нет: ", "there is no such payment: ") + one + ". " + c.tr("Есть: ", "There are: ") + strings.Join(ids, ", "))
		}
		pay = append(pay, one)
	}
	if len(args) == 0 {
		type country struct {
			Code    string `json:"code"`
			Name    string `json:"name"`
			Hosters int    `json:"hosters"`
		}
		amount := map[string]int{}
		for _, one := range setup.Hosters("", pay...) {
			for _, code := range one.Countries {
				amount[code]++
			}
		}
		out := []country{}
		for code, n := range amount {
			out = append(out, country{code, c.words(setup.Countries[code]), n})
		}
		slices.SortFunc(out, func(a, b country) int {
			return cmp.Or(cmp.Compare(b.Hosters, a.Hosters), cmp.Compare(a.Code, b.Code))
		})
		if c.json {
			return c.print(map[string]any{"countries": out})
		}
		for _, one := range out {
			c.say(fmt.Sprintf("%s  %3d  %s", strings.ToLower(one.Code), one.Hosters, one.Name))
		}
		return nil
	}
	typed, code := strings.Join(args, " "), ""
	for one, name := range setup.Countries {
		if strings.EqualFold(typed, one) || strings.EqualFold(typed, name.Ru) || strings.EqualFold(typed, name.En) {
			code = one
		}
	}
	if code == "" {
		return c.misused(c.tr("нет такой страны: ", "there is no such country: ") + typed + c.tr(". Все: vpnhub hosters", ". All of them: vpnhub hosters"))
	}
	found := setup.Hosters(code, pay...)
	if c.json {
		if found == nil {
			found = []setup.Hoster{}
		}
		return c.print(map[string]any{"country": code, "hosters": found})
	}
	for _, one := range found {
		ways := []string{}
		for _, p := range setup.Payments {
			if slices.Contains(one.Payments, p.ID) {
				ways = append(ways, c.words(p.Title))
			}
		}
		c.say(one.Name + "  " + one.URL + "\n    " + cmp.Or(strings.Join(ways, ", "), c.tr("оплата неизвестна", "the payment is not known")))
	}
	if len(found) == 0 {
		c.say(c.tr("Таких хостеров там нет", "There are no such companies there"))
	}
	return nil
}
