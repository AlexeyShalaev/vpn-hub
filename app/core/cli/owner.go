package cli

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

func askCommand() command {
	return command{
		name: "ask", args: "[<message>|done]", flags: []string{"--about", "--yes"}, about: [2]string{"написать владельцу хаба, что VPN не работает", "tell the owner of the hub that the VPN does not work"},
		more: [2]string{
			"Сначала пробует каждый способ подключения, это до минуты. Потом показывает, что уйдёт вместе с сообщением: работает ли VPN, какой город выбран и какие серверы отвечают. Сайтов и адресов там нет. --about — nothing (ничего не открывается), site (один сайт), slow (медленно) или breaks (обрывается). Без сообщения показывает ответ владельца, done закрывает вопрос.",
			"First it tries every way to connect, which takes up to a minute. Then it shows what goes along with the message: whether the VPN works, which city is chosen and which servers answer. Never sites or addresses. --about is nothing (nothing opens), site (one site), slow or breaks (it keeps breaking). Without a message it shows the answer of the owner, done closes the question."},
		examples: []string{"vpnhub ask", "vpnhub ask 'YouTube не открывается с утра' --about site", "vpnhub ask done"}, run: (*cli).askOwner,
	}
}

type helpRequest struct {
	At         float64
	Kind, Text string
	Closed     bool
	Answer     *struct {
		At   float64
		Text string
		Do   *struct {
			Do     string `json:"do"`
			Server string `json:"server,omitempty"`
			Proto  string `json:"proto,omitempty"`
		}
	}
}

var helpKinds = []string{"nothing", "site", "slow", "breaks"}

func (c *cli) askOwner(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if err := c.needHub(a); err != nil {
		return err
	}
	kind := strings.ToLower(c.flags["--about"])
	if kind != "" && !slices.Contains(helpKinds, kind) {
		return c.misused("--about: " + strings.Join(helpKinds, ", "))
	}
	text := strings.TrimSpace(strings.Join(args, " "))
	if utf8.RuneCountInString(text) > 500 {
		return c.misused(c.tr("сообщение длиннее 500 знаков", "the message is longer than 500 signs"))
	}
	h := a.active()
	for _, one := range a.Hubs { // the one with a question
		if one.request != nil && (h == nil || h.request == nil) {
			h = one
		}
	}
	if h == nil {
		h = a.Hubs[0]
	}
	switch {
	case text == "done" && kind == "":
		if h.request == nil {
			return c.failed("no_question", "вопроса нет", "there is no question")
		}
		if _, err := c.api(http.MethodDelete, h.URL+"/api/v1/client/help", nil, h.Token); err != nil {
			return c.explained(err)
		}
		c.say(c.tr("Вопрос закрыт", "The question is closed"))
	case text != "" || kind != "":
		if h = a.active(); h == nil || h.revoked || !h.takesHelp {
			return c.failed("no_help", "этот хаб не принимает сообщения. Напишите владельцу сами", "this hub takes no messages. Write to its owner yourself")
		}
		c.note(c.tr("Пробуем каждый способ подключения, это занимает до минуты…", "Trying every way to connect, this takes up to a minute…"))
		tried, hubAnswers := c.tryAll(h)
		facts, lines := c.facts(a, h, tried, hubAnswers)
		if text != "" {
			lines = append([]string{text}, lines...)
		}
		if kind != "" {
			lines = append([]string{c.kindText(kind)}, lines...)
		}
		what := "\n  " + strings.Join(lines, "\n  ") + "\n"
		if err := c.sure("Владельцу хаба «"+h.Name+"» уйдёт:"+what+"Отправить?", "This goes to the owner of the hub “"+h.Name+"”:"+what+"Send it?"); err != nil {
			return err
		}
		if _, err := c.api(http.MethodPost, h.URL+"/api/v1/client/help", map[string]any{"kind": kind, "text": text, "seen": facts}, h.Token); err != nil {
			if errors.Is(err, errNotAHub) {
				return c.failed("no_help", "этот хаб не принимает сообщения. Напишите владельцу сами", "this hub takes no messages. Write to its owner yourself")
			}
			return err
		}
		c.say(c.tr("Отправлено. Ответ появится здесь: vpnhub ask", "Sent. The answer appears here: vpnhub ask"))
	}
	if err := c.ask("refresh", h.ID, nil); err != nil {
		return err
	}
	if a, err = c.load(); err != nil {
		return err
	}
	if h = a.hub(h.ID); h == nil {
		return c.failed("removed", "хаб отключили", "the hub was disconnected")
	}
	return c.tellRequest(h, text == "")
}

