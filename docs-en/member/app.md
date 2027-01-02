# The VPN Hub app

![The app: the VPN is on, the order of cities and what goes direct](../assets/screenshots/app.png)

One app for all your servers. Connect it to the hub once, and from then on servers and keys appear in it by themselves:
if the owner adds a server or changes a key, you do not have to install anything again. No hub? [A key or a
subscription](#no-hub) is enough.

The app is available for Android, Windows, macOS and Linux, and also for [TVs with Android TV](#tv). This is a test version.

## Download {#download}

The easiest way is in the panel itself: open the address of the hub with `/app` at the end, for example
`https://vpn.example.com/app`. The button **"Download the app"** on the sign-in screen leads there too. Inside the panel the same files and steps are in the section **"Apps"**.
The page recognizes your system by itself, you do not have to sign in to see it, and you can send the link to family and
friends.

Or take the file here:

| System | File | What the system asks |
|---|---|---|
| Android 8 and newer | [vpn-hub.apk](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.apk) | To allow installing from the browser: the app is not on Google Play |
| Windows 10 and 11 | [vpn-hub-setup.exe](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub-setup.exe) | It warns about an unknown app: press **"More info"**, then **"Run anyway"** |
| macOS 12 and newer | [vpn-hub.pkg](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.pkg) | The Mac warns that it could not verify the file. Press **"Done"**, not "Move to Trash". Then open "System Settings" → "Privacy & Security", scroll down and press **"Open Anyway"** |
| Ubuntu 22.04, Debian 12 and newer | [vpn-hub.deb](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.deb), for ARM64 [vpn-hub-arm64.deb](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub-arm64.deb) | The administrator password. In a terminal: `sudo apt install ./vpn-hub.deb` |
| Fedora | [vpn-hub.rpm](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.rpm), for ARM64 [vpn-hub-arm64.rpm](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub-arm64.rpm) | The administrator password. In a terminal: `sudo dnf install ./vpn-hub.rpm` |
| openSUSE Tumbleweed | The same files as for Fedora | The administrator password. In a terminal: `sudo zypper install --allow-unsigned-rpm ./vpn-hub.rpm` |

The app does not work on Windows 8 and older systems. On Linux it needs systemd and a 64-bit processor. The command `uname -m` tells which
one you have: `x86_64` is the ordinary file, `aarch64` is the file for ARM64. There is no package for Arch and other systems.

### Android: “unverified developer” {#android-unverified}

In 2027 Google starts to [verify developers](https://developer.android.com/developer-verification) in all countries. Stores of
apps come first, files from web sites follow some months later. Then Android may refuse to install and update VPN Hub.
There is nothing to do now. Once it refuses, allow such apps one time:

1. Open “Settings” → “System” → **“Developer options”** and turn on **“Allow apps from unverified developers”**.
2. Wait for a day: this is how Google protects people from scammers who hurry them.
3. Choose for how long, a week or with no end, and install the app. Answer the warning with **“Install anyway”**.

The names may be different on your phone, here is [the description by Google](https://support.google.com/android/answer/17588095).
Take the file only from here or from your own panel.

### Windows: with one command {#windows-command}

This way the blue window "Windows protected your PC" does not appear: it checks files that a browser has downloaded. Press
"Start", type `PowerShell`, open it and paste the command:

```powershell
curl.exe -fL -o "$env:TEMP\vpn-hub-setup.exe" https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub-setup.exe; if ($?) { Start-Process "$env:TEMP\vpn-hub-setup.exe" }
```

Windows still asks whether to let the program change the computer: press **"Yes"**. Take the command only from here or from
your own panel. If "Smart App Control" of Windows 11 is on, it may block the app even this way.

### Mac: with one command {#mac-command}

This way macOS does not show the warning: it checks files that a browser has downloaded. Open "Terminal", paste the command
and enter the password of the Mac. You do not see it while you type.

```bash
curl -fL -o "$TMPDIR/vpn-hub.pkg" https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.pkg && sudo installer -pkg "$TMPDIR/vpn-hub.pkg" -target / && open "/Applications/VPN Hub.app"
```

The command installs the app without the check by Apple, so take it only from here or from your own panel.

The download does not start? The page `/app` has the link **"Get the file from the hub"**: the same file comes through your
panel and not from GitHub.

!!! note "What the hub needs"
    A panel of version 0.18 or newer, opened over `https`. The page `/app`, codes and QR codes appeared in 0.19.

There is no iPhone app yet. [Clash Mi with one link for all servers](iphone.md) works there.

## Connect

The panel gives you a code and a QR code for connecting: **My VPN → Add device → VPN Hub**. You can also do without a
code: [through the browser](#browser), with your face or fingerprint, or with the phone and password of the panel.

Did you use another app, and the device is already in the panel? Take the code
[on its page](devices.md#existing), then no second entry appears.

### On a phone

1. Install the app and press **"Scan the code"** in it. Point the camera at the QR code in the panel. The ordinary camera
   of the phone works too: it opens a page with the button **"Open in the app"**.
2. Check the address of the hub and press **"Connect"**.
3. Wait until the hub creates the keys, and turn the VPN on.

You can do without a code on a phone too: choose **"Connect to a hub"**, then **"Sign in with the browser"**, or enter the
phone and password of the panel.

### On a computer

1. Install the app and press **"Connect to a hub"**.
2. Enter the address of the panel, then press **"Sign in with the browser"**, or enter a code from the panel or the phone
   and password.
3. Turn the VPN on. You can close the window: the icon stays near the clock.

Click the icon, and the window opens near the clock. Click somewhere else, and it hides. The right mouse button opens a
menu. On Linux the icon shows only the menu. If the Linux panel has no place for icons, the window closes completely, and
the VPN goes on working. Fedora with GNOME is like that: the icon appears there with the GNOME extension AppIndicator.

Maximize the window or make it wider: a menu with all sections appears on the left, and the first screen shows the cities
next to the VPN. A wide window does not hide when you click somewhere else.

### A VPN of your own from scratch {#own-vpn}

No hub, but you are ready to rent a server? Press **"Make a VPN of your own"** on the first screen. The app helps to choose a
hosting company, checks the server, puts a hub with a VPN on it and connects. All you need is the letter of the hosting
company with an address and a password: [how it goes](../deploy/app.md). On a computer you can do without a panel on the internet: the app
[keeps the hub itself](../deploy/computer.md). An iPhone and a TV cannot do this, start with a
computer or an Android phone.

### Without a hub {#no-hub}

Has a friend given you a key, have you bought a VPN, or did you use another program? You do not need a hub for that, the
app works by itself too.

1. Press **"Add a key or a subscription"** on the first screen. A `vless://`, `vpn://` or another key, a link `https://…` or
   a `.conf` file will do, [the whole list is below](#own).
2. Check the name and press **"Add"**. The app tells at once whether the server answers.
3. Press **"Continue"** and turn the VPN on.

You can have several servers. "Automatic" leaves the one that no longer answers, and you choose their order and leave out
some, as with the cities of a hub. The other settings work as well: sites past the VPN, a city of its own for a site, the
pause, the widgets.

- **A file of a network at work or at home** leads only there. The VPN also needs a key, a subscription or a file for the
  whole internet.
- **Do you have an old phone or a computer with these keys?** Press ["Move from another device"](#move).
- **The keys are kept only on this device.** Only the person who gave them to you can change them: you add a key again,
  and a subscription updates by itself.
- **You have got a hub?** "Settings" → "Connect to a hub". Your own servers stay next to its cities.

An iPhone cannot do without a hub yet.

### On a TV {#tv}

A TV or a set-top box with Android TV or Google TV will do, Android 8 or newer. The app does not install on Samsung (Tizen)
and LG (webOS).

**Install.** The steps with your address are on the page `/app` of the hub, the button **"TV"**:

1. Install the free app **Downloader** from Google Play on the TV.
2. Enter the address of the hub with `/tv` at the end in it, for example `vpn.example.com/tv`. The address works if the
   panel is version 0.27 or newer. With an older one, get the file the second way.
3. The TV asks you to allow installing from this app. Turn the permission on, go back and press "Install".

No Downloader? Download [vpn-hub.apk](https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.apk) to
your phone and pass it on with the app **Send files to TV**: you need it both on the phone and on the TV. Or bring the file
on a USB stick.

**Connect.** There is nothing to type with the remote:

1. Open VPN Hub on the TV. A large code and a number appear on the screen.
2. Point the camera of a phone that already has the app at the code. It did not open? In the app on the phone, open
   "Settings" → "Hubs" and press **"Connect a TV"**.
3. Compare the number, sign in to the hub and press **"Connect"**.
4. The TV asks whether to connect it to your hub. Press **"OK"** on the remote and turn the VPN on.

The phone and the TV have to be in the same Wi-Fi. If the networks differ or the phone does not have the app, choose
**"Enter the address"** on the TV and type the address. Another code appears, which leads straight to the page of the hub.
This needs a panel of version 0.27 or newer; with an older one, enter a code from the panel.

**Without a hub.** Add a key or a subscription to the app on a phone. Press **"I have no hub"** on the TV, then "Move from a
phone or a computer", and scan the code with that phone: [how it works](#move).

**Use.** Everything works with the arrows, "OK" and "Back". A TV has no widgets, no scanner and lacks a few more settings:
you need a phone for them. Russian apps, including the video services Kinopoisk, Okko and Wink, go past the VPN, as on a
phone. After a restart the VPN turns on by itself if it was on; you can switch this off in "Settings" → "Connection".

!!! warning "Guests see the code on the screen too"
    A person who scans it can only offer the TV a hub of their own. Refuse if an address you do not know appears on the
    TV. The code gives no access to your hub and servers.

### Through the browser, with your face or fingerprint {#browser}

The app opens a page of your panel in the browser, and you sign in there as usual: with a passkey, that is with your face,
fingerprint or PIN, or with the password. If you are already signed in to the panel in this browser, you do not have to
sign in again.

1. Enter the address of the hub in the app and press **"Sign in with the browser"**.
2. Sign in and check that the page names your device. Press **"Connect"**.
3. The browser takes you back to the app. If it asks whether to open VPN Hub, agree.

You add a passkey once, in the panel: [Profile → Passkeys](../help/profile.md#passkeys).

!!! warning "The page opened by itself?"
    Press "Connect" only if you have just started signing in from the app yourself. Otherwise a stranger's device gets the
    VPN in your name.

The button appears if the panel is version 0.21 or newer. With an older one, use a code or the password.

!!! note "A computer has one VPN for everybody"
    Anybody who has an account on this computer can turn the VPN on and off and read its settings.

!!! warning "The code is your access"
    It is valid for 30 minutes and works once. Whoever enters it first gets the VPN in your name.

## What it can do

| What it can do | Where |
|---|---|
| Choose a city. **"Automatic"** leaves a city that has stopped responding by itself | Press the city on the main screen |
| Turn the VPN on and change the city right from the home screen of the phone | [The widget, a long press on the icon and the notification](#widgets) |
| Turn the VPN on and change the city on a computer without opening the window | [The menu near the clock and the hotkey](#tray) |
| Turn the VPN on and change the city right from the Mac desktop | [The widget](#mac-widget), macOS 14 and newer |
| Turn the VPN off for 15 minutes, an hour or a time of your own, and then it comes back by itself | The [pause](#pause) icon at the top of the main screen, except on iPhone |
| Decide which cities "Automatic" uses and in what order | City → "Order": drag the cities, turn off those you do not need |
| Choose the way of connecting (protocol) for a city and see which one works now | City → the settings icon to the right of it. On a TV: City → "Way of connecting" |
| Decide for each city which ways to try first and which not to use | The same place → "Order for 'Automatic'" |
| Go to a city [through another server](#through) | City → "Through another server", except on iPhone |
| Decide what goes [direct, past the VPN](#direct): Russian services, your own sites and apps. Or the other way round: only what you chose goes through the VPN | Press the orange caption on the main screen |
| Give YouTube, single sites or a program [a city of their own](#ways), while the rest goes as usual | "Settings" → "What goes where" → a site or a program → "Through one city", except on iPhone |
| Connect several hubs | "Settings" → "Hubs" |
| Read an announcement of the owner, for example about work at night | The card on the main screen. Press the cross when you have read it |
| Open a network at work or school with your WireGuard file, without turning the VPN off | ["Settings" → "Connection" → "Your own connections"](#own) |
| Add a VPN you have bought as one more city: a key or [a subscription](#own-subs) | The same place |
| Find out why it does not work, repair it with one button or [write to the owner](#help) | "Help me" on the main screen when the VPN does not work, and always in "Settings" → "Help" |
| Leave the setup to an [AI assistant](ai.md) | "Settings" → "AI assistant", only on a computer |
| Check which ways work in this network | "Settings" → "Help" → "Check the connection" |
| See how much every service takes and [let what may do without the VPN go past it](#needs) | "Settings" → "What goes where" → "Traffic of services" |
| See which sites are open and which way they go, and change the way | "Settings" → "What goes where" → "Open now" |
| Keep you off [fraud sites and remove ads](#guard) | "Settings" → "Protection" |
| Stay on after a restart | "Settings" → "Protection" → "Keep the VPN on", on a computer "Connection" → "Turn on with the computer" |
| Not let programs go to the internet past the VPN if it breaks off | ["Settings" → "Protection" → "No internet without the VPN"](#lock), only on a computer. On Android this is a system setting: "Keep the VPN on" |
| Repair a slow or breaking connection in one network | "Settings" → "Connection" → "For bad networks": the way of connecting, the packet size, the look of Xray, the speed for Hysteria2 |
| Lead one program of the computer through the VPN | "Settings" → "Connection" → "Proxy for programs". Enter the login and password in the settings of the program itself |
| Share the VPN with [a console, a television or a guest](guests.md) without the app | "Settings" → "Connection" → "Share the VPN", only on a computer |
| Turn the VPN on, change the city and check the connection with commands, in a script or over SSH | The command `vpnhub`: [the app in the terminal](terminal.md) |
| Update without you. If you do not want to wait, press the green arrow at the top of the main screen | "Settings" → "The app" → "Update automatically" |
| Find any setting by a word: "bank", "slow", "printer" | The search at the top of "Settings", except on a TV |
| [Move your own connections and settings](#move) to another device | "Settings" → "The app" → "Moving and reset" |

## What goes direct {#direct}

From the first start, Russian sites open without the VPN: Yandex, VK, shops, banks, Gosuslugi (the portal of state
services) and others. This way they work as usual and do not see the address of the server. Everything else goes through
the VPN, including Russian sites that are blocked in Russia.

On Android, Russian apps go past the VPN as a whole too, also those you install later. Many of them look for a VPN on the
phone and refuse to work with it. Browsers stay in the VPN, and so do Yandex Browser and the "Yandex" app with search.

Press the orange caption on the main screen. It opens **"What goes where"**: one list of sites, services and programs. The
same screen is in "Settings".

- **Choose the way of a site, a service or a program**: type its name or address into the field "A site, a service, a
  program", press what was found and choose "In the VPN", "Direct", "By itself" or "Through one city". Programs have no "By
  itself", and an iPhone has neither programs nor cities there.
- **Change a choice**: press its line in the list. "As in the general settings" takes it off the list.
- **Take Russian services back into the VPN**: turn off "Russian apps" and "Russian sites". Banks and government sites then
  appear below as separate lines, turn them off too.
- **Take one app back**: "Apps" at the bottom of the screen, clear its mark.
- **Let only what you chose use the VPN**: "Everything else" → "Direct". Then add what needs the VPN.
- **Add many sites at once**: paste them into the field with spaces between them, or open "Sites as a list" at the bottom of
  the screen, which also reads them from a file and saves them to one.

A Russian site did not open? It may have been blocked recently. Open "What goes where" → "Open now", press the site and
choose **"In the VPN"**.

!!! note "The lists do not know everything"
    They are updated together with the app. Small Russian sites on `.com` and `.net`, rare apps and sites blocked in the
    last few days may be missing. What is not in the lists goes through the VPN, while sites on `.ru`, `.рф` and `.su` go
    direct.

A choice works at once. Calls and downloads go on: only the connections whose way has changed are closed. The VPN connects
again when you change the city itself, or lead something through another city for the first time.

Did you change this list before the update? Then the app has kept your choice. You can turn the new one on in the same
place.

When you install a Russian app or change the list of apps, Android restarts the VPN. For a fraction of a second other
programs may reach the internet directly. This is how Android itself works, the app cannot change it.

If "Block connections without VPN" is on in the Android settings, the phone lets nothing go past the VPN. Russian apps then
go through the VPN: otherwise they would have no internet at all.

## What may do without the VPN {#needs}

Games, videos and updates take much of the VPN, although some of them open without it. The app helps to find such
services, and you decide.

Open "Settings" → "What goes where" → "Traffic of services" and press **"Count the traffic of services"**. Until you do,
the app counts nothing.
In a day or two there is a list: how much every service has taken in 30 days and which way it went. Press a service and
choose:

- **"In the VPN"**: always through the VPN;
- **"Direct"**: always past the VPN;
- **"By itself"**: direct where the service opens without the VPN, and through the VPN in all other networks. The app
  checks every new network by itself, and once a day it checks again;
- **"Through one city"**: always through [the city you pick](#ways), except on iPhone;
- **"As in the general settings"**: take your choice back.

All sites of a service change their way together. The choice works at once, and the VPN does not break off. Only for
a new city it reconnects, which takes a couple of seconds. The numbers also stand next to the names in "What goes where".

**Advice on the main screen.** If one service has taken a notable part of the VPN, the app asks: "Does it need the VPN?"
Press the line, then "Check". Does the service open without the VPN? The app offers to let it go direct and changes
nothing before you agree. This question comes once a week at most, and you can forbid it for a service altogether.

!!! warning "Direct means without the protection of the VPN"
    The site sees your usual address, and the provider sees the name of the site and how much you load. The check does the
    same: it goes past the VPN. The service may ask you to sign in again, because your address has changed for it.

**What is remembered.** Only the service, the way and how much went through in a day. No times, no addresses of pages and
no parts of sites. The numbers are kept for 30 days on this device and never go to the hub. You can clear the counting or
turn it off in the same place, in the line "Counting and the common choice". The list "Open now" is not remembered at all.

### One choice on all devices {#shared}

You sent Steam direct on your laptop, and on your phone it goes direct too: the hub keeps the choice of ways. Another
device takes it when you open the app there, or within ten minutes if it is open. Did you change the same thing on two
devices? What you chose last stays. If the hub does not answer, what is saved on the device works.

- **One device with a way of its own**: turn on "Only on this device" on the page of the service.
- **No choice on the hub**: "What goes where" → "Counting and the common choice" → turn off "One choice on all devices".
  The hub forgets it, and every device keeps its own copy.
- **Move the sites you added earlier**: in the same place, "Move the older lists". The sites whose way was chosen only here become common for
  all devices.
- **Several hubs**: the first one keeps the choice. You can pick another in the same place, in the line "Where to keep it".

The hub keeps only the choice itself, such as "Steam, direct", and it is encrypted. It is neither in the panel nor in the
event log. But technically the owner of the hub can read it. The hub does not know how much you load and when you open
something.

The hub needs a version newer than 0.32 for this. With an older hub the choice stays on the device.

**What the app does not know.** The check opens the main pages of a service, not everything inside it. If something in it
does not work after you chose "Direct" or "By itself", give the service "In the VPN" back. Shared servers that many sites
use, programs without the name of a site, and small things are in "Everything else": there is no choice for them.

## Ads and fraud {#guard}

**Protection from fraud** is on from the very beginning. While the VPN is on, the app does not open known fake shops and
banks, pyramid schemes and sites with viruses. It also checks Russian sites that go direct. The browser then says that the
site does not respond, and the app explains why: you get a notification, and the line "A fraud site was closed" appears on
the main screen.

**Ad blocking** is off until you turn it on in "Settings" → "Protection". It closes ad networks and visit counters. Ads
that a site shows by itself, for example on YouTube, stay.

**Something you need was closed?** The same place has the list "Closed since the VPN is on". Find the name in it, press
**"Allow"** and refresh the page. The VPN is not interrupted.

- "Allow" opens this name everywhere: on all pages and in all apps, not only where you needed it.
- For a fraud site the app asks you once more. Agree only if you know this site for sure.
- The names you have allowed are listed below, and you can remove them there.

The hub downloads the lists once a day, and the app takes new ones from it by itself. It compares the names on your device:
neither the hub nor the authors of the lists learn which sites you open. Only numbers get into a problem report.

!!! warning "This is not an antivirus"
    Fraudsters set up new sites every day, and the newest ones may be missing from the list. Check the address of a site
    before you enter a password or a card number. The app does not see a deceptive page inside an ordinary site, such as a
    group in a social network: it knows only the name of the site.

**What is not checked:**

- on Android, the apps that [go past the VPN](#direct) as a whole, including the Russian ones. Browsers stay in the VPN and
  are checked, unless you took them out yourself;
- internal networks from [your WireGuard files](#own).

Sites that you have given [a way of their own](#ways) or "Direct" are not closed as ads, but they are closed as fraud until
you allow them. The same goes for programs of the computer that go past the VPN.

There is no switch "Protection from fraud"? Then the hub does not send the list: it is an old version, or the administrator
has turned this off. Ad blocking then works with a short list inside the app. On iPhone it is always like this: the system
gives a VPN too little memory.

## Through another server {#through}

The VPN can go to your city not straight but through one more server. The operator sees only the first one, and sites see
the address of your city. This helps when the network does not let you reach the city you need but lets you reach another
one.

Press the city on the main screen, then "Through another server":

- **"Automatic"**: the app chooses the first server, by your order of cities. If one stops responding, it takes another,
  and your city stays;
- **a city from the list**: it is always the first one;
- **"Off"**: straight to the city, as it is from the beginning.

You need at least two servers that are ready on one hub. Each of them may use any way of connecting, and there is nothing
to set up on the hub.

Together with [your own WireGuard files](#own) it works like this:

- **a file for the whole internet, chosen as a city**, also goes through the first server: your device → the first server →
  your server → sites. One server on the hub is enough. The file itself is never the first one;
- **a file for a few networks** goes straight to its own server, without the first one. If the first server stops
  responding, these networks still open.

!!! note "What changes with this"
    - Traffic is counted at both servers: you download 1 GB, and it is recorded twice. If the second server is from your
      file, the hub sees only the first one.
    - Sites open a little later, because the way is longer. The speed is no higher than that of the slower one of the two
      servers.
    - If the first server does not respond and there is nothing to replace it with, there is no internet: the app does not
      go straight to the city without your decision. It tells you about it and offers the button "Without the second
      server".

There is no such thing on iPhone: the system gives a VPN too little memory.

## A city of its own for a site or a program {#ways}

You can lead different things through the VPN in different ways at the same time. For example, YouTube through Helsinki,
the network at work through [a WireGuard file](#own), and everything else as usual.

**"Settings" → "What goes where".** Type what to lead into the field, press what was found and choose **"Through one city"**:

- **a service**: YouTube, Telegram, Steam and others, with all their sites;
- **AI services**: type "AI", and ChatGPT, Claude, Gemini and others go together;
- **a site**: its subdomains are included;
- **a program**: everything that it opens. On Android this needs Android 10 or newer.

Then choose where: to a city of the hub or to the server from your WireGuard file, if that file is for the whole internet.
The app chooses the way of connecting by itself. You need a particular one, such as AmneziaWG? Press the line in the list,
then "Set this way up" → "Protocol". It is there when the city has several. In the same place you can add more sites.

**If a way does not respond:**

- a city of the hub: the sites wait for 10–15 seconds and go the usual way, and when the city is back, they go through it
  again;
- your own file: its sites are closed until the server responds. The app does not let them go another way.

A line on the main screen tells you about it, for example "YouTube: Helsinki does not answer, goes the usual way".

!!! note "Good to know"
    - A city comes before all other rules: before the lists and before the way of a whole service.
    - [The other server](#through) stands only on the usual way. Something with a way of its own goes straight to its city.
    - A way that nobody uses takes neither battery nor traffic: the connection appears with the first site.
    - The sites of services are updated together with the app. Something from a service did not open? Add that site as a separate
      line.

There is no such section on iPhone: the system gives a VPN too little memory.

## Pause {#pause}

A site does not open through the VPN, and you need to turn it off for a short time? Press the pause icon at the top of the
main screen, next to the settings, and choose 15 minutes or an hour. On a TV it is the button **"Pause"** above "Turn off".
The VPN goes off, and when the time is up, it comes back by itself: you do not have to remember about it. The main screen
says how long the pause lasts.

Need another time? Press **"Another time…"** and set the hours and minutes, from a minute to a day. The app remembers it,
and next time it is in the list next to the usual ones. The notification on Android and the widget on a Mac offer it too.

- **"Turn on now"** ends the pause early.
- **"Keep it off"** leaves the VPN off.

You can close the app and restart the computer or phone: the pause ends on time. If the computer was asleep or off at that
moment, the VPN turns on as soon as it wakes up or starts.

You can also start a pause without the main screen: in [the menu near the clock](#tray), in [the Android
notification](#widgets) or with the command [`vpnhub pause`](terminal.md).

On a phone it can be different:

- The phone lies idle with the screen off? The VPN may turn on later, at the latest when you light up the screen.
- If Android closed the app by itself and does not let it turn the VPN on, you get a notification. Tap it, and the VPN
  turns on. Notifications have to be allowed.
- You stopped the app in the phone settings? The pause ends when you open it.
- You turned on another VPN during the pause? The app does not turn it off but asks you with a notification.
- The Android settings forbid the internet without a VPN ("Block connections without VPN")? Then there is no pause: while
  the VPN is off, the phone would let nothing reach the internet.

## Without opening the app: Android {#widgets}

**The widget.** "Settings" → "The app" → "Widget for the home screen", choose the look and agree when the phone asks. Tap the round
icon, and the VPN turns on or off. The rest of the widget opens the app.

- **The small one** shows the city and whether the VPN is on.
- **The wide one** also opens the choice of a city with the button **"Change"**.
- **The large one** changes the city with one tap. If not all cities fit, the rest are under the button **"More"**.

You can change the size later: hold a finger on the widget and pull its edge. The look adapts by itself. The phone did not
offer to add the widget? Hold a finger on an empty place of the screen, open "Widgets" and find VPN Hub there.

**A long press on the app icon** turns the VPN on and off, opens the choice of a city and the list of what goes direct.

**The notification**, while the VPN is on, shows the city and how much time has passed. It also has the buttons "Change
city", "Pause 15 min" and "Turn off". If "Automatic" moves to another city, the name in the notification and on the widget
just changes, without a sound.

## Without opening the window: a computer {#tray}

**The menu near the clock.** Click the VPN Hub icon with the right mouse button (on Linux, with any). The menu shows
whether the VPN is on, and you can turn it on or off, [pause it](#pause) or choose a city: click it, and the tick moves
there. Not all cities fit? The rest are under the line **"More…"**.

**The hotkey** turns the VPN on and off from any program: on Windows it is `Ctrl+Alt+Shift+V`, on a Mac
`Control+Option+V`, on Linux `Ctrl+Alt+V`. A short message tells you what happened. You can change or remove it in
"Settings" → "The app" → "Hotkey".

- It says "These keys are taken"? Another program already uses them, choose others. A Mac does not always say so: if two
  programs react to the same keys, choose others too.
- On Linux the hotkey exists only on an X11 desktop. Wayland does not give programs this possibility.

**A message about a problem**, such as "No answer from the servers", comes with the buttons "Change city" and "Turn off". On
a Mac they appear if you point the mouse at the message and press "Options". The Mac asks once whether messages may be
shown: allow them.

## On the Mac desktop {#mac-widget}

**The widget** shows whether the VPN is on and which city is in use, and turns it on or off with one button. It needs macOS
14 (Sonoma) or newer.

1. Click an empty place of the desktop with the right mouse button → **"Edit Widgets"**.
2. Find **VPN Hub** in the list.
3. Click the small or the medium look, and it appears on the desktop. Drag it where you like. You can also put it in
   Notification Center, which opens with a click on the clock.

The medium widget also has the way of connecting, "Automatic", two or three cities and "Pause 15 minutes". A click outside
the buttons opens the app. The language and the light or dark look are the same as in the app.

- VPN Hub is not in the list? Open the app once and look again.
- The buttons do nothing? Open the app once. This happens if you delete an old copy of the app while VPN Hub is closed.
- The widget changes at once while the VPN Hub icon is in the menu bar. If you chose "Quit" there, the buttons still work,
  but it shows changes that were not made from the widget only after about fifteen minutes.
- When you work in another program, macOS itself makes the widgets on the desktop pale. You can change this in "System
  Settings" → "Desktop & Dock" → the section "Widgets".

## How the app updates

It finds and installs a new version by itself. The VPN is interrupted for this, for less than a minute, so the app waits
for a good moment:

- **on a computer**: when almost nothing has gone through the VPN for a few minutes and the app window is not in front of
  you;
- **on a phone**: when it lies idle and is connected to Wi-Fi, usually at night.

The phone needs your consent the first time: you get a notification, open it, press **"Update"** and allow the
installation. After that there are no more questions if the phone has Android 12 or newer. An older Android asks every time.

You do not want to wait? Open "Settings" → "The app" → "About" and press **"Check for updates"**. If there is a new version,
the app offers to install it at once.

Hubs, keys and settings stay. Only versions [signed by the author of the app](../help/signing.md) are installed.

**There are no new screens on your Mac, and the menu "About VPN Hub" shows an old version?** You have opened a copy of the
app, for example from the desktop: only the one in the "Applications" folder is updated. Close the copy ("Quit" in the menu
of the icon near the clock) and open VPN Hub from "Applications". You can delete the copy. Hubs and settings are not lost.
Copies made from newer versions open the app from "Applications" by themselves.

## Together with another VPN {#other-vpn}

On a computer the app works side by side with a VPN for work or a second one: Check Point, Cisco, WireGuard, Amnezia,
OpenVPN. There is nothing to set up, and you can turn them on in any order. Work sites open through the work VPN,
everything else goes through VPN Hub. A line on the main screen tells you about it.

### Two VPNs get in each other's way {#other-vpn-choice}

Sometimes the second VPN is set up to take all the traffic and not only its own networks. The two cannot live together. The
app names it and shows a line on the main screen, for example **"What to do about AmneziaVPN"**. There you choose:

- **Turn off.** The app turns off WireGuard and AmneziaWG tunnels and VPNs from the system settings by itself. The others,
  AmneziaVPN among them, can only be turned off by their own program: the app opens it and tells you what to press. Then it
  checks whether there is internet. The app does not touch the autostart of the other program: after a restart of the
  computer it may turn on again.
- **Move it here.** For WireGuard, AmneziaWG and AmneziaVPN. You need the `.conf` file or a `vpn://` key, and the app adds it
  to ["Your own connections"](#own). First check that the new connection responds, then the app offers to turn the old one
  off. Is this server already in the hub? The app says so and does not make a copy.
- **Leave it.** The app does not ask about this VPN again.

"Settings" → "Connection" → "Other VPNs" lists every VPN that is on, as long as VPN Hub is on. The app looks only at those that are running
now, not at the list of programs, and does not read the keys of others. The hub does not learn about these VPNs. The program
could not be recognized? Then it just says "Another VPN".

### If something is wrong {#other-vpn-help}

| What you see | What to do |
|---|---|
| "Sites do not open": the second VPN takes the names of all sites (Windows) | The second VPN has told Windows to ask only it for the addresses of all sites. Turn one of the two off |
| The second VPN is off, but there is no internet | Its Kill Switch is still on. Open that program and turn it off in the settings |
| Nothing opens while the second VPN is on | Turn off the KillSwitch in it: it forbids everything that does not go through that VPN |
| The second VPN does not connect while VPN Hub is on | Add its program to the list of apps that go past the VPN |
| A work site opens, but not the one inside the company | It has the same name inside and on the internet. Ask the administrator to make the work VPN tell the system its DNS zone |

This does not work on a phone: Android and iOS keep only one VPN on. On Android the app warns you that the other VPN will turn
off. If that one then turns on by itself, switch off "Always-on VPN" for it: phone settings → VPN → the gear next to it. An
iPhone does not tell about other VPNs. If another one turns on by itself, switch off automatic connection in its app.

## Your own connections: files, keys and subscriptions {#own}

Were you given a WireGuard file at work, at school or for a home server, for example `cluster.conf`? Add it to the app, and
the internal network opens together with your usual VPN. You need no second program and no switching. A key or a
subscription of a VPN you have bought becomes one more city.

**"Settings" → "Connection" → "Your own connections" → "Add".** Choose the file or paste its text, a key or a link; on a phone you can also
scan a QR code. You can have several connections, each with its own switch. They work while the VPN is on. No hub is needed:
[without one](#no-hub) these servers are your cities, and "Automatic" chooses among them. There is no such section on
iPhone yet.

| What will do | Details |
|---|---|
| A `.conf` file | WireGuard and AmneziaWG, 3.0 and 3.1 too |
| A `vless://` key | Xray with Reality or TLS: plain, XHTTP, WebSocket and gRPC |
| `trojan://`, `vmess://`, `ss://`, `hysteria2://` keys | Trojan, VMess, Shadowsocks without additions (`plugin`) and Hysteria2, also with changing ports |
| A `vpn://` key from AmneziaVPN | If it holds AmneziaWG, WireGuard or XRay |
| A link `https://…` or a list of keys | [A subscription](#own-subs): several servers at once |

A key always becomes one more city. Keys without encryption or with old ciphers, Amnezia subscription keys and keys with
full access to a server will not do. The app always checks the certificate of the server, even if the key asks not to.

A WireGuard file itself says what goes through it, in the line `AllowedIPs`:

- **It has a few networks**, for example `10.20.0.0/16`. Only they go through the file, the rest goes as usual. A line like
  "Cluster: through your own file" appears on the main screen.
- **It has `0.0.0.0/0`**, that is the whole internet. The file becomes one more city. With a hub you choose it yourself,
  "Automatic" does not take it.
  You do not have to use it as a city, you can also give it only some sites: ["A city of its own"](#ways).
  You can go to it [through another server](#through) too. The first server cannot reach an address of your home network
  such as `192.168.1.1`, so `Endpoint` needs an address from the internet.

### A subscription {#own-subs}

People who sell a VPN, and friends with a server of their own, often give you a link `https://…` instead of a key. A list
of servers stands behind it, and the keys in it change now and then.

1. "Your own connections" → "Add" → "Paste the text", paste the link.
2. Mark the servers you need. Each becomes a city of its own. If there are five or fewer, all are marked already.
3. Press **"Add"** and choose the city as usual. With a hub "Automatic" does not take the cities of a subscription.

The app loads the list again by itself twice a day while it is open, and sooner if a server has fallen silent. New keys
start to work by themselves. Press the subscription to update it now, to see the traffic left and the last day (if the
seller tells them), or to choose other servers.

Has a server gone from the list? "The subscription no longer has this server" appears next to it. Remove it or choose
another one. Servers that the app cannot work with, TUIC for example, are in the line "Not usable" together with the reason.

The link of a subscription opens your keys, so guard it like a password. The app opens only `https://`: over `http://`
anybody on the way would see the keys.

### Names inside the network {#own-names}

Internal sites are often opened by name: `git.study.example` or `node1.cluster.local`. The DNS server given in the line
`DNS` of the file knows them. To make the app ask it about them, open the connection and add the name in the section "Names
inside". A common ending is enough: `cluster.local` covers all names that end this way. If such an ending is written in the
file itself, it is already in the list.

Write the full name: `node1.cluster.local`, not `node1`. The DNS server from the file does not learn about sites that are
not in the list.

### If something does not open {#own-help}

| What you see | What to do |
|---|---|
| "The server does not answer" | Turn off this same file in another program and on another device: one file works in only one place. Did not help? Ask the person who gave you the file. The addresses of this network do not open for now: the app does not let them go another way. The rest of the VPN works |
| A city of a subscription does not answer | Open the subscription and press "Update": the keys may have changed. Check the last day and the traffic there too |
| "The link does not open" | Check your internet. While the VPN is on, the app tries both directly and through the VPN |
| It opens by address but not by name | Add the name in "Names inside" |
| "The same networks" | Two files lead to the same networks, and only one can be on. The app asks which one |
| "The network around the computer has the same addresses" | Your home or a café has the same addresses as the file. On a computer they open in the local network, and on Android through the file. Connect to another network |
| On Android one app does not see the internal network | It goes [past the VPN](#direct). Take it back into the VPN |

The keys and the links are kept only on this device, encrypted. They are neither in the file with the settings nor in a
problem report. [The app itself gives them](#move) to another device of yours. Remove the connection, and the keys are erased. The app does not run commands from the file, such as `PostUp`.

## Move to another device {#move}

Have you bought a new phone, or do you want the same connections on the computer and the TV? The app hands over your own
connections with their keys, and the settings: lists of sites, own ways, DNS and the look. All of it goes straight through
the home network, encrypted: neither the hub nor the internet sees it.

One device shows a code and the other one reads it. Only a phone can scan, so a computer and a TV show the code.

1. Connect both devices to the same home network.
2. On the device that gets everything, open **"Settings" → "The app" → "Moving and reset"** and press **"Get from another
   device"**. A code appears. A new device has this button on its first screen: **"Move from another device"**.
3. On the old phone press **"Give to another device"** in the same place, choose what to give, and scan the code.
4. On the new device press **"Take"**.

Do you move **from a computer or a TV** to a phone? Then it is the other way round: press "Give to another device" and "Show
a code" on them, and "Get from another device" and **"Scan the code"** on the phone. From a computer **to another
computer**: press "Copy the link" under the code and open it on the second one. The [command](terminal.md#move)
`vpnhub move` can do the same.

- Connections come next to those that are already there. The same ones do not appear twice, they get the new keys.
- Settings take the place of the old ones. You do not want that? Turn them off before you press "Take".
- Lists of programs move only to the same system.
- Connect the hub on the new device yourself: every device has keys of its own. If the old device had a hub and the new one
  has none yet, the app offers to sign in to the same one.
- A WireGuard file is usually made for one device. When it is on at two of them, both keep losing the connection.

**The devices do not see each other?** A guest Wi-Fi often keeps them apart, connect to the usual one. Check that "Home
network" is on in "Settings" → "Connection". On Linux a firewall of its own may be in the way.

!!! warning "The code opens the keys"
    It is valid for 10 minutes and only once, and the app asks before it gives anything. Still, send neither a picture of
    the code nor the link to anybody.

## No internet without the VPN {#lock}

This is a switch in the settings on a computer, and it is off at first. Usually, if the VPN breaks off, programs go to the
internet directly a second or two later. With this setting they wait until the VPN is back.

**The internet is closed from the moment you turn the VPN on until the moment you turn it off yourself.** A failure, an
update of the app and a restart of the computer do not open it: after a restart the VPN turns on by itself.

During a [pause](#pause) the internet is open, because you asked for it, and at the end it closes again, even if the VPN has
not connected yet.

These work while the internet is closed too:

- the home network: a printer, a TV, a router;
- sites and programs that you let go direct, while the VPN is on;
- [a second VPN](#other-vpn) that takes only its own networks.

### How to open the internet {#lock-open}

1. Press **"Turn off"** or **"Open the internet"** in the app or in the menu near the clock. This is almost always enough. In
   the terminal, `vpnhub off` does the same.
2. The app says that the service does not answer? The same button asks for the administrator password and opens the
   internet without the service.
3. The app does not open? Run a command with administrator rights:

    | System | Command |
    |---|---|
    | Windows, "Terminal (Admin)" | `& "$env:ProgramFiles\VPN Hub\vpnhub-service.exe" open` |
    | macOS, "Terminal" | `sudo /Library/PrivilegedHelperTools/vpn-hub-service open` |
    | Linux | `sudo /opt/vpn-hub/vpnhub-service open` |

4. Remove the app: the ban goes away with it. On Windows, if the removal ended with an error, restart the computer.

!!! tip "Wi-Fi in a hotel or café"
    Such a network first asks you to sign in on its own page, and that page opens only without the VPN. Press
    ["Pause"](#pause), sign in and press "Turn on now".

What the setting cannot do:

- Another VPN that takes all the traffic does not work while the internet is closed. Turn VPN Hub off when you need it.
- Until our VPN has connected, a second VPN may not find its server by name. Turn it on earlier or wait.
- On a Mac, after the computer is turned on, programs may reach the internet in the first seconds, until the service has
  started.
- If the power went out during a pause on Windows or a Mac, the internet is open until the service starts, even if the pause
  is already over.
- On Windows the ban does not cover virtual machines, WSL and Docker.
- Linux needs the package `nftables`, which is usually there already. If the computer did not accept the ban, the app says so
  on the main screen.

When you move the settings to another device, this switch is not moved. Turn it on there yourself.

## Help me {#help}

Something does not open? Press **"Help me"**: on the main screen when the VPN does not work, or in "Settings" → "Help". The app looks
for the reason by itself, tells you in words and offers one button: go to another city, connect another way, update the app,
check again.

Did not help? Press **"Write to the owner"**. Choose a ready answer ("Nothing opens", "One site does not open", "It is
slow", "It keeps breaking") or write in your own words. You can also write nothing and press "Send" right away.

The answer comes to the same place, "Help me". While the app is open, it asks for the answer once a minute. An Android phone
and a computer show a notification. There may be a button under the answer, such as "Go to Oslo": nothing changes until you
press it. It works now? Press **"It works, thanks"**.

The hub does not respond, or the owner has an old version? The app offers you to send the same text yourself: on a phone with
any app, on a computer the text is copied.

### What the owner gets {#help-sent}

Everything that will be sent is shown on the screen before you send it. The app never sends anything by itself, only when you
press the button.

- **It sends:** your text, whether the VPN is on, which city is chosen, which cities and ways of connecting have answered,
  what the app has concluded, whether another VPN is in the way and whether there is a new version. The hub knows the name
  and version of the device anyway.
- **It does not send:** sites, addresses, names of networks, your location, keys and the log. About a city from your
  WireGuard file it only says that it is yours. You can name a site yourself.
- **It is read** by the person who gave you the servers: the owner of your group. If you are in no group, the administrator
  of the hub reads it.
- **It is kept** only as the last request from the device. The hub deletes it 30 days after it is closed, and together with
  the device at once.

## Good to know

If the hub is not available, the VPN goes on working with the last settings it received.

A server has stopped responding? "Automatic" moves to the next one in about ten seconds, you do not have to press anything.
It goes back to the previous city when that one has worked without failures for at least a few minutes. If the device itself
has no internet, the app changes nothing and waits.

The owner has changed the address of a server? The app takes the new one by itself, there is nothing to press or download.

The hub itself has moved? Most often the app finds that out by itself too. If it has not, ask the owner for the new address and
enter it: "Settings" → "Hubs" → "Address". You do not have to sign in again.

A city says "Seems blocked"? This is how the hub speaks of a server that other devices cannot reach either. "Automatic" takes
it last. You can choose it yourself: it may work in your network.

"Only permitted sites open" means that your mobile operator lets through only the sites on its own list for now. No VPN can
connect through it, and the app has nothing to do with this. Connect to Wi-Fi or wait: when this ends, the VPN comes back by
itself. To tell this case from a broken server, while there is no connection, the app checks now and then without the VPN
whether `ya.ru`, `vk.com`, `mail.ru` and a few foreign sites open. When the VPN works, there are no such checks.

"Finding settings for this network" means that there is internet, but no connection with the usual settings gets through. The
app then tries others by itself: which browser to imitate for Xray, which packets to send at the start of AmneziaWG. It does
this one at a time and with pauses, so that the network does not close the server, and so the search takes from a minute and
a half to eight minutes, and sometimes longer. The app remembers what it has found on this device for this network and uses
it at once when you come back to it. If the usual settings work again, it returns to them. What has already
helped another device of your hub on the same kind of internet, mobile or other, the app tries first, so the search is
sometimes shorter.

The search does not always help. It cannot open a server whose address is blocked as a whole, and it cannot get around a list
of permitted sites. There is nothing to change for Hysteria2, Outline and OpenVPN. The app does not touch what you have set in
"Connection" yourself. You can turn the search off in the same place.

A program does not download files while the VPN is on? VPN Hub gives programs temporary addresses of sites, 198.18.x.x, and
knows by them where to lead each site. Some programs, such as Ollama, do not connect to such addresses. The app notices this
and gives the real address to such a program, and the site goes the same way as before. If it did not work the first time,
try the download again in a few seconds. This works on computers.

### What the app tells the hub {#reports}

The app tells its hub which of the hub's servers respond. This is how the owner learns that a server is blocked and changes
its address, and you do not have to write to anybody.

- **It tells** about each server of this hub: which server and which way of connecting it is, whether it responds, in how many
  milliseconds, how long ago, and what kind of internet you have, mobile or other. The hub knows which device the message came
  from.
- If a server responded only with the settings the app found, the hub learns them too: one word from the list of the app, for
  example `safari`. It passes this word on to other devices with the number of devices it helped, and does not say whose they
  are.
- **It does not tell** anything else: neither sites, nor the name of the network or operator, nor your location, nor your
  WireGuard files.
- The message goes together with the usual question to the hub, "is there anything new", once an hour. The app asks earlier
  only if a server has stopped responding or responds again. It does not check servers just for this.
- The hub keeps the last word about each server and ignores anything older than a day.

You do not want this? Turn off **"Settings" → "Hubs" → "Tell the hub which servers do not answer"**. The VPN does not change because of
it.

On a computer, calls and downloads that began before the VPN was turned on finish directly. To make them go through the VPN
too, restart the program. A program that binds itself to the network card, such as a torrent client with this setting, can get
around the VPN.
