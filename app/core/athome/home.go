// Package athome keeps a hub on the computer of its owner. It loads the packed hub (deploy/computer), runs it while the app
// is open, lets the person in without a password and puts a VPN on their servers. Only this computer reaches that hub.
package athome

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/sealed"
	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
)

// Home is the folder of one person on this computer.
//
//	settings       which program runs and the secrets of the hub, encrypted where the system can do that
//	want           "on", "off" or "update": any program of the person writes it, the one that keeps the hub follows
//	state          what the one that keeps the hub tells everybody
//	lock           is held by the one that keeps the hub
//	program-0.36.0 Python, PostgreSQL and the hub, as they came
//	home           the data, the logs and the copies
//	place          where the hub is when it is not simply here
//	moving         is held by the one that moves the hub
type Home struct {
	Dir string

	mu     sync.Mutex
	cookie string       // of the owner
	adding *setup.State // the work on one server, the window looks at it again and again
	moving *setup.State // the hub itself is on its way

	listing sync.Mutex // the list of the copies
}

// Of is the hub of the person who runs this program.
var Of = sync.OnceValues(func() (*Home, error) {
	if dir := os.Getenv("VPNHUB_HOME"); dir != "" { // for a trial
		return &Home{Dir: dir}, nil
	}
	dir, err := folder()
	return &Home{Dir: dir}, err
})

func folder() (string, error) {
	person, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		if local == "" {
			local = filepath.Join(person, "AppData", "Local")
		}
		return filepath.Join(local, "VPN Hub", "Hub"), nil
	case "darwin":
		return filepath.Join(person, "Library", "Application Support", "VPN Hub", "Hub"), nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(person, ".local", "share")
	}
	return filepath.Join(data, "vpn-hub", "hub"), nil
}

func (h *Home) path(name string) string { return filepath.Join(h.Dir, name) }

type settings struct {
	Version  string `json:"version"`          // of the program that runs, empty before the first one is here
	Before   string `json:"before,omitempty"` // the one to go back to while the new one has not started yet
	Port     int    `json:"port"`
	Database string `json:"database"`
	Master   string `json:"master"`
	Entry    string `json:"entry"`
}

// settings reads them, and makes them the first time. A file that does not open is a failure and not a first time: with new
// secrets the data would be lost.
func (h *Home) settings() (settings, error) {
	var s settings
	closed, err := os.ReadFile(h.path("settings"))
	if errors.Is(err, os.ErrNotExist) {
		s.Port, s.Database, s.Master, s.Entry = freshPort(), secret(), secret(), secret()
		return s, h.save(s)
	}
	if err != nil {
		return s, err
	}
	open, err := sealed.Open(closed)
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(open, &s)
}

func (h *Home) save(s settings) error {
	open, err := json.Marshal(s)
	if err != nil {
		return err
	}
	closed, err := sealed.Close(open)
	if err != nil {
		return err
	}
	return h.write("settings", closed)
}

// write replaces a file at once: a reader sees the old text or the new one.
func (h *Home) write(name string, text []byte) error { return replace(h.path(name), text) }

