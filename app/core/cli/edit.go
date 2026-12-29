package cli

import (
	"encoding/json"
	"io"
	"runtime"
	"slices"
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

var system = runtime.GOOS

// state is everything that the person has chosen, as the window saves it. It has tokens and passwords: never print it.
func (c *cli) state() (map[string]any, error) {
	text, out := "", map[string]any{}
	if err := c.ask("read", "state", &text); err != nil || text == "" {
		return out, err
	}
	return out, json.Unmarshal([]byte(text), &out)
}

func activeIn(state map[string]any) map[string]any {
	id, _ := state["active"].(string)
	return client.HubIn(state, id)
}

// edit saves a change and lets the VPN take it. One that is off stays off.
func (c *cli) edit(takes takes, edit func(state map[string]any)) error {
	if err := c.change(edit); err != nil {
		return err
	}
	return c.take(takes)
}

func (c *cli) take(takes takes) error {
	switch takes {
	case atOnce:
		return c.ask("guard", nil, nil)
	case again:
		now, err := c.status()
		if err != nil || now.State == "off" {
			return err
		}
		return c.again()
	}
	return nil
}

// texts reads a list of the state.
func texts(list any) []string {
	out := []string{}
	switch list := list.(type) {
	case []string:
		return append(out, list...)
	case []any:
		for _, one := range list {
			if text, ok := one.(string); ok {
				out = append(out, text)
			}
		}
	}
	return out
}

func whole(value any) int {
	switch n := value.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		out, _ := n.Int64()
		return int(out)
	}
	return 0
}

// with puts these first in the list, without takes them out.
func with(list any, first []string) []string {
	return append(slices.Clone(first), without(list, first)...)
}

func without(list any, gone []string) []string {
	return slices.DeleteFunc(texts(list), func(one string) bool { return slices.Contains(gone, one) })
}

const mostSites = 5000

// sitesOf cleans what the person has typed: links, addresses and names. A single - stands for the standard input, with a
// site on each line or the file that Amnezia saves. What is not a site is left out there.
func (c *cli) sitesOf(typed []string) ([]string, error) {
	sites := []string{}
	if len(typed) == 1 && typed[0] == "-" {
		text, err := io.ReadAll(io.LimitReader(c.In, longestBackup))
		if err != nil {
			return nil, err
		}
		if sites, err = c.goodSites(sitesInFile(string(text))); err == nil && len(sites) == 0 {
			err = c.misused(c.tr("в файле нет сайтов", "there are no sites in the file"))
		}
		return sites, err
	}
	for _, text := range typed {
		var clean *string
		if err := c.ask("site", text, &clean); err != nil {
			return nil, err
		}
		if clean == nil {
			return nil, c.misused(c.tr("это не похоже на сайт: ", "this does not look like a site: ") + text)
		}
		if !slices.Contains(sites, *clean) {
			sites = append(sites, *clean)
		}
	}
	return sites, nil
}

// sitesInFile is SitesScreen.parseFile of the window.
func sitesInFile(text string) (sites []string) {
	var list []any
	if json.Unmarshal([]byte(text), &list) == nil {
		for _, one := range list {
			switch one := one.(type) {
			case string:
				sites = append(sites, one)
			case map[string]any:
				if name, ok := one["hostname"].(string); ok {
					sites = append(sites, name)
				}
			}
		}
		return sites
	}
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		sites = append(sites, strings.Fields(line)...)
	}
	return sites
}
