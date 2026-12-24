package core

import (
	_ "embed"
	"path"
	"regexp"
	"strings"
	"sync"
)

// Lists are the ready-made site lists that a person can switch on, by the id used in Settings.
var (
	//go:embed lists/banks.txt
	banks string
	//go:embed lists/gov.txt
	gov string
	//go:embed lists/ru.txt
	ru string
	//go:embed lists/networks.txt
	networksRu string
	//go:embed lists/blocked.txt
	blocked string
	//go:embed lists/ads.txt
	ads string
	//go:embed lists/apps.txt
	apps string
)

// readyLists gives the rules of the lists and what is in them. Banks and government sites stand first: nothing takes them
// out. All other Russian names go past the VPN too, except for the sites that do not open in Russia without it.
func readyLists(chosen map[string]bool) (rules []string, providers map[string]any) {
	providers = map[string]any{}
	add := func(id, behavior, text, target, options string) {
		providers[id] = map[string]any{"type": "inline", "behavior": behavior, "payload": strings.Fields(text)}
		rules = append(rules, orNothing("RULE-SET,"+id, target, options)...)
	}
	if chosen["banks"] {
		add("banks", "domain", banks, "DIRECT", "")
	}
	if chosen["gov"] {
		add("gov", "domain", gov, "DIRECT", "")
	}
	if chosen["ru"] {
		add("blocked", "domain", blocked, groupTop, "")
		add("ru", "domain", ru, "DIRECT", "")
		add("networks", "ipcidr", networksRu, "DIRECT", ",no-resolve")
	}
	return rules, providers
}

var comment = regexp.MustCompile(`(?m)^#.*$`)

var russianApps = sync.OnceValue(func() []string { return strings.Fields(comment.ReplaceAllString(apps, "")) })

// IsRussianApp tells whether an app of Android belongs to a Russian bank, shop or service that needs an address in Russia
// and often refuses to work with a VPN. The id is the name of its package.
func IsRussianApp(id string) bool {
	found := false
	for _, one := range russianApps() {
		name, without := strings.CutPrefix(one, "-")
		if same, _ := path.Match(name, id); same {
			if without {
				return false
			}
			found = true
		}
	}
	return found
}
