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
				"порт %d занят другой программой. Выберите другой в окне: «Настройки» → «Тонкая настройка» → «Прокси для программ»",
				"another program holds the port %d. Choose another one in the window: Settings → Fine tuning → Proxy for programs"), a.Proxy.Port)}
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
		c.note(c.tr("Нужен «Прокси для программ»: вход в VPN с паролем, который виден только на этом компьютере. Он останется включённым, выключить его можно в тонкой настройке.",
			`The "Proxy for programs" is needed: a way into the VPN with a password, only on this computer. It stays on, the fine tuning turns it off.`))
		if !c.asks(c.tr("Включить?", "Turn it on?")) {
			return c.failed("refused", "команда не запущена", "the command was not started")
		}
	}
	err := c.change(func(state map[string]any) {
		proxy, _ := state["proxy"].(map[string]any)
		if proxy == nil {
			proxy = map[string]any{}
		}
		if password, _ := proxy["password"].(string); password == "" {
			proxy["password"] = rand.Text()[:20]
		}
		if proxy["port"] == nil {
			proxy["port"] = usualPort
		}
		proxy["on"] = true
		state["proxy"] = proxy
	})
	if err != nil {
		return err
	}
	if err := c.again(); err != nil {
		return err
	}
	a.Core.Proxy = "" // what was loaded is old
	return nil
}
