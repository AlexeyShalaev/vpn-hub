package core

import (
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/metacubex/mihomo/common/yaml"
)

// Whoever sells a VPN or runs a server for friends gives a link to a list of servers, a subscription. Each server of it
// that the person wants is a file of their own, see own.go. The list is loaded again now and then, because the keys in it
// change.

const (
	mostOwn       = 300 // servers of one list
	longestItem   = 40
	mostRedirects = 5
)

// ownList is a list of servers for the interface.
type ownList struct {
	Title   string    `json:"title"`
	List    []Own     `json:"list"`
	Skipped []leftOut `json:"skipped"`

	// What the seller tells about the subscription; zero and empty are unknown.
	Used    int64  `json:"used"`
	Limit   int64  `json:"limit"`
	Expires int64  `json:"expires"` // seconds
	Site    string `json:"site"`
	Support string `json:"support"`
}

// leftOut is a server that the app cannot use, and why.
type leftOut struct {
	Name string            `json:"name"`
	Why  map[string]string `json:"why"`
}

func (l *ownList) add(own Own, err error, name string) {
	name = shortName(name)
	if err != nil {
		l.Skipped = append(l.Skipped, leftOut{name, textsOf(err)})
		return
	}
	if name == "" {
		name, _ = own.Core["server"].(string)
	}
	free := name
	for n := 2; slices.ContainsFunc(l.List, func(other Own) bool { return other.Item == free }); n++ {
		free = fmt.Sprint(name, " ", n)
	}
	own.Name, own.Item = free, free
	l.List = append(l.List, own)
}

// textsOf is what the person sees about a mistake.
func textsOf(err error) map[string]string {
	texts := wrongFile{err.Error(), err.Error()}
	_ = errors.As(err, &texts)
	return map[string]string{"ru": texts[0], "en": texts[1]}
}

// shortName is what a stranger calls something, in one line.
func shortName(name string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(name, ""))), " ")
	if letters := []rune(name); len(letters) > longestItem {
		name = strings.TrimSpace(string(letters[:longestItem-1])) + "…"
	}
	return name
}

// linkOf gives the address of a list, when the text is nothing else.
func linkOf(text string) string {
	text = strings.TrimSpace(text)
	if !in("http https", schemeOf(text)) || len(strings.Fields(text)) != 1 || len(text) > 4096 {
		return ""
	}
	return text
}

// readServers understands what stands behind such a link: keys one on a line, also as base64, the config of Clash, configs of
// Xray, or one file of WireGuard.
func readServers(text string) (list ownList, err error) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if plain := unpackList(text); plain != "" {
		text = plain
	}
	switch {
	case strings.HasPrefix(text, "{") || strings.HasPrefix(text, "["):
		if !readConfigs([]byte(text), &list) {
			readClash([]byte(text), &list)
		}
	case strings.HasPrefix(text, "<"):
		return list, wrong("По этой ссылке открывается страница, а не список серверов. Найдите на ней ссылку для приложений, её ещё называют подпиской",
			"This link opens a page and not a list of servers. Look there for a link for apps, it is also called a subscription")
	default:
		readLines(text, &list)
		if len(list.List)+len(list.Skipped) == 0 {
			readClash([]byte(text), &list)
		}
	}
	if len(list.List)+len(list.Skipped) == 0 {
		return list, wrong("Здесь нет серверов, которые приложение умеет читать", "There are no servers here that the app can read")
	}
	return list, nil
}

func unpackList(text string) string {
	packed := strings.NewReplacer("-", "+", "_", "/", "=", "").Replace(strings.Join(strings.Fields(text), ""))
	plain, err := base64.RawStdEncoding.DecodeString(packed)
	if err != nil || len(plain) == 0 {
		return ""
	}
	return strings.TrimSpace(string(plain))
}

func readLines(text string, list *ownList) {
	if strings.HasPrefix(strings.ToLower(text), "[interface]") {
		own, _, err := ReadOwn(text)
		list.add(own, err, own.Name)
		return
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if name, value, found := strings.Cut(strings.TrimPrefix(line, "#"), ":"); found && line[0] == '#' {
			list.about(strings.TrimSpace(name), strings.TrimSpace(value))
			continue
		}
		scheme := schemeOf(line)
		if scheme == "" || len(list.List) == mostOwn {
			continue
		}
		key, name := splitKey(line)
		switch {
		case isKey(line):
			own, _, err := ReadLink(line)
			if name == "" {
				name = own.Name
			}
			list.add(own, err, name)
		case scheme == "vpn":
			own, _, err := ReadOwn(key)
			if name == "" {
				name = own.Name
			}
			list.add(own, err, name)
		case scheme == "awg" || scheme == "amneziawg":
			own, _, err := ReadOwn(unpackList(key[len(scheme)+len("://"):]))
			list.add(own, err, name)
		case !in("http https", scheme): // those are links to a site
			list.add(Own{}, unknownKind(scheme), name)
		}
	}
}

