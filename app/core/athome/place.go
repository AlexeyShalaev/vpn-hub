package athome

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// Place tells where the hub is, when it is not simply here. A hub works in one place at a time: two that manage the same
// servers erase the keys of each other. It is written before each step that it tells of, so whatever is cut off, one hub at
// most goes on by itself.
type Place struct {
	From string `json:"from,omitempty"` // the server it came from, the hub there rests
	To   string `json:"to,omitempty"`   // it works there now, and here is what it had before
	At   int64  `json:"at,omitempty"`

	// It is on its way to a server, and off here.
	Host string `json:"host,omitempty"`
	Sent string `json:"sent,omitempty"` // the copy that goes there, see setup.Copy
	Back bool   `json:"back,omitempty"` // that is the server it came from
	// Nameless is an owner without a phone and a password: this computer has let them in, and a server will not.
	Nameless bool `json:"nameless,omitempty"`

	// It is on its way here.
	Comes bool   `json:"comes,omitempty"`
	Asked bool   `json:"asked,omitempty"` // the hub on the server may rest already
	Held  bool   `json:"held,omitempty"`  // there was another one here, it waits in home.before
	Was   *Place `json:"was,omitempty"`   // its place
	Wish  string `json:"wish,omitempty"`  // and whether it was on
}

// away: it must not run here.
func (p Place) away() bool { return p.To != "" || p.Host != "" }

// where reads the mark. One that does not open is a failure and not a hub that is here: it may work elsewhere.
func (h *Home) where() (p Place, err error) {
	text, err := h.text("place")
	if errors.Is(err, os.ErrNotExist) {
		return Place{}, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &p)
	}
	if err != nil {
		return Place{}, trouble("place", err.Error())
	}
	return p, nil
}

func (h *Home) settle(p Place) error {
	if p == (Place{}) {
		return h.clear("place")
	}
	p.At = time.Now().Unix()
	text, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return h.write("place", text)
}

// mine lets one program at a time move the hub: a window and a terminal do not know of each other.
func (h *Home) mine() (free func(), err error) {
	if free, err = h.hold("moving"); errors.Is(err, errKept) {
		return nil, trouble("leaving", "")
	}
	return free, err
}

var stepsHere = []setup.Step{
	{ID: "program", Title: setup.Words{Ru: "Хаб на этом компьютере", En: "The hub on this computer"}},
	{ID: "copy", Title: setup.Words{Ru: "Копия хаба", En: "The copy of the hub"}},
	{ID: "data", Title: setup.Words{Ru: "Люди, серверы и ключи", En: "People, servers and keys"}},
}

var stepsBack = []setup.Step{
	{ID: "copy", Title: setup.Words{Ru: "Копия с этого компьютера", En: "The copy from this computer"}},
	{ID: "data", Title: setup.Words{Ru: "Хаб на сервере", En: "The hub on the server"}},
}

// tells hears how a step goes on. words are about it, or empty.
type tells func(id, state string, words setup.Words)

// begin does a long work while the window looks at it with "moving". free is called at its end.
func (h *Home) begin(free func(), steps []setup.Step, work func(ctx context.Context, tell tells) (url string, err error)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	steps = slices.Clone(steps)
	for i := range steps {
		steps[i].State = "wait"
	}
	h.moving = &setup.State{Running: true, Steps: steps}
	tell := func(id, state string, words setup.Words) {
		h.mu.Lock()
		defer h.mu.Unlock()
		now := *h.moving
		now.Steps = slices.Clone(now.Steps)
		for i := range now.Steps {
			if now.Steps[i].ID == id {
				now.Steps[i].State, now.Steps[i].Text = state, words
			}
		}
		h.moving = &now
	}
	go func() {
		ctx, done := context.WithTimeout(context.Background(), time.Hour)
		defer done()
		url, err := work(ctx, tell)
		h.mu.Lock()
		defer h.mu.Unlock()
		free()
		now := *h.moving
		now.Running, now.Done, now.URL, now.Steps = false, err == nil, url, slices.Clone(now.Steps)
		if err != nil {
			now.Trouble = known(err, "move")
			for i := range now.Steps {
				if now.Steps[i].State == "run" {
					now.Steps[i].State = "fail"
				}
			}
		}
		h.moving = &now
	}()
}

