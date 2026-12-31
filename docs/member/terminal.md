# Приложение в терминале

Вместе с приложением на Windows, macOS и Linux ставится команда `vpnhub`. Она умеет всё, что умеет окно: включает VPN,
меняет город и любую настройку, показывает, работает ли связь. Удобно, если вы и так сидите в терминале, работаете на компьютере по SSH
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
| `vpnhub protocols <город>` | Показывает [способы подключения](#protocols) города. `order`, `on`, `off`, `only` и `reset` меняют их |
| `vpnhub auto` | Показывает, какие города и в каком порядке берёт [«Авто»](#cities). `order`, `on`, `off` и `reset` меняют это |
| `vpnhub through <город>` | Ведёт в город [через ещё один сервер](app.md#through). `auto` выбирает его сам, `off` выключает |
| `vpnhub ways` | Показывает [свой путь](#ways) сайтов и сервисов. `add` и `remove` меняют его |
| `vpnhub direct` | Показывает сайты, которые идут [мимо VPN](#direct). `add` и `remove` меняют список |
| `vpnhub only` | Показывает сайты, которые [одни идут через VPN](#only). `add` и `remove` меняют список |
| `vpnhub programs` | Показывает программы, которые идут [мимо VPN](#programs). `add` и `remove` меняют список, `all` показывает все |
| `vpnhub need <сервис>` | Показывает, [нужен ли сервису VPN](#need). `vpn`, `direct`, `auto` и `usual` меняют это, `check` проверяет |
| `vpnhub traffic <дней>` | Показывает, какой сервис [сколько занял](#need). `forget` стирает числа |
| `vpnhub advice` | Показывает совет, [чему VPN не нужен](#need). `yes`, `later` и `never` отвечают на него |
| `vpnhub shared` | Показывает, [общий ли выбор](#shared) у ваших устройств. `sync`, `on`, `off` и другие слова меняют это |
| `vpnhub connections` | Показывает, какие сайты открыты сейчас и каким путём |
| `vpnhub blocked` | Показывает, что закрыли списки рекламы и мошенников |
| `vpnhub allow` | Показывает сайты, которые открыты, что бы ни говорили эти списки. `add` и `remove` меняют их |
| `vpnhub why <сайт>` | Говорит, каким путём идёт сайт [и почему](ai.md#plan). Ничего не открывает |
| `vpnhub compare <сайт>` | Открывает сайт без VPN и через каждый город и говорит, [где он открывается](ai.md#compare) |
| `vpnhub plan`, `apply`, `undo` | Показывает, что изменят несколько команд, [выполняет их разом](ai.md#plan) и отменяет |
| `vpnhub ai` | Печатает инструкцию для [ИИ-помощника](ai.md), с `--chat` готовит текст для чата, который команд не выполняет |
| `vpnhub assistants` | [Подключает](ai.md#programs) Claude Desktop, LM Studio, Cursor или Jan |
| `vpnhub snapshot` | Отдаёт всё о VPN одним ответом, для [помощника](ai.md#privacy) или скрипта |
| `vpnhub settings` | Показывает и меняет [остальные настройки](#settings) |
| `vpnhub proxy` | Показывает прокси для программ. `on`, `off` и `new-password` меняют его |
| `vpnhub others` | Показывает [другие VPN](#others) на компьютере. `off`, `leave` и `ask` решают, что с ними делать |
| `vpnhub backup` | [Сохраняет настройки в файл](#backup), берёт их из файла или возвращает исходные |
| `vpnhub guests` | [Раздаёт VPN](#guests) приставке, телевизору или гостю без приложения |
| `vpnhub move` | [Передаёт свои подключения и настройки](#move) на другое устройство или берёт их с него |
| `vpnhub check` | Пробует каждый способ подключения. С адресом сайта говорит, каким путём он идёт |
| `vpnhub connect <ссылка или адрес>` | Подключает хаб |
| `vpnhub setup <адрес сервера>` | [Ставит свой хаб](#setup) на сервер. С `--check` только проверяет его |
| `vpnhub home` | Держит [хаб на этом компьютере](#home): `start`, `stop`, `add`, `open`, `move` и другие |
| `vpnhub copies` | Каждый день [сохраняет сюда копию](#copies) хаба с сервера: `on`, `off`, `now` |
| `vpnhub hosters <страна>` | Показывает, где взять сервер для своего хаба и чем за него платят |
| `vpnhub hubs` | Показывает [подключённые хабы](#hubs). `use`, `rename`, `address`, `refresh` и `remove` меняют их |
| `vpnhub notice` | Показывает объявления владельца хаба, `done` закрывает их. Они видны и в `vpnhub status` |
| `vpnhub ask <сообщение>` | [Пишет владельцу хаба](#ask), что VPN не работает. Без сообщения показывает ответ |
| `vpnhub import <файл, ключ или ссылка>` | Добавляет [свой файл WireGuard, ключ](#own) или [подписку](#subs) |
| `vpnhub own` | Показывает свои файлы. `on`, `off`, `rename` и `remove` включают, выключают, переименовывают и удаляют |
| `vpnhub subs` | Показывает [подписки](#subs). `update`, `servers`, `rename` и `remove` обновляют их, меняют серверы, переименовывают и удаляют |
| `vpnhub run -- <команда>` | Выполняет одну команду через VPN |
| `vpnhub logs` | Показывает последние события: кто выключил VPN и почему он подключался заново. С `-f` ждёт новых |
| `vpnhub update` | Ставит новую версию приложения. Запущенные команды `vpnhub` на Windows при этом закроются. `--check` только говорит, есть ли новая версия |
| `vpnhub version` | Показывает версию |
| `vpnhub completion <оболочка>` | Включает дополнение по Tab |
| `vpnhub help <команда>` | Рассказывает о команде подробнее |

Язык тот же, что у системы: русский или английский.

## Способы подключения {#protocols}

VPN берёт первый способ (протокол), который отвечает. Порядок задаёт хаб, а для каждого города его можно поменять:

```console
$ vpnhub protocols амстердам
   Способ         В командах  Задержка
*  Xray Reality   xray        48 мс
   Hysteria2      hysteria2   51 мс
   AmneziaWG      awg         не отвечает
```

Звёздочка стоит у способа, который работает сейчас. Без города команда говорит о том, через который идёт интернет.

- `vpnhub protocols амстердам order hysteria2 xray` ставит названные способы вперёд, остальные идут за ними.
- `vpnhub protocols амстердам off awg` запрещает способ, `on` разрешает снова. Хотя бы один должен остаться.
- `vpnhub protocols амстердам only xray` оставляет один, даже если он не отвечает. Чтобы снова разрешить остальные,
  напишите `order`, `on`, `off` или `reset`.
- `vpnhub protocols амстердам reset` возвращает порядок хаба.

Это те же настройки, что в окне приложения, поэтому там сразу видно то же самое. Включённый VPN применит их сам,
выключенный останется выключенным.

## Порядок городов для «Авто» {#cities}

«Авто» берёт первый город сверху, который отвечает.

- `vpnhub auto order варшава амстердам` ставит названные города вперёд, остальные идут за ними.
- `vpnhub auto off вена` запрещает «Авто» брать город, `on` разрешает снова. Хотя бы один должен остаться.
- `vpnhub auto reset` возвращает порядок хаба.

Город из двух слов пишите в кавычках: `vpnhub auto off "нью йорк"`.

## Сайты мимо VPN {#direct}

```console
$ vpnhub direct
example.com
Кроме них напрямую идут: российские сайты
Всё равно через VPN: vk.com
```

`vpnhub direct add` пускает сайт напрямую, `vpnhub direct remove` возвращает его в VPN. Вернуть можно и сайт из готового
списка: `vpnhub direct remove vk.com` оставит остальные российские сайты как есть, а `vpnhub direct add vk.com` отменит
это. Сам список выключает `vpnhub settings direct-russian off`.

### Через VPN только выбранное {#only}

Бывает нужно наоборот: через VPN идут несколько сайтов, а всё остальное напрямую.

```console
$ vpnhub only add example.com
$ vpnhub settings only-chosen on
```

Вернуть как было: `vpnhub settings only-chosen off`. Список при этом сохранится.

### Много сайтов сразу {#many}

Вместо сайтов можно написать `-`, тогда `direct`, `only` и `allow` прочитают их со стандартного ввода: по одному в строке
или файл, который сохраняет Amnezia. Строки, где сайта нет, пропускаются.

```console
$ vpnhub direct add - < sites.txt
```

## Программы мимо VPN {#programs}

```console
$ vpnhub programs all
$ vpnhub programs add firefox
$ vpnhub programs remove firefox
```

Хватит начала названия или его части. `vpnhub programs all` ищет программы несколько секунд и показывает ещё и имя, по
которому их знает VPN: его тоже можно писать.

После `vpnhub settings only-programs on` действует другой список: через VPN идут только программы из него, а остальные
напрямую.

## Каким сервисам нужен VPN {#need}

`vpnhub need` выбирает путь сразу для всего сервиса, со всеми его адресами. Подойдёт и любой его сайт.

```console
$ vpnhub need youtube check
YouTube: как обычно. Без VPN в этой сети: открывается, но замирает

$ vpnhub need spotify auto
Spotify: само, сейчас напрямую. Без VPN в этой сети: открывается
```

- `vpn` и `direct` ведут сервис через VPN или мимо него.
- `auto` ведёт его напрямую в тех сетях, где он открывается без VPN, а в остальных через VPN.
- `usual` убирает выбор, и сервис идёт как все.

VPN при этом не переподключается. Проверка идёт мимо VPN, поэтому провайдер увидит имя сайта.

Что занимает больше всего, покажет `vpnhub traffic`. Считать приложение начинает после
`vpnhub settings count-traffic on`. Числа остаются на этом компьютере, `vpnhub traffic forget` стирает их. Если окно
запущено, приложение само заметит сервис, которому VPN, похоже, не нужен. Этот совет покажет `vpnhub advice`.

### Общий выбор для ваших устройств {#shared}

Выбор [общий для ваших устройств](app.md#needs), его хранит хаб. Команда сразу передаёт ему изменения.

- `vpnhub shared sync` спрашивает у хаба, что выбрали на других устройствах. Открытое окно делает это само.
- `vpnhub shared alone youtube` оставляет выбор для сервиса только на этом компьютере, `together` снова делает его общим.
- `vpnhub shared lists` делает общими отдельные сайты из `vpnhub direct`.
- `vpnhub shared hub Дача` переносит хранение на другой ваш хаб.
- `vpnhub shared off` просит хаб всё забыть, и у каждого устройства остаётся своё. `on` включает общий выбор снова.

## Свой путь {#ways}

Отдельным сайтам можно дать свой город, а всё остальное пойдёт как обычно:

```console
$ vpnhub ways add youtube --to варшава
YouTube: через Варшава

$ vpnhub ways add example.com example.org --to амстердам --protocol xray
$ vpnhub ways remove youtube
```

Вместо сайтов можно назвать сервис, например `youtube` или `spotify`: он пойдёт со всеми своими адресами. `ai` — это ChatGPT, Claude,
Gemini и другие ИИ-сервисы сразу. Программе путь даёт `--app`:
`vpnhub ways add --app firefox --to варшава`. Вместо города подойдёт
[свой файл на весь интернет](#own). Свой путь важнее списка сайтов мимо VPN. `vpnhub` показывает его под состоянием VPN:

```console
$ vpnhub
● VPN включён: Амстердам, 45 мс
YouTube: через Хельсинки
```

## Остальные настройки {#settings}

```console
$ vpnhub settings
$ vpnhub settings block-ads on
$ vpnhub settings dns 9.9.9.9
$ vpnhub settings dns usual
```

Без имени команда покажет все настройки, с именем — одну. `usual` возвращает обычное значение. Включённый VPN применит
новое сам, выключенный останется выключенным.

| Настройка | Что делает | Значения |
|---|---|---|
| `autostart` | Включает VPN вместе с компьютером, если он был включён | `on`, `off` |
| `lock` | [Без VPN интернета нет](app.md#lock) | `on`, `off` |
| `home-network` | Принтер и роутер доступны при включённом VPN | `on`, `off` |
| `block-ads`, `block-fraud` | Закрывают рекламу со слежкой и сайты мошенников | `on`, `off` |
| `only-chosen` | Через VPN идут [только выбранные сайты](#only) | `on`, `off` |
| `only-programs` | Через VPN идут [только выбранные программы](#programs) | `on`, `off` |
| `direct-russian`, `direct-banks`, `direct-government`, `direct-hub` | Готовые списки [мимо VPN](#direct): российские сайты, банки, госсайты, список хаба | `on`, `off` |
| `count-traffic` | Считает, [какой сервис сколько занял](#need) | `on`, `off` |
| `dns` | Свой DNS-сервер | адрес, `tls://…`, `https://…` |
| `find-settings` | Подбирает настройки, если обычные в этой сети не проходят | `on`, `off` |
| `packet-size` | Размер пакета для AmneziaWG и OpenVPN | от 1000 до 1500 |
| `looks-like` | На какой браузер похож Xray | `chrome`, `firefox`, `safari`, `random` |
| `download-mbit`, `upload-mbit` | Скорость для Hysteria2 | от 1 до 10000 |
| `proxy`, `proxy-port` | Прокси для программ и его порт | `on`, `off`; от 1024 до 65535 |
| `guests`, `guests-port` | [Раздаёт VPN](#guests) приставке, телевизору и гостям, и порт для них | `on`, `off`; от 1024 до 65535 |
| `reports` | Сообщает хабу, какие его серверы не отвечают | `on`, `off` |
| `auto-update` | Обновляет приложение автоматически | `on`, `off` |
| `own-pause` | Своя длина паузы в окне | от 1 до 1440 минут |
| `hotkey` | Клавиши, которые включают VPN, пока открыто приложение | `ctrl+alt+v`, `off` |
| `theme`, `language` | Вид и язык окна | `system`, `light`, `dark`; `system`, `ru`, `en` |

### Сохранить настройки {#backup}

```console
$ vpnhub backup save vpn-hub-settings.json
$ vpnhub backup load vpn-hub-settings.json
```

Это тот же файл, что в окне: списки сайтов, свой путь, DNS и вид. Хабов, ключей и паролей в нём нет. Он годится и для
другого компьютера, но списки программ переносятся только на такую же систему. `vpnhub backup reset` возвращает исходные
настройки: списки сотрутся, а хабы, свои файлы и ключи останутся.

### Перенести на другое устройство {#move}

```console
$ vpnhub move give
$ vpnhub move take 'https://alexeyshalaev.github.io/vpn-hub/move/#…'
```

Свои подключения вместе с ключами и настройки идут [напрямую по домашней сети](app.md#move). Первая команда показывает
код для камеры телефона и ссылку для другого компьютера и ждёт 10 минут. Вторая берёт то, что отдают по ссылке. Можно и
наоборот: `take` без ссылки показывает код, а отдаёт телефон или `vpnhub move give '<ссылка>'`.

`--only connections` переносит только подключения, `--only settings` — только настройки. Команда спросит, кому отдать и
что взять; `--yes` отвечает «да» сразу. Ссылка открывает ключи: никому её не отправляйте.

## Другие VPN {#others}

Пока VPN Hub включён, `vpnhub others` показывает, какие ещё VPN работают на компьютере и мешают ли они ему.

- `vpnhub others off wireguard` выключает тот, который мешает, если это под силу приложению. Рабочий VPN без вашего
  согласия или `--yes` не выключится.
- `vpnhub others leave wireguard` оставляет его как есть, и окно больше о нём не спрашивает. `ask` отменяет это.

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

### Несколько хабов {#hubs}

`vpnhub hubs` показывает подключённые хабы, звёздочка стоит у того, через который работает VPN.

- `vpnhub hubs use Дача` переводит VPN на другой хаб.
- `vpnhub hubs rename Дача --name Дом` меняет название, его видно только здесь.
- `vpnhub hubs address Дача --to new.example.com` нужен, если хаб переехал, а приложение само об этом не узнало. Входить
  заново не придётся.
- `vpnhub hubs refresh` спрашивает у хабов, что нового.
- `vpnhub hubs remove Дача` отключает компьютер от хаба и стирает ключи. Чтобы вернуться, понадобится новый код.

### Поставить свой хаб {#setup}

```console
$ vpnhub setup 203.0.113.7
```

Понадобится новый сервер с Ubuntu или Debian. Команда спросит пароль от него, проверит сервер, покажет, что нашла, и
попросит придумать вход в панель. Потом поставит Docker, хаб и VPN и подключит этот компьютер. Это 5–10 минут, и сервер
работает сам: прервали команду, запустите её снова, и она продолжит с того же места.

- `--check` только смотрит и ничего не меняет.
- `ubuntu@203.0.113.7:2222` задаёт пользователя и порт, без них это `root` и 22.
- `--key ~/.ssh/id_ed25519` входит с ключом вместо пароля.
- `--phone`, `--domain` и `--name` задают логин в панель, свой домен и название сервера, `--yes` соглашается со всем.
- `--copy hub.vhb` ставит не новый хаб, а тот, что в [копии](#copies).
- Для скриптов пароли берутся из переменных `VPNHUB_SERVER_PASSWORD` (от сервера или файла ключа) и `VPNHUB_PANEL_PASSWORD`
  (новый, для панели).

Сервера ещё нет? `vpnhub hosters` перечисляет страны, `vpnhub hosters nl --pay sbp,ru_card` — хостеров с такой оплатой.
Что именно появится на сервере, написано [здесь](../deploy/app.md).

### Хаб на этом компьютере {#home}

```console
$ vpnhub home start
$ vpnhub home add 203.0.113.7
```

Первая команда скачивает хаб (около 60 МБ), запускает его и подключает к нему этот компьютер. Вторая ставит VPN на ваш
сервер, это 3–7 минут, а флаги `--check`, `--key`, `--name` и `--yes` у неё те же, что у [`setup`](#setup). Хаб работает, пока
открыто приложение VPN Hub. На компьютере без окон его держит `vpnhub home run`.

- `vpnhub home` говорит, работает ли хаб и есть ли новая версия, `update` обновляет его.
- `vpnhub home open` открывает панель, `open /devices` — сразу нужную страницу.
- `vpnhub home api GET /servers` спрашивает хаб напрямую. Так можно всё, что умеет панель, например из скрипта.
- `vpnhub home key` показывает ключ восстановления. Храните его в менеджере паролей.
- `vpnhub home stop` выключает хаб, `remove` удаляет его вместе с данными. VPN на серверах при этом работает.

[Переезжает](../deploy/computer.md#move) он так:

- `vpnhub home take hub.example.com` забирает сюда хаб с сервера, `vpnhub home back` возвращает его обратно.
- `vpnhub home move root@203.0.113.7` переносит хаб с этого компьютера на новый сервер.
- `vpnhub home cancel` отменяет переезд, который прервался.
- `vpnhub home take hub.vhb` поднимает здесь хаб из копии.

Когда такой хаб удобнее, чем на сервере, написано [здесь](../deploy/computer.md).

### Копии хаба {#copies}

```console
$ vpnhub copies on
```

Каждый день сохраняет на этот компьютер копию хаба с сервера, пока открыто приложение. Хранятся последние 14. Команда один
раз спросит ваш пароль от панели, нужны права администратора.

- `vpnhub copies` показывает, когда была последняя копия и где лежат файлы.
- `vpnhub copies now` сохраняет копию сейчас, `off` перестаёт их делать.
- Для скриптов пароль берётся из переменной `VPNHUB_PANEL_PASSWORD`, а ключ восстановления для `home take` и
  `setup --copy` — из `VPNHUB_RECOVERY_KEY`.

### Без хаба {#no-hub}

Хватит своего ключа, файла на весь интернет или [подписки](#subs):

```console
$ vpnhub import 'https://seller.example/sub/…'
$ vpnhub on
```

`vpnhub city`, `vpnhub auto` и остальные команды работают со своими серверами так же, как с городами хаба.
[Подробнее](app.md#no-hub).

## Написать владельцу хаба {#ask}

```console
$ vpnhub ask 'с утра всё медленно' --about slow
$ vpnhub ask
$ vpnhub ask done
```

Команда пробует каждый способ подключения и показывает, что уйдёт вместе с сообщением: работает ли VPN, какой город
выбран, какие серверы отвечают. Сайтов и адресов там нет. Без вашего согласия или `--yes` ничего не отправится.

`--about` уточняет, что случилось: `nothing` (ничего не открывается), `site` (не открывается один сайт), `slow`
(медленно), `breaks` (обрывается). `vpnhub ask` без сообщения показывает ответ, `done` закрывает вопрос.

## Свой файл WireGuard {#own}

```console
$ vpnhub import cluster.conf --name Кластер
$ vpnhub own names Кластер cluster.local
$ ssh node1.cluster.local
```

Через файл пойдут только сети из его `AllowedIPs`, а с `0.0.0.0/0` он станет ещё одним городом для `vpnhub city`. Что
это даёт и что делать, если не открывается, рассказано [в описании приложения](app.md#own).

- Вместо файла `.conf` подойдёт текстовый файл с ключом `vpn://` из AmneziaVPN.
- Ключ `vless://`, `trojan://`, `vmess://`, `ss://`, `hysteria2://` или `vpn://` можно передать и сразу, в кавычках:
  `vpnhub import 'vless://…'`. Он останется в истории терминала. Чтобы не остался, положите ключ в файл.
- `vpnhub import -` читает файл со стандартного ввода. Для файла WireGuard тогда нужно `--name`.
- `vpnhub own names <имя>` показывает имена, за которыми приложение ходит к DNS-серверу из файла. С именами в конце
  заменяет весь список.
- Сети совпали с другим включённым файлом? `import` добавит новый выключенным, а `own on` спросит. С `--yes` включится
  новый, а прежний выключится.
- `vpnhub own rename Кластер --name Работа` меняет название.
- `vpnhub own remove` стирает и ключи.

## Подписки {#subs}

```console
$ vpnhub import 'https://seller.example/sub/…' --servers 'Берлин, Рига'
$ vpnhub city Берлин
$ vpnhub subs update
```

[Подписка](app.md#own-subs) — это ссылка на список серверов. Каждый выбранный сервер становится городом.

- Без `--servers` берутся все серверы, если их не больше пяти. Если больше, команда перечислит их и попросит выбрать.
  Хватит части названия, `--servers all` берёт все.
- `vpnhub subs` показывает остаток трафика, срок, время обновления и серверы. Саму ссылку команда не показывает.
- `vpnhub subs update` загружает списки заново и берёт новые ключи. Окно приложения делает это само два раза в день. На
  компьютере без окна запускайте команду по расписанию.
- `vpnhub subs servers <название>` показывает, какие серверы есть в списке. С `--servers` меняет выбор.
- `vpnhub subs remove <название>` стирает ссылку и серверы из неё.

## Одна команда через VPN {#run}

`vpnhub run -- команда` пригодится, когда программа или сайт у вас идут мимо VPN, а один раз нужно через него. VPN
должен быть включён.

Команда получает адрес «Прокси для программ» в переменных `http_proxy`, `https_proxy` и `all_proxy`. Если этот прокси
выключен, `vpnhub` спросит, можно ли его включить. Он останется включённым, выключит его `vpnhub proxy off`. Пароль прокси
терминал не показывает, он виден в окне. `vpnhub proxy new-password` меняет его.

- **Понимают эти переменные:** git по `https`, curl, wget, pip, npm, cargo, go.
- **Не понимают:** ssh и git по `ssh`, ping, dig, многие программы на Node.js и почти все программы с окнами. Они пойдут
  своим обычным путём, и `vpnhub` об этом не узнает.

## Раздать VPN {#guests}

```console
$ vpnhub guests on
192.168.1.5, порт 11090, имя vpnhub. Пароль: vpnhub guests password
Просится без пароля: 192.168.1.35. Пустить: vpnhub guests let 192.168.1.35
$ vpnhub guests let 192.168.1.35 PlayStation
```

[Приставка, телевизор или гость](guests.md) без приложения выходят в интернет через этот компьютер, пока на нём включён
VPN. `password` показывает пароль, `new-password` меняет его, `forget PlayStation` закрывает вход. В другой сети раздача
закрыта, пока вы не выполните `vpnhub guests here`.

## Для скриптов {#scripts}

`--json` работает с любой командой. Поля могут добавляться, а те, что есть, не меняют имени и смысла. Токенов, ключей и
паролей в ответах нет, кроме ответа `vpnhub guests password`.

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
| `own` | [Свои файлы WireGuard](#own): `id`, `name`, `on`, `city` (`true`, если файл для всего интернета), `networks`, `names`, `health` (`ok`, `down` или `null`, если туда давно никто не обращался), `subscription` (название подписки или `null`) |
| `ways` | [Свой путь](app.md#ways) сайтов и программ: `sites`, `app`, `set` (`youtube`, `telegram`, `ai`), `title` (имя сервиса или программы), `city`, `protocol` (`null`, если выбирается сам), `state` (`ok`; `usual`, если город молчит и сайты идут обычным путём; `closed`, если молчит свой файл; `null`, если туда давно никто не обращался) |

| `problem` | Причина |
|---|---|
| `no_hub` | Хаб не подключён или отключил этот компьютер, и [своего сервера](#no-hub) для всего интернета нет |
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
| `protocols` | `city`, `only` (единственный выбранный способ или `null`) и список `protocols` по порядку: `protocol`, `name`, `on`, `ready`, `state`, `reason`, `delayMs`, `inUse` |
| `direct` | `onlyChosenInVpn`, `sites`, `inside` (всё равно через VPN), `vpnSites`, `lists` (`banks`, `gov`, `ru`), `hubSites` |
| `auto` | `chosen` (`true`, если выбрано «Авто») и список `cities` по порядку: `id`, `name`, `location`, `on`, `ready` |
| `through` | `on`, `auto` (первый сервер выбирается сам), `city` (он же, если выбран вами) |
| `ways` | Список `ways`, как у `status` |
| `only` | `on` (через VPN идёт только этот список), `sites` |
| `need` | Список `needs`. С именем сервиса — один ответ: `id`, `kind`, `name`, `sites`, `way` (`vpn`, `direct`, `auto` или `null`), `now` (куда это ведёт сейчас), `withoutVpn` (`null` или `result`: `opens`, `refuses`, `closed`, `unsure`, и ещё `why`, `at`) |
| `programs` | `onlyChosenInVpn` (через VPN идут только отмеченные) и список `programs`: `id`, `name`, `marked`. С `all` в нём все программы |
| `advice` | `advice` (`null` или `id`, `name`, `vpnBytes`, `allBytes`, `at`), `quiet` (про что больше не советовать) |
| `shared` | `on`, `hub`, `unsent` (о чём хаб ещё не знает), `alone` (только на этом компьютере) |
| `traffic` | `counting`, `days`, `from` (первый день, о котором что-то известно) и список `items`: `id`, `kind`, `name`, `vpnBytes`, `directBytes` |
| `connections` | Список `connections`: `site`, `way` (`vpn`, `direct`, `own`, `blocked`), `city`, `protocol`, `own`, `bytes` |
| `blocked` | `ads` и `fraud` (включены ли списки), `allowed` и список `closed`: `site`, `list` (`ads`, `fraud`), `count`, `at` |
| `allow` | `sites` |
| `why` | `onlyPrograms` (правила только для отмеченных программ) и список `sites`: `site`, `way` (`vpn`, `direct`, `city`, `own`, `blocked`), `city`, `own`, `rule` (`own`, `fraud`, `way`, `program`, `service`, `inside`, `only`, `site`, `hub`, `home`, `ads`, `list`, `rest`), `by` (строка, которая решила) |
| `compare` | `id`, `name`, `withoutVpn` и список `cities`, лучшие первыми: `city`, `protocol`, `result` (`opens`, `refuses`, `closed`, `unsure`), `why`, `ms` |
| `plan`, `apply` | Список `commands`: `command`, `changes` (`false`, если уже так). `reconnects`, `days`, `vpnBytesBefore`, `vpnBytesAfter` и список `moves`: `id`, `kind`, `name`, `bytes`, `from` и `to` с полями, как у `why`. У `apply` ещё `applied` |
| `undo` | `undone`: отменённые команды |
| `ai` | `guide`: текст, `version` |
| `assistants` | `command` (что запускает программа, с аргументом `mcp`) и список `programs`: `id`, `name`, `connected`, `readOnly`, `needsRestart` (программу надо открыть заново), `files`. С `connect` и `disconnect` — одна программа |
| `snapshot` | `version`, `system`, `text` и ответы команд `status`, `cities`, `need`, `direct`, `allow`, `ways`, `programs`, `traffic`, `connections`, `blocked`, `advice` под их именами. `settings` — имя и значение. У трафика и открытых сайтов есть ещё `goes`, `rule`, `by` и `withoutVpn`. Длинные списки обрезаны, сколько осталось, говорит `more` |
| `ai` | `guide`, `version` |
| `help` | `help` и список `commands`: `name`, `args`, `options`, `about`, `more`, `examples` |
| `settings` | Список `settings`: `name`, `value`, `usual`, `values` (`null`, если подходит не только слово из списка), `about`. С именем — одна настройка |
| `proxy` | `on`, `address`, `user`, `state` (`open`, `busy` или `null`) |
| `others` | Список `others`: `id`, `name`, `clashes` (мешает), `canTurnOff`, `work` (похож на рабочий), `left` (оставлен как есть) |
| `backup` | `done`. `backup save -` печатает сам файл |
| `move` | `done` (`give` или `take`), `device`, списки названий `added`, `renewed`, `off` (выключены: те же сети у другого подключения), `settings`. Ссылка печатается раньше, в поток ошибок |
| `setup` | `running`, `done`, `steps` (`id`, `state`), `url` (адрес панели), `key` (ключ восстановления), `log`, `trouble`. С `--check`: `ready`, `findings`, `country`, `hub` |
| `home` | `stage` (`none`, `loading`, `starting`, `ready`, `trouble`, `off`), `version`, `newer`, `kept` (хаб сейчас кто-то держит), `url`, `trouble`, `place` (`from`, `to`, `host`, если хаб переезжал) |
| `copies` | `folder`, `hubs` (по `id` хаба: `name`, `at`, `trouble`) и список `files`, новые первыми: `path`, `hub`, `at`, `size` |
| `hubs` | Список `hubs`: `id`, `name`, `url`, `account`, `active`, `disconnected` (хаб отключил этот компьютер) |
| `ask` | `request`: `null` или `at`, `about`, `text`, `state` (`waiting`, `answered`, `closed`), `answer`, `offer` (что советует владелец) |
| `check` | `works`, `hubAnswers`, `hub` и список `connections`: `city`, `protocol`, `ms`, `problem` |
| `check <сайт>` | `site`, `opens`, `ms`, `way` (`vpn`, `direct`, `own`, `blocked`, `unknown`), `city`, `protocol`, `own` (имя своего файла) |
| `connect` | `hub` и список `cities`: `id`, `name`, `location`, `ready` |
| `import`, `own on` | Поля файла, как в `own` у `status`, и ещё `answers` (сервер ответил), `sameAsHome` (такие же адреса вокруг компьютера), `ignored` (пропущенные строки) |
| `own`, `own off`, `own rename`, `own remove` | Список `own`. `own names` отвечает полями одного файла |
| `import` со ссылкой или списком ключей | `sub` (подписка или `null`), список `own`, `skipped` (серверы, которые не подошли: `name`, `why`) |
| `subs`, `subs update`, `subs rename`, `subs remove`, `subs servers --servers` | Список `subs`: `id`, `name`, `updated`, `usedBytes`, `limitBytes`, `expires`, `site`, `support`, `servers`, `gone` (чего в списке больше нет) |
| `subs servers` | Списки `servers` (`name`, `protocol`, `chosen`) и `skipped` |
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

Дополняются команды, города, сервисы и настройки. На Linux это уже работает, если дополнение включено в самой оболочке.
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
