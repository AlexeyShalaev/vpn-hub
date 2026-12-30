package cli

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The same choice of ways on all devices of the person, which one hub keeps. The window does it in lib/shared.dart and
// AppModel.shareChoice; both work with the same lines of the state.

func sharedCommand() command {
	return command{
		name: "shared", args: "[on|off|sync|hub|alone|together|lists] [<hub|service>]", flags: []string{"--yes"},
		about: [2]string{"общий выбор путей на всех ваших устройствах", "the same choice of ways on all your devices"},
		more: [2]string{
			"Общим становится то, что выбрано в vpnhub need. sync обменивается с хабом сейчас. hub переносит хранение на другой хаб. alone оставляет выбор для сервиса только на этом компьютере, together снова делает его общим. lists переносит туда отдельные сайты из vpnhub direct. off просит хаб всё забыть, у каждого устройства останется своё.",
			"What vpnhub need has chosen is common. sync talks to the hub now. hub lets another hub keep it. alone keeps the choice about a service on this computer only, together makes it common again. lists moves the single sites of vpnhub direct there. off asks the hub to forget everything, and every device keeps its own."},
		examples: []string{"vpnhub shared", "vpnhub shared sync", "vpnhub shared alone youtube", "vpnhub shared off"}, run: (*cli).shared,
	}
}

type sharedState struct {
	Home     string
	Hub      string
	Revision int
	On       *bool
	At       map[string]int
	Unsent   []string
	Alone    []string
}

func sharedIn(state map[string]any) (s sharedState) {
	text, _ := json.Marshal(state["shared"])
	_ = json.Unmarshal(text, &s)
	return s
}

func (s sharedState) on() bool { return s.On == nil || *s.On }

func needsIn(state map[string]any) map[string]string {
	out := map[string]string{}
	needs, _ := state["services"].(map[string]any)
	for id, way := range needs {
		if text, _ := way.(string); slices.Contains(needWays, text) {
			out[id] = text
		}
	}
	return out
}

// sharedMap is what the state keeps about it, made when it is missing.
func sharedMap(state map[string]any) map[string]any {
	shared, _ := state["shared"].(map[string]any)
	if shared == nil {
		shared = map[string]any{"hub": "", "revision": 0, "on": true, "at": map[string]any{}, "unsent": []string{}, "alone": []string{}}
		state["shared"] = shared
	}
	if at, _ := shared["at"].(map[string]any); at == nil {
		shared["at"] = map[string]any{}
	}
	return shared
}

// touch is Shared.touch: the other devices have to hear about this line.
func touch(state map[string]any, id string) {
	shared := sharedMap(state)
	at := shared["at"].(map[string]any)
	at[id] = max(int(time.Now().Unix()), whole(at[id])+1) // two changes in one second must differ
	shared["unsent"] = with(shared["unsent"], []string{id})
}

type commonLine struct {
	ID  string  `json:"id"`
	Way *string `json:"way"`
	Ago float64 `json:"ago"`
}

// common is the answer of the hub.
type common struct {
	On       *bool
	Revision *int
	Items    []commonLine
}

func (c *cli) askCommon(h *hub, change map[string]any) (*common, error) {
	method := http.MethodGet
	var body any
	if change != nil {
		method, body = http.MethodPut, change
	}
	got, err := c.api(method, h.URL+"/api/v1/client/rules", body, h.Token)
	if err != nil {
		return nil, err
	}
	out := &common{}
	text, _ := json.Marshal(got)
	if err := json.Unmarshal(text, out); err != nil || out.Revision == nil || out.Items == nil {
		return nil, errNotAHub
	}
	return out, nil
}

func (s sharedState) hubOf(a *app) *hub {
	if h := a.hub(s.Home); h != nil {
		return h
	}
	if len(a.Hubs) > 0 {
		return a.Hubs[0]
	}
	return nil
}

// news is what the hub should hear now, see Shared.news.
func (s sharedState) news(needs map[string]string, to string, common *common, start bool) []commonLine {
	on := common.On == nil || *common.On
	ids := slices.Clone(s.Unsent)
	if start || to != s.Hub || *common.Revision < s.Revision || on && !s.on() {
		ids = append(ids, slices.Sorted(maps.Keys(needs))...)
	}
	now, lines := int(time.Now().Unix()), []commonLine{}
	for _, id := range firstOf(nil, ids) {
		if slices.Contains(s.Alone, id) {
			continue
		}
		line := commonLine{ID: id, Ago: float64(min(max(now-s.At[id], 0), now))}
		if way, chosen := needs[id]; chosen {
			line.Way = &way
		}
		lines = append(lines, line)
	}
	return lines
}

