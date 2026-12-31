package cli

import (
	"slices"
	"strings"
	"unicode"
)

func isAuto(text string) bool {
	return slices.Contains([]string{"auto", "automatic", "авто"}, strings.ToLower(strings.TrimSpace(text)))
}

// find understands what the person has typed: the name of a city or its beginning, in Russian or in Latin letters
// whatever the hub calls it, then the country, or the id from --json.
func (c *cli) find(a *app, text string) (*server, error) {
	asked := spellings(text)
	if asked[0] == "" {
		return nil, c.misused(c.tr("какой город? Список: vpnhub cities", "which city? The list: vpnhub cities"))
	}
	all, best, found := []string{}, 2*unlike, []*server{}
	for _, h := range a.places() {
		for _, s := range h.servers {
			if s.ID == text {
				return s, nil
			}
			all = append(all, s.Name)
			fits := closeness(asked, s.Name)
			if fits == unlike {
				fits += closeness(asked, s.Location)
			}
			if fits < best {
				best, found = fits, nil
			}
			if fits == best && fits < 2*unlike {
				found = append(found, s)
			}
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) == 0 {
		return nil, &problem{misused, "no_such_city", c.tr("нет такого города: ", "no such city: ") + text + ". " + c.tr("Есть: ", "There are: ") + strings.Join(all, ", ")}
	}
	names, same := []string{}, true
	for _, s := range found {
		names, same = append(names, s.Name), same && s.Name == found[0].Name
	}
	if same { // more letters would not help
		for i, s := range found {
			names[i] = s.Name + " (" + s.hub.Name + "): vpnhub city " + s.ID
		}
		return nil, &problem{misused, "several_cities", c.tr("таких городов несколько. Выберите по номеру:\n  ", "there are several such cities. Choose by the number:\n  ") + strings.Join(names, "\n  ")}
	}
	return nil, &problem{misused, "several_cities", c.tr("подходят несколько: ", "several fit: ") + strings.Join(names, ", ") + ". " + c.tr("Напишите больше букв", "Write more letters")}
}

const unlike = 3

// closeness is 0 for the same name, 1 for its beginning and 2 for the beginning of another word in it.
func closeness(asked []string, name string) int {
	best := unlike
	words := strings.FieldsFunc(name, func(sign rune) bool { return !unicode.IsLetter(sign) && !unicode.IsDigit(sign) })
	for i := range words {
		for _, have := range spellings(strings.Join(words[i:], "")) {
			for _, want := range asked {
				switch {
				case i == 0 && have == want:
					best = min(best, 0)
				case i == 0 && strings.HasPrefix(have, want):
					best = min(best, 1)
				case strings.HasPrefix(have, want):
					best = min(best, 2)
				}
			}
		}
	}
	return best
}

// spellings gives the name in small letters without spaces and signs, first as it is and then in other ways.
func spellings(name string) []string {
	var plain strings.Builder
	for _, sign := range strings.ReplaceAll(strings.ToLower(name), "ё", "е") {
		if unicode.IsLetter(sign) || unicode.IsDigit(sign) {
			plain.WriteRune(sign)
		}
	}
	out := []string{plain.String()}
	for _, pair := range otherNames {
		for _, from := range []int{0, 1} {
			if strings.Contains(out[0], pair[from]) {
				out = append(out, strings.ReplaceAll(out[0], pair[from], pair[1-from]))
			}
		}
	}
	return append(out, latin(out[0]))
}

var letters = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l",
	'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "h", 'ц': "ts", 'ч': "ch",
	'ш': "sh", 'щ': "sch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

func latin(name string) string {
	var out strings.Builder
	for _, sign := range name {
		if text, ok := letters[sign]; ok {
			out.WriteString(text)
		} else {
			out.WriteRune(sign)
		}
	}
	return out.String()
}

// otherNames are those that are not the same word in other letters.
var otherNames = [][2]string{
	{"афины", "athens"}, {"белград", "belgrade"}, {"берлин", "berlin"}, {"брюссель", "brussels"}, {"бухарест", "bucharest"},
	{"варшава", "warsaw"}, {"вашингтон", "washington"}, {"вена", "vienna"}, {"гонконг", "hongkong"}, {"екатеринбург", "yekaterinburg"},
	{"ереван", "yerevan"}, {"женева", "geneva"}, {"кишинев", "chisinau"}, {"копенгаген", "copenhagen"}, {"лиссабон", "lisbon"},
	{"лосанджелес", "losangeles"}, {"люксембург", "luxembourg"}, {"майами", "miami"}, {"марсель", "marseille"},
	{"монреаль", "montreal"}, {"москва", "moscow"}, {"мюнхен", "munich"}, {"ньюйорк", "newyork"}, {"нюрнберг", "nuremberg"},
	{"париж", "paris"}, {"прага", "prague"}, {"рейкьявик", "reykjavik"}, {"рим", "rome"}, {"санктпетербург", "saintpetersburg"},
	{"сеул", "seoul"}, {"сидней", "sydney"}, {"сингапур", "singapore"}, {"стамбул", "istanbul"}, {"стокгольм", "stockholm"},
	{"страсбург", "strasbourg"}, {"таллин", "tallinn"}, {"токио", "tokyo"}, {"цюрих", "zurich"}, {"чикаго", "chicago"},
	{"эшберн", "ashburn"}, {"дюссельдорф", "dusseldorf"}, {"фалькенштейн", "falkenstein"}, {"сиэтл", "seattle"},

	{"австрия", "austria"}, {"азербайджан", "azerbaijan"}, {"армения", "armenia"}, {"беларусь", "belarus"}, {"болгария", "bulgaria"},
	{"бразилия", "brazil"}, {"великобритания", "unitedkingdom"}, {"венгрия", "hungary"}, {"германия", "germany"}, {"греция", "greece"},
	{"грузия", "georgia"}, {"дания", "denmark"}, {"израиль", "israel"}, {"индия", "india"}, {"ирландия", "ireland"},
	{"испания", "spain"}, {"италия", "italy"}, {"казахстан", "kazakhstan"}, {"канада", "canada"}, {"киргизия", "kyrgyzstan"},
	{"латвия", "latvia"}, {"литва", "lithuania"}, {"мексика", "mexico"}, {"нидерланды", "netherlands"}, {"норвегия", "norway"},
	{"оаэ", "uae"}, {"польша", "poland"}, {"португалия", "portugal"}, {"россия", "russia"}, {"румыния", "romania"},
	{"сербия", "serbia"}, {"словакия", "slovakia"}, {"сша", "usa"}, {"турция", "turkey"}, {"узбекистан", "uzbekistan"},
	{"украина", "ukraine"}, {"финляндия", "finland"}, {"франция", "france"}, {"чехия", "czechia"}, {"швейцария", "switzerland"},
	{"швеция", "sweden"}, {"эстония", "estonia"}, {"япония", "japan"},
}
