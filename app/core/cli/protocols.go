package cli

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

func protocolCommand() command {
	return command{
		name: "protocols", args: "[<city>] [order|on|off|only|reset] [<protocol>...]", flags: []string{"--timeout"},
		about: [2]string{"способы подключения города и их порядок", "the protocols of a city and their order"},
		more: [2]string{
			"VPN берёт первый способ, который отвечает. order ставит названные вперёд, остальные идут за ними. off запрещает способ, on разрешает снова. only оставляет один, пока вы не напишете order, on, off или reset. reset возвращает порядок хаба. Без города команда говорит о том, который работает или выбран сейчас.",
			"The VPN takes the first protocol that answers. order puts the named ones first, the rest follow. off forbids a protocol, on allows it again. only leaves a single one until you write order, on, off or reset. reset brings back the order of the hub. Without a city the command is about the one in use or chosen now."},
		examples: []string{"vpnhub protocols", "vpnhub protocols амстердам order xray hysteria2", "vpnhub protocols варшава off openvpn", "vpnhub protocols only awg", "vpnhub protocols reset"},
		run:      (*cli).protocols,
	}
}

var protocolActions = []string{"order", "on", "off", "only", "reset"}

// protocolOrder is what the VPN tries at this server, the first one first, with those that are turned off. The same as
// inOrder in config.go and protocolsInOrder in lib/model.dart.
func (h *hub) protocolOrder(s *server) []string {
	all := []string{}
	for _, one := range s.Connections {
		all = append(all, one.Proto)
	}
	return firstOf(h.ProtocolOrder[s.ID], all)
}

// firstOf puts those of all that are named in first before the others.
func firstOf(first, all []string) []string {
	sorted := []string{}
	for _, one := range slices.Concat(first, all) {
		if slices.Contains(all, one) && !slices.Contains(sorted, one) {
			sorted = append(sorted, one)
		}
	}
	return sorted
}

