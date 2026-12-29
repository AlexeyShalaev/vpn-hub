package cli

import (
	"encoding/json"
	"io"
	"strings"
)

func aiCommands() []command {
	return []command{
		{
			name: "ai", flags: []string{"--chat"}, about: [2]string{"инструкция для ИИ-помощника, который настроит VPN за вас", "instructions for an AI assistant that sets the VPN up for you"},
			more: [2]string{
				"Скажите помощнику, который умеет выполнять команды: «Выполни vpnhub ai и помоги мне с VPN». Подойдут Claude Code, Codex, opencode и другие. Он увидит города, правила и названия сайтов. Ключи, пароли и адреса серверов команды не показывают. --chat готовит текст для чата, который команд не выполняет: инструкцию вместе со снимком. Ответ чата понимает vpnhub plan -.",
				`Tell an assistant that can run commands: "Run vpnhub ai and help me with the VPN". Claude Code, Codex, opencode and others will do. It sees the cities, the rules and the names of sites. The commands never show keys, passwords or addresses of servers. --chat makes a text for a chat that runs no commands: the instructions together with a snapshot. vpnhub plan - understands the answer of the chat.`},
			examples: []string{"vpnhub ai"}, run: (*cli).ai,
		},
		{
			name: "snapshot", about: [2]string{"всё о VPN одним ответом, для помощника или скрипта", "everything about the VPN in one answer, for an assistant or a script"},
			more: [2]string{
				"Это JSON: состояние, города, правила, настройки, трафик по сервисам и сайтам, что открыто и что закрыто. В нём есть названия сайтов, которые вы открывали, поэтому показывайте его только тому, кому доверяете. Ключей, паролей и адресов хаба и серверов там нет.",
				"It is JSON: the state, the cities, the rules, the settings, the traffic of services and sites, what is open and what is closed. It has names of sites that you have opened, so show it only to those whom you trust. There are no keys, passwords or addresses of the hub and the servers."},
			examples: []string{"vpnhub snapshot", "vpnhub snapshot --json"}, run: (*cli).snapshot,
		},
		assistantsCommand(), mcpCommand(),
	}
}

// jsonOf gives what a command says with --json.
func (c *cli) jsonOf(args ...string) (map[string]any, error) {
	mine, script, given, exit := c.IO, c.json, c.flags, c.exit
	defer func() { c.IO, c.json, c.flags, c.exit = mine, script, given, exit }()
	var text strings.Builder
	c.Out, c.Err, c.Reads, c.json, c.flags = &text, io.Discard, false, true, map[string]string{}
	if err := c.start(args); err != nil {
		return nil, err
	}
	out := map[string]any{}
	reader := json.NewDecoder(strings.NewReader(text.String()))
	reader.UseNumber()
	return out, reader.Decode(&out)
}

const (
	mostUsed = 60 // lines of the traffic in a snapshot; the rest is only counted
	mostOpen = 40
)

func (c *cli) snapshot(args []string) error {
	if err := c.nothingMore(args); err != nil {
		return err
	}
	out, err := c.everything()
	if err != nil {
		return err
	}
	if c.json || !c.Terminal {
		return c.print(out)
	}
	text, err := json.MarshalIndent(out, "", " ")
	if err == nil {
		_, err = c.Out.Write(append(text, '\n'))
	}
	return err
}

func (c *cli) everything() (map[string]any, error) {
	a, err := c.load()
	if err != nil {
		return nil, err
	}
	state, err := c.state()
	if err != nil {
		return nil, err
	}
	out := map[string]any{"version": c.version, "system": systemInFile(), "text": c.view(a).all()}
	for _, name := range []string{"status", "cities", "need", "direct", "allow", "ways", "traffic", "connections", "blocked", "advice"} {
		if name == "cities" && len(a.Hubs) == 0 {
			continue
		}
		if out[name], err = c.jsonOf(name); err != nil {
			return nil, err
		}
	}
	each := func(name, list string, do func(one map[string]any)) {
		part, _ := out[name].(map[string]any)
		all, _ := part[list].([]any)
		for _, one := range all {
			if one, ok := one.(map[string]any); ok {
				do(one)
			}
		}
	}
	cut := func(name, list string, most int) {
		part, _ := out[name].(map[string]any)
		if all, _ := part[list].([]any); len(all) > most {
			part[list], part["more"] = all[:most], len(all)-most
		}
	}
	// the address of the hub is nobody's business, and the names of a service are many
	if hub, ok := out["status"].(map[string]any)["hub"].(map[string]any); ok {
		delete(hub, "url")
	}
	each("cities", "cities", func(one map[string]any) {
		if hub, ok := one["hub"].(map[string]any); ok {
			delete(hub, "url")
		}
	})
	each("need", "needs", func(one map[string]any) { delete(one, "sites") })

	cut("traffic", "items", mostUsed)
	cut("connections", "connections", mostOpen)
	cut("blocked", "closed", mostOpen)
	known, what := map[string]past{}, []string{}
	if err := c.askJSON("openedPast", nil, &known); err != nil {
		return nil, err
	}
	question := func(one map[string]any) string {
		id, _ := one["id"].(string)
		if one["kind"] == "program" {
			return "app:" + id
		}
		return id
	}
	each("traffic", "items", func(one map[string]any) { what = append(what, question(one)) })
	each("connections", "connections", func(one map[string]any) { what = append(what, one["site"].(string)) })
	reasons, err := c.reasons("", what)
	if err != nil {
		return nil, err
	}
	explain := func(one map[string]any, r reason) {
		if r.What == "" {
			return
		}
		about := a.reasonOf(r)
		one["goes"], one["rule"] = about.Way, about.Rule
		if about.By != nil {
			one["by"] = *about.By
		}
	}
	each("traffic", "items", func(one map[string]any) {
		explain(one, reasons[question(one)])
		if found, ok := known[question(one)]; ok {
			one["withoutVpn"] = found.Result
		}
	})
	each("connections", "connections", func(one map[string]any) { explain(one, reasons[one["site"].(string)]) })

	values := map[string]string{}
	for _, one := range settings() {
		if values[one.name] = one.get(state); one.name == "dns" && values[one.name] != usual {
			values[one.name] = "own" // such an address may name the person
		}
	}
	apps := texts(state["apps"])
	if a.OnlyApps {
		apps = texts(state["vpnApps"])
	}
	out["settings"], out["programs"] = values, map[string]any{"onlyChosenInVpn": a.OnlyApps, "programs": apps}
	return out, nil
}
