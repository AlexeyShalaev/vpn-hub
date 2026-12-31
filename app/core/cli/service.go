package cli

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// status is what the service tells about the VPN, see VPN.status and core.Status.
type status struct {
	State  string // off, connecting, on
	Error  string // no_hub, no_server, failed
	Hub    string // the one in use
	Since  int64  // milliseconds
	Pause  int64  // the VPN is off until then, in milliseconds, and comes back by itself; see desktop/pause.go
	Lock   string // the internet past the VPN is "closed", or could not be: "failed"; see desktop/lock.go
	Update *int   // percent of a new version
	Core   struct {
		Health             string // ok, down, checking
		Proxy, Beside      string
		Guests             *guestsNow
		Others             []otherVPN
		Entry              string // the server that stands before the city, and its protocol
		EntryDown          bool
		Chain              []string
		Delays             map[string]int
		UpTotal, DownTotal int64
		Own                map[string]string // the health of the files that are on
		Ways               map[string]string // the state of the servers of the own ways: ok, away or nothing
		Listed             bool              // the network lets through only the sites that it permits
		Picking            bool              // the app looks for settings that work in this network
		Picked             string            // what it has found
	}
}

// choices are the parts of the state that the command line reads. It never prints the tokens and the password.
type choices struct {
	Hubs      []*hub
	Alone     *hub // the choice of the city while there is no hub, see app.places
	Active    string
	OnlySites bool
	OnlyApps  bool
	Sites     []string
	VPNSites  []string
	Inside    []string // in the VPN although a list says otherwise
	Lists     []string
	Services  map[string]string // which way a service or a site goes: vpn, direct, auto
	Usage     bool
	LeftVPNs  []string `json:"leftVpns"`
	Own       []*ownFile
	Subs      []*sub
	Ways      []*ownWay
	Proxy     struct {
		On       bool
		Port     int
		Password string
	}
	Guests struct {
		On       bool
		Port     int
		Password string
		Devices  []guestDevice
	}
}

type guestDevice struct {
	Card string `json:"card"`
	Name string `json:"name"`
}

type hub struct {
	ID, URL, Name, Token, Server, Through string
	User                                  string // whose device this is
	HubSites                              bool
	Protocols                             map[string]string
	Order, Skipped                        []string // of the automatic choice
	ProtocolOrder, ProtocolSkipped        map[string][]string
	Heard                                 string // the announcement that the person has closed

	at        string   // where it has answered last
	addresses []string // all that it has named, the main one first
	notice    *notice  // what its owner says to everybody
	alone     bool     // no hub, only the person's own connections
	revoked   bool
	takesHelp bool
	request   *helpRequest // to the owner
	sites     []string
	servers   []*server
}

// uses tells whether the person lets the VPN use this protocol of the server.
func (h *hub) uses(server, proto string) bool {
	if only := h.Protocols[server]; only != "" {
		return only == proto
	}
	return !slices.Contains(h.ProtocolSkipped[server], proto)
}

type server struct {
	ID, Name, Location, State, Reason string
	Connections                       []way

	hub *hub
	own *ownFile // when it is not a server of the hub
}

type way struct{ Proto, State, Reason string }

func (s *server) ready() bool { return s.State == "ready" }

// app is everything that a command may need to know.
type app struct {
	status
	choices
}

func (c *cli) ask(method string, args, result any) error {
	if c.draft != nil {
		if done, err := c.draft.ask(method, args, result); done || err != nil {
			return err
		}
	}
	question, err := json.Marshal(args)
	if err != nil {
		return err
	}
	answer, err := c.link.Ask(method, question)
	if err != nil || result == nil {
		return err
	}
	return json.Unmarshal(answer, result)
}

func (c *cli) status() (st status, err error) {
	text := ""
	if err = c.ask("status", "terminal", &text); err == nil {
		err = json.Unmarshal([]byte(text), &st)
	}
	return st, err
}

func (c *cli) load() (*app, error) {
	a := &app{}
	var err error
	if a.status, err = c.status(); err != nil {
		return nil, err
	}
	text := ""
	if err = c.ask("read", "state", &text); err != nil || text == "" {
		return a, err
	}
	if err = json.Unmarshal([]byte(text), &a.choices); err != nil {
		return nil, err
	}
	for _, h := range a.Hubs {
		h.Name = plain(h.Name)
		if err = c.loadHub(h); err != nil {
			return nil, err
		}
	}
	if a.addOwnCities(c); a.Alone != nil && len(a.Alone.servers) == 0 {
		a.Alone = nil
	}
	if a.Error == "no_hub" && a.Alone != nil && len(a.Hubs) == 0 {
		a.Error = "" // it was about a hub that is no longer here
	}
	return a, nil
}

