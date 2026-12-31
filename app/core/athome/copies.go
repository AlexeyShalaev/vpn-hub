package athome

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/setup"
	"golang.org/x/crypto/scrypt"
)

// A computer keeps copies of hubs on servers: one a day, the last fourteen. They are closed with the recovery key of the
// hub, that this computer does not know. They lie beside the hub of this computer and not inside: that one may be deleted.

const keepCopies = 14

// Tests make them shorter.
var (
	copyEvery = 22 * time.Hour // a computer is turned on at about the same time each day
	copyAgain = time.Hour      // after a failure
	copyLook  = 10 * time.Minute
)

// Remote is a hub on a server that this device is connected to.
type Remote struct {
	ID    string `json:"id"` // among the hubs of the app
	Name  string `json:"name"`
	URL   string `json:"url"`
	Token string `json:"token"`
}

// folder is a name that a person recognises: hub.example.com or hub.example.com_8443.
func (r Remote) folder() string {
	at, err := url.Parse(r.URL)
	if err != nil || at.Hostname() == "" {
		return "hub"
	}
	name := strings.ReplaceAll(at.Hostname(), ":", "_")
	if port := at.Port(); port != "" {
		name += "_" + port
	}
	return name
}

// Remotes are the hubs in the choices of the person, as the service of the VPN keeps them.
func Remotes(state string) []Remote {
	var all struct{ Hubs []Remote }
	_ = json.Unmarshal([]byte(state), &all)
	return all.Hubs
}

func (r Remote) here() bool { return strings.HasPrefix(r.URL, "http://127.0.0.1:") }

// Kept is a hub whose copies are taken every day.
type Kept struct {
	Name    string         `json:"name"`
	Folder  string         `json:"folder"`
	At      int64          `json:"at,omitempty"` // of the last copy
	Trouble *setup.Trouble `json:"trouble,omitempty"`

	Language string `json:"language"` // of the words of the hub
}

// File is one copy on this computer.
type File struct {
	Path string `json:"path"`
	Hub  string `json:"hub"` // its folder
	At   int64  `json:"at"`
	Size int64  `json:"size"`
}

// Copies is what the window shows.
type Copies struct {
	Folder string          `json:"folder"`
	Hubs   map[string]Kept `json:"hubs"` // by the id in the app
	Files  []File          `json:"files"`
}

func (h *Home) copies() string { return filepath.Join(filepath.Dir(h.Dir), "Copies") }

func (h *Home) kept() map[string]Kept {
	out := map[string]Kept{}
	if text, err := os.ReadFile(filepath.Join(h.copies(), "list.json")); err == nil {
		_ = json.Unmarshal(text, &out)
	}
	return out
}

// keeps changes the list of the hubs.
func (h *Home) keeps(change func(map[string]Kept)) error {
	h.listing.Lock()
	defer h.listing.Unlock()
	list := h.kept()
	change(list)
	text, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return replace(filepath.Join(h.copies(), "list.json"), text)
}

func (h *Home) files(folder string) []File {
	out := []File{}
	names, _ := filepath.Glob(filepath.Join(h.copies(), folder, "*.vhb"))
	for _, name := range names {
		if info, err := os.Stat(name); err == nil {
			out = append(out, File{Path: name, Hub: filepath.Base(filepath.Dir(name)), At: info.ModTime().Unix(), Size: info.Size()})
		}
	}
	slices.SortStableFunc(out, func(a, b File) int { return int(b.At - a.At) })
	return out
}

// allow makes the hub give its copies to this device, and takes the first one.
func (h *Home) allow(ctx context.Context, r Remote, password, language string) error {
	body, err := json.Marshal(map[string]string{"password": password})
	if err != nil {
		return err
	}
	if _, err := r.call(ctx, http.MethodPut, "/client/copies", body, "", language); err != nil {
		return err
	}
	if err := h.keeps(func(list map[string]Kept) { list[r.ID] = Kept{Name: r.Name, Folder: r.folder(), Language: language} }); err != nil {
		return known(err, "copy")
	}
	return h.take(ctx, r, language)
}

// forbid stops it. The copies that are here stay, and a hub that does not answer now hears it from its administrator.
func (h *Home) forbid(ctx context.Context, r Remote, language string) error {
	ctx, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	_, _ = r.call(ctx, http.MethodDelete, "/client/copies", nil, "", language)
	return h.keeps(func(list map[string]Kept) { delete(list, r.ID) })
}

// take gets a copy now.
func (h *Home) take(ctx context.Context, r Remote, language string) error {
	data, err := r.call(ctx, http.MethodGet, "/client/copies", nil, "", language)
	if err == nil && !isCopy(data) {
		err = trouble("copy_file", "")
	}
	if err == nil {
		err = h.lay(r.folder(), data)
	}
	bad := (*setup.Trouble)(nil)
	if err != nil {
		bad = known(err, "copy")
	}
	saved := h.keeps(func(list map[string]Kept) {
		one, ok := list[r.ID]
		if !ok {
			return // turned off meanwhile
		}
		one.Name, one.Folder, one.Trouble = r.Name, r.folder(), bad
		if bad == nil {
			one.At = time.Now().Unix()
		}
		list[r.ID] = one
	})
	if bad != nil {
		return bad
	}
	return saved
}

// lay puts a copy into the folder of its hub and throws the oldest ones away.
func (h *Home) lay(folder string, data []byte) error {
	name := filepath.Join(h.copies(), folder, time.Now().Format(time.DateOnly)+".vhb")
	if err := replace(name, data); err != nil {
		return err
	}
	for _, old := range h.files(folder)[min(keepCopies, len(h.files(folder))):] {
		_ = os.Remove(old.Path)
	}
	return nil
}

