# The app in the terminal

The app for Windows, macOS and Linux comes with the command `vpnhub`. It can do everything that the window can: it turns
the VPN on, changes the city and any setting, shows whether the connection works. It is handy if you live in the terminal anyway, work on a computer
over SSH, or want to turn the VPN on from a script.

It does not need the window. If the window is open, changes made in the terminal show up there within a second, and the
other way round.

There is nothing extra to install. On Windows, open the terminal again after installing the app, otherwise it does not
find the command. On Linux, do not mix them up: `vpnhub` is the command, and `vpn-hub` opens the window.

## Examples {#examples}

```console
$ vpnhub
● The VPN is on: Amsterdam, 45 ms

$ vpnhub on
● The VPN is on: Amsterdam, 45 ms

$ vpnhub cities
   City       Where        Delay
*  Amsterdam  Netherlands  45 ms
   Warsaw     Poland       62 ms

$ vpnhub city wars
Switching: Warsaw…
● The VPN is on: Warsaw, 62 ms

$ vpnhub city auto
Switching: automatic…
● The VPN is on: Amsterdam, 45 ms

$ vpnhub direct add example.com
example.com: now goes past the VPN

$ vpnhub check example.com
example.com: direct, past the VPN. It opens in 180 ms

$ vpnhub run -- git clone https://github.com/golang/example
Cloning into 'example'...

$ vpnhub connect hub.example.com
Opening the browser. Sign in on the page of the hub and press "Connect", it goes on here by itself.
Done. The cities: Amsterdam, Warsaw. To turn the VPN on: vpnhub on

$ vpnhub pause 15m
○ The VPN is paused until 15:40 and comes back by itself. To turn it on now: vpnhub on

$ vpnhub off
○ The VPN is off
```

`vpnhub on` and `vpnhub city` return when the internet really goes through the VPN. If that does not happen within 45
seconds, the command says why and ends with an error. To set another limit: `--timeout 90`.

You can write a city in Russian or in Latin letters, and the beginning of the name is enough. If several cities fit, the
command asks you to write more letters.

## All commands {#commands}