// places are the hubs, or without one the place of the person's own connections, see core/alone.go. It is empty when there
// is nothing to connect to.
func (a *app) places() []*hub {
	if len(a.Hubs) == 0 && a.Alone != nil {
		return []*hub{a.Alone}
	}
	return a.Hubs
}

// plain keeps the words of a hub from giving orders to the terminal.
func plain(text string) string {
	return strings.Map(func(sign rune) rune {
		if unicode.IsControl(sign) {
			return -1
		}
		return sign
	}, text)
}

// loadHub reads the last answer of the hub, which the service keeps.
func (c *cli) loadHub(h *hub) error {
	text := ""
	h.at = h.URL
	if err := c.ask("read", "profile-"+h.ID, &text); err != nil || text == "" {
		return err
	}
	var saved struct {
		Revoked      bool
		Address, URL string // see core/addresses.go
		Profile      struct {
			DirectSites []string
			Addresses   []string
			Notice      json.RawMessage
			Help        *struct{ Request json.RawMessage }
			Servers     []json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(text), &saved); err != nil {
		return err
	}
	if help := saved.Profile.Help; help != nil {
		h.takesHelp = true
		if json.Unmarshal(help.Request, &h.request) != nil { // a newer hub may say it in a way that this version does not know
			h.request = nil
		}
	}
	if json.Unmarshal(saved.Profile.Notice, &h.notice) != nil {
		h.notice = nil
	}
	h.addresses = saved.Profile.Addresses
	if saved.URL == h.URL && saved.Address != "" { // else the person has just typed another one
		if h.at = saved.Address; len(h.addresses) > 0 && h.addresses[0] == h.at {
			h.URL = h.at // the hub has moved, the window writes it down
		}
	}
	h.revoked, h.sites, h.servers = saved.Revoked, saved.Profile.DirectSites, []*server{}
	for _, text := range saved.Profile.Servers {
		s := &server{hub: h}
		if json.Unmarshal(text, s) == nil { // a newer hub may describe one in a way that this version does not know
			s.Name, s.Location = plain(s.Name), plain(s.Location)
			h.servers = append(h.servers, s)
		}
	}
	return nil
}

var errChanging = errors.New("the settings are being changed by another program")

// change edits the choices of the person as they are saved now. When the window has changed them in the same moment,
// the edit is made once more.
func (c *cli) change(edit func(state map[string]any)) error {
	for try := range 10 {
		time.Sleep(time.Duration(try) * 20 * time.Millisecond)
		text := ""
		if err := c.ask("read", "state", &text); err != nil {
			return err
		}
		next, err := client.Edit(text, edit)
		if err != nil {
			return err
		}
		saved := false
		err = c.ask("save", map[string]string{"state": next, "after": client.Revision(text)}, &saved)
		if err != nil || saved {
			return err
		}
	}
	return errChanging
}

// again lets a running VPN take the change, and waits until it has.
func (c *cli) again() error { return c.ask("restart", "wait", nil) }

// active is the hub in use, or the place without one.
func (a *app) active() *hub {
	if places := a.places(); len(places) == 1 && places[0].alone {
		return places[0]
	}
	return a.hub(a.Active)
}

func (a *app) hub(id string) *hub {
	if id == client.Alone && len(a.Hubs) > 0 { // the VPN was on before there was a hub, whose cities have the own ones too
		id = a.Active
	}
	for _, h := range a.places() {
		if h.ID == id {
			return h
		}
	}
	return nil
}

func (h *hub) server(id string) *server {
	if h != nil {
		for _, s := range h.servers {
			if s.ID == id {
				return s
			}
		}
	}
	return nil
}

// inUse is the server and the protocol that the internet goes through.
func (a *app) inUse() (*server, string) {
	if a.State != "on" || len(a.Core.Chain) == 0 {
		return nil, ""
	}
	id, protocol, _ := strings.Cut(a.Core.Chain[len(a.Core.Chain)-1], "/")
	return a.hub(a.status.Hub).server(id), protocol
}

// first is the server that stands before the city now, nil without one.
func (a *app) first() *server {
	id, _, _ := strings.Cut(a.Core.Entry, "/")
	if a.State != "on" || id == "" {
		return nil
	}
	return a.hub(a.status.Hub).server(id)
}

// chosen is the city that the person has chosen, nil for the automatic choice.
func (a *app) chosen() *server {
	if h := a.active(); h != nil && h.Server != "" {
		return h.server(h.Server)
	}
	return nil
}

// delay is what the running VPN has measured last. Nil when it knows nothing, 0 when the server does not answer.
func (a *app) delay(s *server) *int {
	var best *int
	if a.State != "on" || a.status.Hub != s.hub.ID {
		return nil
	}
	for _, one := range s.Connections {
		if ms, known := a.Core.Delays[s.ID+"/"+one.Proto]; known && (best == nil || *best == 0 || ms > 0 && ms < *best) {
			best = &ms
		}
	}
	return best
}

// view is the VPN in one line. The window says the same in SwitchView, lib/screens/home.dart.
type view struct {
	state   string // off, connecting, on
	working bool
	problem string // for scripts: no_hub, no_server, failed, other_vpn, no_answer, only_permitted_sites, not_closed
	text    string
	closed  bool   // there is no internet at all until the VPN works or is turned off
	lock    string // what to say about that
}

func (v view) all() string {
	if v.lock == "" {
		return v.text
	}
	return v.text + ". " + v.lock
}

func (c *cli) view(a *app) view {
	now := c.look(a)
	switch works := a.State == "on" && a.Core.Health == "ok" && now.problem != "other_vpn"; {
	case a.Lock == "closed" && !works:
		now.closed = true
		now.lock = c.tr("Интернет закрыт, пока VPN не работает: так выбрано в настройках. ", "The internet is closed while the VPN does not work: the settings say so. ")
		if a.State == "off" {
			now.lock += c.tr("Открыть его: vpnhub off", "To open it: vpnhub off")
		} else {
			now.lock += c.tr("Выключить VPN и открыть интернет: vpnhub off", "To turn the VPN off and open the internet: vpnhub off")
		}
	case a.Lock == "failed":
		now.lock = c.tr("Закрыть интернет без VPN не получилось: компьютер не принял запрет", "The internet without the VPN could not be closed: the computer did not take the rules")
		if now.working {
			now.problem = "not_closed"
		}
	}
	return now
}

func (c *cli) look(a *app) view {
	noHub := c.tr("Этот компьютер отключён от хаба, подключите его заново: vpnhub connect", "This computer was disconnected from the hub, connect it again: vpnhub connect")
	if len(a.Hubs) == 0 {
		noHub = c.nothingYet(a)
	}
	noServer := c.tr("Выбранный город сейчас недоступен. Выберите другой: vpnhub cities", "The chosen city is not available now. Choose another one: vpnhub cities")
	if h := a.active(); h != nil && h.alone {
		if h.Server == "" {
			noServer = c.tr("Ни один свой сервер сейчас нельзя использовать: vpnhub cities", "None of your own servers can be used now: vpnhub cities")
		}
	} else if h == nil || h.Server == "" {
		noServer = c.tr("На хабе сейчас нет готовых серверов", "The hub has no server ready now")
	}
	if h := a.active(); h != nil && h.Through != "" {
		noServer += c.tr(". Выключить путь через другой сервер: vpnhub through off", ". To turn off the way through another server: vpnhub through off")
	}
	if a.State == "off" {
		off := view{state: "off", problem: a.Error, text: c.tr("VPN выключен", "The VPN is off")}
		if a.Pause > 0 {
			at := time.UnixMilli(a.Pause).Format("15:04")
			off.text = c.tr("VPN на паузе до "+at+", потом включится сам. Включить сейчас: vpnhub on", "The VPN is paused until "+at+" and comes back by itself. To turn it on now: vpnhub on")
			return off
		}
		switch a.Error {
		case "no_hub":
			off.text += ". " + noHub
		case "no_server":
			off.text += ". " + noServer
		case "failed":
			off.text += ". " + c.tr("Включить не получилось. Попробуйте ещё раз или посмотрите журнал: vpnhub logs", "It did not turn on. Try again or see the log: vpnhub logs")
		}
		if len(a.places()) == 0 {
			off.problem, off.text = "no_hub", c.tr("VPN выключен", "The VPN is off")+". "+noHub
		}
		return off
	}
	trouble := func(id, text string) view {
		return view{state: "on", problem: id, text: c.tr("VPN включён, но не работает. ", "The VPN is on but does not work. ") + text}
	}
	healthy := a.State == "on" && a.Core.Health == "ok"
	switch {
	case a.State != "on":
	case a.Error == "no_hub" && !(healthy && a.hub(a.status.Hub) != a.active()):
		return trouble("no_hub", noHub)
	case a.Core.Beside == "names" || a.Core.Beside == "theirs":
		return trouble("other_vpn", c.tr("Интернет забрал "+c.rival(a)+", выключите один из двух", "Your internet goes through "+c.rival(a)+", turn one of the two off"))
	case healthy:
		s, _ := a.inUse()
		if s == nil {
			return view{state: "on", working: true, text: c.tr("VPN включён", "The VPN is on")}
		}
		text := c.tr("VPN включён: ", "The VPN is on: ") + s.Name
		if ms := a.Core.Delays[a.Core.Chain[len(a.Core.Chain)-1]]; ms > 0 {
			text += ", " + c.ms(ms)
		}
		if first := a.first(); first != nil {
			text += c.tr(", через другой сервер: ", ", through another server: ") + first.Name
		}
		if a.Core.Picked != "" {
			text += c.tr(", настройки подобраны для этой сети", ", with settings found for this network")
		}
		return view{state: "on", working: true, text: text}
	case a.Error == "no_server":
		return trouble("no_server", noServer)
	case a.Core.Health == "down" && a.Core.Beside == "both":
		return trouble("other_vpn", c.tr("Мешает "+c.rival(a)+", выключите один из двух", "The reason is "+c.rival(a)+", turn one of the two off"))
	case a.Core.Health == "down" && a.Core.Listed:
		return trouble("only_permitted_sites", c.tr(
			"Оператор сейчас пропускает только разрешённые сайты, VPN здесь не подключится. Поможет Wi-Fi. Когда это закончится, VPN заработает сам",
			"Your operator lets through only permitted sites now, the VPN cannot connect here. Wi-Fi helps. The VPN works again by itself when this ends"))
	case a.Core.Health == "down" && a.Core.Picking:
		return trouble("no_answer", c.tr("Подбираем настройки для этой сети: обычные здесь не проходят. Это может занять несколько минут", "Finding settings for this network: the usual ones do not get through here. This can take a few minutes"))
	case a.Core.Health == "down" && a.Core.EntryDown:
		return trouble("no_answer", c.tr("Другой сервер, через который он идёт, не отвечает. Пробуем снова. Выключить этот путь: vpnhub through off", "The other server that it goes through does not answer. Still trying. To turn this way off: vpnhub through off"))
	case a.Core.Health == "down":
		return trouble("no_answer", c.tr("Серверы не отвечают, пробуем снова. Проверить: vpnhub check", "No answer from the servers, still trying. To check: vpnhub check"))
	}
	return view{state: "connecting", text: c.tr("VPN подключается", "The VPN is connecting")}
}

// rival names the other VPN that is in the way.
func (c *cli) rival(a *app) string {
	for _, other := range a.Core.Others {
		if name := strings.TrimSpace(plain(other.Name + " " + other.Tunnel)); other.Clashes && name != "" {
			return name
		}
	}
	return c.tr("другой VPN", "another VPN")
}

// waitWorking returns when the internet really goes through the VPN.
func (c *cli) waitWorking(limit time.Duration) (*app, error) {
	if c.draft != nil {
		return c.load()
	}
	started := time.Now()
	for {
		a, err := c.load()
		if err != nil {
			return nil, err
		}
		now := c.view(a)
		if now.working && a.Error == "" {
			return a, nil
		}
		if now.state == "off" || a.Error != "" { // it would not get better by waiting
			if a.State == "off" && a.Error == "" {
				return nil, c.failed("off", "VPN выключили, пока он подключался", "The VPN was turned off while it was connecting")
			}
			if now.working { // through the former choice
				return nil, &problem{failed, a.Error, c.tr("Новый выбор сейчас недоступен. Пока ", "The new choice is not available now. Until then: ") + now.all()}
			}
			return nil, &problem{failed, now.problem, now.all()}
		}
		if time.Since(started) > limit || now.problem == "only_permitted_sites" {
			if now.state == "connecting" {
				now.text = c.tr("VPN всё ещё подключается", "The VPN is still connecting")
			}
			id := now.problem
			if id == "" {
				id = "timeout"
			}
			text := now.all()
			if !now.closed { // that names the way out itself
				text += ". " + c.tr("Он остаётся включённым. Выключить: vpnhub off", "It stays on. To turn it off: vpnhub off")
			}
			return nil, &problem{failed, id, text}
		}
		time.Sleep(300 * time.Millisecond)
	}
}