// Daily takes the copies while the program that calls it runs. hubs tells which hubs this device has now: their addresses
// and keys are nobody's business here.
func (h *Home) Daily(ctx context.Context, hubs func() []Remote) {
	tried := map[string]time.Time{}
	for ctx.Err() == nil {
		h.daily(ctx, hubs, tried)
		pause(ctx, copyLook)
	}
}

func (h *Home) daily(ctx context.Context, hubs func() []Remote, tried map[string]time.Time) {
	list, due := h.kept(), []string{}
	for id, one := range list {
		if time.Since(time.Unix(one.At, 0)) > copyEvery && time.Since(tried[id]) > copyAgain {
			due = append(due, id)
		}
	}
	if len(due) == 0 {
		return
	}
	for _, r := range hubs() {
		if slices.Contains(due, r.ID) && !r.here() && ctx.Err() == nil {
			tried[r.ID] = time.Now()
			_ = h.take(ctx, r, list[r.ID].Language) // the list tells of the trouble
		}
	}
}

// ── the file ──

// VHB1, 16 bytes of salt, 12 of a nonce and what is closed with AES, see services/backups.py.
const (
	copyMagic = "VHB1"
	copyHead  = len(copyMagic) + 16 + 12
)

func isCopy(data []byte) bool {
	return len(data) > copyHead && strings.HasPrefix(string(data[:len(copyMagic)]), copyMagic)
}

// opens tells whether the recovery key fits the copy, and which version of the hub has made it.
func opens(data []byte, key string) (version string, err error) {
	text, err := unpacked(data, key)
	if err != nil {
		return "", err
	}
	first := make([]byte, 300) // {"format":2,"app_version":"0.36.0","alembic_revision":"…"}
	n, _ := io.ReadFull(text, first)
	line, _, _ := bytes.Cut(first[:n], []byte("\n"))
	var head struct {
		Version string `json:"app_version"`
	}
	_ = json.Unmarshal(line, &head)
	return head.Version, nil
}

// nameless tells whether the owner of the hub in a copy has no login yet.
func nameless(data []byte, key string) bool {
	text, err := unpacked(data, key)
	if err != nil {
		return false
	}
	phones := map[any]any{}
	for lines := json.NewDecoder(text); ; {
		var part struct {
			Table string
			Rows  []map[string]any
		}
		if lines.Decode(&part) != nil {
			return false
		}
		for _, row := range part.Rows {
			switch part.Table {
			case "users":
				phones[row["id"]] = row["phone"]
			case "admins":
				return phones[row["user_id"]] == ""
			}
		}
	}
}

func unpacked(data []byte, key string) (io.Reader, error) {
	if !isCopy(data) {
		return nil, trouble("copy_file", "")
	}
	phrase, err := hkdf.Key(sha256.New, []byte(key), nil, "vpnhub/backup/v1", 32)
	if err != nil {
		return nil, err
	}
	text, err := decrypt(data, hex.EncodeToString(phrase))
	if err != nil {
		if text, err = decrypt(data, key); err != nil { // old hubs had a key only for the copies
			return nil, trouble("copy_key", "")
		}
	}
	open, err := gzip.NewReader(bytes.NewReader(text))
	if err != nil {
		return nil, trouble("copy_file", "")
	}
	return open, nil
}

func decrypt(data []byte, phrase string) ([]byte, error) {
	secret, err := scrypt.Key([]byte(phrase), data[len(copyMagic):len(copyMagic)+16], 1<<14, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, err
	}
	closed, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return closed.Open(nil, data[len(copyMagic)+16:copyHead], data[copyHead:], []byte(copyMagic))
}

// ── the hub on the server ──

const longestCopy = 512 << 20

var web = &http.Client{
	Timeout:       10 * time.Minute, // a big copy over a slow line
	Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 3 * time.Minute},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// call sends a request to the hub in the name of this device.
func (r Remote) call(ctx context.Context, method, path string, body []byte, kind, language string) ([]byte, error) {
	ask, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(r.URL, "/")+"/api/v1"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if kind == "" {
		kind = "application/json"
	}
	ask.Header = http.Header{
		"Content-Type": {kind}, "Authorization": {"Bearer " + r.Token}, "X-Requested-With": {"vpnhub-app"}, "Accept-Language": {language},
	}
	answer, err := web.Do(ask)
	if err != nil {
		return nil, trouble("silent", "") // the text of the error has the address
	}
	defer answer.Body.Close()
	said, err := io.ReadAll(io.LimitReader(answer.Body, longestCopy))
	switch code := answer.StatusCode; {
	case err != nil:
		return nil, trouble("silent", "")
	case code >= 500: // of the hub, or of a proxy that has not waited for it
		return nil, trouble("silent", fmt.Sprintf("HTTP %d", code))
	case code < 300:
		return said, nil
	case code == http.StatusNotFound || code == http.StatusMethodNotAllowed:
		return nil, trouble("old_hub", "")
	case code == http.StatusUnauthorized:
		return nil, trouble("not_ours", "")
	default:
		return nil, refusal(said)
	}
}

// refusal has the words of the hub, that come in the language of the person.
func refusal(said []byte) *setup.Trouble {
	var words struct{ Message string }
	out := trouble("refused", "")
	if json.Unmarshal(said, &words) == nil && words.Message != "" {
		out.Text = setup.Words{Ru: words.Message, En: words.Message}
	}
	return out
}
