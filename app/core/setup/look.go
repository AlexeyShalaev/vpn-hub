package setup

import (
	"cmp"
	_ "embed"
	"slices"
	"strconv"
	"strings"
)

//go:embed server/look.sh
var lookScript []byte

// Finding is one line of the check.
type Finding struct {
	ID    string `json:"id"`
	Level string `json:"level"`
	Title Words  `json:"title"`
	Text  Words  `json:"text"`
	Agree string `json:"agree,omitempty"` // comes back with "start" when the person says yes: to this and to nothing else
}

const (
	fine = "ok"
	mend = "fix"  // the app does something about it by itself
	want = "ask"  // the person has to agree first
	halt = "stop" // it cannot go on like this
)

// facts is what look.sh has said.
type facts map[string]string

func factsOf(said string) facts {
	out := facts{}
	for _, one := range strings.Split(said, "\n") {
		if name, value, ok := strings.Cut(one, "="); ok {
			out[name] = strings.TrimSpace(value)
		}
	}
	return out
}

// unfinished tells of an installation that has not come to its end, or has and nobody has seen it yet.
func (f facts) unfinished() bool {
	switch begun := f["begun"]; {
	case begun == "" || f["folder"] != "":
		return false
	case strings.HasPrefix(begun, "end "):
		return f["hub"] != "" && (begun != "end ok" || f["seen"] == "")
	}
	return true
}

func (f facts) number(name string) int { n, _ := strconv.Atoi(f[name]); return n }

// Programs with a site that the person may agree to stop, and what the system calls them.
var servers = map[string]string{"nginx": "nginx", "apache2": "apache2", "httpd": "httpd", "lighttpd": "lighttpd", "caddy": "caddy"}

// port is where the panel will be. 443 stays for the VPN: it is the port that is blocked least of all.
func (f facts) port() int {
	if hub := f["hub"]; hub != "" { // it has one already
		_, after, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(hub, "https://"), "http://"), ":")
		if n, err := strconv.Atoi(strings.Trim(after, "/")); err == nil {
			return n
		}
		return 443
	}
	for _, port := range []int{8443, 9443, 10443} {
		if f["port"+strconv.Itoa(port)] == "" {
			return port
		}
	}
	return 0
}

// protocols are what is installed at once: the one that is the hardest to block and the fastest one.
func (f facts) protocols() []string {
	if holder := f["port443"]; holder != "" && !strings.Contains(f["boxes"], "amnezia-xray") {
		return []string{"xray_xhttp", "awg"} // the same Xray on another port
	}
	return []string{"xray", "awg"}
}

// mirror is where the images come from when their usual place does not open.
func (f facts) mirror() string {
	if f.closed("dockerhub") && !f.closed("spare") {
		return "https://mirror.gcr.io"
	}
	return ""
}

// closed: it was asked and did not answer as usual. Without curl nobody asked.
func (f facts) closed(name string) bool {
	code := f[name]
	return code != "" && code != "200" && code != "401"
}

var oldest = map[string]float64{"ubuntu": 20.04, "debian": 11, "centos": 9, "rhel": 8, "rocky": 8, "almalinux": 8, "ol": 8, "fedora": 41}