func unknownKind(kind string) error {
	if len(kind) > 20 {
		kind = kind[:20] + "…"
	}
	return wrong("Такое подключение приложение не умеет: "+kind, "The app cannot use this kind of connection: "+kind)
}

// readClash understands the part of a config with the servers.
func readClash(text []byte, list *ownList) {
	var config struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if yaml.Unmarshal(text, &config) != nil {
		return
	}
	for _, proxy := range config.Proxies {
		if len(list.List) == mostOwn {
			return
		}
		kind, _ := proxy["type"].(string)
		name := fmt.Sprint(proxy["name"])
		if !in(keyTypes+" wireguard", kind) {
			list.add(Own{}, unknownKind(kind), name)
			continue
		}
		if plugin := fmt.Sprint(proxy["plugin"]); proxy["plugin"] != nil {
			list.add(Own{}, unknownPart(kind, "plugin", plugin), name)
			continue
		}
		own, err := ownCity(name, proxy)
		if err != nil {
			err = wrong("Настройки этого сервера приложению не подходят", "The settings of this server do not fit the app")
		}
		list.add(own, err, name)
	}
}

// readConfigs understands configs of Xray, one or several, and servers of AmneziaWG packed the same way.
func readConfigs(text []byte, list *ownList) bool {
	var configs []json.RawMessage
	if json.Unmarshal(text, &configs) != nil {
		configs = []json.RawMessage{text}
	}
	for _, config := range configs {
		var about struct {
			Remarks   string
			Type      string
			Servers   []struct{ Name, Config string }
			Outbounds []struct{ Protocol string }
		}
		if json.Unmarshal(config, &about) != nil || len(list.List) >= mostOwn {
			continue
		}
		if about.Type == "amneziawg" {
			for _, server := range about.Servers {
				own, _, err := ReadOwn(unpackList(server.Config))
				list.add(own, err, server.Name)
			}
		} else if link := xrayLink(string(config)); link != "" {
			own, _, err := ReadLink(link)
			list.add(own, err, about.Remarks)
		} else if len(about.Outbounds) > 0 {
			list.add(Own{}, unknownKind(about.Outbounds[0].Protocol), about.Remarks)
		}
	}
	return len(list.List)+len(list.Skipped) > 0
}

// about takes what stands next to the servers, in the headers of the answer or in lines that begin with #.
func (l *ownList) about(name, value string) {
	if packed, found := strings.CutPrefix(value, "base64:"); found {
		value = unpackList(packed)
	}
	link := func() string {
		if u, err := url.Parse(value); err == nil && u.Scheme == "https" && u.Host != "" {
			return value
		}
		return ""
	}
	switch strings.ToLower(name) {
	case "profile-title":
		value, _, _ = strings.Cut(value, "\n") // the rest describes it
		l.Title = shortName(value)
	case "profile-web-page-url":
		l.Site = link()
	case "support-url":
		l.Support = link()
	case "subscription-userinfo":
		numbers := map[string]int64{}
		for _, part := range strings.Split(value, ";") {
			key, text, _ := strings.Cut(strings.TrimSpace(part), "=")
			if number, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil && number > 0 && number < 1<<53 {
				numbers[strings.ToLower(strings.TrimSpace(key))] = int64(number)
			}
		}
		l.Used, l.Limit, l.Expires = numbers["upload"]+numbers["download"], numbers["total"], numbers["expire"]
		if l.Expires > 32e9 { // in milliseconds
			l.Expires /= 1000
		}
	}
}

var loadPage = FetchHub // tests replace it

