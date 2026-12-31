// Package cli is the command line of the app. It is a thin client of the same service that the window uses and
// keeps nothing itself. What it prints with --json is described in docs/member/terminal.md and may only grow.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/AlexeyShalaev/vpn-hub/app/core/desktop/client"
)

// The exit codes.
const (
	fine    = 0
	failed  = 1
	misused = 2
	notOn   = 3 // only of "status"
)

// IO is what the command gets from the terminal.
type IO struct {
	In              io.Reader
	Out, Err        io.Writer
	Env             func(string) string
	Environ         func() []string
	Language        string // of the system: "ru", or anything else for English
	Reads, Terminal bool   // a person answers questions; a person reads the output
	Color           bool
	Secret          func() (string, error) // reads a password without showing it
}

// problem is an error with a text for the person. The id is for scripts.
type problem struct {
	exit     int
	id, text string
}

func (p *problem) Error() string { return p.text }

type command struct {
	name, args string
	flags      []string // besides --json and --help
	about      [2]string
	more       [2]string
	examples   []string
	run        func(c *cli, args []string) error
}

type cli struct {
	IO
	version string
	json    bool
	flags   map[string]string
	link    client.Link
	draft   *draft // while a plan is made
	exit    int
}

// The flags, and whether a value follows.
var flags = map[string]bool{"--json": false, "--help": false, "--yes": false, "--follow": false, "--timeout": true, "--code": true, "--name": true, "--servers": true, "--to": true, "--protocol": true, "--app": true, "--about": true, "--read-only": false, "--chat": false, "--only": true, "--check": false, "--key": true, "--phone": true, "--domain": true, "--pay": true, "--copy": true}

var short = map[string]string{"-h": "--help", "-y": "--yes", "-f": "--follow"}

// Run does what the arguments say and gives the exit code.
func Run(args []string, version string, io IO) int {
	c := &cli{IO: io, version: version, flags: map[string]string{}}
	defer c.link.Close() // the helper of the window goes on after this
	if len(args) > 0 && args[0] == "__complete" {
		c.complete(args[1:])
		return fine
	}
	c.json = slices.Contains(beforeCommand(args), "--json") // also for a mistake in the other arguments
	err := c.start(args)
	if err == nil {
		return c.exit
	}
	told := c.told(err)
	if c.json {
		_ = c.print(map[string]any{"error": map[string]string{"code": told.id, "message": told.text}})
	} else {
		fmt.Fprintln(c.Err, "vpnhub: "+told.text)
	}
	return told.exit
}

// beforeCommand cuts off the command of "run" with its own flags.
func beforeCommand(args []string) []string {
	run := slices.Index(args, "run")
	if run < 0 || slices.ContainsFunc(args[:run], func(a string) bool { return !strings.HasPrefix(a, "-") }) {
		return args
	}
	for i, arg := range args[run+1:] {
		if arg == "--" || !strings.HasPrefix(arg, "-") {
			return args[:run+1+i]
		}
	}
	return args
}

func (c *cli) start(args []string) error {
	rest := []string{}
	own := beforeCommand(args)
	for i := 0; i < len(own); i++ {
		name, value, given := strings.Cut(own[i], "=")
		if full, ok := short[name]; ok {
			name = full
		}
		if !strings.HasPrefix(name, "-") || name == "-" {
			rest = append(rest, own[i])
			continue
		}
		takes, known := flags[name]
		if name == "--version" {
			rest = append(rest, "version")
			continue
		}
		if !known || given && !takes {
			return c.misused(c.tr("нет такого параметра: ", "no such option: ") + own[i])
		}
		if takes && !given {
			if i++; i == len(own) {
				return c.misused(c.tr("после "+name+" нужно значение", name+" needs a value"))
			}
			value = own[i]
		}
		c.flags[name] = value
	}
	name := "status"
	if len(rest) > 0 {
		name, rest = rest[0], rest[1:]
	}
	i := slices.IndexFunc(commands(), func(one command) bool { return one.name == name })
	if i < 0 {
		return c.misused(c.tr("нет такой команды: ", "no such command: ") + name + ". " + c.tr("Все команды: ", "All commands: ") + "vpnhub help")
	}
	chosen := commands()[i]
	if c.has("--help") {
		if name == "status" && len(own) == 1 {
			return c.help(nil)
		}
		return c.help([]string{name})
	}
	for flag := range c.flags {
		if flag != "--json" && !slices.Contains(chosen.flags, flag) {
			return c.misused(c.tr("у команды "+name+" нет параметра "+flag, name+" has no option "+flag))
		}
	}
	if name == "run" {
		rest = args[len(own):]
		if len(rest) > 0 && rest[0] == "--" {
			rest = rest[1:]
		}
	}
	return chosen.run(c, rest)
}

func (c *cli) has(flag string) bool { _, ok := c.flags[flag]; return ok }

func (c *cli) limit(usual time.Duration) (time.Duration, error) {
	text, given := c.flags["--timeout"]
	if !given {
		return usual, nil
	}
	seconds, err := strconv.Atoi(strings.TrimSuffix(text, "s"))
	if err != nil || seconds < 1 {
		return 0, c.misused(c.tr("--timeout — это число секунд, например --timeout 60", "--timeout is a number of seconds, such as --timeout 60"))
	}
	return time.Duration(seconds) * time.Second, nil
}

// --- what the person sees ---

func (c *cli) tr(ru, en string) string {
	if c.Language == "ru" {
		return ru
	}
	return en
}

