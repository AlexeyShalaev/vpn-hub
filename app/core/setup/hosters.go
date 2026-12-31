package setup

import (
	_ "embed"
	"encoding/json"
	"slices"
)

// The catalog of the panel without what only a hub can keep fresh, the prices first of all. scripts/gen_hosters.py makes it.
//
//go:embed hosters.json
var hosters []byte

// Hoster rents out servers.
type Hoster struct {
	Name      string   `json:"name"`
	URL       string   `json:"url"` // where a server is ordered
	Countries []string `json:"countries"`
	Payments  []string `json:"payments"` // the names are in Payments
}

// Payment is a way to pay a hosting company.
type Payment struct {
	ID    string `json:"id"`
	Title Words  `json:"title"`
}

// Payments are in the order people ask about them.
var Payments = []Payment{
	{"ru_card", Words{"карта РФ", "Russian card"}},
	{"sbp", Words{"СБП", "SBP"}},
	{"ru_wallet", Words{"ЮMoney или WebMoney", "YooMoney or WebMoney"}},
	{"crypto", Words{"криптовалюта", "crypto"}},
	{"card", Words{"зарубежная карта", "international card"}},
	{"paypal", Words{"PayPal", "PayPal"}},
	{"bank", Words{"банковский перевод", "bank transfer"}},
	{"local", Words{"местные способы", "local methods"}},
}

// Hosters gives the companies of a country that take one of these payments. Without a country or payments it is any.
func Hosters(country string, payments ...string) (out []Hoster) {
	all := []Hoster{}
	_ = json.Unmarshal(hosters, &all) // a test reads it too
	for _, one := range all {
		if country != "" && !slices.Contains(one.Countries, country) {
			continue
		}
		if len(payments) == 0 || slices.ContainsFunc(payments, func(way string) bool { return slices.Contains(one.Payments, way) }) {
			out = append(out, one)
		}
	}
	return out
}