| Command | What it does |
|---|---|
| `vpnhub`, `vpnhub status` | Tells whether the VPN works |
| `vpnhub on`, `off`, `toggle` | Turns it on, turns it off, switches between the two |
| `vpnhub pause <time>` | Turns the VPN off for a while, then it [comes back by itself](app.md#pause): `15m`, `1h`, `1h30m`. Without a time, 15 minutes |
| `vpnhub cities` | Shows the cities. The delay is known while the VPN is on |
| `vpnhub city <city>` | Changes the city, `auto` brings back the automatic choice |
| `vpnhub protocols <city>` | Shows the [protocols](#protocols) of a city. `order`, `on`, `off`, `only` and `reset` change them |
| `vpnhub auto` | Shows which cities [the automatic choice](#cities) takes, and in which order. `order`, `on`, `off` and `reset` change this |
| `vpnhub through <city>` | Reaches the city [through one more server](app.md#through). `auto` picks it by itself, `off` turns it off |
| `vpnhub ways` | Shows the [own ways](#ways) of sites and services. `add` and `remove` change them |
| `vpnhub direct` | Shows the sites that go [past the VPN](#direct). `add` and `remove` change the list |
| `vpnhub only` | Shows the sites that are [the only ones in the VPN](#only). `add` and `remove` change the list |
| `vpnhub programs` | Shows the programs that go [past the VPN](#programs). `add` and `remove` change the list, `all` shows all programs |
| `vpnhub need <service>` | Shows whether a service [needs the VPN](#need). `vpn`, `direct`, `auto` and `usual` change this, `check` finds out |
| `vpnhub traffic <days>` | Shows [how much every service has taken](#need). `forget` erases the numbers |
| `vpnhub advice` | Shows the advice about [what may do without the VPN](#need). `yes`, `later` and `never` answer it |
| `vpnhub shared` | Shows whether your devices [have the same choice](#shared). `sync`, `on`, `off` and other words change this |
| `vpnhub connections` | Shows which sites are open now, and which way they go |
| `vpnhub blocked` | Shows what the lists of advertising and fraud have closed |
| `vpnhub allow` | Shows the sites that stay open whatever these lists say. `add` and `remove` change them |
| `vpnhub why <site>` | Tells which way a site goes [and why](ai.md#plan). Opens nothing |
| `vpnhub compare <site>` | Opens a site without the VPN and through every city and tells [where it opens](ai.md#compare) |
| `vpnhub plan`, `apply`, `undo` | Shows what several commands would change, [carries them out at once](ai.md#plan) and takes them back |
| `vpnhub ai` | Prints the instructions for an [AI assistant](ai.md), with `--chat` it makes a text for a chat that runs no commands |
| `vpnhub assistants` | [Connects](ai.md#programs) Claude Desktop, LM Studio, Cursor or Jan |
| `vpnhub snapshot` | Gives everything about the VPN in one answer, for an [assistant](ai.md#privacy) or a script |
| `vpnhub settings` | Shows and changes [all other settings](#settings) |
| `vpnhub proxy` | Shows the proxy for programs. `on`, `off` and `new-password` change it |
| `vpnhub others` | Shows [other VPNs](#others) on the computer. `off`, `leave` and `ask` decide what to do about them |
| `vpnhub backup` | [Saves the settings to a file](#backup), takes them from a file or goes back to the defaults |
| `vpnhub guests` | [Shares the VPN](#guests) with a console, a television or a guest without the app |
| `vpnhub move` | [Gives your own connections and settings](#move) to another device, or takes them from it |
| `vpnhub check` | Tries every way of connecting. With the address of a site, tells which way it goes |
| `vpnhub connect <link or address>` | Connects a hub |
| `vpnhub setup <address of a server>` | [Puts a hub of your own](#setup) on a server. With `--check` it only looks at it |
| `vpnhub home` | Keeps [a hub on this computer](#home): `start`, `stop`, `add`, `open`, `move` and others |
| `vpnhub copies` | [Saves a copy](#copies) of a hub on a server here every day: `on`, `off`, `now` |
| `vpnhub hosters <country>` | Shows where to rent a server for a hub of your own, and how it is paid |
| `vpnhub hubs` | Shows the [connected hubs](#hubs). `use`, `rename`, `address`, `refresh` and `remove` change them |
| `vpnhub notice` | Shows the announcements of the owner of the hub, `done` closes them. `vpnhub status` shows them too |
| `vpnhub ask <message>` | [Tells the owner of the hub](#ask) that the VPN does not work. Without a message, shows the answer |
| `vpnhub import <file, key or link>` | Adds [a WireGuard file, a key](#own) or [a subscription](#subs) of your own |
| `vpnhub own` | Shows your own files. `on`, `off`, `rename` and `remove` turn them on, turn them off, rename and remove them |
| `vpnhub subs` | Shows the [subscriptions](#subs). `update`, `servers`, `rename` and `remove` load them again, change the servers, rename and remove them |
| `vpnhub run -- <command>` | Runs one command through the VPN |
| `vpnhub logs` | Shows the last events: who has turned the VPN off and why it has connected again. With `-f` waits for new ones |
| `vpnhub update` | Installs a new version of the app. On Windows, running `vpnhub` commands are closed when this happens. `--check` only tells whether there is one |
| `vpnhub version` | Shows the version |
| `vpnhub completion <shell>` | Turns on completion with Tab |
| `vpnhub help <command>` | Tells more about a command |

The language is the one of the system: Russian or English.

## Protocols {#protocols}

The VPN takes the first protocol that answers. The hub sets the order, and you can change it for every city:

```console
$ vpnhub protocols amsterdam
   Protocol       In commands  Delay
*  Xray Reality   xray         48 ms
   Hysteria2      hysteria2    51 ms
   AmneziaWG      awg          no answer
```

The star marks the protocol that works now. Without a city the command is about the one that the internet goes through.

- `vpnhub protocols amsterdam order hysteria2 xray` puts the named protocols first, the rest follow.
- `vpnhub protocols amsterdam off awg` forbids a protocol, `on` allows it again. At least one has to stay.
- `vpnhub protocols amsterdam only xray` leaves a single one, even if it does not answer. To allow the others again,
  write `order`, `on`, `off` or `reset`.
- `vpnhub protocols amsterdam reset` brings back the order of the hub.

These are the same settings as in the window of the app, so it shows the same at once. A VPN that is on applies them by
itself, one that is off stays off.

## The order of cities for the automatic choice {#cities}

The automatic choice takes the first city from the top that answers.

- `vpnhub auto order warsaw amsterdam` puts the named cities first, the rest follow.
- `vpnhub auto off vienna` keeps the automatic choice from taking a city, `on` allows it again. At least one has to stay.
- `vpnhub auto reset` brings back the order of the hub.

Put a city of two words in quotes: `vpnhub auto off "new york"`.

## Sites past the VPN {#direct}

```console
$ vpnhub direct
example.com
Direct besides them: Russian sites
In the VPN anyway: vk.com
```

`vpnhub direct add` lets a site go direct, `vpnhub direct remove` takes it back into the VPN. You can also take back a site
from a ready-made list: `vpnhub direct remove vk.com` leaves the other Russian sites as they are, and
`vpnhub direct add vk.com` undoes it. `vpnhub settings direct-russian off` turns off the list itself.

### Only chosen sites in the VPN {#only}

Sometimes you need the opposite: a few sites use the VPN and everything else goes direct.

```console
$ vpnhub only add example.com
$ vpnhub settings only-chosen on
```

To go back: `vpnhub settings only-chosen off`. The list is kept.

### Many sites at once {#many}

Write `-` instead of the sites, and `direct`, `only` and `allow` read them from the standard input: one on a line, or the
file that Amnezia saves. Lines without a site are left out.

```console
$ vpnhub direct add - < sites.txt
```

## Programs past the VPN {#programs}

```console
$ vpnhub programs all
$ vpnhub programs add firefox
$ vpnhub programs remove firefox
```

A part of the name is enough. `vpnhub programs all` looks for programs for a few seconds. It also shows the name that the
VPN knows them by, and you can write that one too.

After `vpnhub settings only-programs on` another list is in use: only the programs in it use the VPN, and all others go
direct.

## Which services need the VPN {#need}

`vpnhub need` chooses the way of a whole service, with all its addresses. Any site of it will do too.

```console
$ vpnhub need youtube check
YouTube: as usual. Without the VPN in this network: opens, but stands still

$ vpnhub need spotify auto
Spotify: by itself, now direct. Without the VPN in this network: opens
```

- `vpn` and `direct` lead the service through the VPN or past it.
- `auto` leads it direct in the networks where it opens without the VPN, and through the VPN in all others.
- `usual` takes the choice away, and the service goes like everything else.

The VPN does not connect again for this. The check goes past the VPN, so the provider sees the name of the site.

`vpnhub traffic` shows what takes the most. The app starts counting after `vpnhub settings count-traffic on`. The numbers
stay on this computer, `vpnhub traffic forget` erases them. While the window runs, the app also notices a service that seems
to need no VPN. `vpnhub advice` shows this advice.

### The same choice on your devices {#shared}

The choice is [the same on all your devices](app.md#needs), and a hub keeps it. The command passes changes on at once.

- `vpnhub shared sync` asks the hub what your other devices have chosen. An open window does this by itself.
- `vpnhub shared alone youtube` keeps the choice about a service on this computer only, `together` makes it common again.
- `vpnhub shared lists` makes the single sites of `vpnhub direct` common.
- `vpnhub shared hub Cottage` lets another hub of yours keep it.
- `vpnhub shared off` asks the hub to forget everything, and every device keeps its own. `on` turns it on again.

## Own ways {#ways}

Some sites can have a city of their own while everything else goes as usual:

```console
$ vpnhub ways add youtube --to warsaw
YouTube: through Warsaw

$ vpnhub ways add example.com example.org --to amsterdam --protocol xray
$ vpnhub ways remove youtube
```

Instead of sites you can name a service, such as `youtube` or `spotify`: it goes with all its addresses. `ai` stands for ChatGPT,
Claude, Gemini and other AI services at once. `--app` gives a way to a program:
`vpnhub ways add --app firefox --to warsaw`. Instead of a city you can name
[a file of your own for the whole internet](#own). An own way comes before the list of sites past the VPN. `vpnhub` shows
it below the state of the VPN:

```console
$ vpnhub
● The VPN is on: Amsterdam, 45 ms
YouTube: through Helsinki
```

## All other settings {#settings}

```console
$ vpnhub settings
$ vpnhub settings block-ads on
$ vpnhub settings dns 9.9.9.9
$ vpnhub settings dns usual
```

Without a name the command shows all settings, with a name one of them. `usual` brings back the usual value. A VPN that is
on takes the change by itself, one that is off stays off.

| Setting | What it does | Values |
|---|---|---|
| `autostart` | Turns the VPN on with the computer when it was on before | `on`, `off` |
| `lock` | [No internet without the VPN](app.md#lock) | `on`, `off` |
| `home-network` | The printer and the router stay reachable while the VPN is on | `on`, `off` |
| `block-ads`, `block-fraud` | Close advertising with tracking, and sites of fraud | `on`, `off` |
| `only-chosen` | [Only the chosen sites](#only) use the VPN | `on`, `off` |
| `only-programs` | [Only the chosen programs](#programs) use the VPN | `on`, `off` |
| `direct-russian`, `direct-banks`, `direct-government`, `direct-hub` | The ready-made lists [past the VPN](#direct): Russian sites, banks, government sites, the list of the hub | `on`, `off` |
| `count-traffic` | Counts [how much every service takes](#need) | `on`, `off` |
| `dns` | A DNS server of your own | an address, `tls://…`, `https://…` |
| `find-settings` | Finds other settings where the usual ones do not get through | `on`, `off` |
| `packet-size` | The size of a packet for AmneziaWG and OpenVPN | from 1000 to 1500 |
| `looks-like` | The browser that Xray looks like | `chrome`, `firefox`, `safari`, `random` |
| `download-mbit`, `upload-mbit` | The speed for Hysteria2 | from 1 to 10000 |
| `proxy`, `proxy-port` | The proxy for programs and its port | `on`, `off`; from 1024 to 65535 |
| `guests`, `guests-port` | [Shares the VPN](#guests) with consoles, televisions and guests, and the port for them | `on`, `off`; from 1024 to 65535 |
| `reports` | Tells the hub which of its servers do not answer | `on`, `off` |
| `auto-update` | Installs new versions of the app by itself | `on`, `off` |
| `own-pause` | Your own length of a pause in the window | from 1 to 1440 minutes |
| `hotkey` | The keys that turn the VPN on while the app is open | `ctrl+alt+v`, `off` |
| `theme`, `language` | The look and the language of the window | `system`, `light`, `dark`; `system`, `ru`, `en` |

### Save the settings {#backup}

```console
$ vpnhub backup save vpn-hub-settings.json
$ vpnhub backup load vpn-hub-settings.json
```

This is the same file as in the window: the lists of sites, own ways, DNS and the look. It has no hubs, keys or passwords.
Another computer may take it too, but the lists of programs move only to the same system. `vpnhub backup reset` goes back to
the default settings: the lists are erased, while hubs, your own files and keys stay.

### Move to another device {#move}

```console
$ vpnhub move give
$ vpnhub move take 'https://alexeyshalaev.github.io/vpn-hub/move/#…'
```

Your own connections with their keys, and the settings, go [straight through the home network](app.md#move). The first
command shows a code for the camera of a phone and a link for another computer, and waits for 10 minutes. The second one
takes what is given by the link. The other way round works too: `take` without a link shows a code, and a phone or
`vpnhub move give '<link>'` gives.

`--only connections` moves only the connections, `--only settings` only the settings. The command asks whom to give to and
what to take; `--yes` says yes at once. The link opens the keys: send it to nobody.

## Other VPNs {#others}

While VPN Hub is on, `vpnhub others` shows which other VPNs run on the computer and whether they are in its way.

- `vpnhub others off wireguard` turns off the one that is in the way, if the app is able to. The VPN of a company does not go
  off unless you agree or add `--yes`.
- `vpnhub others leave wireguard` lets it be, and the window asks no more about it. `ask` undoes this.

## If the internet is closed {#closed}

With the setting ["No internet without the VPN"](app.md#lock), the computer does not let programs reach the internet while
the VPN does not work. `vpnhub` tells you about it. To open the internet: `vpnhub off`.

The command says that the service does not answer? It also names the way to open the internet without the service. You need
administrator rights:

| System | Command |
|---|---|
| Windows, "Terminal (Admin)" | `& "$env:ProgramFiles\VPN Hub\vpnhub-service.exe" open` |
| macOS | `sudo /Library/PrivilegedHelperTools/vpn-hub-service open` |
| Linux | `sudo /opt/vpn-hub/vpnhub-service open` |

## Connect a hub {#connect}

- **By its address:** `vpnhub connect hub.example.com`. The browser opens, sign in there as usual. If the browser asks
  whether to open VPN Hub, agree.
- **With a code:** `vpnhub connect hub.example.com --code ABCD2345`. This is the way over SSH, where there is no browser.
  The panel gives you the code: **My VPN → Add device → VPN Hub app**.
- **With a link from the panel:** `vpnhub connect 'https://hub.example.com/pair#ABCD2345'`. The quotes are needed. The
  command shows whose hub it is and asks you to agree, `--yes` answers in advance.

### Several hubs {#hubs}

`vpnhub hubs` shows the connected hubs, and the star marks the one that the VPN uses.

- `vpnhub hubs use Cottage` moves the VPN to another hub.
- `vpnhub hubs rename Cottage --name Home` changes the name, which is seen only here.
- `vpnhub hubs address Cottage --to new.example.com` helps when the hub has moved and the app has not found out by itself. You
  do not have to sign in again.
- `vpnhub hubs refresh` asks the hubs for news.
- `vpnhub hubs remove Cottage` disconnects the computer from the hub and erases the keys. To come back you need a new code.

### Put a hub of your own on a server {#setup}

```console
$ vpnhub setup 203.0.113.7
```

It takes a new server with Ubuntu or Debian. The command asks for its password, checks the server, shows what it has found
and asks you to think of a login for the panel. Then it installs Docker, the hub and a VPN and connects this computer. That
takes 5–10 minutes, and the server works by itself: stop the command, run it again, and it goes on from the same place.

- `--check` only looks and changes nothing.
- `ubuntu@203.0.113.7:2222` sets the user and the port, without them it is `root` and 22.
- `--key ~/.ssh/id_ed25519` comes in with a key instead of a password.
- `--phone`, `--domain` and `--name` set the login of the panel, a domain of your own and the name of the server, `--yes`
  agrees to everything.
- `--copy hub.vhb` puts there not a new hub but the one in the [copy](#copies).
- In scripts the passwords come from the variables `VPNHUB_SERVER_PASSWORD` (of the server or of the key file) and
  `VPNHUB_PANEL_PASSWORD` (a new one, for the panel).

No server yet? `vpnhub hosters` lists the countries, `vpnhub hosters nl --pay card,paypal` the companies that take such a
payment. What exactly appears on the server is told [here](../deploy/app.md).

### A hub on this computer {#home}

```console
$ vpnhub home start
$ vpnhub home add 203.0.113.7
```

The first command downloads the hub (about 60 MB), starts it and connects this computer to it. The second one puts a VPN
on your server, which takes 3–7 minutes, and its flags `--check`, `--key`, `--name` and `--yes` are those of [`setup`](#setup).
The hub runs while the app VPN Hub is open. On a computer without windows `vpnhub home run` keeps it.

- `vpnhub home` tells whether the hub runs and whether there is a new version, `update` updates it.
- `vpnhub home open` opens the panel, `open /devices` a page of it.
- `vpnhub home api GET /servers` asks the hub directly. That does everything the panel can, in a script for example.
- `vpnhub home key` shows the recovery key. Keep it in a password manager.
- `vpnhub home stop` turns the hub off, `remove` deletes it with its data. The VPN on the servers goes on working.

This is how it [moves](../deploy/computer.md#move):

- `vpnhub home take hub.example.com` takes the hub from its server to this computer, `vpnhub home back` returns it.
- `vpnhub home move root@203.0.113.7` moves the hub from this computer to a new server.
- `vpnhub home cancel` calls off a move that was cut off.
- `vpnhub home take hub.vhb` brings a hub back here from a copy.

When such a hub is handier than one on a server is told [here](../deploy/computer.md).

### Copies of a hub {#copies}

```console
$ vpnhub copies on
```

Saves a copy of a hub on a server to this computer every day, while the app is open. The last 14 are kept. The command asks
for your password of the panel once, it takes the rights of an administrator.

- `vpnhub copies` shows when the last copy was made and where the files are.
- `vpnhub copies now` saves a copy at once, `off` stops making them.
- In scripts the password comes from the variable `VPNHUB_PANEL_PASSWORD`, and the recovery key for `home take` and
  `setup --copy` from `VPNHUB_RECOVERY_KEY`.

### Without a hub {#no-hub}

A key of your own, a file for the whole internet or [a subscription](#subs) is enough:

```console
$ vpnhub import 'https://seller.example/sub/…'
$ vpnhub on
```

`vpnhub city`, `vpnhub auto` and the other commands work with your own servers as with the cities of a hub.
[More about it](app.md#no-hub).

## Write to the owner of the hub {#ask}

```console
$ vpnhub ask 'everything is slow since this morning' --about slow
$ vpnhub ask
$ vpnhub ask done
```

The command tries every way of connecting and shows what goes along with the message: whether the VPN works, which city is
chosen, which servers answer. Never sites or addresses. Nothing is sent unless you agree or add `--yes`.

`--about` tells what has happened: `nothing` (nothing opens), `site` (one site does not open), `slow`, `breaks` (it keeps
breaking). `vpnhub ask` without a message shows the answer, `done` closes the question.

## A WireGuard file of your own {#own}

```console
$ vpnhub import cluster.conf --name Cluster
$ vpnhub own names Cluster cluster.local
$ ssh node1.cluster.local
```

Only the networks from its `AllowedIPs` go through the file, and with `0.0.0.0/0` it becomes one more city for
`vpnhub city`. What this gives you and what to do if something does not open is told
[in the description of the app](app.md#own).

- Instead of a `.conf` file, a text file with a `vpn://` key from AmneziaVPN will do.
- You can also pass a `vless://`, `trojan://`, `vmess://`, `ss://`, `hysteria2://` or `vpn://` key itself, in quotes:
  `vpnhub import 'vless://…'`. It stays in the history of the terminal. Put the key into a file to avoid that.
- `vpnhub import -` reads the file from the standard input. A WireGuard file then needs `--name`.
- `vpnhub own names <name>` shows the names that the app looks up on the DNS server from the file. With names at the end,
  it replaces the whole list.
- The networks are the same as in another file that is on? `import` adds the new file turned off, and `own on` asks you.
  With `--yes`, the new one is turned on and the previous one is turned off.
- `vpnhub own rename Cluster --name Work` changes the name.
- `vpnhub own remove` erases the keys too.

## Subscriptions {#subs}

```console
$ vpnhub import 'https://seller.example/sub/…' --servers 'Berlin, Riga'
$ vpnhub city Berlin
$ vpnhub subs update
```

[A subscription](app.md#own-subs) is a link to a list of servers. Each chosen server becomes a city.

- Without `--servers` all servers are taken if there are five or fewer. If there are more, the command names them and asks you
  to choose. A part of a name is enough, `--servers all` takes all.
- `vpnhub subs` shows the traffic left, the last day, the time of the update and the servers. The link itself is never shown.
- `vpnhub subs update` loads the lists again and takes new keys. The window of the app does it by itself twice a day. On a
  computer without a window, run the command on a schedule.
- `vpnhub subs servers <name>` shows the servers of the list. With `--servers`, it changes the choice.
- `vpnhub subs remove <name>` erases the link and its servers.

## One command through the VPN {#run}

`vpnhub run -- command` is useful when a program or a site normally goes past the VPN, but this once you need it to go
through. The VPN has to be on.

The command gets the address of the "Proxy for programs" in the variables `http_proxy`, `https_proxy` and `all_proxy`. If
this proxy is off, `vpnhub` asks whether it may turn it on. It stays on, and `vpnhub proxy off` turns it off. The terminal
does not show the password of the proxy, the window does. `vpnhub proxy new-password` changes it.

- **These understand the variables:** git over `https`, curl, wget, pip, npm, cargo, go.
- **These do not:** ssh and git over `ssh`, ping, dig, many Node.js programs and almost all programs with windows. They go
  their usual way, and `vpnhub` does not find out about it.

## Share the VPN {#guests}

```console
$ vpnhub guests on
192.168.1.5, port 11090, the name is vpnhub. The password: vpnhub guests password
Asks to come in without a password: 192.168.1.35. To let it in: vpnhub guests let 192.168.1.35
$ vpnhub guests let 192.168.1.35 PlayStation
```

[A console, a television or a guest](guests.md) without the app goes online through this computer while its VPN is on.
`password` shows the password, `new-password` changes it, and `forget PlayStation` closes the door. In another network
sharing is closed until you run `vpnhub guests here`.

## For scripts {#scripts}

`--json` works with any command. New fields may be added, but the existing ones keep their names and meaning. The answers
contain no tokens, keys or passwords, except the one of `vpnhub guests password`.

`vpnhub status --json`; `on`, `off`, `toggle`, `pause` and `city` give the same answer:

```json
{
  "state": "on",
  "working": true,
  "problem": null,
  "city": { "id": "s1", "name": "Amsterdam", "location": "Netherlands" },
  "chosen": null,
  "through": null,
  "protocol": "xray",
  "delayMs": 45,
  "hub": { "name": "Home", "url": "https://hub.example.com" },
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

| Field | Value |
|---|---|
| `state` | `on`, `connecting` or `off` |
| `working` | `true` if the internet goes through the VPN now |
| `problem` | `null` or the reason, see below |
| `city` | The city that the internet goes through. `null` if the VPN is off |
| `chosen` | The city you have chosen. `null` means "Automatic" |
| `through` | [Another server](app.md#through) that the VPN goes through on its way to the city. `null` if this way is off |
| `pausedUntil` | When the [pause](app.md#pause) ends and the VPN comes back by itself. `null` if there is no pause |
| `internetClosed` | `true` if there is no internet at all now: the VPN does not work, and [without it the internet is closed](#closed) |
| `lookingForSettings` | `true` while the app is finding settings for this network |
| `foundSettings` | What was found: the look of Xray `firefox`, `safari` or `chrome`, the start of AmneziaWG `quic`, `noise` or `plain`, small packets `small`. `null` if the usual ones work |
| `own` | [WireGuard files of your own](#own): `id`, `name`, `on`, `city` (`true` if the file is for the whole internet), `networks`, `names`, `health` (`ok`, `down`, or `null` if nobody has used it for a long time), `subscription` (the name of the subscription or `null`) |
| `ways` | [Ways of their own](app.md#ways) for sites and programs: `sites`, `app`, `set` (`youtube`, `telegram`, `ai`), `title` (the name of the service or the program), `city`, `protocol` (`null` if it is chosen automatically), `state` (`ok`; `usual` if the city does not answer and the sites go the usual way; `closed` if your own file does not answer; `null` if nobody has used it for a long time) |

| `problem` | Reason |
|---|---|
| `no_hub` | No hub is connected, or the hub has disconnected this computer, and there is no [server of your own](#no-hub) for the whole internet |
| `no_server` | The chosen city or all cities are not available |
| `failed` | The VPN did not turn on |
| `other_vpn` | Another VPN is in the way |
| `no_answer` | The servers do not answer |
| `only_permitted_sites` | The operator lets through only permitted sites. Wi-Fi helps |
| `not_closed` | The VPN works, but the computer did not let the app close the internet without it |

The other commands:

| Command | Answer |
|---|---|
| `cities` | `auto` and the list `cities`: `id`, `name`, `location`, `hub`, `ready`, `state`, `reason`, `delayMs`, `inUse`, `chosen` |
| `protocols` | `city`, `only` (the single chosen protocol or `null`) and the list `protocols` in order: `protocol`, `name`, `on`, `ready`, `state`, `reason`, `delayMs`, `inUse` |
| `direct` | `onlyChosenInVpn`, `sites`, `inside` (in the VPN anyway), `vpnSites`, `lists` (`banks`, `gov`, `ru`), `hubSites` |
| `auto` | `chosen` (`true` when the choice is automatic) and the list `cities` in order: `id`, `name`, `location`, `on`, `ready` |
| `through` | `on`, `auto` (the first server is picked by itself), `city` (that server when you have chosen it) |
| `ways` | The list `ways`, as in `status` |
| `only` | `on` (only this list uses the VPN), `sites` |
| `need` | The list `needs`. With the name of a service, one answer: `id`, `kind`, `name`, `sites`, `way` (`vpn`, `direct`, `auto` or `null`), `now` (where that leads now), `withoutVpn` (`null`, or `result`: `opens`, `refuses`, `closed`, `unsure`, and also `why`, `at`) |
| `programs` | `onlyChosenInVpn` (only the marked ones use the VPN) and the list `programs`: `id`, `name`, `marked`. With `all`, every program is in it |
| `advice` | `advice` (`null`, or `id`, `name`, `vpnBytes`, `allBytes`, `at`), `quiet` (what no more advice is wanted about) |
| `shared` | `on`, `hub`, `unsent` (what the hub does not know yet), `alone` (only on this computer) |
| `traffic` | `counting`, `days`, `from` (the first day that anything is known about) and the list `items`: `id`, `kind`, `name`, `vpnBytes`, `directBytes` |
| `connections` | The list `connections`: `site`, `way` (`vpn`, `direct`, `own`, `blocked`), `city`, `protocol`, `own`, `bytes` |
| `blocked` | `ads` and `fraud` (whether the lists are on), `allowed` and the list `closed`: `site`, `list` (`ads`, `fraud`), `count`, `at` |
| `allow` | `sites` |
| `why` | `onlyPrograms` (the rules are only for the marked programs) and the list `sites`: `site`, `way` (`vpn`, `direct`, `city`, `own`, `blocked`), `city`, `own`, `rule` (`own`, `fraud`, `way`, `program`, `service`, `inside`, `only`, `site`, `hub`, `home`, `ads`, `list`, `rest`), `by` (the line that decides) |
| `compare` | `id`, `name`, `withoutVpn` and the list `cities`, the best first: `city`, `protocol`, `result` (`opens`, `refuses`, `closed`, `unsure`), `why`, `ms` |
| `plan`, `apply` | The list `commands`: `command`, `changes` (`false` when it is like that already). `reconnects`, `days`, `vpnBytesBefore`, `vpnBytesAfter` and the list `moves`: `id`, `kind`, `name`, `bytes`, `from` and `to` with the fields of `why`. `apply` also has `applied` |
| `undo` | `undone`: the commands that were taken back |
| `ai` | `guide`: the text, `version` |
| `assistants` | `command` (what the program starts, with the argument `mcp`) and the list `programs`: `id`, `name`, `connected`, `readOnly`, `needsRestart` (the program has to be opened again), `files`. With `connect` and `disconnect`, one program |
| `snapshot` | `version`, `system`, `text` and the answers of the commands `status`, `cities`, `need`, `direct`, `allow`, `ways`, `programs`, `traffic`, `connections`, `blocked`, `advice` under their names. `settings` has names and values. The traffic and the open sites also have `goes`, `rule`, `by` and `withoutVpn`. Long lists are cut, `more` tells how many are left |
| `ai` | `guide`, `version` |
| `help` | `help` and the list `commands`: `name`, `args`, `options`, `about`, `more`, `examples` |
| `settings` | The list `settings`: `name`, `value`, `usual`, `values` (`null` when more than the words of a list will do), `about`. With a name, one setting |
| `proxy` | `on`, `address`, `user`, `state` (`open`, `busy` or `null`) |
| `others` | The list `others`: `id`, `name`, `clashes` (it is in the way), `canTurnOff`, `work` (it looks like the VPN of a company), `left` (it is left as it is) |
| `backup` | `done`. `backup save -` prints the file itself |
| `move` | `done` (`give` or `take`), `device`, the lists of names `added`, `renewed` and `off` (turned off: another connection has the same networks), `settings`. The link is printed earlier, to the standard error |
| `setup` | `running`, `done`, `steps` (`id`, `state`), `url` (of the panel), `key` (the recovery key), `log`, `trouble`. With `--check`: `ready`, `findings`, `country`, `hub` |
| `home` | `stage` (`none`, `loading`, `starting`, `ready`, `trouble`, `off`), `version`, `newer`, `kept` (something keeps the hub right now), `url`, `trouble`, `place` (`from`, `to`, `host`, when the hub has moved) |
| `copies` | `folder`, `hubs` (by the `id` of the hub: `name`, `at`, `trouble`) and the list `files`, the newest first: `path`, `hub`, `at`, `size` |
| `hubs` | The list `hubs`: `id`, `name`, `url`, `account`, `active`, `disconnected` (the hub has disconnected this computer) |
| `ask` | `request`: `null`, or `at`, `about`, `text`, `state` (`waiting`, `answered`, `closed`), `answer`, `offer` (what the owner advises) |
| `check` | `works`, `hubAnswers`, `hub` and the list `connections`: `city`, `protocol`, `ms`, `problem` |
| `check <site>` | `site`, `opens`, `ms`, `way` (`vpn`, `direct`, `own`, `blocked`, `unknown`), `city`, `protocol`, `own` (the name of your own file) |
| `connect` | `hub` and the list `cities`: `id`, `name`, `location`, `ready` |
| `import`, `own on` | The fields of the file, as in `own` of `status`, and also `answers` (the server has answered), `sameAsHome` (the same addresses exist around the computer), `ignored` (lines that were left out) |
| `own`, `own off`, `own rename`, `own remove` | The list `own`. `own names` answers with the fields of one file |
| `import` with a link or a list of keys | `sub` (the subscription or `null`), the list `own`, `skipped` (servers that did not fit: `name`, `why`) |
| `subs`, `subs update`, `subs rename`, `subs remove`, `subs servers --servers` | The list `subs`: `id`, `name`, `updated`, `usedBytes`, `limitBytes`, `expires`, `site`, `support`, `servers`, `gone` (what the list has no more) |
| `subs servers` | The lists `servers` (`name`, `protocol`, `chosen`) and `skipped` |
| `logs` | The list `lines`, with `-f` one answer `{"line": "…"}` per line |
| `update` | `version`, `available`, `installing` |
| `version` | `version`, `service`, `system` |
| An error of any command | `{"error": {"code": "no_such_city", "message": "…"}}` |

`run` passes on the output of the program itself, `--json` changes nothing for it.

The exit code:

| Code | When |
|---|---|
| `0` | It worked |
| `1` | It did not work |
| `2` | A mistake in the command itself: no such city, an extra word |
| `3` | Only for `vpnhub` and `vpnhub status`: the VPN is off or does not work |

`vpnhub run` returns the exit code of the program it ran.

A script that downloads files through Warsaw and then puts everything back as it was:

```bash
#!/bin/bash
set -e
was=$(vpnhub status --json | jq -r '.state')
city=$(vpnhub status --json | jq -r '.chosen.id // "auto"')

vpnhub city warsaw
vpnhub on --timeout 90
curl -fO https://example.com/file.zip

vpnhub city "$city"
[ "$was" != off ] || vpnhub off
```

Without a terminal, that is in a script or after `|`, the output has no color, and the columns of `cities` and `check` are
separated with tabs. In a terminal, the variable `NO_COLOR` turns the color off.

## Completion with Tab {#completion}

Commands, cities, services and settings are completed. On Linux this already works if completion is turned on in the
shell itself. Otherwise add a line to the settings file:

- **zsh**, `~/.zshrc`: `autoload -Uz compinit && compinit; source <(vpnhub completion zsh)`
- **bash**, `~/.bashrc`: `eval "$(vpnhub completion bash)"`
- **fish**, `~/.config/fish/config.fish`: `vpnhub completion fish | source`
- **PowerShell**, the file from `$PROFILE`: `vpnhub completion powershell | Out-String | Invoke-Expression`

## Who can use it {#who}

You do not need administrator rights: a computer has one VPN for everybody, and the command is open to the same people as
the window.

- **macOS and Linux:** it also works over SSH if you signed in as an ordinary user. The service does not answer system
  accounts of Linux, such as `www-data`.
- **Windows:** only at the computer itself or through a remote desktop. Windows does not let people who signed in over SSH
  talk to the service, and this is on purpose: otherwise somebody from the network could control it.

The command needs the service that comes with the app. There is no separate package for servers without a desktop yet.