func (c *cli) misused(text string) error { return &problem{misused, "usage", text} }

func (c *cli) failed(id, ru, en string) error { return &problem{failed, id, c.tr(ru, en)} }

func (c *cli) noService(err error) *problem {
	if errors.Is(err, fs.ErrPermission) {
		if runtime.GOOS == "windows" {
			return &problem{failed, "not_allowed", c.tr(
				"Windows не пускает к службе VPN Hub тех, кто вошёл по сети, например по SSH. Откройте терминал на самом компьютере",
				"Windows does not let people who came over the network, by SSH for example, use the VPN Hub service. Open a terminal on the computer itself")}
		}
		return &problem{failed, "not_allowed", c.tr(
			"у этой учётной записи нет доступа к службе VPN Hub. Войдите как обычный пользователь",
			"this account may not use the VPN Hub service. Sign in as an ordinary person")}
	}
	text := map[string][2]string{
		"darwin": {
			"Подождите минуту. Не помогло — откройте «Системные настройки» → «Основные» → «Объекты входа» и проверьте, что vpn-hub-service включён",
			"Wait a minute. If that does not help, open System Settings → General → Login Items and check that vpn-hub-service is on"},
		"linux": {
			"Посмотрите, что с ней: systemctl status vpn-hub. Служебным учётным записям (номер меньше 1000) она не отвечает",
			"See what is wrong: systemctl status vpn-hub. It does not answer the accounts of services (with a number below 1000)"},
		"windows": {
			"Подождите минуту. Не помогло — перезагрузите компьютер или установите приложение заново",
			"Wait a minute. If that does not help, restart the computer or install the app again"},
	}[runtime.GOOS]
	// the command line may not see whether the service has closed the internet
	open := map[string]string{
		"darwin": "sudo /Library/PrivilegedHelperTools/vpn-hub-service open",
		"linux":  "sudo /opt/vpn-hub/vpnhub-service open",
	}[runtime.GOOS]
	way := c.tr("Если пропал интернет, откройте его: ", "If there is no internet, open it: ") + open
	if runtime.GOOS == "windows" {
		way = c.tr("Если пропал интернет, откройте его в «Терминале (администратор)»: ", "If there is no internet, open it in Terminal (Admin): ") +
			`& "$env:ProgramFiles\VPN Hub\vpnhub-service.exe" open`
	}
	return &problem{failed, "no_service", c.tr("служба VPN Hub не отвечает. "+text[0], "the VPN Hub service does not answer. "+text[1]) + ". " + way}
}

func (c *cli) say(text string) {
	if !c.json {
		fmt.Fprintln(c.Out, text)
	}
}

// note is for somebody who waits; a script does not need it.
func (c *cli) note(text string) {
	if !c.json && c.Terminal {
		fmt.Fprintln(c.Err, text)
	}
}

func (c *cli) print(value any) error {
	var text strings.Builder
	out := json.NewEncoder(&text)
	out.SetEscapeHTML(false)
	if err := out.Encode(value); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		_, err := io.WriteString(c.Out, text.String())
		return err
	}
	// PowerShell reads what comes from a program in the old alphabet of the system
	var plain strings.Builder
	for _, sign := range text.String() {
		switch {
		case sign < 0x80:
			plain.WriteRune(sign)
		case sign > 0xffff:
			fmt.Fprintf(&plain, `\u%04x\u%04x`, 0xd800+(sign-0x10000)>>10, 0xdc00+(sign-0x10000)&0x3ff)
		default:
			fmt.Fprintf(&plain, `\u%04x`, sign)
		}
	}
	_, err := io.WriteString(c.Out, plain.String())
	return err
}

// table is for people; a program gets the same columns with a tab between them and no heading.
func (c *cli) table(head []string, rows [][]string) {
	if !c.Terminal {
		for _, row := range rows {
			fmt.Fprintln(c.Out, strings.Join(row, "\t"))
		}
		return
	}
	wide := make([]int, len(head))
	for _, row := range append([][]string{head}, rows...) {
		for i, cell := range row {
			wide[i] = max(wide[i], len([]rune(cell)))
		}
	}
	line := func(row []string) string {
		var text strings.Builder
		for i, cell := range row {
			text.WriteString(cell + strings.Repeat(" ", wide[i]-len([]rune(cell))+2))
		}
		return strings.TrimRight(text.String(), " ")
	}
	fmt.Fprintln(c.Out, c.paint(grey, line(head)))
	for _, row := range rows {
		fmt.Fprintln(c.Out, line(row))
	}
}

const (
	green  = "32"
	yellow = "33"
	grey   = "90"
)

func (c *cli) paint(color, text string) string {
	if !c.Color {
		return text
	}
	return "\x1b[" + color + "m" + text + "\x1b[0m"
}

// asks is false without a person who could answer.
func (c *cli) asks(question string) bool {
	fmt.Fprint(c.Err, question+" "+c.tr("[д/Н] ", "[y/N] "))
	switch strings.ToLower(c.answer()) {
	case "y", "yes", "д", "да":
		return true
	}
	return false
}

// answer reads one line, byte by byte: the rest belongs to the next question.
func (c *cli) answer() string {
	line, one := []byte{}, make([]byte, 1)
	for {
		n, err := c.In.Read(one)
		if n == 0 || one[0] == '\n' || err != nil && n == 0 {
			return strings.TrimSpace(string(line))
		}
		line = append(line, one[0])
	}
}