func replace(file string, text []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	next, err := os.OpenFile(file+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = next.Write(text)
	// on the disk before it gets the name: a computer that loses its power now must not find an empty file
	if err = errors.Join(err, next.Sync(), next.Close()); err != nil {
		return err
	}
	return rename(file+".new", file)
}

// text reads a file that somebody may be replacing at this moment.
func (h *Home) text(name string) ([]byte, error) {
	text, err := os.ReadFile(h.path(name))
	for left := 20; err != nil && !errors.Is(err, os.ErrNotExist) && left > 0 && runtime.GOOS == "windows"; left-- {
		time.Sleep(50 * time.Millisecond)
		text, err = os.ReadFile(h.path(name))
	}
	return text, err
}

// rename waits for programs that look at each new file, as the antivirus of Windows does.
func rename(from, to string) error {
	err := os.Rename(from, to)
	for left := 100; err != nil && left > 0 && runtime.GOOS == "windows"; left-- {
		time.Sleep(100 * time.Millisecond)
		err = os.Rename(from, to)
	}
	return err
}

func secret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// freshPort is one that systems do not give to programs by themselves.
func freshPort() int {
	n, _ := rand.Int(rand.Reader, big.NewInt(12000))
	return 20000 + int(n.Int64())
}

// What the person wants from the hub.
const (
	on     = "on"
	off    = "off"
	update = "update" // the newest version, and then on
)

type wish struct {
	text string
	at   time.Time // the same word written again means "try again"
}

// wanted is also "off" while the hub is elsewhere, and when nobody can tell where it is: two hubs must never work at a time.
func (h *Home) wanted() wish {
	if p, err := h.where(); err != nil || p.away() {
		return wish{text: off}
	}
	text, err := h.text("want")
	if err != nil {
		return wish{text: off}
	}
	info, err := os.Stat(h.path("want"))
	if err != nil {
		return wish{text: off}
	}
	word := string(bytes.TrimSpace(text))
	if word != on && word != update {
		return wish{text: off}
	}
	return wish{word, info.ModTime()}
}

func (h *Home) want(text string) error { return h.write("want", []byte(text)) }

// State is what the window shows.
type State struct {
	Stage   string         `json:"stage"`             // none, loading, starting, ready, trouble or off
	Step    string         `json:"step,omitempty"`    // of the start: make, copy, base, hub; of loading: file, unpack
	Percent int64          `json:"percent,omitempty"` // of the file
	URL     string         `json:"url,omitempty"`     // while it is ready
	Version string         `json:"version,omitempty"`
	Newer   string         `json:"newer,omitempty"`   // a version that can be installed
	Trouble *setup.Trouble `json:"trouble,omitempty"` // also after a start that went well: the new version did not
	Kept    bool           `json:"kept"`              // a program looks after it right now
	Place   *Place         `json:"place,omitempty"`   // of a hub that has moved
}

func (h *Home) tell(s State) {
	s.Kept = true
	if text, err := json.Marshal(s); err == nil {
		_ = h.write("state", text)
	}
}

// State is what the one that keeps the hub has told last, as long as there is one.
func (h *Home) State() (s State) {
	defer func() { // where it is matters more than what the one that keeps it says
		if p, err := h.where(); err != nil {
			s.Trouble = known(err, "place")
		} else if p != (Place{}) {
			s.Place = &p
		}
	}()
	text, err := h.text("state")
	if err != nil || json.Unmarshal(text, &s) != nil {
		return State{Stage: "none"}
	}
	if free, err := h.lock(); err == nil { // nobody keeps it
		free()
		s = State{Stage: "off", Version: s.Version, Newer: s.Newer, Trouble: s.Trouble}
	} else if told, err := os.Stat(h.path("state")); err == nil && s.Stage == "ready" {
		if now := h.wanted(); now.text == on && now.at.After(told.ModTime()) {
			s.Stage, s.URL = "starting", "" // it was to be off for a moment, and starts again right away
		}
	}
	return s
}

var errKept = errors.New("somebody else keeps the hub")

func trouble(id, said string) *setup.Trouble {
	words := troubles[id]
	return &setup.Trouble{ID: id, Title: words[0], Text: words[1], Said: said}
}

var troubles = map[string][2]setup.Words{
	"system": {
		{Ru: "Для этого компьютера хаба нет", En: "There is no hub for this computer"},
		{Ru: "Он работает на Windows и Linux и на macOS 12 и новее. Поставьте хаб на сервер.", En: "It runs on Windows, on Linux and on macOS 12 or later. Put the hub on a server instead."}},
	"load": {
		{Ru: "Не удалось скачать хаб", En: "The hub could not be downloaded"},
		{Ru: "Проверьте интернет и попробуйте ещё раз. Файл лежит на GitHub.", En: "Check the internet and try again. The file is on GitHub."}},
	"file": {
		{Ru: "Скачался не тот файл", En: "The wrong file has come"},
		{Ru: "Его подпись не сошлась, поэтому запускать его нельзя. Попробуйте ещё раз позже.", En: "Its signature does not match, so it must not run. Try again later."}},
	"space": {
		{Ru: "На диске не хватает места", En: "There is not enough room on the disk"},
		{Ru: "Нужно около 1 ГБ. Освободите место и попробуйте ещё раз.", En: "About 1 GB is needed. Free some room and try again."}},
	"unpack": {
		{Ru: "Не удалось распаковать хаб", En: "The hub could not be unpacked"},
		{Ru: "Чаще всего мешает антивирус. Попробуйте ещё раз.", En: "Most often an antivirus is in the way. Try again."}},
	"path": {
		{Ru: "Хаб не запускается из этой папки", En: "The hub does not start from this folder"},
		{Ru: "В имени папки пользователя есть нелатинские буквы, а короткие имена в Windows выключены. Поставьте хаб на сервер.", En: "The name of your user folder has letters that are not Latin, and Windows keeps no short names. Put the hub on a server instead."}},
	"base": {
		{Ru: "База данных хаба не запустилась", En: "The database of the hub did not start"},
		{Ru: "Попробуйте ещё раз. Если не поможет, перезагрузите компьютер.", En: "Try again. If that does not help, restart the computer."}},
	"port": {
		{Ru: "Хабу не досталось порта", En: "There is no port for the hub"},
		{Ru: "Порты этого компьютера заняты другими программами. Перезагрузите его и попробуйте ещё раз.", En: "Other programs have taken the ports of this computer. Restart it and try again."}},
	"hub": {
		{Ru: "Хаб не запустился", En: "The hub did not start"},
		{Ru: "Попробуйте ещё раз. Данные на месте.", En: "Try again. The data is safe."}},
	"update": {
		{Ru: "Новая версия хаба не запустилась", En: "The new version of the hub did not start"},
		{Ru: "Вернулась прежняя, данные на месте.", En: "The previous one is back, the data is safe."}},
	"secrets": {
		{Ru: "Не открываются настройки хаба", En: "The settings of the hub do not open"},
		{Ru: "Их может открыть только тот же пользователь на том же компьютере. Верните папку на место или восстановите хаб из копии.", En: "Only the same person on the same computer can open them. Put the folder back or restore the hub from a copy."}},
	"place": {
		{Ru: "Не читается папка хаба", En: "The folder of the hub does not read"},
		{Ru: "Перезагрузите компьютер и попробуйте ещё раз. Не поможет — удалите хаб здесь и поднимите его из копии.", En: "Restart the computer and try again. If that does not help, delete the hub here and bring it back from a copy."}},
	"alone": {
		{Ru: "За хабом никто не присматривает", En: "Nobody looks after the hub"},
		{Ru: "Он работает, пока открыто приложение VPN Hub. Откройте его и попробуйте ещё раз.", En: "It runs while the app VPN Hub is open. Open it and try again."}},
	"taken": {
		{Ru: "На этом компьютере уже есть хаб", En: "There is a hub on this computer already"},
		{Ru: "Тот, что переезжает, займёт его место, вместе с серверами и ключами.", En: "The one that moves takes its place, with its servers and keys."}},
	"moved": {
		{Ru: "Хаб переехал", En: "The hub has moved"},
		{Ru: "Он работает на сервере. Двум хабам нельзя управлять одними серверами: они стирают ключи друг друга.", En: "It works on a server. Two hubs must not manage the same servers: they erase the keys of each other."}},
	"leaving": {
		{Ru: "Хаб сейчас переезжает", En: "The hub is moving now"},
		{Ru: "Дождитесь конца переезда или отмените его.", En: "Wait until it is over, or call it off."}},
	"elsewhere": {
		{Ru: "Хаб переезжает на другой сервер", En: "The hub is moving to another server"},
		{Ru: "Введите адрес того сервера, с которого начали, или отмените переезд.", En: "Enter the address of the server that you have begun with, or call the move off."}},
	"other": {
		{Ru: "На сервере не тот хаб", En: "That is not the hub that was sent"},
		{Ru: "Там не то, что отправил этот компьютер. Проверьте сервер ещё раз и продолжите переезд.", En: "The server has something else than this computer has sent. Check the server again and go on with the move."}},
	"lives_here": {
		{Ru: "Этот хаб есть на этом компьютере", En: "This hub is on this computer"},
		{Ru: "Двум одинаковым хабам нельзя работать вместе: они стирают ключи друг друга. Перенесите его отсюда или сначала удалите здесь.", En: "Two equal hubs must not work at the same time: they erase the keys of each other. Move it from here, or delete it here first."}},
	"works_there": {
		{Ru: "Хаб на сервере уже включён", En: "The hub on the server is on already"},
		{Ru: "Его включили в панели. Двум хабам нельзя управлять одними серверами: выключите тот, что на этом компьютере.", En: "Somebody has turned it on in its panel. Two hubs must not manage the same servers: turn the one on this computer off."}},
	"nowhere": {
		{Ru: "Возвращаться некуда", En: "There is nowhere to go back to"},
		{Ru: "Этот хаб появился на компьютере. Чтобы перенести его, выберите сервер.", En: "This hub was made on the computer. Choose a server to move it to."}},
	"login": {
		{Ru: "Нужен вход в панель", En: "The panel needs a login"},
		{Ru: "На этом компьютере хаб узнаёт вас сам, а на сервере понадобятся телефон и пароль. Придумайте их.", En: "On this computer the hub knows you by itself, a server will ask for a phone number and a password. Think of them."}},
	"busy": {
		{Ru: "Хаб сейчас ставит VPN", En: "The hub is installing a VPN now"},
		{Ru: "Подождите, пока он закончит, и попробуйте ещё раз.", En: "Wait until that is over and try again."}},
	"move": {
		{Ru: "Переезд не удался", En: "The move did not work"},
		{Ru: "Всё осталось как было. Попробуйте ещё раз.", En: "Everything is as it was. Try again."}},
	"copy": {
		{Ru: "Копия не сохранилась", En: "The copy was not saved"},
		{Ru: "Проверьте место на диске и попробуйте ещё раз.", En: "Check the room on the disk and try again."}},
	"copy_key": {
		{Ru: "Ключ восстановления не подошёл", En: "The recovery key does not fit"},
		{Ru: "Это строка VPNHUB_MASTER_KEY из файла .env на сервере с хабом. Её же показывали в конце установки.", En: "It is the line VPNHUB_MASTER_KEY of the file .env on the server with the hub. The end of the installation has shown it too."}},
	"copy_file": {
		{Ru: "Это не копия хаба", En: "This is not a copy of a hub"},
		{Ru: "Нужен файл с окончанием .vhb.", En: "A file that ends with .vhb is needed."}},
	"silent": {
		{Ru: "Хаб на сервере не отвечает", En: "The hub on the server does not answer"},
		{Ru: "Проверьте, открывается ли его панель, и попробуйте ещё раз.", En: "Check that its panel opens and try again."}},
	"old_hub": {
		{Ru: "Хаб на сервере этого ещё не умеет", En: "The hub on the server cannot do this yet"},
		{Ru: "Обновите его до 0.36 или новее и попробуйте ещё раз.", En: "Update it to 0.36 or later and try again."}},
	"not_ours": {
		{Ru: "Хаб больше не знает это устройство", En: "The hub does not know this device any more"},
		{Ru: "Подключите его к хабу заново.", En: "Connect it to the hub again."}},
	"refused": {
		{Ru: "Хаб отказал", En: "The hub refused"},
		{Ru: "Попробуйте ещё раз.", En: "Try again."}},
	"off": {
		{Ru: "Хаб выключен", En: "The hub is off"},
		{Ru: "Включите его и попробуйте ещё раз.", En: "Turn it on and try again."}},
}

// known is the trouble for the person, whatever has happened.
func known(err error, otherwise string) *setup.Trouble {
	if t := (*setup.Trouble)(nil); errors.As(err, &t) {
		return t
	}
	if full(err) {
		otherwise = "space"
	}
	return trouble(otherwise, err.Error())
}

func (h *Home) url(s settings) string { return fmt.Sprintf("http://127.0.0.1:%d", s.Port) }

// local talks to the hub: never through a proxy, and a redirect is an answer.
var local = &http.Client{
	Timeout:       5 * time.Minute, // a check of a server takes long
	Transport:     &http.Transport{Proxy: nil},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func readable(text string) string { return strings.TrimSpace(strings.ToValidUTF8(text, "?")) }