func (c *cli) tellRequest(h *hub, aloud bool) error {
	r := h.request
	if c.json {
		if r == nil {
			return c.print(map[string]any{"request": nil})
		}
		state := "waiting"
		out := map[string]any{"at": secondsText(r.At), "about": r.Kind, "text": plain(r.Text), "answer": nil, "offer": nil}
		if r.Answer != nil {
			state, out["answer"] = "answered", plain(r.Answer.Text)
			if r.Answer.Do != nil {
				out["offer"] = r.Answer.Do
			}
		}
		if r.Closed {
			state = "closed"
		}
		out["state"] = state
		return c.print(map[string]any{"request": out})
	}
	switch {
	case !aloud:
	case r == nil:
		c.say(c.tr("Вопросов к владельцу нет. Написать: vpnhub ask 'что случилось'", "There are no questions to the owner. To write: vpnhub ask 'what has happened'"))
	case r.Answer == nil && r.Closed:
		c.say(c.tr("Владелец отметил: решено. Закрыть вопрос: vpnhub ask done", "The owner marked it as solved. To close the question: vpnhub ask done"))
	case r.Answer == nil:
		c.say(c.tr("Отправлено, ответа пока нет", "Sent, there is no answer yet"))
	default:
		c.say(c.tr("Владелец ответил: ", "The owner has answered: ") + plain(r.Answer.Text))
		if do := r.Answer.Do; do != nil {
			if text := c.offered(h, do.Do, do.Server, do.Proto); text != "" {
				c.say(c.tr("И советует: ", "And advises: ") + text)
			}
		}
		c.say(c.tr("Закрыть вопрос: vpnhub ask done", "To close the question: vpnhub ask done"))
	}
	return nil
}

// offered is the command for the button that the owner offers. It is empty for what this computer cannot do.
func (c *cli) offered(h *hub, do, server, proto string) string {
	s := h.server(server)
	switch {
	case do == "auto":
		return "vpnhub city auto"
	case do == "update":
		return "vpnhub update"
	case do == "city" && s != nil:
		return "vpnhub city " + quoted(s.Name)
	case do == "way" && s != nil && slices.ContainsFunc(s.Connections, func(one way) bool { return one.Proto == proto }):
		return "vpnhub city " + quoted(s.Name) + ", vpnhub protocols " + quoted(s.Name) + " only " + proto
	}
	return ""
}

func (c *cli) kindText(kind string) string {
	return map[string]string{
		"nothing": c.tr("Ничего не открывается", "Nothing opens"), "site": c.tr("Не открывается один сайт", "One site does not open"),
		"slow": c.tr("Медленно", "It is slow"), "breaks": c.tr("Обрывается", "It keeps breaking"),
	}[kind]
}

// foundText is what the app thinks, in words: the person reads everything that is sent.
func (c *cli) foundText(found string) string {
	return map[string]string{
		"access": c.tr("нет готового города", "there is no city ready"), "paused": c.tr("доступ на паузе", "access is paused"),
		"limit": c.tr("закончился трафик", "the traffic is used up"), "other_vpn": c.tr("мешает другой VPN", "another VPN gets in the way"),
		"listed": c.tr("оператор пускает только на разрешённые сайты", "the operator lets only permitted sites through"),
		"entry":  c.tr("не отвечает первый из двух серверов", "the first of two servers does not answer"),
		"city":   c.tr("выбранный город не отвечает", "the chosen city does not answer"), "way": c.tr("выбранный способ подключения не работает", "the chosen way of connecting does not work"),
		"offline": c.tr("нет интернета", "there is no internet"), "frozen": c.tr("сеть останавливает VPN", "the network stops the VPN"),
		"silent": c.tr("не отвечает ни один город", "no city answers"), "stuck": c.tr("VPN потерял связь", "the VPN has lost its connection"),
		"closed": c.tr("VPN выключен, интернет без него закрыт", "the VPN is off, the internet is closed without it"), "off": c.tr("VPN выключен", "the VPN is off"),
		"fine": c.tr("всё работает", "everything works"),
	}[found]
}