func (h *Home) moves() setup.State {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.moving == nil {
		return setup.State{}
	}
	return *h.moving
}

// ── to this computer ──

// here brings a hub to this computer: from a server, where it rests from then on, or from a copy.
func (h *Home) here(a ask) error {
	if h.moves().Running {
		return nil // it goes on
	}
	free, err := h.mine()
	if err != nil {
		return err
	}
	a.Key = strings.TrimSpace(a.Key)
	copied, err := h.mayCome(a)
	if err != nil {
		free()
		return err
	}
	h.begin(free, stepsHere, func(ctx context.Context, tell tells) (string, error) { return h.bring(ctx, a, copied, tell) })
	return nil
}

func (h *Home) mayCome(a ask) (copied []byte, err error) {
	if a.Copy != "" {
		if copied, err = h.read(a.Copy, a.Key); err != nil {
			return nil, err
		}
	} else if len(a.Key) < 8 {
		return nil, trouble("copy_key", "")
	}
	p, err := h.where()
	switch {
	case err != nil:
		return nil, err
	case p.Host != "" || p.Comes && p.From != a.Hub.URL:
		return nil, trouble("leaving", "") // another move, and nobody would remember it after this one
	case !a.Sure && !h.replaceable(p):
		return nil, trouble("taken", "")
	}
	return copied, nil
}

func (h *Home) read(name, key string) ([]byte, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, trouble("copy_file", "")
	}
	_, err = opens(data, key)
	return data, err
}

// replaceable tells that nothing is lost with the hub that is here now.
func (h *Home) replaceable(p Place) bool {
	if p.To != "" || p.Comes { // it works elsewhere, or the person has agreed already
		return true
	}
	if !h.there("home/data") {
		return true
	}
	if h.State().Stage != "ready" {
		return false
	}
	ctx, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	answer, err := h.ask(ctx, http.MethodGet, "/servers", nil, "")
	return err == nil && answer.Code == http.StatusOK && string(bytes.TrimSpace(answer.Body)) == "[]"
}

func (h *Home) bring(ctx context.Context, a ask, copied []byte, tell tells) (_ string, err error) {
	nothing := setup.Words{}
	defer func() {
		if err != nil {
			ctx, done := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
			defer done()
			err = errors.Join(err, h.callOff(ctx, a.Hub, a.Language, false))
		}
	}()
	tell("program", "run", nothing)
	if err := h.aside(a.Key, a.Hub.URL); err != nil {
		return "", err
	}
	if err := h.want(update); err != nil { // an older hub does not open the copy of a newer one
		return "", err
	}
	if err := h.comes(ctx, func(words setup.Words) { tell("program", "run", words) }); err != nil {
		return "", err
	}
	tell("program", "ok", nothing)

	tell("copy", "run", nothing)
	if copied == nil {
		if copied, err = h.fetch(ctx, a); err != nil {
			return "", err
		}
	}
	tell("copy", "ok", nothing)

	tell("data", "run", nothing)
	form, kind := parts(copied, map[string]string{"key": a.Key})
	answer, err := h.send(ctx, http.MethodPost, "/admin/system/backups/import", form, kind, a.Language)
	if err != nil {
		return "", err
	}
	if answer.Code >= 300 {
		return "", refusal(answer.Body)
	}
	if answer, err := h.ask(ctx, http.MethodGet, "/auth/me", nil, a.Language); err != nil {
		return "", err
	} else if answer.Code >= 300 {
		return "", refusal(answer.Body)
	}
	if err := h.settle(Place{From: a.Hub.URL}); err != nil {
		return "", err
	}
	tell("data", "ok", nothing)
	_ = h.forget()
	return h.State().URL, nil
}

