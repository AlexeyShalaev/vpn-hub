package setup

import (
	"errors"
	"fmt"
)

// Words are the same thing in Russian and in English: the window and the terminal show one of them.
type Words struct {
	Ru string `json:"ru"`
	En string `json:"en"`
}

func (w Words) with(values ...any) Words {
	return Words{fmt.Sprintf(w.Ru, values...), fmt.Sprintf(w.En, values...)}
}

// Trouble is why something did not work, and what the person does about it.
type Trouble struct {
	ID    string  `json:"id"`
	Title Words   `json:"title"`
	Text  Words   `json:"text"`
	Steps []Words `json:"steps,omitempty"`
	Said  string  `json:"said,omitempty"` // by a program, in its own words

	Fingerprint string `json:"fingerprint,omitempty"` // of the server that wants a new password
}

func (t *Trouble) Error() string {
	if t.Said != "" {
		return t.ID + ": " + t.Said
	}
	return t.ID
}

func inTrouble(err error) bool { return errors.As(err, new(*Trouble)) }

func trouble(id, said string) *Trouble {
	t, known := troubles[id]
	if !known {
		t = troubles["unknown"]
	}
	t.ID, t.Said = id, said
	return &t
}

// openPorts tells how to open them. Where that is differs between hosting companies, the way there hardly does.
func openPorts(panel int) []Words {
	return []Words{
		{"Откройте личный кабинет хостера и найдите этот сервер.", "Open your account at the hosting company and find this server."},
		{"Найдите раздел «Сеть», «Firewall», «Файрвол» или «Группы безопасности».", "Look for “Network”, “Firewall” or “Security groups”."},
		Words{"Разрешите входящие порты: TCP 80, 443, 2087 и %[1]d, UDP 443, 55424 и %[1]d.", "Allow the incoming ports: TCP 80, 443, 2087 and %[1]d, UDP 443, 55424 and %[1]d."}.with(panel),
	}
}