// merge takes the answer of the hub, see Shared.merge. A line that was changed since it was sent stays, and goes next time.
func merge(state map[string]any, from string, common *common, sent map[string]int) {
	shared, s, needs := sharedMap(state), sharedIn(state), needsIn(state)
	on := common.On == nil || *common.On
	shared["hub"], shared["revision"], shared["on"] = from, *common.Revision, on
	if !on {
		return
	}
	unsent := slices.DeleteFunc(slices.Clone(s.Unsent), func(id string) bool {
		at, heard := sent[id]
		return heard && at == s.At[id]
	})
	mine := func(id string) bool { return slices.Contains(s.Alone, id) || slices.Contains(unsent, id) }
	services, _ := state["services"].(map[string]any)
	if services == nil {
		services = map[string]any{}
	}
	named := map[string]bool{}
	for _, line := range common.Items {
		named[line.ID] = true
	}
	for id := range needs {
		if !mine(id) && !named[id] {
			delete(services, id)
		}
	}
	at, now := shared["at"].(map[string]any), int(time.Now().Unix())
	for _, line := range common.Items {
		if mine(line.ID) {
			continue
		}
		if line.Way != nil && slices.Contains(needWays, *line.Way) { // a newer app may know other ways
			services[line.ID] = *line.Way
		}
		if then := now - int(math.Round(line.Ago)); max(s.At[line.ID]-then, then-s.At[line.ID]) > 5 {
			at[line.ID] = then // the same moment is rounded in another way every time
		}
	}
	for id := range at {
		if _, chosen := services[id]; !chosen && !slices.Contains(unsent, id) {
			delete(at, id)
		}
	}
	state["services"], shared["unsent"] = services, append([]string{}, unsent...)
}

// share tells the hub what this computer has changed and takes what the others have. With on it switches the common
// choice for all devices.
func (c *cli) share(on *bool) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	state, err := c.state()
	if err != nil {
		return err
	}
	s := sharedIn(state)
	h := s.hubOf(a)
	if h == nil {
		return c.needHub(a)
	}
	if h.revoked {
		return c.failed("revoked", "хаб «"+h.Name+"» отключил этот компьютер", "the hub “"+h.Name+"” has disconnected this computer")
	}
	if on == nil && !s.on() && s.Hub != h.ID { // switched off, and that holds for a new hub too
		return nil
	}
	got, err := c.askCommon(h, nil)
	if err == nil {
		start := on != nil && *on
		lines, sent := s.news(needsIn(state), h.ID, got, start), map[string]int{}
		for _, line := range lines {
			sent[line.ID] = s.At[line.ID]
		}
		if now := got.On == nil || *got.On; on != nil || now && len(lines) > 0 {
			change := map[string]any{"items": lines}
			if on != nil {
				if change["on"] = *on; !*on {
					change["items"] = []commonLine{}
				}
			}
			got, err = c.askCommon(h, change)
		}
		if err == nil {
			before := needsIn(state)
			merge(state, h.ID, got, sent)
			needed := byItself
			if !maps.Equal(before, needsIn(state)) {
				needed = atOnce
			}
			return c.edit(needed, func(state map[string]any) { merge(state, h.ID, got, sent) })
		}
	}
	if errors.Is(err, errNotAHub) {
		return c.failed("old_hub", "хаб «"+h.Name+"» так не умеет: ему нужна версия поновее", "the hub “"+h.Name+"” cannot do this: it needs a newer version")
	}
	return err
}