// findings are for a server that gets a hub. With home the hub is on the computer of the person, and what only a hub needs
// does not matter.
func (f facts) findings(private, home bool) []Finding {
	var out []Finding
	add := func(id, level string, title, text Words) {
		one := Finding{ID: id, Level: level, Title: title, Text: text}
		if level == want {
			one.Agree = id + ": " + title.En
		}
		out = append(out, one)
	}

	name := f["name"]
	if name == "" {
		name = "Linux"
	}
	version, _ := strconv.ParseFloat(f["version"], 64)
	least, known := oldest[f["system"]]
	again := Words{"У хостера в разделе сервера есть кнопка «Переустановить». Выберите Ubuntu 24.04 и вернитесь сюда: всё с этого сервера сотрётся.",
		"The hosting company has a button “Reinstall” for the server. Choose Ubuntu 24.04 and come back: everything on this server will be erased."}
	switch {
	case private:
		add("address", halt, Words{"Это адрес домашней сети", "This is an address of a home network"},
			Words{"К такому серверу не подключиться из интернета. Нужен сервер с публичным адресом IPv4.", "Nobody can connect to it from the internet. A server with a public IPv4 address is needed."})
	case f["packages"] == "" || f["has_bash"] == "" || f["has_setsid"] == "":
		add("system", halt, Words{"Эта система не подходит: %s", "This system does not suit: %s"}.with(name), again)
	case known && version < least:
		add("system", halt, Words{"Система устарела: %s", "The system is too old: %s"}.with(name), again)
	case !known:
		add("system", want, Words{"Незнакомая система: %s", "An unknown system: %s"}.with(name),
			Words{"Может заработать, но проверено на Ubuntu и Debian.", "It may work, but Ubuntu and Debian are what was tried."})
	default:
		add("system", fine, Words{name, name}, Words{"Подходит", "Suits"})
	}
	if !slices.Contains([]string{"x86_64", "amd64", "aarch64", "arm64"}, f["arch"]) {
		add("arch", halt, Words{"Не тот процессор: %s", "The wrong processor: %s"}.with(f["arch"]),
			Words{"Нужен 64-битный Intel, AMD или ARM.", "A 64-bit Intel, AMD or ARM is needed."})
	}
	if box := f["box"]; box == "openvz" || box == "lxc" {
		add("box", want, Words{"Сервер-контейнер (%s)", "The server is a container (%s)"}.with(box),
			Words{"На таких Docker и VPN работают не всегда. Надёжнее сервер с виртуализацией KVM.", "Docker and a VPN do not always work on these. A server with KVM is safer."})
	}

	if hub := f["hub"]; hub != "" || f["folder"] != "" {
		if !home && f.unfinished() {
			add("hub", mend, Words{"Здесь начатая установка", "An installation has begun here"},
				Words{"Продолжу с того же места.", "It will go on from the same place."})
		} else if there := (Words{"Здесь уже есть хаб", "There is a hub here already"}); strings.HasPrefix(hub, "https://") {
			add("hub", halt, there, Words{"Его адрес: %s. Подключитесь к нему.", "Its address: %s. Connect to it."}.with(hub))
		} else {
			add("hub", halt, there, Words{"У него нет защищённого адреса, поэтому приложения к нему не подключаются. Папка на сервере: %s. Добавьте ему HTTPS или возьмите другой сервер.",
				"It has no protected address, so apps do not connect to it. Its folder on the server: %s. Give it HTTPS or take another server."}.with(cmp.Or(f["folder"], "/root/vpn-hub")))
		}
		return out // the rest was looked at before it was installed, and now the hub itself uses it
	}

	if f["left"] != "" && !home {
		add("left", halt, Words{"Здесь остались данные прежнего хаба", "The data of an earlier hub is still here"},
			Words{"Открыть их можно только с его прежним файлом /root/vpn-hub/.env: верните его. Если данные не нужны, удалите их на сервере командой docker volume rm vpnhub_pgdata и проверьте ещё раз.",
				"They open only with its file /root/vpn-hub/.env: put it back. If you do not need them, delete them on the server with docker volume rm vpnhub_pgdata and check again."})
	}

	memory, swap, disk := f.number("memory"), f.number("swap"), f.number("disk")
	switch size := (Words{"Память: %d МБ", "Memory: %d MB"}).with(memory); {
	case memory < 400 && !home:
		add("memory", halt, size, Words{"Мало для хаба. Нужно от 1 ГБ.", "Too little for the hub. 1 GB or more is needed."})
	case memory < 1500 && swap < 512:
		add("memory", mend, size, Words{"Маловато: добавлю 1 ГБ на диске.", "A little short: 1 GB on the disk will be added."})
	default:
		add("memory", fine, size, Words{"Хватает", "Enough"})
	}
	free := Words{"Свободно на диске: %.0f ГБ", "Free on the disk: %.0f GB"}.with(float64(disk) / 1024)
	enough := 4
	if home {
		enough = 2
	}
	if disk < enough*1024 {
		add("disk", halt, free, Words{"Нужно от %d ГБ. Удалите лишнее или возьмите диск больше.", "%d GB or more is needed. Delete what you do not need or take a bigger disk."}.with(enough))
	} else {
		add("disk", fine, free, Words{"Хватает", "Enough"})
	}

	if !home {
		switch holder := f["port80"]; {
		case holder == "":
			if f["listens"] != "" {
				add("port80", fine, Words{"Порт 80 свободен", "Port 80 is free"}, Words{"Нужен для сертификата", "The certificate needs it"})
			}
		case servers[holder] != "":
			add("port80", want, Words{"Порт 80 занят: %s", "Port 80 is taken: %s"}.with(holder),
				Words{"Он нужен для сертификата. Остановлю эту программу: сайты, которые она показывает, перестанут открываться.", "The certificate needs it. This program will be stopped, and the sites it shows will no longer open."})
		default:
			add("port80", halt, Words{"Порт 80 занят: %s", "Port 80 is taken: %s"}.with(holder),
				Words{"Он нужен для сертификата. Освободите его или возьмите отдельный сервер.", "The certificate needs it. Free it or take a separate server."})
		}
		if port := f.port(); port == 0 {
			add("panel", halt, Words{"Для панели нет свободного порта", "There is no free port for the panel"},
				Words{"Заняты 8443, 9443 и 10443.", "8443, 9443 and 10443 are taken."})
		} else if port != 8443 {
			add("panel", mend, Words{"Порт 8443 занят: %s", "Port 8443 is taken: %s"}.with(f["port8443"]),
				Words{"Панель будет на %d.", "The panel will be on %d."}.with(port))
		}
	}
	if holder := f["port443"]; holder == "" && f["listens"] != "" {
		add("port443", fine, Words{"Порт 443 свободен", "Port 443 is free"}, Words{"Оставлю для VPN, его реже блокируют", "It is left for the VPN, it is blocked less often"})
	} else if holder != "" && !strings.Contains(f["boxes"], "amnezia-") {
		add("port443", mend, Words{"Порт 443 занят: %s", "Port 443 is taken: %s"}.with(holder), Words{"VPN встанет на порт 2087.", "The VPN will be on port 2087."})
	}

	switch {
	case strings.Contains(strings.ToLower(f["docker"]), "podman"):
		add("docker", halt, Words{"Вместо Docker здесь Podman", "Podman stands in for Docker here"},
			Words{"Удалите пакет podman-docker и проверьте ещё раз.", "Remove the package podman-docker and check again."})
	case f["docker"] != "" && (home || f["compose"] != ""):
		add("docker", fine, Words{"Docker уже есть", "Docker is here already"}, Words{"Подходит", "Suits"})
	default:
		add("docker", mend, Words{"Docker не установлен", "Docker is not installed"}, Words{"Поставлю сам.", "It will be installed."})
	}

	switch {
	case f.closed("ghcr") && !home:
		add("downloads", halt, Words{"Сервер не может скачать хаб", "The server cannot download the hub"},
			Words{"Отсюда не открывается ghcr.io, где лежит программа. Возьмите сервер в другой стране или у другого хостера.", "ghcr.io, where the program lies, does not open from there. Take a server in another country or at another hosting company."})
	case f.closed("dockerhub") && f.mirror() == "":
		what := Words{"Сервер не может скачать базу данных", "The server cannot download the database"}
		if home {
			what = Words{"Сервер не может скачать VPN", "The server cannot download the VPN"}
		}
		add("downloads", halt, what,
			Words{"Отсюда не открываются ни Docker Hub, ни его запасной адрес. Возьмите сервер в другой стране или у другого хостера.", "Neither Docker Hub nor its spare address opens from there. Take a server in another country or at another hosting company."})
	case f.closed("dockerhub"):
		add("downloads", mend, Words{"Docker Hub отсюда не открывается", "Docker Hub does not open from there"}, Words{"Возьму с запасного адреса.", "A spare address will be used."})
	}
	if f.closed("certificates") && !home {
		add("certificates", want, Words{"Служба сертификатов не отвечает", "The certificate service does not answer"},
			Words{"Без неё панель не откроется по защищённому адресу. Можно попробовать: иногда это ненадолго.", "Without it the panel has no protected address. You can try: sometimes it is only for a while."})
	}

	if boxes := strings.Fields(f["boxes"]); slices.ContainsFunc(boxes, func(one string) bool { return strings.HasPrefix(one, "amnezia-") }) {
		add("others", fine, Words{"Здесь уже стоит Amnezia", "Amnezia is here already"},
			Words{"Останется работать, выданные ключи не изменятся. Хаб увидит её и будет выдавать новые.", "It goes on working and its keys stay the same. The hub will see it and give new ones."})
	} else if len(boxes) > 0 {
		add("others", want, Words{"Здесь уже работает: %s", "This is running here: %s"}.with(strings.Join(boxes, ", ")),
			Words{"Установка этого не касается, но память и диск у сервера общие.", "The installation does not touch it, but it shares the memory and the disk."})
	} else if f["port80"] == "" || home {
		add("others", fine, Words{"Больше ничего нет", "Nothing else is here"}, Words{"Установка никому не помешает", "The installation is in nobody's way"})
	}
	return out
}
