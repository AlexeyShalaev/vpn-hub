package cli

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/programs"
)

func programsCommand() command {
	return command{
		name: "programs", args: "[all|add|remove <program>...]", about: [2]string{"программы, которые идут мимо VPN", "programs that go past the VPN"},
		more: [2]string{
			"all показывает все программы компьютера и то, как их называть. С vpnhub settings only-programs on список другой: только эти программы идут через VPN, остальные напрямую.",
			"all shows all programs of the computer and what to call them. With vpnhub settings only-programs on it is another list: only these programs use the VPN, all others go direct."},
		examples: []string{"vpnhub programs", "vpnhub programs all", "vpnhub programs add firefox", "vpnhub programs remove firefox"}, run: (*cli).programs,
	}
}

// Installed gives the programs of the computer. Tests replace it.
var Installed = programs.List

// findProgram understands the name in the menu, a part of it and the id. One that is not in the menu has to be given as
// the core knows it.
func (c *cli) findProgram(all []programs.Program, text string) (programs.Program, error) {
	low, found := strings.ToLower(strings.TrimSpace(text)), []programs.Program{}
	for _, one := range all {
		if strings.ToLower(one.ID) == low || strings.ToLower(one.Name) == low || strings.ToLower(one.ID) == low+".exe" {
			return one, nil
		}
		if low != "" && strings.Contains(strings.ToLower(one.Name), low) {
			found = append(found, one)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) > 1 {
		names := []string{}
		for _, one := range found {
			names = append(names, plain(one.Name))
		}
		return programs.Program{}, &problem{misused, "several_programs", c.tr("подходят несколько: ", "several fit: ") + strings.Join(names, ", ")}
	}
	if isFile := system == "windows" && strings.HasSuffix(low, ".exe") && !strings.ContainsAny(low, `\/`) || system != "windows" && strings.HasPrefix(low, "/"); isFile && !strings.ContainsAny(text, ",()") {
		return programs.Program{ID: text, Name: nameOf(text)}, nil
	}
	return programs.Program{}, &problem{misused, "no_such_program", c.tr("нет такой программы: ", "no such program: ") + text + ". " + c.tr("Все: ", "All of them: ") + "vpnhub programs all"}
}

func nameOf(id string) string {
	return strings.TrimSuffix(filepath.Base(strings.TrimSuffix(id, "/")), ".app")
}

func (c *cli) programs(args []string) error {
	state, err := c.state()
	if err != nil {
		return err
	}
	only, key := state["onlyApps"] == true, "apps"
	if only {
		key = "vpnApps"
	}
	all := []programs.Program{}
	if len(args) > 0 || len(texts(state[key])) > 0 { // it takes some seconds
		if all, err = Installed(); err != nil {
			return err
		}
	}
	slices.SortFunc(all, func(a, b programs.Program) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	whole := len(args) == 1 && args[0] == "all"
	if len(args) > 0 && !whole {
		if args[0] != "add" && args[0] != "remove" || len(args) == 1 {
			return c.misused(c.tr("например: vpnhub programs add firefox. Все программы: vpnhub programs all", "for example: vpnhub programs add firefox. All programs: vpnhub programs all"))
		}
		ids := []string{}
		for _, text := range args[1:] {
			one, err := c.findProgram(all, text)
			if err != nil {
				return err
			}
			ids = append(ids, one.ID)
		}
		before := texts(state[key])
		next := without(state[key], ids)
		if args[0] == "add" {
			next = firstOf(nil, slices.Concat(before, ids))
		}
		if !slices.Equal(before, next) {
			err := c.edit(again, func(state map[string]any) {
				if args[0] == "add" {
					state[key] = firstOf(nil, slices.Concat(texts(state[key]), ids))
				} else {
					state[key] = without(state[key], ids)
				}
			})
			if err != nil {
				return err
			}
			if state, err = c.state(); err != nil {
				return err
			}
		}
	}
	type item struct {
		programs.Program
		Marked bool `json:"marked"`
	}
	list, rows := []item{}, [][]string{}
	add := func(one programs.Program, marked bool) {
		one.Name = plain(one.Name)
		mark := ""
		if marked && whole {
			mark = "*"
		}
		list, rows = append(list, item{one, marked}), append(rows, []string{mark, one.Name, plain(one.ID)})
	}
	marked := texts(state[key])
	for _, id := range marked { // also one that was removed from here since then
		if !slices.ContainsFunc(all, func(one programs.Program) bool { return one.ID == id }) {
			add(programs.Program{ID: id, Name: nameOf(id)}, true)
		}
	}
	for _, one := range all {
		if is := slices.Contains(marked, one.ID); is || whole {
			add(one, is)
		}
	}
	if c.json {
		return c.print(map[string]any{"onlyChosenInVpn": only, "programs": list})
	}
	switch {
	case only && len(marked) > 0:
		c.note(c.tr("Через VPN идут только отмеченные программы, остальные напрямую", "Only the marked programs use the VPN, all others go direct"))
	case only:
		c.note(c.tr("Пока ничего не отмечено, через VPN идут все программы", "Nothing is marked yet, so all programs use the VPN"))
	case len(marked) == 0:
		c.note(c.tr("Все программы идут через VPN", "All programs use the VPN"))
	}
	if len(rows) > 0 {
		c.table([]string{"", c.tr("Программа", "Program"), c.tr("В командах", "In commands")}, rows)
	}
	return nil
}