// shareSoon is after a change of a line. When the hub does not hear it in time, the line stays marked and goes later.
func (c *cli) shareSoon() {
	if c.draft != nil {
		return
	}
	done := make(chan struct{})
	go func() { defer close(done); _ = c.share(nil) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

func (c *cli) shared(args []string) error {
	a, err := c.load()
	if err != nil {
		return err
	}
	if err := c.needHub(a); err != nil {
		return err
	}
	state, err := c.state()
	if err != nil {
		return err
	}
	if len(args) > 0 {
		does, text := args[0], strings.Join(args[1:], " ")
		if named := slices.Contains([]string{"hub", "alone", "together"}, does); !named && !slices.Contains([]string{"on", "off", "sync", "lists"}, does) || named != (text != "") {
			return c.misused(c.tr("так не получится. Примеры: vpnhub help shared", "this does not work like that. Examples: vpnhub help shared"))
		}
		switch does {
		case "on", "off":
			on := does == yes
			if !on {
				if err := c.sure("Хаб забудет общий выбор, и дальше устройства будут меняться отдельно. Выключить?",
					"The hub forgets the common choice, and from then on the devices change apart. Turn it off?"); err != nil {
					return err
				}
			}
			err = c.share(&on)
		case "sync":
			err = c.share(nil)
		case "hub":
			err = c.moveShared(a, state, text)
		case "alone", "together":
			about := service{}
			if err := c.askJSON("service", strings.ToLower(text), &about); err != nil {
				return err
			}
			if about.ID == "" {
				return c.misused(c.tr("нет такого сервиса: ", "no such service: ") + text)
			}
			err = c.edit(byItself, func(state map[string]any) {
				shared := sharedMap(state)
				if shared["alone"] = without(shared["alone"], []string{about.ID}); does == "alone" {
					shared["alone"] = append(texts(shared["alone"]), about.ID)
				} else {
					touch(state, about.ID)
				}
			})
			if err == nil && does == "together" {
				c.shareSoon()
			}
		case "lists":
			err = c.moveLists()
		}
		if err != nil {
			return err
		}
		if state, err = c.state(); err != nil {
			return err
		}
	}
	s := sharedIn(state)
	h := s.hubOf(a)
	if c.json {
		return c.print(map[string]any{"on": s.on(), "hub": hubOf(h), "unsent": append([]string{}, s.Unsent...), "alone": append([]string{}, s.Alone...)})
	}
	if !s.on() {
		c.say(c.tr("Общий выбор выключен, у каждого устройства свой", "The common choice is off, every device has its own"))
		return nil
	}
	c.say(c.tr("Выбор общий для ваших устройств, его хранит хаб: ", "The choice is common for your devices, this hub keeps it: ") + h.Name)
	if len(s.Unsent) > 0 {
		c.say(c.tr("Хаб ещё не знает: ", "The hub does not know yet: ") + strings.Join(s.Unsent, ", "))
	}
	if len(s.Alone) > 0 {
		c.say(c.tr("Только на этом компьютере: ", "Only on this computer: ") + strings.Join(s.Alone, ", "))
	}
	return nil
}

func (c *cli) moveShared(a *app, state map[string]any, text string) error {
	to, err := c.findHubHere(a, text)
	if err != nil {
		return err
	}
	from := sharedIn(state).hubOf(a)
	if from == to {
		return nil
	}
	if err := c.sure("«"+from.Name+"» забудет ваш выбор, хранить его будет «"+to.Name+"». На других устройствах выберите его тоже. Перенести?",
		"“"+from.Name+"” forgets your choice, “"+to.Name+"” will keep it. Pick it on your other devices too. Move it?"); err != nil {
		return err
	}
	if err := c.edit(byItself, func(state map[string]any) { sharedMap(state)["home"] = to.ID }); err != nil {
		return err
	}
	_, _ = c.askCommon(from, map[string]any{"on": false, "items": []commonLine{}}) // it may be gone for good
	return c.share(nil)
}

// moveLists makes the single sites of the two older lists common. An address or a whole zone cannot be.
func (c *cli) moveLists() error {
	movable := func(state map[string]any) (moving []string) {
		needs := needsIn(state)
		for _, site := range firstOf(nil, slices.Concat(texts(state["sites"]), texts(state["inside"]))) {
			if strings.Contains(site, ".") && !strings.Contains(site, "/") && needs[site] == "" {
				moving = append(moving, site)
			}
		}
		return moving
	}
	state, err := c.state()
	if err != nil || len(movable(state)) == 0 {
		return err
	}
	err = c.edit(again, func(state map[string]any) {
		moving, past, inside := movable(state), texts(state["sites"]), texts(state["inside"])
		for _, site := range moving {
			way := "direct"
			if slices.Contains(inside, site) {
				way = "vpn"
			}
			chooseNeed(state, site, way)
		}
		state["sites"], state["inside"] = without(past, moving), without(inside, moving)
	})
	if err == nil {
		c.shareSoon()
	}
	return err
}
