package cli

import (
	"encoding/json"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

// The same file as in lib/transfer.dart.

func backupCommand() command {
	return command{
		name: "backup", args: "[save|load <file>|reset]", flags: []string{"--yes"}, about: [2]string{"сохранить настройки в файл, взять их из файла или вернуть исходные", "save the settings to a file, take them from a file or go back to the defaults"},
		more: [2]string{
			"В файле списки сайтов, свой путь, DNS и вид окна. Хабов, ключей и паролей там нет, поэтому он годится и для другого компьютера. Вместо файла можно написать -. reset стирает списки, а хабы, свои файлы и ключи остаются.",
			"The file has the lists of sites, own ways, DNS and the look of the window. There are no hubs, keys or passwords in it, so another computer may take it too. Write - instead of the file for the standard input or output. reset erases the lists, while hubs, your own files and keys stay."},
		examples: []string{"vpnhub backup save vpn-hub-settings.json", "vpnhub backup load vpn-hub-settings.json", "vpnhub backup reset"}, run: (*cli).backup,
	}
}

func (c *cli) backup(args []string) error {
	if len(args) == 0 || args[0] == "reset" && len(args) > 1 || args[0] != "reset" && len(args) != 2 || !slices.Contains([]string{"save", "load", "reset"}, args[0]) {
		return c.misused(c.tr("нужно save, load или reset. Примеры: vpnhub help backup", "save, load or reset is needed. Examples: vpnhub help backup"))
	}
	done := ""
	var err error
	switch args[0] {
	case "save":
		if err = c.saveBackup(args[1]); args[1] == "-" {
			return err
		}
		done = c.tr("Настройки сохранены: ", "The settings are saved: ") + args[1]
	case "load":
		err = c.loadBackup(args[1])
		done = c.tr("Настройки взяты из файла", "The settings are taken from the file")
	case "reset":
		if err = c.sure("Свои списки сайтов и программ сотрутся. Хабы, свои файлы и ключи останутся. Вернуть исходные настройки?",
			"Your lists of sites and programs are erased. Hubs, your own files and keys stay. Back to the default settings?"); err != nil {
			return err
		}
		err = c.edit(again, func(state map[string]any) {
			kept := []string{"hubs", "alone", "active", "own", "subs", "reports", "usage"}
			maps.DeleteFunc(state, func(key string, _ any) bool { return !slices.Contains(kept, key) })
			state["lists"], state["ruApps"] = []string{"banks", "gov", "ru"}, true
		})
		done = c.tr("Настройки исходные", "The settings are the default ones")
	}
	if err != nil {
		return err
	}
	if c.json {
		return c.print(map[string]any{"done": args[0]})
	}
	c.say(done)
	return nil
}

// systemInFile is how the window calls the system in the file.
func systemInFile() string {
	if system == "darwin" {
		return "macos"
	}
	return system
}

// settingsOf leaves out keys, passwords and what is only about this computer.
func settingsOf(state map[string]any) map[string]any {
	state = maps.Clone(state)
	for _, key := range []string{"hubs", "alone", "own", "subs", "proxy", "guests", "news", "advice", "usage", "shared", "leftVpns", "lock", "active"} {
		delete(state, key)
	}
	state["vpnHubSettings"], state["system"] = 1, systemInFile()
	return state
}

func (c *cli) saveBackup(file string) error {
	state, err := c.state()
	if err != nil {
		return err
	}
	text, err := json.MarshalIndent(settingsOf(state), "", "  ")
	if err != nil {
		return err
	}
	if file == "-" {
		_, err := c.Out.Write(append(text, '\n'))
		return err
	}
	if _, err := os.Stat(file); err == nil {
		if err := c.sure("Файл "+file+" уже есть. Записать поверх него?", "The file "+file+" is there already. Write over it?"); err != nil {
			return err
		}
	}
	if err := os.WriteFile(file, append(text, '\n'), 0o600); err != nil {
		return &problem{failed, "not_saved", c.tr("файл не сохранён: ", "the file was not saved: ") + err.Error()}
	}
	return nil
}

const longestBackup = 4 << 20

func (c *cli) loadBackup(name string) error {
	in := c.In
	if name != "-" {
		file, err := os.Open(name)
		if err != nil {
			return &problem{failed, "no_such_file", c.tr("не получилось открыть файл: ", "cannot open the file: ") + err.Error()}
		}
		defer file.Close()
		in = file
	}
	text, err := io.ReadAll(io.LimitReader(in, longestBackup))
	file := map[string]any{}
	if err != nil || json.Unmarshal(text, &file) != nil || whole(file["vpnHubSettings"]) == 0 {
		return c.failed("bad_file", "это не файл настроек VPN Hub", "this is not a file with VPN Hub settings")
	}
	return c.takeSettings(file)
}

// takeSettings puts the settings of a file, or of another device, in the place of those here.
func (c *cli) takeSettings(file map[string]any) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	same := file["system"] == systemInFile() // the names of programs mean something only there

	lists := map[string][]string{}
	for _, key := range []string{"sites", "vpnSites", "inside", "allowed"} {
		if lists[key], err = c.goodSites(texts(file[key])); err != nil {
			return err
		}
	}
	lists["quiet"] = texts(file["quiet"])
	if same {
		for _, key := range []string{"apps", "vpnApps", "appsInside"} {
			lists[key] = texts(file[key])
		}
	}
	ways := []map[string]any{}
	for _, way := range waysIn(file) {
		if way, err = c.wayHere(a, way, same); err != nil {
			return err
		}
		if way != nil && len(ways) < 200 {
			ways = append(ways, way)
		}
	}
	values := map[string]string{}
	for _, one := range settings() {
		if slices.Contains([]string{"lock", "count-traffic", "proxy", "proxy-port", "guests", "guests-port", "own-pause", "direct-hub"}, one.name) || // about this computer
			!same && slices.Contains([]string{"autostart", "hotkey", "only-programs"}, one.name) || one.name == "reports" && file["reports"] == nil {
			continue
		}
		value := one.get(file)
		if one.clean != nil && value != one.usual {
			clean, fits := one.clean(c, value)
			if value = clean; !fits { // one bad line must not stop the VPN
				value = one.usual
			}
		}
		values[one.name] = value
	}
	touched := false
	err = c.edit(again, func(state map[string]any) {
		for key, list := range lists {
			state[key] = list
		}
		if same {
			state["ruApps"] = file["ruApps"] == true
		}
		state["ways"] = ways
		for _, one := range settings() {
			if value, known := values[one.name]; known {
				one.set(c, state, value)
			}
		}
		before, after := needsIn(state), needsIn(file)
		for id := range before {
			if _, left := after[id]; !left {
				chooseNeed(state, id, usual)
				touched = true
			}
		}
		for id, way := range after {
			if before[id] != way {
				chooseNeed(state, id, way)
				touched = true
			}
		}
	})
	if err == nil && touched {
		c.shareSoon()
	}
	return err
}

