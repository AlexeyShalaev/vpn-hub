package setup

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// What goes to the server. The files are those of deploy/: a server does not always reach GitHub, and this way it gets
// what was tried together with this app. A test keeps the copies equal.
//
//go:embed files server/work.sh server/finish.py
var parcel embed.FS

// Wish is what the person has chosen.
type Wish struct {
	Phone, Password string // of the first administrator
	Name            string // of the server, a country by default
	Provider        string
	Domain          string // empty: the panel lives at the address of the server
	Language        string
	Agreed          []string // the findings of the level "ask" that the person has said yes to
}

var (
	goodPhone      = regexp.MustCompile(`^\+?[0-9]{10,15}$`)
	goodPassword   = regexp.MustCompile(`^[^\s"'\\]{8,}$`)
	strongPassword = regexp.MustCompile(`^[!-~]{12,64}$`) // goes through a terminal and the rules of any system
	goodDomain     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	gaps           = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", "\u00a0", "")
)

func (w *Wish) check() error {
	w.Phone, w.Domain = gaps.Replace(w.Phone), strings.ToLower(strings.TrimSpace(w.Domain))
	switch {
	case !goodPhone.MatchString(w.Phone):
		return trouble("phone", "")
	case !goodPassword.MatchString(w.Password) || kinds(w.Password) < 2:
		return trouble("password", "")
	case w.Domain != "" && !goodDomain.MatchString(w.Domain):
		return trouble("domain", "")
	}
	return nil
}

// The hub wants two kinds of characters. These are its own rules (validate_password): with a password that they do not let
// through it would not start.
var characters = []*regexp.Regexp{
	regexp.MustCompile(`[a-zа-яё]`), regexp.MustCompile(`[A-ZА-ЯЁ]`), regexp.MustCompile(`\p{Nd}`), regexp.MustCompile(`[^\p{L}\p{N}_\s]`),
}

func kinds(password string) int {
	n := 0
	for _, kind := range characters {
		if kind.MatchString(password) {
			n++
		}
	}
	return n
}

// unix undoes what git does to the files where the app for Windows is built.
func unix(text []byte) string { return strings.ReplaceAll(string(text), "\r\n", "\n") }

const end = "VPNHUB_END"

// start hands the work over to the server.
func (l *line) start(ctx context.Context, f facts, w Wish) error {
	place := []string{"--ip", l.at.String()}
	if w.Domain != "" {
		place = []string{"--domain", w.Domain}
	}
	plan, err := l.plan(f, w)
	if err != nil {
		return err
	}
	files := file("plan", plan) + file("wish", strings.Join(append([]string{
		"login=" + quoted(l.access.User),
		fmt.Sprintf("ssh=%d", l.access.Port),
		fmt.Sprintf("port=%d", f.port()),
		"place=(" + place[0] + " " + quoted(place[1]) + ")",
		"mirror=" + quoted(f.mirror()),
		"free=" + quoted(servers[f["port80"]]), // the person has agreed, or it would not come to this
	}, more...), "\n")) + file("secret", "phone="+quoted(w.Phone)+"\npassword="+quoted(w.Password))
	return l.launch(ctx, hubFolder, files)
}

// plan is what finish.py does: which server the hub gets and what is installed there.
func (l *line) plan(f facts, w Wish) (string, error) {
	country := Countries[f["country"]]
	where := country.Ru
	group := "Семья"
	if w.Language != "ru" {
		where, group = country.En, "Family"
	}
	if where == "" {
		where = l.at.String()
	}
	if w.Name == "" {
		w.Name = where
	}
	plan, err := json.Marshal(map[string]any{
		"phone": w.Phone, "password": w.Password, "lang": w.Language, "group": group,
		"ip": l.at.String(), "port": l.access.Port, "name": w.Name, "location": where, "provider": w.Provider, "protos": f.protocols(),
	})
	return string(plan), err
}

// Folders on the server.
const (
	hubFolder = "/var/lib/vpnhub-setup"
	vpnFolder = "/var/lib/vpnhub-server" // there is nothing left of it in the end
)

// again goes on with what was wished the last time. The login of the panel is there until the hub knows it, and then only
// the certificate can be missing.
func (l *line) again(ctx context.Context) error {
	return l.launch(ctx, hubFolder, "if [ -f secret ]; then :; elif [ -f wish ]; then only=https; else echo nothing; exit; fi\n")
}

func file(name, text string) string {
	return fmt.Sprintf("cat >%s <<'%s'\n%s\n%s\n", quoted(name), end, strings.TrimSuffix(text, "\n"), end)
}

func (l *line) launch(ctx context.Context, folder, first string) error {
	var out strings.Builder
	out.WriteString("folder=" + folder + `
set -e
umask 077
mkdir -p $folder
cd $folder
if [ -f pid ] && grep -qs work.sh "/proc/$(cat pid)/cmdline"; then echo running; exit; fi
only=
` + first)
	if err := fs.WalkDir(parcel, ".", func(name string, one fs.DirEntry, err error) error {
		if err != nil || one.IsDir() {
			return err
		}
		text, err := parcel.ReadFile(name)
		out.WriteString(file(path.Base(name), unix(text)))
		return err
	}); err != nil {
		return err
	}
	out.WriteString(`rm -f seen
if [ -f steps ]; then mv -f steps before; fi
setsid nohup bash ./work.sh $only >log 2>&1 </dev/null &
echo $! >pid
echo started
`)
	said, err := l.script(ctx, out.String())
	if err != nil {
		return err
	}
	switch said = last(said); said {
	case "started":
		return nil
	case "running", "nothing":
		return trouble(said, "")
	}
	return trouble("unknown", said)
}

// more lines for the wish, for the trial with a certificate service of its own.
var more []string