// findProtocol understands the id, the name and a part of it.
func (c *cli) findProtocol(s *server, text string) (string, error) {
	asked, names, found := spellings(text)[0], []string{}, []string{}
	for _, one := range s.Connections {
		name := spellings(protocolName(one.Proto))[0]
		if asked == spellings(one.Proto)[0] || asked == name {
			return one.Proto, nil
		}
		names = append(names, one.Proto)
		if asked != "" && strings.Contains(name, asked) {
			found = append(found, one.Proto)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) > 1 {
		return "", &problem{misused, "several_protocols", c.tr("подходят несколько: ", "several fit: ") + strings.Join(found, ", ")}
	}
	return "", &problem{misused, "no_such_protocol", c.tr("у этого города нет такого способа: ", "this city has no such protocol: ") + text + ". " + c.tr("Есть: ", "There are: ") + strings.Join(names, ", ")}
}

func (c *cli) protocols(args []string) error {
	limit, err := c.limit(45 * time.Second)
	if err != nil {
		return err
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if err := c.needPlace(a); err != nil {
		return err
	}
	city, action, named := args, "", []string{}
	if i := slices.IndexFunc(args, func(one string) bool { return slices.Contains(protocolActions, one) }); i >= 0 {
		city, action, named = args[:i], args[i], args[i+1:]
	}
	var s *server
	if len(city) > 0 {
		if s, err = c.find(a, strings.Join(city, " ")); err != nil {
			return err
		}
	} else if s, _ = a.inUse(); s == nil {
		if s = a.chosen(); s == nil {
			return c.misused(c.tr("какой город? Например: vpnhub protocols амстердам. Список: vpnhub cities", "which city? For example: vpnhub protocols amsterdam. The list: vpnhub cities"))
		}
	}
	if action == "" {
		return c.tellProtocols(a, s)
	}
	if s.own != nil || len(s.Connections) == 0 {
		return c.failed("nothing_to_choose", "у этого города нечего выбирать", "there is nothing to choose for this city")
	}

	protos := []string{}
	for _, text := range named {
		proto, err := c.findProtocol(s, text)
		if err != nil {
			return err
		}
		protos = append(protos, proto)
	}
	if many := len(protos); action == "reset" && many > 0 || action == "only" && many != 1 || action != "reset" && many == 0 {
		return c.misused(c.tr("так не получится. Примеры: vpnhub help protocols", "this does not work like that. Examples: vpnhub help protocols"))
	}

	h := s.hub
	only, order, skipped := "", h.ProtocolOrder[s.ID], slices.Clone(h.ProtocolSkipped[s.ID])
	switch action {
	case "order":
		order = firstOf(protos, h.protocolOrder(s))
	case "on":
		skipped = slices.DeleteFunc(skipped, func(one string) bool { return slices.Contains(protos, one) })
	case "off":
		skipped = firstOf(nil, slices.Concat(skipped, protos))
		if !slices.ContainsFunc(s.Connections, func(one way) bool { return !slices.Contains(skipped, one.Proto) }) {
			return c.failed("last_protocol", "нужен хотя бы один способ", "at least one protocol is needed")
		}
	case "only":
		only = protos[0]
	case "reset":
		order, skipped = nil, nil
	}
	if only != h.Protocols[s.ID] || !slices.Equal(order, h.ProtocolOrder[s.ID]) || !slices.Equal(skipped, h.ProtocolSkipped[s.ID]) {
		err := c.change(func(state map[string]any) {
			saved := client.HubIn(state, h.ID)
			keep(saved, "protocols", s.ID, only, only != "")
			keep(saved, "protocolOrder", s.ID, order, len(order) > 0)
			keep(saved, "protocolSkipped", s.ID, skipped, len(skipped) > 0)
		})
		if err != nil {
			return err
		}
		if a.State != "off" && a.status.Hub == h.ID {
			c.note(c.tr("Применяем…", "Applying…"))
			if err := c.again(); err != nil {
				return err
			}
			if _, err := c.waitWorking(limit); err != nil {
				return err
			}
		}
	}
	if a, err = c.load(); err != nil {
		return err
	}
	if s = a.hub(h.ID).server(s.ID); s == nil { // the hub has taken it away in the meantime
		return c.failed("no_such_city", "хаб только что убрал этот город", "the hub has just removed this city")
	}
	return c.tellProtocols(a, s)
}

// keep saves the value for one server, or forgets it.
func keep(saved map[string]any, field, server string, value any, needed bool) {
	before, _ := saved[field].(map[string]any)
	next := maps.Clone(before)
	if next == nil {
		next = map[string]any{}
	}
	if delete(next, server); needed {
		next[server] = value
	}
	saved[field] = next
}

func (c *cli) tellProtocols(a *app, s *server) error {
	type one struct {
		Protocol string  `json:"protocol"`
		Name     string  `json:"name"`
		On       bool    `json:"on"`
		Ready    bool    `json:"ready"`
		State    string  `json:"state"`
		Reason   *string `json:"reason"`
		DelayMS  *int    `json:"delayMs"`
		InUse    bool    `json:"inUse"`
	}
	h, all, rows := s.hub, []one{}, [][]string{}
	city, used := a.inUse()
	for _, proto := range h.protocolOrder(s) {
		at := s.Connections[slices.IndexFunc(s.Connections, func(one way) bool { return one.Proto == proto })]
		next := one{Protocol: proto, Name: protocolName(proto), On: h.uses(s.ID, proto), Ready: at.State == "ready", State: at.State, InUse: s == city && proto == used}
		if at.Reason != "" {
			next.Reason = &at.Reason
		}
		if ms, known := a.Core.Delays[s.ID+"/"+proto]; known && a.State == "on" && a.status.Hub == h.ID {
			next.DelayMS = &ms
		}
		mark, about := "", ""
		if next.InUse {
			mark = "*"
		}
		switch {
		case !next.On:
			about = c.tr("выключен", "off")
		case !next.Ready:
			about = c.reason(at.State, at.Reason)
		case next.DelayMS != nil && *next.DelayMS == 0:
			about = c.tr("не отвечает", "no answer")
		case next.DelayMS != nil:
			about = c.ms(*next.DelayMS)
		}
		all, rows = append(all, next), append(rows, []string{mark, next.Name, proto, about})
	}
	only := h.Protocols[s.ID]
	if c.json {
		var chosen *string
		if only != "" {
			chosen = &only
		}
		return c.print(map[string]any{"city": cityOf(s), "only": chosen, "protocols": all})
	}
	c.note(s.Name)
	c.table([]string{"", c.tr("Способ", "Protocol"), c.tr("В командах", "In commands"), c.tr("Задержка", "Delay")}, rows)
	if only != "" {
		c.note(c.tr("Выбран только ", "Only this one is chosen: ") + protocolName(only) + c.tr(". Вернуть порядок хаба: vpnhub protocols … reset", ". Back to the order of the hub: vpnhub protocols … reset"))
	}
	return nil
}

// protocolsFor helps to type the command: cities and what to do first, then the protocols of the city.
func (c *cli) protocolsFor(before []string, typed string) []string {
	i := slices.IndexFunc(before, func(one string) bool { return slices.Contains(protocolActions, one) })
	if i < 0 {
		if len(before) > 0 {
			return protocolActions
		}
		return append(slices.DeleteFunc(c.citiesFor(typed), isAuto), protocolActions...)
	}
	a, err := c.load()
	if err != nil || before[i] == "reset" {
		return nil
	}
	s, _ := a.inUse()
	if i > 0 {
		s, _ = c.find(a, strings.Join(before[:i], " "))
	} else if s == nil {
		s = a.chosen()
	}
	if s == nil {
		return nil
	}
	return slices.DeleteFunc(s.hub.protocolOrder(s), func(one string) bool { return slices.Contains(before[i+1:], one) })
}