// goodSites leaves out what is not a site.
func (c *cli) goodSites(list []string) ([]string, error) {
	good := []string{}
	for i, text := range list {
		if i == mostSites {
			break
		}
		var clean *string
		if err := c.ask("site", text, &clean); err != nil {
			return nil, err
		}
		if clean != nil {
			good = append(good, *clean)
		}
	}
	return firstOf(nil, good), nil
}

// wayHere finds the server of a way on this computer: another hub has the same city under another id. Nil for a way that
// means nothing here.
func (c *cli) wayHere(a *app, way map[string]any, same bool) (map[string]any, error) {
	sites, err := c.goodSites(texts(way["sites"]))
	if err != nil {
		return nil, err
	}
	app, _ := way["app"].(string)
	set, _ := way["set"].(string)
	server, _ := way["server"].(string)
	name, _ := way["name"].(string)
	if app != "" && !same || app == "" && len(sites) == 0 && !slices.Contains(readySets, set) || server == "" {
		return nil, nil
	}
	way["sites"] = sites
	if a.active().server(server) == nil && a.ownFile(server) == nil {
		if strings.HasPrefix(server, "own-") {
			for _, o := range a.Own {
				if o.whole() && strings.EqualFold(o.Name, name) {
					way["server"] = o.ID
				}
			}
		} else {
			for _, s := range a.ofActive() {
				if strings.EqualFold(s.Name, name) {
					way["server"] = s.ID
				}
			}
		}
	}
	return way, nil
}