// noReady tells why the hub has nothing for this computer where the person has chosen to go. It is empty when it has.
func noReady(h *hub) string {
	mine := slices.DeleteFunc(slices.Clone(h.servers), func(s *server) bool { return s.own != nil })
	if chosen := h.server(h.Server); chosen != nil {
		mine = []*server{chosen}
	}
	is := func(state string) bool {
		return slices.ContainsFunc(mine, func(s *server) bool { return s.State == state })
	}
	switch {
	case is("ready"):
		return ""
	case is("suspended"):
		return "limit"
	case len(mine) > 0 && mine[0].State == "paused":
		return "paused"
	}
	return "access"
}

func secondsText(at float64) string {
	return time.UnixMilli(int64(at * 1000)).UTC().Format(time.RFC3339)
}

// facts are what helpFacts in lib/help.dart sends, and the same in words. Only names of states and the servers of this hub.
func (c *cli) facts(a *app, h *hub, tried []tried, hubAnswers bool) (map[string]any, []string) {
	servers, lines := map[string]map[string]string{}, []string{}
	works, usable, frozen, otherWay := false, false, false, false
	for _, one := range tried {
		if one.server.own != nil || one.untried {
			continue
		}
		word, text := "silent", c.tr("не отвечает", "does not answer")
		switch {
		case one.MS != nil:
			word, text = "ok", c.tr("отвечает", "answers")
		case one.Problem != nil && *one.Problem == "frozen":
			word, text, frozen = "frozen", c.tr("замирает", "stands still"), true
		}
		works, usable = works || one.MS != nil, usable || one.usable
		mine := h.Server == one.server.ID || h.Server == "" && !slices.Contains(h.Skipped, one.server.ID)
		otherWay = otherWay || one.MS != nil && mine // the city answers, only not the way that is chosen
		if servers[one.server.ID] == nil {
			servers[one.server.ID] = map[string]string{}
		}
		servers[one.server.ID][one.Protocol] = word
		lines = append(lines, one.server.Name+", "+protocolName(one.Protocol)+": "+text)
	}
	now := c.view(a)
	other := slices.Contains([]string{"both", "theirs", "names"}, a.Core.Beside)
	found := ""
	switch {
	case other:
		found = "other_vpn"
	case a.State == "on" && a.Core.Listed:
		found = "listed"
	case noReady(h) != "":
		found = noReady(h)
	case !works && frozen:
		found = "frozen"
	case !works && !hubAnswers:
		found = "offline"
	case !works:
		found = "silent"
	case !usable && otherWay:
		found = "way"
	case !usable:
		found = "city"
	case a.State == "on" && a.Core.EntryDown:
		found = "entry"
	case now.closed:
		found = "closed"
	case a.State == "off":
		found = "off"
	case !now.working:
		found = "stuck"
	default:
		found = "fine"
	}
	facts := map[string]any{"found": found, "vpn": "on", "city": h.Server, "servers": servers}
	about := []string{c.tr("VPN включён", "the VPN is on")}
	if a.State == "off" {
		facts["vpn"], about[0] = "off", c.tr("VPN выключен", "the VPN is off")
	}
	switch s := h.server(h.Server); {
	case h.Server == "":
		about = append(about, c.tr("город выбирается сам", "the city is chosen automatically"))
	case s == nil || s.own != nil:
		facts["city"] = "own"
		about = append(about, c.tr("город из своего файла", "the city comes from an own file"))
	default:
		about = append(about, c.tr("выбран город ", "the chosen city is ")+s.Name)
	}
	if other {
		facts["other"] = true
		about = append(about, c.tr("включён другой VPN", "another VPN is on"))
	}
	if a.State == "on" && a.Core.Listed {
		facts["listed"] = true
		about = append(about, c.tr("открываются только разрешённые сайты", "only permitted sites open"))
	}
	return facts, append([]string{strings.Join(about, ", "), c.tr("приложение думает: ", "the app thinks: ") + c.foundText(found)}, lines...)
}
