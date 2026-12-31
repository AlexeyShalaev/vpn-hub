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
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// Place tells where the hub is, when it is not simply here. A hub works in one place at a time: two that manage the same
// servers erase the keys of each other.
type Place struct {
	From  string `json:"from,omitempty"`  // the server it came from, the hub there rests
	To    string `json:"to,omitempty"`    // it works there now, and here is what it had before
	Host  string `json:"host,omitempty"`  // it is on its way to this server
	Back  bool   `json:"back,omitempty"`  // that is the one it came from
	Comes bool   `json:"comes,omitempty"` // it is on its way here
	// Nameless is an owner without a phone and a password: this computer has let them in, and a server will not.
	Nameless bool  `json:"nameless,omitempty"`
	At       int64 `json:"at,omitempty"`
}

func (p Place) away() bool { return p.To != "" || p.Host != "" }

func (h *Home) place() (p Place) {
	if text, err := os.ReadFile(h.path("place")); err == nil {
		_ = json.Unmarshal(text, &p)
	}
	return p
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

// begin does a long work while the window looks at it with "moving".
func (h *Home) begin(steps []setup.Step, work func(ctx context.Context, tell tells) (url string, err error)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.moving != nil && h.moving.Running {
		return // it goes on
	}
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
	a.Key = strings.TrimSpace(a.Key)
	var copied []byte
	if a.Copy != "" {
		var err error
		if copied, err = h.read(a.Copy, a.Key); err != nil {
			return err
		}
	} else if len(a.Key) < 8 {
		return trouble("copy_key", "")
	}
	if !a.Sure && !h.replaceable() {
		return trouble("taken", "")
	}
	h.begin(stepsHere, func(ctx context.Context, tell tells) (string, error) { return h.bring(ctx, a, copied, tell) })
	return nil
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
func (h *Home) replaceable() bool {
	if p := h.place(); p.away() || p.Comes {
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
	nothing, was, place := setup.Words{}, h.wanted().text, h.place()
	tell("program", "run", nothing)
	if err := h.aside(a.Key, a.Hub.URL); err != nil {
		return "", errors.Join(err, h.want(was))
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, h.undo(place, was))
		}
	}()
	if err := h.want(update); err != nil { // an older hub does not open the copy of a newer one
		return "", err
	}
	if err := h.comes(ctx, func(words setup.Words) { tell("program", "run", words) }); err != nil {
		return "", err
	}
	tell("program", "ok", nothing)

	tell("copy", "run", nothing)
	if copied == nil {
		// of a move that was cut off: the hub there still rests, and this device may wake it
		_, _ = a.Hub.call(ctx, http.MethodDelete, "/client/move", nil, "", a.Language)
		body, _ := json.Marshal(map[string]string{"password": a.Password, "to": a.Name})
		defer func() {
			if err != nil {
				ctx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
				defer done()
				_, _ = a.Hub.call(ctx, http.MethodDelete, "/client/move", nil, "", a.Language)
			}
		}()
		if copied, err = a.Hub.call(ctx, http.MethodPost, "/client/move", body, "", a.Language); err != nil {
			return "", err
		}
		if _, err := opens(copied, a.Key); err != nil {
			return "", err
		}
		_ = h.lay(a.Hub.folder(), copied) // one more copy does no harm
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
	_ = errors.Join(h.clear("home.before"), h.clear("settings.before"))
	return h.State().URL, nil
}

// aside makes room for the hub that comes: what is here now waits next to it until undo is called, or the move is over.
func (h *Home) aside(key, from string) error {
	free, err := h.letGo()
	if err != nil {
		return err
	}
	defer free()
	s, _ := h.settings() // those that do not open hold nothing for the new one
	if h.there("home.before") {
		// a move was cut off, what is in the place now is of no use to anybody
		err = h.clear("home")
	} else if h.there("home") {
		if err = rename(h.path("settings"), h.path("settings.before")); err == nil {
			if err = rename(h.path("home"), h.path("home.before")); err != nil {
				err = errors.Join(err, rename(h.path("settings.before"), h.path("settings")))
			}
		}
	}
	if err != nil {
		return err
	}
	return errors.Join(h.anew(s, key), h.settle(Place{Comes: true, From: from}))
}

func (h *Home) there(name string) bool {
	_, err := os.Stat(h.path(name))
	return err == nil
}

// anew writes the settings of a hub without data. The program is the same, nobody wants to download it twice.
func (h *Home) anew(s settings, key string) error {
	next := settings{Version: s.Version, Port: s.Port, Database: secret(), Master: key, Entry: secret()}
	if next.Port == 0 {
		next.Port = freshPort()
	}
	return h.save(next)
}

// undo puts back what was here before.
func (h *Home) undo(place Place, was string) error {
	free, err := h.letGo()
	if err != nil {
		return err
	}
	defer free()
	if err := h.clear("home"); err != nil {
		return err
	}
	if place.Comes { // that one was cut off too
		place = Place{}
	}
	if !h.there("home.before") {
		s, _ := h.settings()
		return errors.Join(h.anew(s, secret()), h.clear("state"), h.settle(Place{}))
	}
	now, _ := h.settings()
	err = errors.Join(rename(h.path("settings.before"), h.path("settings")), rename(h.path("home.before"), h.path("home")), h.settle(place))
	if s, bad := h.settings(); bad == nil && !h.there("program-"+s.Version) { // the newer one has taken its place meanwhile
		s.Version, s.Before = now.Version, ""
		err = errors.Join(err, h.save(s))
	}
	if was != off {
		err = errors.Join(err, h.want(on))
	}
	return err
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
func (h *Home) away(ctx context.Context, a ask) (setup.Look, error) {
	c, was := setup.Copy{Master: strings.TrimSpace(a.Key)}, h.place()
	if a.Copy != "" {
		data, err := h.read(a.Copy, c.Master)
		if err != nil {
			return setup.Look{}, err
		}
		if err := a.login(nameless(data, c.Master)); err != nil {
			return setup.Look{}, err
		}
		c.Data = data
		return move(ctx, a.Access, a.Wish, c)
	}
	first := was.Host == "" // or this is the next try, and the hub is off already
	if was.To != "" || was.Back || was.Comes {
		return setup.Look{}, trouble("moved", "")
	}
	alone := was.Nameless
	if first {
		answer, err := h.ask(ctx, http.MethodGet, "/auth/me", nil, a.Wish.Language)
		if err != nil {
			return setup.Look{}, err
		}
		var owner struct{ Phone *string }
		_ = json.Unmarshal(answer.Body, &owner)
		alone = owner.Phone != nil && *owner.Phone == ""
	}
	if err := a.login(alone); err != nil {
		return setup.Look{}, err
	}
	if first {
		data, err := h.pack(ctx, a.Wish.Language)
		if err != nil {
			return setup.Look{}, err
		}
		if err := h.write(leaves, data); err != nil {
			return setup.Look{}, known(err, "copy")
		}
	}
	s, err := h.settings()
	if err != nil {
		return setup.Look{}, known(err, "secrets")
	}
	if c.Data, err = os.ReadFile(h.path(leaves)); err != nil {
		return setup.Look{}, known(err, "copy")
	}
	c.Master = s.Master
	if err := h.settle(Place{Host: a.Access.Host, From: was.From, Nameless: alone}); err != nil {
		return setup.Look{}, err
	}
	free, err := h.letGo() // the one on the server may be ready soon
	if err != nil {
		return setup.Look{}, errors.Join(err, h.goOn(was))
	}
	free()
	looked, err := move(ctx, a.Access, a.Wish, c)
	if first && !looked.Started {
		err = errors.Join(err, h.goOn(was))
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
	return errors.Join(h.settle(place), h.clear(leaves), h.want(on))
}

// arrived is the end of it: the hub works on the server.
func (h *Home) arrived(address string) error {
	if at, err := url.Parse(address); err != nil || at.Host == "" {
		return errors.New("not an address")
	}
	if p := h.place(); p.Host == "" || p.Back {
		return nil // it was a copy, and this hub has nothing to do with it
	}
	return errors.Join(h.settle(Place{To: address}), h.clear(leaves))
}

// stay calls a move off, also one that was cut off. The other side has to be asked first: the hub may work there already.
func (h *Home) stay(ctx context.Context, a ask) error {
	if h.moves().Running {
		return trouble("leaving", "")
	}
	switch was := h.place(); {
	case was.Comes:
		if a.Hub.URL != "" {
			_, _ = a.Hub.call(ctx, http.MethodDelete, "/client/move", nil, "", a.Language)
		}
		return h.undo(Place{}, on)
	case was.Back:
		if !a.Sure {
			awake, err := (Remote{URL: was.From, Token: a.Hub.Token}).awake(ctx, a.Language)
			if err != nil {
				return err
			}
			if awake {
				return h.settle(Place{To: was.From})
			}
		}
		return h.goOn(Place{From: was.From})
	case was.Host != "":
		if !a.Sure {
			if err := drop(ctx, a.Access); err != nil {
				return err
			}
		}
		return h.goOn(Place{From: was.From})
	}
	return nil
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
	if p := h.place(); p.From == "" || p.away() {
		return trouble("nowhere", "")
	}
	h.begin(stepsBack, func(ctx context.Context, tell tells) (string, error) { return h.giveBack(ctx, a, tell) })
	return nil
}

func (h *Home) giveBack(ctx context.Context, a ask, tell tells) (string, error) {
	was, nothing := h.place(), setup.Words{}
	there := Remote{URL: was.From, Token: a.Hub.Token}
	tell("copy", "run", nothing)
	data, err := h.pack(ctx, a.Language)
	if err != nil {
		return "", err
	}
	at, _ := url.Parse(was.From)
	if err := h.settle(Place{From: was.From, Host: at.Hostname(), Back: true}); err != nil {
		return "", err
	}
	free, err := h.letGo() // the other one begins to work at once
	if err != nil {
		return "", errors.Join(err, h.goOn(was))
	}
	free()
	tell("copy", "ok", nothing)
	tell("data", "run", nothing)
	form, kind := parts(data, map[string]string{"password": a.Password})
	_, err = there.call(ctx, http.MethodPost, "/client/move/back", form, kind, a.Language)
	if t := (*setup.Trouble)(nil); errors.As(err, &t) && t.ID == "silent" {
		pause(ctx, glance)
		if awake, unsure := there.awake(ctx, a.Language); awake {
			err = nil // the answer was lost and not the copy
		} else if unsure != nil {
			return "", err // it may work there, so it must not work here: "stay" asks again
		}
	}
	if err != nil {
		return "", errors.Join(err, h.goOn(was))
	}
	tell("data", "ok", nothing)
	return was.From, h.settle(Place{To: was.From})
}

// awake tells whether a hub that has rested works again.
func (r Remote) awake(ctx context.Context, language string) (bool, error) {
	said, err := r.call(ctx, http.MethodGet, "/client/profile", nil, "", language)
	if err != nil {
		return false, err
	}
	var profile struct {
		Manage *struct {
			Moved *struct{ To string }
		}
	}
	if err := json.Unmarshal(said, &profile); err != nil || profile.Manage == nil {
		return false, trouble("not_ours", "")
	}
	return profile.Manage.Moved == nil, nil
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
