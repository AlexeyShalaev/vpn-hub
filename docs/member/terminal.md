# Приложение в терминале

Вместе с приложением на Windows, macOS и Linux ставится команда `vpnhub`. Она делает то же, что окно: включает VPN,
меняет город, показывает, работает ли связь. Удобно, если вы и так сидите в терминале, работаете на компьютере по SSH
или хотите включать VPN из скрипта.

Окно для неё не нужно. Если оно открыто, изменения из терминала появятся в нём через секунду, и наоборот.

Ставить отдельно ничего не надо. На Windows после установки приложения откройте терминал заново, иначе он не найдёт
команду. На Linux не перепутайте: `vpnhub` — это команда, а `vpn-hub` открывает окно.

## Примеры {#examples}

```console
$ vpnhub
● VPN включён: Амстердам, 45 мс

$ vpnhub on
● VPN включён: Амстердам, 45 мс

$ vpnhub cities
   Город      Где         Задержка
*  Амстердам  Нидерланды  45 мс
   Варшава    Польша      62 мс

$ vpnhub city варш
Переключаем: Варшава…
● VPN включён: Варшава, 62 мс

$ vpnhub city auto
Переключаем: «Авто»…
● VPN включён: Амстердам, 45 мс

$ vpnhub direct add example.com
example.com: теперь мимо VPN

$ vpnhub check example.com
example.com: напрямую, мимо VPN. Открывается за 180 мс

$ vpnhub run -- git clone https://github.com/golang/example
Cloning into 'example'...

$ vpnhub connect hub.example.com
Открываем браузер. Войдите на странице хаба и нажмите «Подключить», здесь всё продолжится само.
Готово. Города: Амстердам, Варшава. Включить VPN: vpnhub on

$ vpnhub pause 15m
○ VPN на паузе до 15:40, потом включится сам. Включить сейчас: vpnhub on

$ vpnhub off
○ VPN выключен
```

`vpnhub on` и `vpnhub city` возвращаются, когда интернет действительно пошёл через VPN. Если за 45 секунд этого не
случилось, команда скажет почему и закончится с ошибкой. Другой срок: `--timeout 90`.

Город можно писать по-русски или латиницей, хватит начала названия. Если подходят несколько, команда попросит
написать больше букв.

## Все команды {#commands}

