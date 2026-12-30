package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core/move"
	"rsc.io/qr"
)

// The window does the same in lib/moving.dart and lib/screens/move.dart.

func moveCommand() command {
	return command{
		name: "move", args: "<give|take> [<link>]", flags: []string{"--only", "--yes"}, about: [2]string{"передать свои подключения и настройки на другое устройство или взять с него", "give your own connections and settings to another device, or take them from it"},
		more: [2]string{
			"Напрямую по домашней сети, вместе с ключами и в зашифрованном виде. Без ссылки команда показывает код для камеры телефона и ссылку для другого компьютера, потом ждёт 10 минут. Ссылка с другого компьютера пишется в кавычках. Ссылка открывает ключи, никому её не отправляйте. give спросит, кому отдать, take — что взять; --yes отвечает «да» сразу. --only connections — только подключения, --only settings — только настройки. Взятые подключения добавятся к здешним, а настройки встанут вместо здешних. Хабы не переносятся: у каждого устройства свои ключи.",
			"Straight through the home network, together with the keys and encrypted. Without a link the command shows a code for the camera of a phone and a link for another computer, then it waits for 10 minutes. Put the link of another computer in quotes. The link opens the keys, send it to nobody. give asks whom to give to, take asks what to take; --yes says yes at once. --only connections and --only settings leave out the rest. Connections come next to those that are here, settings take the place of those here. Hubs do not move: every device has keys of its own."},
		examples: []string{"vpnhub move give", "vpnhub move take", "vpnhub move take 'https://alexeyshalaev.github.io/vpn-hub/move/#…'", "vpnhub move give --only connections"}, run: (*cli).move,
	}
}

// parcel is what goes over, see Parcel in lib/moving.dart.
type parcel struct {
	Mark     int              `json:"vpnHubParcel"`
	Own      []any            `json:"own,omitempty"`
	Subs     []any            `json:"subs,omitempty"`
	Settings map[string]any   `json:"settings,omitempty"`
	Hubs     []map[string]any `json:"hubs"`
}

func (c *cli) move(args []string) error {
	only := c.flags["--only"]
	if len(args) == 0 || len(args) > 2 || args[0] != "give" && args[0] != "take" || !slices.Contains([]string{"", "connections", "settings"}, only) {
		return c.misused(c.tr("нужно give или take. Примеры: vpnhub help move", "give or take is needed. Examples: vpnhub help move"))
	}
	gives := args[0] == "give"
	if !c.Reads && !c.has("--yes") { // before the other device waits
		return c.misused(c.tr("чтобы ответить «да» без вопроса, добавьте --yes", "to say yes without a question, add --yes"))
	}
	var call move.Call
	if len(args) == 2 {
		ok := false
		if call, ok = move.Read(args[1]); !ok {
			return c.misused(c.tr("это не ссылка другого устройства. Возьмите её там: vpnhub move ", "this is not a link of another device. Get it there: vpnhub move ") + map[bool]string{true: "take", false: "give"}[gives])
		}
		if call.Gives == gives {
			return c.misused(c.tr("другое устройство тоже выбрало ", "the other device has chosen the same: ") + args[0])
		}
	}
	var own device
	if err := c.ask("device", nil, &own); err != nil {
		return err
	}
	var bundle json.RawMessage
	if gives {
		state, err := c.state()
		if err != nil {
			return err
		}
		if bundle, err = json.Marshal(parcelOf(state, only)); err != nil {
			return err
		}
	}
	if len(args) == 2 {
		c.note(c.tr("Подтвердите на другом устройстве: ", "Say yes on the other device: ") + call.Name)
		from, came, err := move.Meet(context.Background(), call, own.Name, bundle)
		if err != nil {
			return c.notMoved(err)
		}
		var got parcel
		if !gives {
			if got, err = c.agreed(from, came, only); err != nil {
				return err
			}
		}
		return c.moved(gives, from, got)
	}

	if err := c.ask("letIn", nil, nil); err != nil {
		return err
	}
	wait, err := move.Show(own.Name, move.Home(), gives)
	if errors.Is(err, move.ErrSilent) {
		return c.failed("no_home_network", "компьютер не подключён к домашней сети", "the computer is not in a home network")
	} else if err != nil {
		return err
	}
	defer wait.Close()
	c.showCode(wait.String())
	guest, err := wait.Next(context.Background())
	if err != nil {
		return c.notMoved(err)
	}
	var got parcel
	if gives {
		err = c.sure("Передать на «"+guest.Name+"»?", "Give to "+guest.Name+"?")
	} else {
		got, err = c.agreed(guest.Name, guest.Bundle, only)
	}
	if err != nil {
		_ = guest.Answer(false, nil)
		return err
	}
	if err := guest.Answer(true, bundle); err != nil && gives {
		return c.notMoved(err)
	}
	return c.moved(gives, guest.Name, got)
}

func parcelOf(state map[string]any, only string) parcel {
	out := parcel{Mark: 1, Hubs: []map[string]any{}}
	if only != "settings" {
		out.Own, _ = state["own"].([]any)
		out.Subs, _ = state["subs"].([]any)
	}
	if only != "connections" {
		out.Settings = settingsOf(state)
	}
	hubs, _ := state["hubs"].([]any)
	for _, one := range hubs {
		if hub, ok := one.(map[string]any); ok { // a hint for a device without a hub, and no key
			out.Hubs = append(out.Hubs, map[string]any{"name": hub["name"], "url": hub["url"]})
		}
	}
	return out
}

