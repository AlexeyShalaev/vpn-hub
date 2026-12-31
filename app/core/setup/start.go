package setup

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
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

// kinds of characters, the hub wants two of them.
func kinds(password string) int {
	n := 0
	for _, kind := range []func(rune) bool{unicode.IsLower, unicode.IsUpper, unicode.IsDigit, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }} {
		if strings.ContainsFunc(password, kind) {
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
	if err != nil {
		return err
	}
	var free string
	if holder := servers[f["port80"]]; holder != "" && slices.Contains(w.Agreed, "port80") {
		free = holder
	}
	var out strings.Builder
	file := func(name, text string) {
		fmt.Fprintf(&out, "cat >%s <<'%s'\n%s\n%s\n", quoted(name), end, strings.TrimSuffix(text, "\n"), end)
	}
	out.WriteString(`set -e
umask 077
mkdir -p /var/lib/vpnhub-setup
cd /var/lib/vpnhub-setup
if [ -f pid ] && grep -qs work.sh "/proc/$(cat pid)/cmdline"; then
  echo started
else
`)
	if err := fs.WalkDir(parcel, ".", func(name string, one fs.DirEntry, err error) error {
		if err != nil || one.IsDir() {
			return err
		}
		text, err := parcel.ReadFile(name)
		file(path.Base(name), unix(text))
		return err
	}); err != nil {
		return err
	}
	file("plan", string(plan))
	file("wish", strings.Join(append([]string{
		"login=" + quoted(l.access.User),
		fmt.Sprintf("ssh=%d", l.access.Port),
		fmt.Sprintf("port=%d", f.port()),
		"place=(" + place[0] + " " + quoted(place[1]) + ")",
		"phone=" + quoted(w.Phone),
		"password=" + quoted(w.Password),
		"mirror=" + quoted(f.mirror()),
		"free=" + quoted(free),
	}, more...), "\n"))
	out.WriteString(`rm -f steps
setsid nohup bash ./work.sh >log 2>&1 </dev/null &
echo $! >pid
echo started
fi
`)
	said, err := l.script(ctx, out.String())
	if err != nil {
		return err
	}
	if last(said) != "started" {
		return trouble("unknown", last(said))
	}
	return nil
}

// more lines for the wish, for the trial with a certificate service of its own.
var more []string
