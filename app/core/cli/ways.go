package cli

import (
	"encoding/json"
	"slices"
	"strings"
)

// ownWay is a line of the person's list: what goes where, next to the usual way.
type ownWay struct {
	Sites  []string
	App    string
	Title  string // of the program, or of the service that the sites belong to
	Set    string // youtube, telegram, ai
	Server string // or a file of the person
	Proto  string
	Name   string // of the server when it was chosen
}

type wayJSON struct {
	Sites    []string  `json:"sites"`
	App      string    `json:"app"`
	Set      string    `json:"set"`
	Title    string    `json:"title"` // of the program or the service
	City     *cityJSON `json:"city"`
	Protocol *string   `json:"protocol"` // null for the automatic choice
	State    *string   `json:"state"`    // ok, usual, closed, or null when nothing went there lately
}

func (w *ownWay) UnmarshalJSON(text []byte) error {
	type plainWay ownWay
	err := json.Unmarshal(text, (*plainWay)(w))
	w.Title, w.Name = plain(w.Title), plain(w.Name)
	return err
}

// wayState is "usual" when the server is silent and the sites go the usual way, "closed" when they go nowhere.
func (a *app) wayState(w *ownWay) string {
	if a.State != "on" {
		return ""
	}
	if strings.HasPrefix(w.Server, "own-") {
		if o := a.ownFile(w.Server); o == nil || !o.On || !o.whole() || a.Core.Own[o.ID] == "down" {
			return "closed"
		}
		return a.Core.Own[w.Server]
	}
	target := w.Server
	if w.Proto != "" {
		target += "/" + w.Proto
	}
	state, known := a.Core.Ways[target]
	if !known || state == "away" {
		return "usual"
	}
	return state
}

func (a *app) wayList() []wayJSON {
	out := []wayJSON{}
	for _, w := range a.Ways {
		one := wayJSON{Sites: append([]string{}, w.Sites...), App: w.App, Set: w.Set, Title: w.Title, City: cityOf(a.active().server(w.Server))}
		if one.City == nil {
			one.City = &cityJSON{ID: w.Server, Name: w.Name}
		}
		if w.Proto != "" {
			one.Protocol = &w.Proto
		}
		if state := a.wayState(w); state != "" {
			one.State = &state
		}
		out = append(out, one)
	}
	return out
}

func (c *cli) wayLine(a *app, w *ownWay) string {
	what := w.Title
	switch {
	case w.Set == "youtube":
		what = "YouTube"
	case w.Set == "telegram":
		what = "Telegram"
	case w.Set == "ai":
		what = c.tr("ИИ-сервисы", "AI services")
	case len(w.Sites) > 0 && what == "":
		names := []string{}
		for _, site := range w.Sites {
			names = append(names, shown(site))
		}
		what = strings.Join(names, ", ")
	case what == "":
		what = w.App
	}
	where := w.Name
	if s := a.active().server(w.Server); s != nil {
		where = s.Name
	} else if o := a.ownFile(w.Server); o != nil {
		where = o.Name
	}
	switch a.wayState(w) {
	case "usual":
		return what + ": " + where + c.tr(" не отвечает, пока идёт обычным путём", " does not answer, for now it goes the usual way")
	case "closed":
		return what + ": " + where + c.tr(" не отвечает, поэтому закрыто", " does not answer, so it is closed")
	}
	return what + c.tr(": через ", ": through ") + where
}

// ownWayOf tells where the list leads a site, nil when nowhere.
func (c *cli) ownWayOf(a *app, site string) (*ownWay, error) {
	if len(a.Ways) == 0 {
		return nil, nil
	}
	question, _ := json.Marshal(map[string]any{"sites": []string{site}, "ways": a.Ways})
	text, targets := "", map[string]string{}
	if err := c.ask("led", string(question), &text); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(text), &targets); err != nil || targets[site] == "" {
		return nil, err
	}
	server, _, _ := strings.Cut(targets[site], "/")
	i := slices.IndexFunc(a.Ways, func(w *ownWay) bool { return w.Server == server })
	if i < 0 {
		return nil, nil
	}
	return a.Ways[i], nil
}