// fetch takes the hub away from its server: it rests from then on.
func (h *Home) fetch(ctx context.Context, a ask) ([]byte, error) {
	p, err := h.where()
	if err != nil {
		return nil, err
	}
	// it may rest since a move that was cut off, and this device may wake it
	if _, err := a.Hub.call(ctx, http.MethodDelete, "/client/move", nil, "", a.Language); err != nil && (p.Asked || unsure(err)) {
		return nil, err
	}
	p.Asked = true
	if err := h.settle(p); err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]string{"password": a.Password, "to": a.Name})
	copied, err := a.Hub.call(ctx, http.MethodPost, "/client/move", body, "", a.Language)
	if err != nil {
		if !unsure(err) {
			p.Asked = false
			err = errors.Join(err, h.settle(p))
		}
		return nil, err
	}
	if _, err := opens(copied, a.Key); err != nil {
		return nil, err
	}
	_ = h.lay(a.Hub.folder(), copied) // one more copy does no harm
	return copied, nil
}

// unsure tells that the hub on the server may have done what it was asked for: only its answer is not here.
func unsure(err error) bool {
	t := (*setup.Trouble)(nil)
	return errors.As(err, &t) && t.ID == "silent"
}

// aside makes room for the hub that comes: what is here now waits next to it until the move is over or called off. Running it
// again goes on from the same place.
func (h *Home) aside(key, from string) error {
	p, err := h.where()
	if err != nil {
		return err
	}
	s, _ := h.settings() // those that do not open hold nothing for the new one
	if !p.Comes {
		if err := h.forget(); err != nil { // of a move that was over
			return err
		}
		was, wish := p, h.wanted().text
		p = Place{Comes: true, From: from, Was: &was, Wish: wish, Held: h.there("home")}
		if err := errors.Join(h.want(off), h.settle(p)); err != nil {
			return err
		}
	}
	free, err := h.letGo()
	if err != nil {
		return err
	}
	defer free()
	if !p.Held || h.there("home.before") {
		err = h.clear("home") // it is of a try before
	} else {
		if !h.there("settings.before") {
			err = rename(h.path("settings"), h.path("settings.before"))
		}
		if err == nil {
			err = rename(h.path("home"), h.path("home.before"))
		}
	}
	if err != nil {
		return err
	}
	return h.anew(s, key)
}

func (h *Home) there(name string) bool {
	_, err := os.Stat(h.path(name))
	return err == nil
}

// forget deletes what was here before the hub that has come.
func (h *Home) forget() error { return errors.Join(h.clear("home.before"), h.clear("settings.before")) }

// anew writes the settings of a hub without data. The program is the same, nobody wants to download it twice.
func (h *Home) anew(s settings, key string) error {
	next := settings{Version: s.Version, Port: s.Port, Database: secret(), Master: key, Entry: secret()}
	if next.Port == 0 {
		next.Port = freshPort()
	}
	return h.save(next)
}

// callOff ends a move to this computer: what was here before is back, and only then the hub on the server wakes. When that
// one does not answer, the mark stays, and the person tries again or is sure.
func (h *Home) callOff(ctx context.Context, r Remote, language string, sure bool) error {
	p, err := h.where()
	if err != nil || !p.Comes {
		return err
	}
	if err := h.undo(p); err != nil {
		return err
	}
	if p.Asked && !sure {
		if r.URL != p.From {
			return trouble("not_ours", "")
		}
		if _, err := r.call(ctx, http.MethodDelete, "/client/move", nil, "", language); err != nil {
			return err
		}
	}
	was := Place{}
	if p.Was != nil {
		was = *p.Was
	}
	if err := h.settle(was); err != nil || !p.Held || p.Wish == off {
		return err
	}
	return h.want(on)
}