| Команда | Что делает |
|---|---|
| `vpnhub`, `vpnhub status` | Говорит, работает ли VPN |
| `vpnhub on`, `off`, `toggle` | Включает, выключает, переключает |
| `vpnhub pause <время>` | Выключает VPN на время, потом он [включится сам](app.md#pause): `15m`, `1h`, `1h30m`. Без времени — 15 минут |
| `vpnhub cities` | Показывает города. Задержка известна, пока VPN включён |
| `vpnhub city <город>` | Меняет город, `auto` возвращает автоматический выбор |
| `vpnhub direct` | Показывает сайты, которые идут [мимо VPN](#direct). `add` и `remove` меняют список |
| `vpnhub check` | Пробует каждый способ подключения. С адресом сайта говорит, каким путём он идёт |
| `vpnhub connect <ссылка или адрес>` | Подключает хаб |
| `vpnhub import <файл или ключ>` | Добавляет [свой файл WireGuard или ключ `vless://`](#own) |
| `vpnhub own` | Показывает свои файлы. `on`, `off` и `remove` включают, выключают и удаляют |
| `vpnhub run -- <команда>` | Выполняет одну команду через VPN |
| `vpnhub logs` | Показывает последние события, с `-f` ждёт новых |
| `vpnhub update` | Ставит новую версию приложения. Запущенные команды `vpnhub` на Windows при этом закроются |
| `vpnhub version` | Показывает версию |
| `vpnhub completion <оболочка>` | Включает дополнение по Tab |
| `vpnhub help <команда>` | Рассказывает о команде подробнее |

Язык тот же, что у системы: русский или английский.

## Сайты мимо VPN {#direct}

```console
$ vpnhub direct
example.com
Кроме них напрямую идут: российские сайты
Всё равно через VPN: vk.com
```

`vpnhub direct add` пускает сайт напрямую, `vpnhub direct remove` возвращает его в VPN. Вернуть можно и сайт из готового
списка: `vpnhub direct remove vk.com` оставит остальные российские сайты как есть, а `vpnhub direct add vk.com` отменит
это. Сами готовые списки [включаются в окне](app.md#direct).

У сайта может быть [свой путь](app.md#ways), он важнее этого списка. Пути настраиваются в окне, а `vpnhub` показывает их
под состоянием VPN:

```console
$ vpnhub
● VPN включён: Амстердам, 45 мс
YouTube: через Хельсинки
```

## Если интернет закрыт {#closed}

С настройкой [«Без VPN интернета нет»](app.md#lock) компьютер не пускает программы в интернет, пока VPN не работает.
`vpnhub` скажет об этом сам. Открыть интернет: `vpnhub off`.

Команда пишет, что служба не отвечает? Она же назовёт способ открыть интернет без службы. Нужны права администратора:

| Система | Команда |
|---|---|
| Windows, «Терминал (администратор)» | `& "$env:ProgramFiles\VPN Hub\vpnhub-service.exe" open` |
| macOS | `sudo /Library/PrivilegedHelperTools/vpn-hub-service open` |
| Linux | `sudo /opt/vpn-hub/vpnhub-service open` |

## Подключить хаб {#connect}

- **По адресу:** `vpnhub connect hub.example.com`. Откроется браузер, войдите там как обычно. Если браузер спросит,
  открыть ли VPN Hub, согласитесь.
- **По коду:** `vpnhub connect hub.example.com --code ABCD2345`. Так подключают по SSH, где браузера нет. Код выдаёт
  панель: **Мой VPN → Добавить устройство → Приложение VPN Hub**.
- **По ссылке из панели:** `vpnhub connect 'https://hub.example.com/pair#ABCD2345'`. Кавычки нужны. Команда покажет,
  чей это хаб, и спросит согласия, `--yes` отвечает заранее.

## Свой файл WireGuard {#own}

```console
$ vpnhub import cluster.conf --name Кластер
$ vpnhub own names Кластер cluster.local
$ ssh node1.cluster.local
```

Через файл пойдут только сети из его `AllowedIPs`, а с `0.0.0.0/0` он станет ещё одним городом для `vpnhub city`. Что
это даёт и что делать, если не открывается, рассказано [в описании приложения](app.md#own).

- Вместо файла `.conf` подойдёт текстовый файл с ключом `vpn://` из AmneziaVPN.
- Ключ `vless://` или `vpn://` можно передать и сразу, в кавычках: `vpnhub import 'vless://…'`. Он останется в истории
  терминала. Чтобы не остался, положите ключ в файл.
- `vpnhub import -` читает файл со стандартного ввода, тогда нужно `--name`.
- `vpnhub own names <имя>` показывает имена, за которыми приложение ходит к DNS-серверу из файла. С именами в конце
  заменяет весь список.
- Сети совпали с другим включённым файлом? `import` добавит новый выключенным, а `own on` спросит. С `--yes` включится
  новый, а прежний выключится.
- `vpnhub own remove` стирает и ключи.

## Одна команда через VPN {#run}

`vpnhub run -- команда` пригодится, когда программа или сайт у вас идут мимо VPN, а один раз нужно через него. VPN
должен быть включён.

Команда получает адрес «Прокси для программ» в переменных `http_proxy`, `https_proxy` и `all_proxy`. Если этот прокси
выключен, `vpnhub` спросит, можно ли его включить. Он останется включённым, выключить его можно в тонкой настройке.

- **Понимают эти переменные:** git по `https`, curl, wget, pip, npm, cargo, go.
- **Не понимают:** ssh и git по `ssh`, ping, dig, многие программы на Node.js и почти все программы с окнами. Они пойдут
  своим обычным путём, и `vpnhub` об этом не узнает.

## Для скриптов {#scripts}

`--json` работает с любой командой. Поля могут добавляться, а те, что есть, не меняют имени и смысла. Токенов, ключей и
паролей в ответах нет.

`vpnhub status --json`, тот же ответ дают `on`, `off`, `toggle`, `pause` и `city`:

```json
{
  "state": "on",
  "working": true,
  "problem": null,
  "city": { "id": "s1", "name": "Амстердам", "location": "Нидерланды" },
  "chosen": null,
  "through": null,
  "protocol": "xray",
  "delayMs": 45,
  "hub": { "name": "Дом", "url": "https://hub.example.com" },
  "since": "2026-12-24T08:48:50Z",
  "pausedUntil": null,
  "downloadedBytes": 1048576,
  "uploadedBytes": 65536,
  "internetClosed": false,
  "lookingForSettings": false,
  "foundSettings": null,
  "own": [],
  "ways": []
}
```

| Поле | Значение |
|---|---|
| `state` | `on`, `connecting` или `off` |
| `working` | `true`, если интернет сейчас идёт через VPN |
| `problem` | `null` или причина, см. ниже |
| `city` | Город, через который идёт интернет. `null`, если VPN выключен |
| `chosen` | Город, который выбрали вы. `null` — «Авто» |
| `through` | [Другой сервер](app.md#through), через который VPN идёт к городу. `null`, если этот путь выключен |
| `pausedUntil` | Когда закончится [пауза](app.md#pause) и VPN включится сам. `null`, если паузы нет |
| `internetClosed` | `true`, если интернета сейчас нет совсем: VPN не работает, а [без него он закрыт](#closed) |
| `lookingForSettings` | `true`, пока приложение подбирает настройки для этой сети |
| `foundSettings` | Что подобрано: вид Xray `firefox`, `safari` или `chrome`, начало AmneziaWG `quic`, `noise` или `plain`, маленькие пакеты `small`. `null`, если работают обычные |
| `own` | [Свои файлы WireGuard](#own): `id`, `name`, `on`, `city` (`true`, если файл для всего интернета), `networks`, `names`, `health` (`ok`, `down` или `null`, если туда давно никто не обращался) |
| `ways` | [Свой путь](app.md#ways) сайтов и программ: `sites`, `app`, `set` (`youtube`, `telegram`, `ai`), `city`, `protocol` (`null`, если выбирается сам), `state` (`ok`; `usual`, если город молчит и сайты идут обычным путём; `closed`, если молчит свой файл; `null`, если туда давно никто не обращался) |

| `problem` | Причина |
|---|---|
| `no_hub` | Хаб не подключён или отключил этот компьютер |
| `no_server` | Выбранный город или все города недоступны |
| `failed` | VPN не включился |
| `other_vpn` | Мешает другой VPN |
| `no_answer` | Серверы не отвечают |
| `only_permitted_sites` | Оператор пропускает только разрешённые сайты. Поможет Wi-Fi |
| `not_closed` | VPN работает, но закрыть интернет без него компьютер не дал |

Остальные команды:

| Команда | Ответ |
|---|---|
| `cities` | `auto` и список `cities`: `id`, `name`, `location`, `hub`, `ready`, `state`, `reason`, `delayMs`, `inUse`, `chosen` |
| `direct` | `onlyChosenInVpn`, `sites`, `inside` (всё равно через VPN), `vpnSites`, `lists` (`banks`, `gov`, `ru`), `hubSites` |
| `check` | `works`, `hubAnswers`, `hub` и список `connections`: `city`, `protocol`, `ms`, `problem` |
| `check <сайт>` | `site`, `opens`, `ms`, `way` (`vpn`, `direct`, `own`, `blocked`, `unknown`), `city`, `protocol`, `own` (имя своего файла) |
| `connect` | `hub` и список `cities`: `id`, `name`, `location`, `ready` |
| `import`, `own on` | Поля файла, как в `own` у `status`, и ещё `answers` (сервер ответил), `sameAsHome` (такие же адреса вокруг компьютера), `ignored` (пропущенные строки) |
| `own`, `own off`, `own remove` | Список `own`. `own names` отвечает полями одного файла |
| `logs` | Список `lines`, с `-f` — по одному ответу `{"line": "…"}` на строку |
| `update` | `version`, `available`, `installing` |
| `version` | `version`, `service`, `system` |
| Ошибка любой команды | `{"error": {"code": "no_such_city", "message": "…"}}` |

`run` отдаёт вывод самой программы, `--json` для него ничего не меняет.

Код выхода:

| Код | Когда |
|---|---|
| `0` | Получилось |
| `1` | Не получилось |
| `2` | Ошибка в самой команде: нет такого города, лишнее слово |
| `3` | Только у `vpnhub` и `vpnhub status`: VPN выключен или не работает |

`vpnhub run` возвращает код запущенной программы.

Скрипт, который берёт файлы через Варшаву, а потом возвращает всё как было:

```bash
#!/bin/bash
set -e
was=$(vpnhub status --json | jq -r '.state')
city=$(vpnhub status --json | jq -r '.chosen.id // "auto"')

vpnhub city варшава
vpnhub on --timeout 90
curl -fO https://example.com/file.zip

vpnhub city "$city"
[ "$was" != off ] || vpnhub off
```

Без терминала, то есть в скрипте или после `|`, вывод без цвета, а столбцы `cities` и `check` разделены табуляцией.
Цвет в терминале выключает переменная `NO_COLOR`.

## Дополнение по Tab {#completion}

Дополняются команды и города. На Linux из пакета `.deb` это уже работает, если дополнение включено в самой оболочке.
Иначе добавьте строку в файл настроек:

- **zsh**, `~/.zshrc`: `autoload -Uz compinit && compinit; source <(vpnhub completion zsh)`
- **bash**, `~/.bashrc`: `eval "$(vpnhub completion bash)"`
- **fish**, `~/.config/fish/config.fish`: `vpnhub completion fish | source`
- **PowerShell**, файл из `$PROFILE`: `vpnhub completion powershell | Out-String | Invoke-Expression`

## Кому можно {#who}

Права администратора не нужны: VPN на компьютере один на всех, и команда доступна тем же людям, что и окно.

- **macOS и Linux:** работает и по SSH, если вы вошли как обычный пользователь. Служебным учётным записям Linux, например
  `www-data`, служба не отвечает.
- **Windows:** только за самим компьютером или через удалённый рабочий стол. Тем, кто вошёл по SSH, Windows не даёт
  говорить со службой, и так задумано: иначе ею мог бы управлять кто-то из сети.

Команде нужна служба из приложения. Отдельного пакета для серверов без рабочего стола пока нет.