// loadList loads what stands behind the link: past the VPN, or through it when the address is blocked here.
func loadList(link string) (list ownList, err error) {
	silent := wrong("Ссылка не открывается. Проверьте интернет и попробуйте ещё раз", "The link does not open. Check your internet and try once more")
	first, err := url.Parse(link)
	if err != nil || first.Host == "" {
		return list, wrong("Ссылка испорчена. Скопируйте её ещё раз целиком", "The link is broken. Copy the whole link once more")
	}
	var answer *Answer
	for left := mostRedirects; ; left-- {
		at, err := url.Parse(link)
		if err != nil || left == 0 {
			return list, silent
		}
		if at.Scheme != "https" {
			return list, wrong("Ссылка начинается с http://, то есть ключи по пути увидит любой. Попросите ссылку с https:// или откройте эту в браузере и вставьте сюда весь текст",
				"The link begins with http://, so anybody on the way sees the keys. Ask for a link with https://, or open this one in a browser and paste the whole text here")
		}
		// a panel gives its page to a browser, and to an app that it does not know the usual list of keys
		if answer, err = loadPage(link, `{"User-Agent": "VPNHub/1", "Accept": "*/*"}`); err != nil {
			if bad := new(tls.CertificateVerificationError); errors.As(err, &bad) {
				return list, wrong("У сайта с этой ссылкой недействительный сертификат, ключи с него брать опасно", "The site of this link has a certificate that is not valid. It is not safe to take keys from it")
			}
			return list, silent
		}
		next := answer.header.Get("Location")
		if answer.Code < 300 || answer.Code > 399 || next == "" {
			break
		}
		there, err := at.Parse(next)
		if err != nil {
			return list, silent
		}
		link = there.String()
	}
	if answer.Code != http.StatusOK {
		return list, wrong(fmt.Sprint("Ссылка больше не действует или скопирована не целиком (ответ ", answer.Code, ")"),
			fmt.Sprint("The link is no longer valid, or a part of it is missing (answer ", answer.Code, ")"))
	}
	if list, err = readServers(answer.Body); err != nil {
		return list, err
	}
	for _, name := range []string{"profile-title", "profile-web-page-url", "support-url", "subscription-userinfo"} {
		if value := answer.header.Get(name); value != "" {
			list.about(name, value)
		}
	}
	if list.Title == "" {
		if _, how, err := mime.ParseMediaType(answer.header.Get("Content-Disposition")); err == nil {
			list.Title = shortName(strings.TrimSuffix(strings.TrimSuffix(how["filename"], ".txt"), ".yaml"))
		}
	}
	if list.Title == "" {
		list.Title = shortName(first.Hostname())
	}
	return list, nil
}

// LoadOwn loads a list for the interface. It gets {"url": "https://…", "own": the files that came with the list before} and
// gives the list and these files with the settings that they have there now, or {"error": {"ru": "…", "en": "…"}}. "gone"
// has the ids of those that the list has no more: they stay as they were.
func LoadOwn(text string) string {
	var ask struct {
		URL string
		Own []Own
	}
	_ = json.Unmarshal([]byte(text), &ask)
	list, err := loadList(ask.URL)
	if err != nil {
		return asJSON(map[string]any{"error": textsOf(err)})
	}
	return asJSON(refreshed(list, ask.Own))
}

type renewal struct {
	ownList
	Own     []Own    `json:"own"`
	Gone    []string `json:"gone"`
	Changed []string `json:"changed"` // a running VPN needs a new connection for them
}

func refreshed(list ownList, files []Own) renewal {
	out := renewal{list, []Own{}, []string{}, []string{}}
	for _, file := range files {
		i := slices.IndexFunc(list.List, func(now Own) bool { return now.Item == file.Item })
		if i < 0 { // it has another name, or is no longer there
			same := func(now Own) bool {
				return now.Core["type"] == file.Core["type"] && now.Core["server"] == file.Core["server"] && reflect.DeepEqual(now.Core["port"], file.Core["port"]) &&
					!slices.ContainsFunc(files, func(other Own) bool { return other.Item == now.Item })
			}
			i = slices.IndexFunc(list.List, same)
		}
		if i < 0 {
			out.Gone = append(out.Gone, file.ID)
		} else {
			now := list.List[i]
			if !reflect.DeepEqual(now.Core, file.Core) {
				out.Changed = append(out.Changed, file.ID)
			}
			file.Item, file.Core, file.Networks, file.DNS = now.Item, now.Core, now.Networks, now.DNS
		}
		out.Own = append(out.Own, file)
	}
	return out
}

func asJSON(value any) string {
	text, _ := json.Marshal(value)
	return string(text)
}
