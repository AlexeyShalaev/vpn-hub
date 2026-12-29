package cli

import (
	"crypto/rand"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const usualPort = 11080 // the same as in lib/model.dart

// through runs a command with the "proxy for programs" of the app in its environment, see core/door.go.
func (c *cli) through(args []string) error {
	if len(args) == 0 {
		return c.misused(c.tr("какую команду? Например: vpnhub run -- git clone https://…", "which command? For example: vpnhub run -- git clone https://…"))
	}
	path, err := exec.LookPath(args[0])
	if err != nil {
		return c.failed("no_command", "нет такой программы: "+args[0], "no such program: "+args[0])
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	if now := c.view(a); now.state == "off" {
		text := now.text
		if now.problem == "" {
			text += c.tr(". Сначала включите его: vpnhub on", ". Turn it on first: vpnhub on")
		}
		return &problem{failed, "not_working", text}
	}
	if a, err = c.waitWorking(20 * time.Second); err != nil { // it may be on its way
		return err
	}
	if !a.Proxy.On {
		if err := c.openProxy(a); err != nil {
			return err
		}
	}
	for started := time.Now(); a.Core.Proxy != "open"; time.Sleep(300 * time.Millisecond) {
		if a, err = c.load(); err != nil {
			return err
		}
		if a.Core.Proxy == "busy" || time.Since(started) > 15*time.Second {
			return &problem{failed, "proxy_busy", fmt.Sprintf(c.tr(
				"порт %d занят другой программой. Выберите другой, например: vpnhub settings proxy-port 11081",
				"another program holds the port %d. Choose another one, for example: vpnhub settings proxy-port 11081"), a.Proxy.Port)}
		}
	}
	return c.replace(path, args, proxyEnv(c.Environ(), a.Proxy.Port, a.Proxy.Password))
}

func proxyEnv(env []string, port int, password string) []string {
	ours := []string{"http_proxy", "https_proxy", "all_proxy"}
	env = slices.DeleteFunc(slices.Clone(env), func(one string) bool {
		name, _, _ := strings.Cut(one, "=")
		return slices.Contains(ours, strings.ToLower(name))
	})
	address := fmt.Sprintf("http://vpnhub:%s@127.0.0.1:%d", password, port)
	for _, name := range ours { // programs do not agree about the letters
		env = append(env, name+"="+address, strings.ToUpper(name)+"="+address)
	}
	return env
}

// openProxy turns the proxy on. It is a setting of the app and stays, so the person has to agree.
func (c *cli) openProxy(a *app) error {
	if !c.has("--yes") {
		if !c.Reads {
			return c.misused(c.tr("нужен «Прокси для программ», а он выключен. Добавьте --yes, чтобы включить его", `the "Proxy for programs" is needed, and it is off. Add --yes to turn it on`))
		}
		c.note(c.tr("Нужен «Прокси для программ»: вход в VPN с паролем, который виден только на этом компьютере. Он останется включённым. Выключить его: vpnhub settings proxy off",
			`The "Proxy for programs" is needed: a way into the VPN with a password, only on this computer. It stays on. To turn it off: vpnhub settings proxy off`))
		if !c.asks(c.tr("Включить?", "Turn it on?")) {
			return c.failed("refused", "команда не запущена", "the command was not started")
		}
	}
	err := c.change(func(state map[string]any) { proxyIn(state)["on"] = true })
	if err != nil {
		return err
	}
	if err := c.again(); err != nil {
		return err
	}
	a.Core.Proxy = "" // what was loaded is old
	return nil
}

func proxyCommand() command {
	return command{
		name: "proxy", args: "[on|off|new-password]", about: [2]string{"прокси для программ на этом компьютере", "the proxy for programs on this computer"},
		more: [2]string{
			"Программа, которая ходит через него, всегда попадает в VPN. Пароль терминал не показывает, он виден в окне: «Подключение» → «Прокси для программ». Командам пароль передаёт vpnhub run.",
			"A program that uses it is always in the VPN. The terminal does not show the password, the window does: Connection → Proxy for programs. vpnhub run hands it to a command."},
		examples: []string{"vpnhub proxy", "vpnhub proxy on", "vpnhub proxy new-password"}, run: (*cli).proxy,
	}
}

func (c *cli) proxy(args []string) error {
	if len(args) > 0 {
		if err := c.nothingMore(args[1:]); err != nil {
			return err
		}
		if !slices.Contains([]string{yes, no, "new-password"}, args[0]) {
			return c.misused(c.tr("нужно on, off или new-password", "on, off or new-password is needed"))
		}
		err := c.edit(again, func(state map[string]any) {
			proxy := proxyIn(state)
			if args[0] == "new-password" {
				proxy["password"] = rand.Text()[:20]
			} else {
				proxy["on"] = args[0] == yes
			}
		})
		if err != nil {
			return err
		}
	}
	a, err := c.load()
	if err != nil {
		return err
	}
	port := a.Proxy.Port
	if port == 0 {
		port = usualPort
	}
	address := fmt.Sprintf("127.0.0.1:%d", port)
	if c.json {
		var state *string // open, busy
		if a.Core.Proxy != "" {
			state = &a.Core.Proxy
		}
		return c.print(map[string]any{"on": a.Proxy.On, "address": address, "user": "vpnhub", "state": state})
	}
	switch {
	case !a.Proxy.On:
		c.say(c.tr("Прокси для программ выключен", "The proxy for programs is off"))
	case a.Core.Proxy == "busy":
		c.say(address + c.tr(": порт занят другой программой. Выберите другой: vpnhub settings proxy-port 11081", ": another program holds the port. Choose another one: vpnhub settings proxy-port 11081"))
	default:
		c.say(address + c.tr(", имя vpnhub, пароль виден в окне", ", the name is vpnhub, the password is in the window"))
	}
	return nil
}