// the names are the ones the scripts write and the code asks for
var troubles = map[string]Trouble{
	// ── coming in ──
	"no_answer": {
		Title: Words{"Сервер не отвечает", "The server does not answer"},
		Text: Words{"Проверьте адрес и порт. Новый сервер бывает готов только через несколько минут после покупки. Если на этом устройстве включён VPN, выключите его и попробуйте ещё раз.",
			"Check the address and the port. A new server may need a few minutes after you have bought it. If a VPN is on here, turn it off and try again."}},
	"no_ssh": {
		Title: Words{"По этому адресу отвечает не SSH", "It is not SSH that answers there"},
		Text:  Words{"Проверьте порт: обычно это 22, другой указан в письме хостера.", "Check the port: usually it is 22, the letter of the hosting company tells another one."}},
	"stranger": {
		Title: Words{"Это другой сервер", "This is another server"},
		Text: Words{"По этому адресу отвечает не тот сервер, что в прошлый раз. Если вы переустановили на нём систему, начните проверку заново. Если нет, пароль лучше не вводить.",
			"The server that answers there is not the one from the last time. If you have installed its system anew, start the check again. If not, better not enter the password."}},
	"wrong_password": {
		Title: Words{"Пароль не подошёл", "The password is wrong"},
		Text: Words{"Скопируйте пользователя и пароль из письма хостера целиком, без пробелов. Бывает и так, что хостер разрешает вход только по ключу.",
			"Copy the user and the password from the letter of the hosting company, without spaces. Some hosting companies let you in only with a key."}},
	"only_key": {
		Title: Words{"Сервер пускает только по ключу", "The server lets you in only with a key"},
		Text:  Words{"Вставьте закрытый ключ от того открытого, который вы добавляли у хостера.", "Paste the private key that belongs to the public one you have added at the hosting company."}},
	"wrong_key": {
		Title: Words{"Ключ не подошёл", "The key does not fit"},
		Text:  Words{"Проверьте пользователя: у некоторых хостеров это ubuntu, debian или admin, а не root. И что выбран тот самый ключ.", "Check the user: at some hosting companies it is ubuntu, debian or admin and not root. And check that it is the right key."}},
	"key_locked": {
		Title: Words{"Ключ закрыт паролем", "The key has a password"},
		Text:  Words{"Введите пароль от ключа: его придумали, когда создавали ключ.", "Enter the password of the key, the one from when the key was made."}},
	"wrong_passphrase": {
		Title: Words{"Пароль ключа не подошёл", "The password of the key is wrong"},
		Text:  Words{"Это пароль от самого файла ключа, а не от сервера.", "It is the password of the file with the key, not of the server."}},
	"key_putty": {
		Title: Words{"Это ключ программы PuTTY", "This is a key of PuTTY"},
		Text:  Words{"Откройте его в PuTTYgen и сохраните: Conversions → Export OpenSSH key. Полученный файл подойдёт.", "Open it in PuTTYgen and save it: Conversions → Export OpenSSH key. That file will do."}},
	"bad_key": {
		Title: Words{"Это не закрытый ключ", "This is not a private key"},
		Text:  Words{"Нужен ключ из файла без окончания .pub, целиком: от «-----BEGIN» до «END-----».", "The key from the file without .pub is needed, all of it: from “-----BEGIN” to “END-----”."}},
	"no_root": {
		Title: Words{"Не хватает прав", "Not enough rights"},
		Text:  Words{"Этот пользователь не может управлять сервером. Войдите как root или как пользователь, которому разрешён sudo.", "This user may not manage the server. Come in as root or as a user who may use sudo."}},
	"password_expired": {
		Title: Words{"Сервер просит новый пароль", "The server wants a new password"},
		Text:  Words{"Хостер выдал пароль на один вход. Придумайте новый: от 12 латинских букв, цифр и знаков, без пробелов.", "The hosting company gave a password for the first time only. Think of a new one: 12 or more Latin letters, digits and signs, without spaces."}},
	"password_refused": {
		Title: Words{"Сервер не принял новый пароль", "The server did not take the new password"},
		Text:  Words{"Попробуйте другой, длиннее и не похожий на прежний: от 12 латинских букв, цифр и знаков, без пробелов.", "Try another one, longer and not like the old one: 12 or more Latin letters, digits and signs, without spaces."}},
	"password_unsure": {
		Title: Words{"Новый пароль, скорее всего, уже действует", "The new password most likely works already"},
		Text:  Words{"Сервер перестал отвечать сразу после смены. Подождите минуту и проверьте его с новым паролем.", "The server stopped answering right after the change. Wait a minute and check it with the new password."}},
	"lost": {
		Title: Words{"Связь с сервером прервалась", "The connection to the server is lost"},
		Text:  Words{"Начатая работа на сервере продолжается. Попробуйте ещё раз.", "What has been started on the server goes on. Try again."}},
	"unknown": {
		Title: Words{"Не получилось", "It did not work"},
		Text:  Words{"Подробности в журнале ниже.", "The log below tells more."}},

	// ── what the person has typed ──
	"phone": {
		Title: Words{"Проверьте телефон", "Check the phone number"},
		Text:  Words{"Нужен номер с кодом страны, например +79001234567. Это логин в панель, сообщений на него не приходит.", "The number with the code of the country is needed, for example +12025550123. It is the login of the panel, nothing is sent to it."}},
	"password": {
		Title: Words{"Проверьте пароль для панели", "Check the password for the panel"},
		Text:  Words{"От 8 знаков, буквы и цифры, без пробелов и кавычек.", "8 characters or more, letters and digits, without spaces and quotes."}},
	"domain": {
		Title: Words{"Проверьте домен", "Check the domain"},
		Text:  Words{"Нужен вид vpn.mydomain.com, без https:// и без пути.", "It should look like vpn.mydomain.com, without https:// and without a path."}},

	// ── on the server ──
	"server": {
		Title: Words{"Не удалось подготовить сервер", "The server could not be prepared"},
		Text:  Words{"Обычно это сбой его системы обновлений. Попробуйте ещё раз, а если не поможет, переустановите систему у хостера: лучше всего Ubuntu 24.04.", "Usually its system of updates has failed. Try again, and if that does not help, install the system anew at the hosting company, best of all Ubuntu 24.04."}},
	"docker": {
		Title: Words{"Не удалось поставить Docker", "Docker could not be installed"},
		Text:  Words{"На нём работает хаб. Попробуйте ещё раз, а если не поможет, переустановите систему у хостера: лучше всего Ubuntu 24.04.", "The hub runs on it. Try again, and if that does not help, install the system anew at the hosting company, best of all Ubuntu 24.04."}},
	"space": {
		Title: Words{"На сервере кончилось место", "The server is out of space"},
		Text:  Words{"Нужно около 4 ГБ свободных. Удалите лишнее или возьмите диск больше, потом продолжите.", "About 4 GB must be free. Delete what you do not need or take a bigger disk, then go on."}},
	"download": {
		Title: Words{"Сервер не смог скачать хаб", "The server could not download the hub"},
		Text:  Words{"Хранилище программ не ответило или временно ограничило скачивание. Попробуйте ещё раз через 10–15 минут.", "The store of programs did not answer or limits downloads for a while. Try again in 10–15 minutes."}},
	"hub": {
		Title: Words{"Хаб не запустился", "The hub did not start"},
		Text:  Words{"Чаще всего серверу не хватает памяти. Попробуйте ещё раз. Если не поможет, возьмите сервер с 1 ГБ памяти или больше.", "Most often the server has too little memory. Try again. If that does not help, take a server with 1 GB of memory or more."}},
	"port_taken": {
		Title: Words{"Порт на сервере занят", "A port of the server is taken"},
		Text:  Words{"Другая программа на сервере заняла порт 80 или порт панели. Начните с проверки ещё раз: она покажет, какая.", "Another program on the server has taken port 80 or the port of the panel. Start with the check again, it tells which one."}},
	"port80": {
		Title: Words{"Порт 80 закрыт снаружи", "Port 80 is closed from outside"},
		Text:  Words{"Через него сервер получает сертификат, без которого панель не откроется. Закрывает его сам хостер, с сервера это не исправить.", "The server gets its certificate through it, and without one the panel does not open. The hosting company closes it, this cannot be fixed on the server."}},
	"port_panel": {
		Title: Words{"Панель закрыта снаружи", "The panel is closed from outside"},
		Text:  Words{"На сервере всё работает, но его порт не открывается с этого устройства. Обычно его закрывает хостер.", "Everything works on the server, but its port does not open from this device. Usually the hosting company closes it."}},
	"https": {
		Title: Words{"Сертификат пока не пришёл", "The certificate has not come yet"},
		Text:  Words{"Порт 80 открыт, значит, дело в самой службе сертификатов или в домене. Сервер просит его снова сам. Проверьте ещё раз через 10–15 минут.", "Port 80 is open, so it is the certificate service itself or the domain. The server goes on asking by itself. Check again in 10–15 minutes."}},
	"enter": {
		Title: Words{"Хаб уже создан с другим паролем", "The hub already has another password"},
		Text:  Words{"На этом сервере хаб был поставлен раньше. Введите телефон и пароль, которые вы придумали в тот раз.", "The hub on this server was set up earlier. Enter the phone number and the password from that time."}},
	"vpn": {
		Title: Words{"Хаб работает, но не может войти на свой сервер", "The hub works but cannot come in to its own server"},
		Text: Words{"Панель уже открывается. Скорее всего, SSH на этом сервере разрешён только с вашего адреса: разрешите его и самому серверу, потом продолжите.",
			"The panel already opens. Most likely SSH is allowed on this server only from your address: allow it from the server itself too, then go on."}},
	"vpn_home": {
		Title: Words{"Хаб не смог войти на сервер", "The hub could not come in to the server"},
		Text:  Words{"Сервер подготовлен, но не пустил хаб с его ключом. Попробуйте ещё раз.", "The server is ready, but it did not let the hub in with its key. Try again."}},
	"restore": {
		Title: Words{"Хаб поставлен, но данные в него не переехали", "The hub is there, but the data has not moved into it"},
		Text:  Words{"Попробуйте ещё раз. Прежние данные на месте.", "Try again. The data is safe where it was."}},
	"another": {
		Title: Words{"На этом сервере начата установка другого хаба", "The installation of another hub has begun on this server"},
		Text:  Words{"Закончите её или возьмите другой сервер.", "Finish it or take another server."}},
	"moved_already": {
		Title: Words{"Хаб уже переехал и работает там", "The hub has moved already and works there"},
		Text:  Words{"Чтобы вернуть его сюда, перенесите его с сервера на этот компьютер.", "To get it back here, move it from the server to this computer."}},
	"protocol": {
		Title: Words{"Хаб работает, но VPN не поставился", "The hub works, but the VPN was not installed"},
		Text:  Words{"Попробуйте ещё раз. Поставить его можно и в панели: она уже открывается и покажет причину.", "Try again. You can also install it in the panel: it already opens and shows the reason."}},
	"running": {
		Title: Words{"Установка уже идёт", "The installation is going on already"},
		Text:  Words{"Её начали раньше, с тем входом в панель, который придумали тогда. Проверьте сервер ещё раз, и вы увидите, как она идёт.", "It was started earlier, with the login of the panel from that time. Check the server again, and you see how far it is."}},
	"changed": {
		Title: Words{"Сервер изменился после проверки", "The server has changed since the check"},
		Text:  Words{"Проверьте его ещё раз.", "Check it again."}},
	"stopped": {
		Title: Words{"Установка прервалась", "The installation was cut off"},
		Text:  Words{"Похоже, сервер перезагрузился. Сделанное не потерялось, можно продолжить.", "It looks like the server has restarted. What was done is not lost, you can go on."}},
	"nothing": {
		Title: Words{"Установка не начиналась", "The installation has not started"},
		Text:  Words{"Начните с проверки сервера.", "Start with the check of the server."}},
}