// undo puts back what was here before, however far aside has come. The order is that of aside, backwards.
func (h *Home) undo(p Place) error {
	free, err := h.letGo()
	if err != nil {
		return err
	}
	defer free()
	now, _ := h.settings()
	if !p.Held {
		if err := h.clear("home"); err != nil {
			return err
		}
		return errors.Join(h.anew(now, secret()), h.clear("state"))
	}
	if h.there("home.before") {
		if err := h.clear("home"); err != nil {
			return err
		}
		if err := rename(h.path("home.before"), h.path("home")); err != nil {
			return err
		}
	}
	if h.there("settings.before") {
		if err := rename(h.path("settings.before"), h.path("settings")); err != nil {
			return err
		}
	}
	if s, bad := h.settings(); bad == nil && !h.there("program-"+s.Version) { // the newer one has taken its place meanwhile
		s.Version, s.Before = now.Version, ""
		return h.save(s)
	}
	return nil
}

// comes waits until the hub is ready and tells how far it is.
func (h *Home) comes(ctx context.Context, tell func(setup.Words)) error {
	alone := time.Now()
	for {
		s := h.State()
		switch {
		case s.Stage == "ready":
			return nil
		case s.Stage == "trouble" && s.Kept && s.Trouble != nil:
			return s.Trouble
		case s.Kept:
			alone = time.Now()
		case time.Since(alone) > nobodyKeeps:
			return trouble("alone", "")
		}
		if s.Step == "file" {
			tell(setup.Words{Ru: fmt.Sprintf("Скачиваем, %d%%", s.Percent), En: fmt.Sprintf("Downloading, %d%%", s.Percent)})
		} else {
			tell(setup.Words{})
		}
		if pause(ctx, glance/2); ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

var nobodyKeeps = 20 * time.Second

// ── to a server ──

// away puts a hub on a server and this hub, or a copy of another one, into it. The work goes on there by itself, see
// setup.Move, and "gone" tells of its end. This hub is off from the beginning: what it would change now is not in the copy.
func (h *Home) away(ctx context.Context, a ask) (looked setup.Look, err error) {
	free, err := h.mine()
	if err != nil {
		return looked, err
	}
	defer free()
	p, err := h.where()
	if err != nil {
		return looked, err
	}
	c := setup.Copy{Master: strings.TrimSpace(a.Key)}
	if a.Copy != "" {
		if c.Data, err = h.read(a.Copy, c.Master); err != nil {
			return looked, err
		}
		if h.there("home/data") && p.To == "" {
			if s, err := h.settings(); err == nil && s.Master == c.Master {
				return looked, trouble("lives_here", "")
			}
		}
		if err := a.login(nameless(c.Data, c.Master)); err != nil {
			return looked, err
		}
		return move(ctx, a.Access, a.Wish, c)
	}
	first, host := p.Host == "", strings.TrimSpace(a.Access.Host) // or this is the next try, and the hub is off already
	switch {
	case p.To != "":
		return looked, trouble("moved", "")
	case p.Back || p.Comes:
		return looked, trouble("leaving", "")
	case !first && !strings.EqualFold(p.Host, host): // the one that was begun may be at work already
		return looked, trouble("elsewhere", p.Host)
	}
	alone := p.Nameless
	if first {
		answer, err := h.ask(ctx, http.MethodGet, "/auth/me", nil, a.Wish.Language)
		if err != nil {
			return looked, err
		}
		var owner struct{ Phone *string }
		_ = json.Unmarshal(answer.Body, &owner)
		alone = owner.Phone != nil && *owner.Phone == ""
	}
	if err := a.login(alone); err != nil {
		return looked, err
	}
	if first {
		data, err := h.pack(ctx, a.Wish.Language)
		if err != nil {
			return looked, err
		}
		if err := h.write(leaves, data); err != nil {
			return looked, known(err, "copy")
		}
	}
	s, err := h.settings()
	if err != nil {
		return looked, known(err, "secrets")
	}
	if c.Data, err = os.ReadFile(h.path(leaves)); err != nil {
		return looked, known(err, "copy")
	}
	c.Master = s.Master
	if err := h.settle(Place{Host: host, Sent: c.Name(), From: p.From, Nameless: alone}); err != nil {
		return looked, err
	}
	let, err := h.letGo() // the one on the server may be ready soon
	if err == nil {
		let()
		looked, err = move(ctx, a.Access, a.Wish, c)
	}
	if first && !looked.Started {
		err = errors.Join(err, h.goOn(p))
	}
	return looked, err
}

// login has to be there for an owner who has none yet, and is of no use for the others: they keep theirs.
func (a *ask) login(nameless bool) error {
	switch {
	case !nameless:
		a.Wish.Phone, a.Wish.Password = "", ""
	case a.Wish.Phone == "" || a.Wish.Password == "":
		return trouble("login", "")
	}
	return nil
}

// Tests replace them.
var move, drop = setup.Move, setup.Drop

const leaves = "leaves.vhb" // the copy that goes to the server, until it is there

// goOn makes the hub work here again.
func (h *Home) goOn(place Place) error {
	if err := h.settle(place); err != nil {
		return err
	}
	return errors.Join(h.clear(leaves), h.want(on))
}

// arrived is the end of it: the hub works on the server. sent is what has come there.
func (h *Home) arrived(address, sent string) error {
	if at, err := url.Parse(address); err != nil || at.Host == "" {
		return errors.New("not an address")
	}
	free, err := h.mine()
	if err != nil {
		return err
	}
	defer free()
	p, err := h.where()
	switch {
	case err != nil:
		return err
	case p.To == address:
		return nil // it was told already
	case p.Host == "" || p.Back || p.Sent != sent:
		return trouble("other", "")
	}
	return errors.Join(h.settle(Place{To: address}), h.clear(leaves))
}

// stay calls a move off, also one that was cut off. The other side has to be asked first: the hub may work there already. The
// person who is sure knows that it does not.
func (h *Home) stay(ctx context.Context, a ask) error {
	free, err := h.mine()
	if err != nil {
		return err
	}
	defer free()
	p, err := h.where()
	switch {
	case err != nil:
		return err
	case p.Comes:
		return h.callOff(ctx, a.Hub, a.Language, a.Sure)
	case p.Host == "":
		return nil
	case a.Sure:
	case p.Back:
		rests, err := (Remote{URL: p.From, Token: a.Hub.Token}).refuses(ctx, a.Language)
		if err != nil {
			return err
		}
		if !rests {
			return h.settle(Place{To: p.From})
		}
	default:
		if !strings.EqualFold(p.Host, strings.TrimSpace(a.Access.Host)) {
			return trouble("elsewhere", p.Host)
		}
		s, err := h.settings()
		if err != nil {
			return known(err, "secrets")
		}
		if err := drop(ctx, a.Access, s.Master); err != nil {
			return err
		}
	}
	return h.goOn(Place{From: p.From})
}

// pack makes a copy of this hub.
func (h *Home) pack(ctx context.Context, language string) ([]byte, error) {
	answer, err := h.ask(ctx, http.MethodGet, "/servers", nil, language)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(answer.Body, []byte(`"state":"installing"`)) {
		return nil, trouble("busy", "")
	}
	if answer, err = h.ask(ctx, http.MethodPost, "/admin/system/backups", nil, language); err != nil {
		return nil, err
	}
	var made struct{ ID string }
	if answer.Code >= 300 || json.Unmarshal(answer.Body, &made) != nil || made.ID == "" {
		return nil, refusal(answer.Body)
	}
	answer, err = h.send(ctx, http.MethodGet, "/admin/system/backups/"+url.PathEscape(made.ID)+"/download", nil, "", language)
	if err != nil {
		return nil, err
	}
	if answer.Code >= 300 || !isCopy(answer.Body) {
		return nil, refusal(answer.Body)
	}
	return answer.Body, nil
}

// ── back to the server it came from ──

func (h *Home) goBack(a ask) error {
	if h.moves().Running {
		return nil // it goes on
	}
	free, err := h.mine()
	if err != nil {
		return err
	}
	p, err := h.where()
	switch {
	case err != nil:
	case p.Host != "" || p.Comes:
		err = trouble("leaving", "")
	case p.From == "" || p.To != "":
		err = trouble("nowhere", "")
	}
	if err != nil {
		free()
		return err
	}
	h.begin(free, stepsBack, func(ctx context.Context, tell tells) (string, error) { return h.giveBack(ctx, a, p, tell) })
	return nil
}

func (h *Home) giveBack(ctx context.Context, a ask, p Place, tell tells) (string, error) {
	nothing, there := setup.Words{}, Remote{URL: p.From, Token: a.Hub.Token}
	tell("copy", "run", nothing)
	turn, err := there.rests(ctx, a.Language)
	if err != nil {
		return "", err
	}
	data, err := h.pack(ctx, a.Language)
	if err != nil {
		return "", err
	}
	at, _ := url.Parse(p.From)
	if err := h.settle(Place{From: p.From, Host: at.Hostname(), Back: true}); err != nil {
		return "", err
	}
	free, err := h.letGo() // the other one begins to work at once
	if err != nil {
		return "", errors.Join(err, h.goOn(p))
	}
	free()
	tell("copy", "ok", nothing)
	tell("data", "run", nothing)
	form, kind := parts(data, map[string]string{"password": a.Password, "turn": strconv.Itoa(turn)})
	_, err = there.call(ctx, http.MethodPost, "/client/move/back", form, kind, a.Language)
	if unsure(err) {
		if rests, lost := there.settled(ctx, a.Language); lost != nil {
			return "", err // it may work there, so it must not work here: "stay" asks again
		} else if !rests {
			err = nil // the answer was lost and not the copy
		}
	}
	if err != nil {
		return "", errors.Join(err, h.goOn(p))
	}
	tell("data", "ok", nothing)
	return p.From, h.settle(Place{To: p.From})
}

// rests asks a hub that has moved here which return it waits for: a copy of an earlier one is not taken.
func (r Remote) rests(ctx context.Context, language string) (turn int, err error) {
	said, err := r.call(ctx, http.MethodGet, "/client/profile", nil, "", language)
	if err != nil {
		return 0, err
	}
	var profile struct {
		Manage *struct {
			Moved *struct{ Turn int }
		}
	}
	switch err := json.Unmarshal(said, &profile); {
	case err != nil || profile.Manage == nil:
		return 0, trouble("not_ours", "")
	case profile.Manage.Moved == nil:
		return 0, trouble("works_there", "")
	}
	return profile.Manage.Moved.Turn, nil
}

// refuses makes a hub that rests refuse everything it was sent before, however late it comes. False: it has taken it, and
// works.
func (r Remote) refuses(ctx context.Context, language string) (rests bool, err error) {
	said, err := r.call(ctx, http.MethodDelete, "/client/move/back", nil, "", language)
	if err != nil {
		return false, err
	}
	var answer struct{ Rests *bool }
	if json.Unmarshal(said, &answer) != nil || answer.Rests == nil {
		return false, trouble("silent", "") // it was not the hub that has answered
	}
	return *answer.Rests, nil
}

var patience = 2 * time.Minute // a restart of the hub or of a router is shorter

// settled asks that until there is an answer.
func (r Remote) settled(ctx context.Context, language string) (rests bool, err error) {
	for over := time.Now().Add(patience); ; pause(ctx, glance) {
		if rests, err = r.refuses(ctx, language); err == nil || ctx.Err() != nil || time.Now().After(over) {
			return rests, err
		}
	}
}

// parts is a form with a copy in it.
func parts(data []byte, fields map[string]string) ([]byte, string) {
	var out bytes.Buffer
	form := multipart.NewWriter(&out)
	for name, value := range fields {
		_ = form.WriteField(name, value)
	}
	file, _ := form.CreateFormFile("file", "hub.vhb")
	_, _ = io.Copy(file, bytes.NewReader(data))
	_ = form.Close()
	return out.Bytes(), form.FormDataContentType()
}
