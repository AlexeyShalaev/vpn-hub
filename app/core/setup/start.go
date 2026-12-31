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
func (l *line) start(ctx context.Context, f facts, w Wish, c *Copy) error {
	first, err := l.wish(f, w, c)
	if err != nil {
		return err
	}
	return l.launch(ctx, hubFolder, first)
}

// wish writes down what the person wants, for work.sh and finish.py.
func (l *line) wish(f facts, w Wish, c *Copy) (string, error) {
	place := []string{"--ip", l.at.String()}
	if w.Domain != "" {
		place = []string{"--domain", w.Domain}
	}
	// two hubs with one key would take each other for themselves
	do, master := l.plan(f, w), "master="
	first := "if [ -f moving ] && [ -f /root/vpn-hub/.env ]; then echo another; exit; fi\nrm -f moving copy copy.new restored\n"
	if c != nil {
		do["master"], do["login"] = c.Master, w.Phone != nobody
		master = "master=" + quoted(c.Master)
		// the same hub from an earlier copy may be here: its move was called off, and what has changed since then is not in it
		first = "if " + others(c.Master) + "then rm -f copy.new; echo another; exit; fi\n" +
			"if [ -f restored ] && [ \"$(cat restored)\" != " + c.Name() + " ]; then\n" +
			"if [ -f seen ] && [ -f /root/vpn-hub/.env ]; then rm -f copy.new; echo another; exit; fi\n" + takeAway + "rm -f restored\nfi\n" +
			"echo " + c.Name() + " >moving\nmv -f copy.new copy\n"
	}
	plan, err := json.Marshal(do)
	if err != nil {
		return "", err
	}
	files := file("plan", string(plan)) + file("wish", strings.Join(append([]string{
		"login=" + quoted(l.access.User),
		fmt.Sprintf("ssh=%d", l.access.Port),
		fmt.Sprintf("port=%d", f.port()),
		"place=(" + place[0] + " " + quoted(place[1]) + ")", master,
		"mirror=" + quoted(f.mirror()),
		"free=" + quoted(servers[f["port80"]]), // the person has agreed, or it would not come to this
	}, more...), "\n")) + file("secret", "phone="+quoted(w.Phone)+"\npassword="+quoted(w.Password))
	if c != nil { // the data is there, and what is left goes on as with "again"
		files = "if [ -f restored ] && [ -f /root/vpn-hub/.env ]; then rm -f copy; [ -f secret ] || only=https\nelse rm -f restored\n" + files + "fi\n"
	}
	return first + files, nil
}

// plan is what finish.py does: which server the hub gets and what is installed there.
func (l *line) plan(f facts, w Wish) map[string]any {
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
	return map[string]any{
		"phone": w.Phone, "password": w.Password, "lang": w.Language, "group": group,
		"ip": l.at.String(), "port": l.access.Port, "name": w.Name, "location": where, "provider": w.Provider, "protos": f.protocols(),
	}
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
	said, err := l.script(ctx, launch(folder, first))
	if err != nil {
		return err
	}
	switch said = last(said); said {
	case "started":
		return nil
	case "running", "nothing", "another":
		return trouble(said, "")
	}
	return trouble("unknown", said)
}

func launch(folder, first string) string {
	var out strings.Builder
	out.WriteString("folder=" + folder + `
set -e
umask 077
mkdir -p $folder
cd $folder
if [ -f pid ] && grep -qs work.sh "/proc/$(cat pid)/cmdline"; then echo running; exit; fi
only=
` + first)
	_ = fs.WalkDir(parcel, ".", func(name string, one fs.DirEntry, err error) error { // inside this program: never fails
		if err != nil || one.IsDir() {
			return err
		}
		text, err := parcel.ReadFile(name)
		out.WriteString(file(path.Base(name), unix(text)))
		return err
	})
	out.WriteString(`rm -f seen
if [ -f steps ]; then mv -f steps before; fi
setsid nohup bash ./work.sh $only >log 2>&1 </dev/null &
echo $! >pid
echo started
`)
	return out.String()
}

// more lines for the wish, for the trial with a certificate service of its own.
var more []string
