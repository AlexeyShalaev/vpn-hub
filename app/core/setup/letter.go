package setup

import (
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Letter finds the access to a server in the letter of a hosting company, or in what was copied from its site. The panel
// does the same in frontend/src/lib/credentialParse.ts.
func Letter(text string) map[string]any {
	lines := strings.Split(strings.NewReplacer("\u00a0", " ", "\r\n", "\n", "\r", "\n").Replace(text), "\n")
	for i, one := range lines {
		lines[i] = strings.TrimSpace(bullet.ReplaceAllString(one, ""))
	}
	type found struct {
		value string
		score int
	}
	best := map[string]found{}
	panel := false // this part of the letter is about the account and not about the server
	for i, line := range lines {
		if line == "" {
			continue
		}
		label, value, split := cut(line)
		name := labelled(label)
		if name == "" || !split && len([]rune(line)) > 24 {
			if aboutPanel.MatchString(line) {
				panel = true
			} else if aboutServer.MatchString(line) {
				panel = false
			}
			continue
		}
		if value == "" { // on one of the next two lines
			for _, next := range lines[i+1 : min(i+3, len(lines))] {
				if next == "" {
					continue
				}
				if other, _, _ := cut(next); labelled(other) == "" {
					value = next
				}
				break
			}
		}
		value = tidy(value, name)
		if !fits[name](value) {
			continue
		}
		score := 1
		if name == "user" || name == "password" {
			if ofServer.MatchString(label) {
				score += 2
			}
			if panel || aboutPanel.MatchString(label) {
				score -= 2
			}
		}
		if before, ok := best[name]; !ok || score > before.score {
			best[name] = found{value, score}
		}
	}
	out := map[string]any{}
	if at := command.FindStringSubmatch(text); at != nil { // ssh root@203.0.113.7 -p 2222
		out["user"], out["host"] = at[1], at[2]
		if at[3] != "" {
			out["port"], _ = strconv.Atoi(at[3])
		}
	}
	for _, name := range []string{"host", "user", "password"} {
		if one, ok := best[name]; ok {
			out[name] = one.value
		}
	}
	if one, ok := best["port"]; ok {
		out["port"], _ = strconv.Atoi(one.value)
	}
	if out["host"] == nil {
		if i := slices.IndexFunc(numbers.FindAllString(text, -1), address); i >= 0 {
			out["host"] = numbers.FindAllString(text, -1)[i]
		} else if name, ok := best["name"]; ok {
			out["host"] = name.value
		}
	}
	return out
}

var (
	bullet      = regexp.MustCompile(`^[\s•*·—-]+\s*`)
	numbers     = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	command     = regexp.MustCompile(`\bssh\s+([\w.-]+)@([\w.-]+\w)(?:\s+-p\s*(\d{1,5}))?`)
	dash        = regexp.MustCompile(`^(.{1,48}?)\s+[—–-]\s+(.*)$`)
	brackets    = regexp.MustCompile(`\s*\([^)]*\)\s*$`)
	aboutPanel  = regexp.MustCompile(`(?i)панел|panel|биллинг|billing|ispmanager|vmmanager|личн\S+\s+кабинет|control|аккаунт|account|ftp|vnc`)
	aboutServer = regexp.MustCompile(`(?i)ssh|root|сервер|server`)
	ofServer    = aboutServer
	hostname    = regexp.MustCompile(`(?i)^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	username    = regexp.MustCompile(`(?i)^[a-z_][\w.@-]{0,63}$`)
)

var labels = []struct {
	name string
	like *regexp.Regexp
}{
	{"host", regexp.MustCompile(`(?i)^(ip(v4)?([\s-]*(адрес|address))?([\s-]*(сервера|server))?|(основной|главный|внешний|main|primary|dedicated|server|external)[\s-]*ip([\s-]*(адрес|address))?|(адрес|address)[\s-]*(сервера|server))$`)},
	{"name", regexp.MustCompile(`(?i)^(доменное имя|domain name|hostname|host\s*name|server\s*(host)?name|имя (хоста|сервера)|fqdn|домен|host|хост)$`)},
	{"user", regexp.MustCompile(`(?i)^(пользователь|имя пользователя|логин|username|login|user|(ssh|root)[\s-]*(пользователь|user|login|логин)|(пользователь|логин|login|user(name)?)\s*(ssh|root)|(логин|login|пользователь|username|user) (для|for) linux)$`)},
	{"password", regexp.MustCompile(`(?i)^(пароль|password|passwd|pass|(root|ssh|администратора?|admin)[\s-]*(пароль|password)|(пароль|password)[\s-]*(root|ssh|administrator|администратора?|суперпользователя)|(пароль|password) (от |для )?(пользователя|user)( \S+)?)$`)},
	{"port", regexp.MustCompile(`(?i)^(ssh[\s-]*)?(порт|port)(\s*(ssh|подключения))?$`)},
}

var fits = map[string]func(string) bool{
	"host":     address,
	"name":     func(v string) bool { return hostname.MatchString(v) && !address(v) },
	"user":     username.MatchString,
	"password": func(v string) bool { return len(v) >= 3 && !strings.ContainsAny(v, " \t") },
	"port":     func(v string) bool { n, err := strconv.Atoi(v); return err == nil && n >= 1 && n <= 65535 },
}

func address(v string) bool { at, err := netip.ParseAddr(v); return err == nil && at.Is4() }

// cut divides "Label: value" and "Label — value".
func cut(line string) (label, value string, split bool) {
	if before, after, ok := strings.Cut(line, ":"); ok && before != "" && len([]rune(before)) <= 48 && !strings.HasPrefix(after, "//") {
		return strings.TrimSpace(before), strings.TrimSpace(after), true
	}
	if parts := dash.FindStringSubmatch(line); parts != nil {
		return strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2]), true
	}
	return line, "", false
}

func labelled(label string) string {
	label = strings.Join(strings.Fields(brackets.ReplaceAllString(label, "")), " ")
	for _, one := range labels {
		if one.like.MatchString(label) {
			return one.name
		}
	}
	return ""
}

func tidy(value, name string) string {
	if name == "password" || name == "user" {
		value = brackets.ReplaceAllString(value, "")
	}
	return strings.TrimSpace(strings.TrimRight(strings.TrimLeft(strings.TrimSpace(value), `"'«`), `"'»,.;`))
}

// public: the address can be reached from the internet, and there are certificates for it.
var public = func(at netip.Addr) bool {
	shared := netip.MustParsePrefix("100.64.0.0/10")
	return at.Is4() && at.IsGlobalUnicast() && !at.IsPrivate() && !shared.Contains(at)
}