// showCode writes for a person and for a script alike, past the answer of the command.
func (c *cli) showCode(link string) {
	if code, err := qr.Encode(link, qr.L); err == nil && c.Color && !c.json {
		c.note(c.tr("Наведите камеру телефона, на котором есть VPN Hub:", "Point the camera of a phone that has VPN Hub:"))
		c.note(picture(code))
		c.note(c.tr("Или откройте ссылку на другом компьютере:", "Or open the link on another computer:"))
	}
	fmt.Fprintln(c.Err, link)
}

// picture draws two rows of a code in one line, dark on light in any terminal.
func picture(code *qr.Code) string {
	const margin = 2
	var out strings.Builder
	for y := -margin; y < code.Size+margin; y += 2 {
		out.WriteString("\x1b[30;107m")
		for x := -margin; x < code.Size+margin; x++ {
			out.WriteString(map[[2]bool]string{{false, false}: " ", {true, false}: "▀", {false, true}: "▄", {true, true}: "█"}[[2]bool{code.Black(x, y), code.Black(x, y+1)}])
		}
		out.WriteString("\x1b[0m\n")
	}
	return strings.TrimSuffix(out.String(), "\n")
}

func (c *cli) notMoved(err error) error {
	switch {
	case errors.Is(err, move.ErrSilent):
		return c.failed("silent", "другое устройство не отвечает. Оба должны быть в одной домашней сети, а на другом открыт код", "the other device does not answer. Both must be in the same home network, and the code must be open on the other one")
	case errors.Is(err, move.ErrRefused):
		return c.failed("refused", "на другом устройстве нажали «Нет»", "the other device has said no")
	case errors.Is(err, move.ErrLost):
		return c.failed("lost", "другое устройство отключилось раньше времени", "the other device has left too early")
	case errors.Is(err, move.ErrClosed):
		return c.failed("timeout", "за 10 минут никто не пришёл", "nobody has come in 10 minutes")
	}
	return err
}

// agreed asks the person what of it to take.
func (c *cli) agreed(other string, bundle json.RawMessage, only string) (got parcel, err error) {
	_ = json.Unmarshal(bundle, &got)
	if only == "settings" {
		got.Own, got.Subs = nil, nil
	}
	if only == "connections" || whole(got.Settings["vpnHubSettings"]) == 0 {
		got.Settings = nil
	}
	ru, en, names := []string{}, []string{}, []string{}
	for _, one := range got.Own {
		own, _ := one.(map[string]any)
		names = append(names, plain(textIn(own, "name")))
	}
	if len(got.Own)+len(got.Subs) > 0 {
		ru, en = append(ru, "подключения: "+strings.Join(names, ", ")), append(en, "connections: "+strings.Join(names, ", "))
	}
	if got.Settings != nil {
		ru, en = append(ru, "настройки: встанут вместо здешних"), append(en, "settings: they take the place of those here")
	}
	if len(ru) == 0 {
		return got, c.failed("nothing", "другое устройство ничего не передало", "the other device has given nothing")
	}
	return got, c.sure("«"+other+"» передаёт\n  "+strings.Join(ru, "\n  ")+"\nВзять?", other+" gives\n  "+strings.Join(en, "\n  ")+"\nTake it?")
}

// moved ends the giving, or puts what has come to what is here.
func (c *cli) moved(gives bool, other string, got parcel) error {
	out := struct {
		Done     string   `json:"done"`
		Device   string   `json:"device"`
		Added    []string `json:"added"`
		Renewed  []string `json:"renewed"`
		Off      []string `json:"off"`
		Settings bool     `json:"settings"`
	}{"give", other, []string{}, []string{}, []string{}, false}
	if gives {
		if c.json {
			return c.print(out)
		}
		c.say(c.tr("Передано на ", "Given to ") + other)
		return nil
	}
	out.Done = "take"
	if len(got.Own)+len(got.Subs) > 0 {
		state, err := c.state()
		if err != nil {
			return err
		}
		answer, all := "", struct {
			Own, Subs           []map[string]any
			Added, Renewed, Off []string
		}{}
		if err := c.ask("ownMerge", map[string]any{"own": state["own"], "subs": state["subs"], "from": map[string]any{"own": got.Own, "subs": got.Subs}}, &answer); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(answer), &all); err != nil {
			return err
		}
		if err := c.edit(again, func(state map[string]any) { state["own"], state["subs"] = all.Own, all.Subs }); err != nil {
			return err
		}
		out.Added, out.Renewed, out.Off = plains(all.Added), plains(all.Renewed), plains(all.Off)
	}
	if got.Settings != nil {
		if err := c.takeSettings(got.Settings); err != nil {
			return err
		}
		out.Settings = true
	}
	if c.json {
		return c.print(out)
	}
	for _, one := range []struct {
		ru, en string
		names  []string
	}{
		{"Добавлено: ", "Added: ", out.Added}, {"Обновлены ключи: ", "New keys: ", out.Renewed},
		{"Выключено, те же сети идут через другое подключение: ", "Off, the same networks go through another connection: ", out.Off},
	} {
		if len(one.names) > 0 {
			c.say(c.tr(one.ru, one.en) + strings.Join(one.names, ", "))
		}
	}
	if out.Settings {
		c.say(c.tr("Настройки взяты", "The settings are taken"))
	} else if len(out.Added)+len(out.Renewed) == 0 {
		c.say(c.tr("Всё это здесь уже есть", "All of it is here already"))
	}
	return nil
}

func plains(names []string) []string {
	out := []string{}
	for _, name := range names {
		out = append(out, plain(name))
	}
	return out
}
