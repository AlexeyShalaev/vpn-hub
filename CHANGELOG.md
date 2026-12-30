# Changelog

All notable changes to this project are documented here.

Generated from `backend/src/vpnhub/infra/changelog.py` via `make changelog` — do not edit by hand.
Release notes are hand-written and bilingual (RU/EN); the panel shows them in the selected language.

## [0.34.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.33.0...v0.34.0) (2026-12-30)


### Features

* an announcement for everybody in the apps, and spare addresses of the hub ([ebeb34f](https://github.com/AlexeyShalaev/vpn-hub/commit/ebeb34f6a3b3c6454b5f45c37f36b45d9c261140))
* **app:** a whole service gets its own city in the terminal ([b4533e1](https://github.com/AlexeyShalaev/vpn-hub/commit/b4533e1d43c4da6c1acca1147fd1c91e7f0b1d90))
* **app:** an AI assistant in the settings, for programs and for any chat ([3ceeafa](https://github.com/AlexeyShalaev/vpn-hub/commit/3ceeafa89dfe137ea61b83ea240e6c1bb22594f8))
* **app:** an AI assistant sets the VPN up, and the settings are short ([f391f84](https://github.com/AlexeyShalaev/vpn-hub/commit/f391f847097852e0e7e5a6f92fdfefadab3984af))
* **app:** compare where a site opens, without the VPN and through every city ([309dafb](https://github.com/AlexeyShalaev/vpn-hub/commit/309dafbc7fde264956f09a72ff5b34810ac41ca0))
* **app:** every button of the window has a command in the terminal ([9781fbc](https://github.com/AlexeyShalaev/vpn-hub/commit/9781fbc24b44e75b16c034625ebf3fb8da47ef75))
* **app:** instructions, plans and a snapshot for an AI assistant in the terminal ([542b1bf](https://github.com/AlexeyShalaev/vpn-hub/commit/542b1bfeef2ad2186b035a68272cd049aac182c3))
* **app:** keys of other protocols, subscriptions and AmneziaWG 3.1 files ([25e62eb](https://github.com/AlexeyShalaev/vpn-hub/commit/25e62ebab4ba4c5c926a7fab5f2079df2ef2f61c))
* **app:** Linux packages for ARM64, and .rpm for Fedora and openSUSE ([45250fd](https://github.com/AlexeyShalaev/vpn-hub/commit/45250fdd6b71d8e32831e641c1801436547a9264))
* **app:** one list of what goes where ([3376f4c](https://github.com/AlexeyShalaev/vpn-hub/commit/3376f4c5d40fa0e9ba7709abd4757e861cf4bcf4))
* **app:** settings in short parts, with a search ([c4d2763](https://github.com/AlexeyShalaev/vpn-hub/commit/c4d27631137be9b603781c0a3c935ce422302412))
* **app:** share the VPN with devices without the app, spare addresses of the hub, moving between devices ([05ebbe0](https://github.com/AlexeyShalaev/vpn-hub/commit/05ebbe083909f6c7f6e83b485b114b260706d206))
* **app:** the terminal changes every setting, own ways, services and the automatic choice ([6ffcd99](https://github.com/AlexeyShalaev/vpn-hub/commit/6ffcd99bfcd007242a63d51b0fcdda69a558421b))
* **app:** the terminal changes everything that the window does in its settings ([e31a3ed](https://github.com/AlexeyShalaev/vpn-hub/commit/e31a3ed5a7835a1d72b06783baead29657ad1704))
* ask other people's networks whether an address answers ([2f33c2d](https://github.com/AlexeyShalaev/vpn-hub/commit/2f33c2d569ea56e69ff589a6ee3a5f05927165ce))
* check a server from Russia and from abroad ([ddda2e6](https://github.com/AlexeyShalaev/vpn-hub/commit/ddda2e6b4d3b2c3024c0c999376e18ed593628f4))
* check a server from Russia and from abroad, by a button or when it falls silent ([c70b1aa](https://github.com/AlexeyShalaev/vpn-hub/commit/c70b1aaf4fcdf19204a183480c932ffa664f3982))
* **hysteria2:** a newer version without new keys, and spare ports ([3a23499](https://github.com/AlexeyShalaev/vpn-hub/commit/3a234999198a9045faa4fb11dde2a2f8caeec5d6))
* **hysteria2:** the update keeps people's keys, and spare UDP ports ([3a51821](https://github.com/AlexeyShalaev/vpn-hub/commit/3a51821bd0ba7fe73f541f57d852a975944df183))
* show the check from other networks on the page of a server ([daf03d8](https://github.com/AlexeyShalaev/vpn-hub/commit/daf03d8aa3cb0f7355dafb85d908c98653abe1eb))
* show the traffic and the panel next to the one link in other apps ([cbfe4c3](https://github.com/AlexeyShalaev/vpn-hub/commit/cbfe4c3fe4806ae99e2b0ac742d1295df721f228))
* the hub hands out the Linux packages for ARM64, Fedora and openSUSE ([1035931](https://github.com/AlexeyShalaev/vpn-hub/commit/103593160574f86da03adf3fe73fe9d2e92ccf10))
* traffic next to the one link, iPhone apps that Russia has, and llms.txt ([307b569](https://github.com/AlexeyShalaev/vpn-hub/commit/307b56902fb5a8a0c18c6f97258358fe96feb45a))


### Bug Fixes

* advise iPhone apps that the Russian App Store has ([a7ebcad](https://github.com/AlexeyShalaev/vpn-hub/commit/a7ebcad579e4f0a386196d285ec70e7c87f2c9d8))
* **app:** one more server of the hub no longer breaks what is open, and the log tells who turned the VPN off ([68eb76c](https://github.com/AlexeyShalaev/vpn-hub/commit/68eb76c9b310479a0f7a35123813c8405d132bc5))
* **app:** programs that refuse our made-up addresses get the real ones ([4672cb7](https://github.com/AlexeyShalaev/vpn-hub/commit/4672cb78f5a972a25e4f394b84933a9bca5b4aef))
* **app:** programs that refuse our made-up addresses get the real ones ([dce143c](https://github.com/AlexeyShalaev/vpn-hub/commit/dce143cf845bc64334c7a7136d5c4d0f5afded82))

## [0.33.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.32.1...v0.33.0) - 2026-12-29

- One choice on all devices: which services go through the VPN and which go direct. Choose it in the app on a laptop, and the phone does the same. It needs the app 0.23.0 or newer
- The hub keeps only the choice itself, encrypted, and the panel does not show it. The hub does not learn what a person loads or how much. The common choice can be switched off in the app, and then the hub forgets it

## [0.32.1](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.32.0...v0.32.1) - 2026-12-28

- When the connection to a server breaks in the middle of a command, the panel no longer takes a part of the answer for the whole. This matters for servers that it reaches only now and then
- The .conf file for AmneziaWG suits the awg-quick program. It used to refuse the file because of empty lines: download it again
- If a protocol is stopped on the server, the panel says so and tells what to do

## [0.32.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.31.1...v0.32.0) - 2026-12-28

- The one-time password of a new server is changed by the button Set a new password right in the panel. It makes up a strong password, sets it on the server and remembers it
- A new server with nothing installed yet is no longer shown as failed: its system and load are visible at once
- The passwords that the panel makes up for people are stronger

## [0.31.1](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.31.0...v0.31.1) - 2026-12-28

- If the provider wants the one-time password changed, the panel says so and shows the steps. It used to say that there is no AmneziaWG image for the server
- The links to AmneziaWG, the OpenWrt guide and Clash Mi open the right pages again, and the English panel leads to the English ones
- Updating the panel by the button in Docker Compose works again on new installations: the Watchtower program has moved to another address

## [0.31.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.30.0...v0.31.0) - 2026-12-27

- The page of a server shows what helped to get past a block: which protocol, with which settings, in which network and on how many devices
- The scripts that install, update and remove the hub speak the language of the system, Russian or English. To choose it yourself: --lang ru or --lang en
- The hint about rights in Kubernetes and the Automatic group of a subscription link are in English too

## [0.30.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.29.0...v0.30.0) - 2026-12-27

- A server that the hub reaches only now and then says so: Answers now and then. Its page shows how many checks passed without losses and what to do
- Such a server no longer jumps between available and unavailable, and members do not see it as dead for nothing
- The theme, the language and the currency of Finance are kept in the account: choose them on one device and the others follow

## [0.29.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.28.0...v0.29.0) - 2026-12-27

- Member mode: everything you need is back in the menu. My VPN, Servers with a Get a key button, Apps for each system, and Help with step-by-step answers
- The Telegram without the VPN button has moved from My VPN to Apps
- The profile is shorter: the main things are in sight, sign-ins and passkeys open with a click
- The mode switch in the menu is now a setting of the account: turn it on once and it is there on all your devices
- A server that answers only now and then is less often taken for a dead one: the hub tries to connect several times

## [0.28.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.27.0...v0.28.0) - 2026-12-26

- Your own page tells which of your servers it is open through, so you see at once that the VPN on this device works
- You can put the panel on the Home Screen of a phone: it opens like an app, without the address bar. The My VPN and devices page of the documentation tells how
- When some settings get one device through a block, the hub tells its other devices, and they try those settings first. It needs the app 0.20.0
- The whole panel is in English now: errors of the servers, hints, events, sizes and numbers
- The documentation is in Russian and English, a button at the top of the site switches the language
- App 0.19.0: a calmer main screen, a widget for the Mac desktop, and other settings tried where the usual ones do not get through. App 0.20.0: it notices other VPNs on the device and offers what to do about them

## [0.27.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.26.0...v0.27.0) - 2026-12-26

- The VPN Hub app now runs on Android TV. The television shows a code and you sign in with your phone: scan it, compare the number and allow it. It needs the app 0.18.0, the App page tells how to install it
- The hub can put a proxy for Telegram on a server, so Telegram opens without the VPN. The card is at the bottom of the Protocols tab of a server, and people get a button on their own page. Everybody has their own link, and it stops together with the access. Calls do not go through the proxy
- Xray configs for AmneziaVPN and other apps now look like the Firefox browser: some providers do not let the look of Chrome through. If Xray did not connect there, get the config again: the ones given out before do not change by themselves
- The App page has a command that installs the app on Windows without the warning about an unknown program
- App 0.18.0: choose the protocol of the current server right on the main screen, set the order of protocols for each server and turn off the ones you do not need
- A stopped container no longer keeps the other protocols of its server without exact statistics

## [0.26.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.25.0...v0.26.0) - 2026-12-25

- The Overview shows who asks for help: from which device, what they wrote and what the reason seems to be, with a button to where it is repaired. People send it with "Help me" in the app 0.17.0 and newer
- You can answer right in the panel, and the answer appears in the app. You may add a button to it: another city, another way of connecting, an update. Nothing changes until the person presses it
- A request is seen by the owners of the groups of that person, with their own servers only. It has no sites, addresses or keys, and the hub deletes it 30 days after it is closed

## [0.25.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.24.0...v0.25.0) - 2026-12-25

- The Overview and the page of a server say that it seems blocked: the hub sees it, the devices of the family do not. They show since when, for how many devices and whether only on mobile internet. Apps 0.16.0 and newer report it
- The app reports only the servers of this hub: which one answers, which way, how fast, how long ago, and whether the internet is mobile. Never sites, the operator or the place, and the app has a switch for it
- “Change the address” moves a server to a new address. The hub compares the key of the server, so it never logs in to somebody else's computer, and corrects the address in Outline and in multihop chains. You can go back to the previous one
- Apps and subscription links take the new address by themselves. The hub lists the people whose files have to be given out again, and they see it on their own page
- In automatic mode the apps try a blocked server last, and only on the kind of network where it is blocked
- App 0.16.0 for Windows: downloads that a program slows down or holds back no longer break off

## [0.24.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.23.0...v0.24.0) - 2026-12-25

- Once a day the hub loads public lists of ads and fraud sites and gives them to the VPN Hub app. The app does not open known fake shops and banks, pyramid schemes and sites with viruses. It needs app 0.15.0
- The hub does not learn what people open: names are compared on their devices. The lists can be turned off on the System page
- App 0.15.0 can pause the VPN for 15 minutes or an hour, then it comes back by itself
- App 0.14.0: single sites and programs can go through a city of their own while the rest goes as usual. 0.13.0 brought the way through another server and your own WireGuard files

## [0.23.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.22.0...v0.23.0) - 2026-12-24

- The VPN Hub app stands out less in the network: Xray connections look like Firefox, and XHTTP takes all programs through one connection to the server. Some providers slow a VPN down by the number of its connections. Nothing has to be changed on the servers
- App 0.12.0 is out: Russian sites open without the VPN from the first start, and computers get the switch No internet without the VPN and the command vpnhub for the terminal

## [0.22.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.21.0...v0.22.0) - 2026-12-24

- The hub watches the systems of your servers: the running kernel, waiting updates and the dangerous hole CVE-2026-98432. The Overview says when something needs to be done
- One button on the page of a server turns on a filter against break-ins through this hole, and the VPN keeps working. New servers get it by themselves
- Update and restart updates the system of a server: it says beforehand who will be without VPN and then checks that everything works again

## [0.21.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.20.0...v0.21.0) - 2026-12-23

- A new look of the panel in every section, light and dark
- My VPN: one screen with your devices, the server each one goes through and whether it works. Tap a device for details. A router and other apps are set up through the link Set it up by hand
- The Overview of the owner starts with what needs attention: a server does not answer, a protocol does not work, there are no backups. Below are the servers and the people who are online
- Groups, access and users are together in the section People
- Search in the panel: ⌘K or Ctrl+K opens any section, server, person or group
- The Owner / Member switch is now in the profile. If you need it often, turn on Show the switch in the menu there
- Sign in to the VPN Hub app through the browser: with your face or fingerprint and a passkey, or with the password. It needs version 0.9.0 of the app or newer
- Fixed: a device could be shown as online long after the hub had received the last data about it
- Fixed: the plain address of the panel took an owner to the member mode

## [0.20.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.19.0...v0.20.0) - 2026-12-23

- The VPN Hub app or a link can be connected to a device that is already added: Connect the app on its card. The name, the keys and the place in the limit stay. After the app was installed again or the phone was replaced, use Connect again there
- Fixed: after an update of the hub a browser could keep showing the previous panel for hours

## [0.19.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.18.0...v0.19.0) - 2026-12-23

- VPN Hub now has its own app for Android, Windows, macOS and Linux (a trial version). Its servers and keys are always up to date. Download it from the panel: Download the app on the sign-in screen and in Devices, or the address of the hub with /app at the end. The app needs a hub with https
- The app connects with a QR code, with a code from New device, or by signing in with the phone and password of the panel. A code works once, for 30 minutes
- Where GitHub does not open, the file of the app can be downloaded through the hub itself
- Fixed: on some AmneziaWG servers pages froze halfway in the mihomo-based apps connected with a link. Refresh the subscription in the app. New servers no longer get such settings

## [0.18.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.17.0...v0.18.0) - 2026-12-22

- One link for all servers: create it in New device. It works in Clash Mi, FlClash and Clash Verge Rev. New servers and keys appear in the app by themselves, and when a protocol is blocked, traffic moves to the next one. An administrator can create the link for another person
- System has a shared list of sites that open without the VPN. It applies to devices connected with the link
- Fixed: the Fix button reinstalled every protocol of that VPN on the server, so keys already issued for the working protocols stopped working. Now only the broken protocol is reinstalled
- Fixed: with a large database the panel ran out of memory while making an automatic backup. No copy was made and the panel restarted every hour. After updating, check the date of the latest copy in System. Copies made by earlier versions can still be restored if the database schema version matches
- The panel is easier to use on a phone: finance, monitoring and client tables became cards, text is no longer cut off and is easier to read. Access switches respond at once and flip back on an error. Stopping a VPN now asks for confirmation
- Removing a server from a pool or deleting the pool now revokes the configs of members who no longer have access to that server. The panel first shows how many configs will be revoked on each server
- Updating the AmneziaWG build waits for keys that are being issued, revoked or paused and no longer loses those changes
- When the container of a protocol fails to build, the panel shows the real cause instead of “container not found”
- netcup and Aeza prices refresh automatically. The diagnostic report shows how long the DNS lookup of the panel address took

## [0.17.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.16.1...v0.17.0) - 2026-12-22

- Sidebar, bottom bar and Home tile items are now regular links: open a section in a new tab with right-click, Ctrl/Cmd+click or the middle mouse button, or copy its address

## [0.16.1](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.16.0...v0.16.1) - 2026-12-21

- Fixed: after an AmneziaWG key was revoked, the server config file could be written with two lines glued together, and no later change reached the running interface. Revoked keys kept working and new ones never connected. The file is now always written whole, and an already glued file is repaired on the next change
- Issuing or revoking an AmneziaWG key counts as done only once the key is added to or removed from both the config file and the running interface. Otherwise the panel shows an error with the server's response instead of silently deleting the config. Changes on one server run one at a time
- Keys on a server with no config in the panel no longer appear in Monitoring as nameless rows: they are marked "outside panel". "Show external" lists all such keys, including ones that are live but missing from the config file, and each can be revoked. Check this list before the first change after updating: keys missing from the file will be disconnected
- Fixed: deleting a user did not revoke the keys of their devices, and a failure while issuing a multi-protocol bundle left keys on the server that the panel did not know about

## [0.16.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.15.0...v0.16.0) - 2026-12-21

- The diagnostic map now uses device reports: transfer and the route through the VPN are shown separately for home and mobile networks. The card lists facts, at most one hypothesis labelled "Hypothesis" and one next safe step. Runs without VPN are context only and never count as a working tunnel
- Each protected server shows how many keys may still work on it and what to do next. Deleting a group, removing a member and changing access first preview the impact on every server: which configs and members lose access and whether Xray restarts. An invite to a group with a protected server no longer blocks registration
- Provider catalog: prices are stored and compared exactly, with no rounding errors. Renewal price, minimum term, setup fee, VAT and IPv4 are shown when the provider publishes them; unpublished terms are marked unknown. The last verified prices survive a panel restart. A broken or partial source response is labelled, and cards link to their source with a check date
- Observation history is kept for up to 90 days as hourly totals. A failure counts only after two misses in a row or a matching miss in another network; a single failed check raises no alert. Maintenance windows run from 15 minutes to 7 days. A backup can be chosen from all your servers with a verdict and reasons, and confirmed failures of the last day appear on the Servers screen. Nothing switches over automatically
- AmneziaWG: a build can be chosen at install time; unverified builds need explicit consent. A server can be updated to another build of the same profile: keys and clients are kept, and the old container stays if the update fails. A profile change (Legacy → 2.0, 2.0 → 3.1) is a preview of the consequences only. arm64 servers are refused before install, and a detected AWG 3.1 is marked unsupported
- Fixed: after an AmneziaWG container or host restart, clients suspended for exceeding their traffic limit got access back. The suspension is now restored on every sync
- The panel runs on Python 3.15

## [0.15.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.14.1...v0.15.0) - 2026-12-21

- Server protection: each server can be set to "No protection", "TCP to SSH only" or "Full isolation". The panel leaves a protected server alone: no SSH, no sync, no access changes and no new configs. Full isolation also turns off TCP checks. Keys already issued keep working; pending revocations run once protection is lifted
- Diagnostic map on the Monitoring tab: TCP to the SSH port, the SSH banner, the container and VPN sessions are shown separately, each with its source and time. "No data" no longer looks like a failure, and an open port no longer looks like a working VPN
- History and backup: success rate, hours with data, latency, overlapping failures and prices of two servers side by side, filtered by network. Handy for picking a backup server
- Transfer check from a device: tools/diagnostics/check.py downloads small files from the panel without and through the VPN and saves a report you can review and import on the server card. It does not change VPN, DNS or route settings and only runs with a one-time 3-minute code
- The Owner / Member switch is now in the main navigation: in the sidebar, and as its own button in the bottom bar on phones. No need to open the profile for it
- Xray changes are checked before restart: the panel validates the new config with the installed Xray, skips restarts when nothing changed and restores the previous config if Xray does not come back. Pausing, resuming and revoking a group's access are applied as one change per container
- Multihop: a link is removed only after both servers confirm the cleanup. If the exit server is unreachable, the link stays with an error and can be retried instead of leaving a key behind. While a link exists, its servers cannot be deleted, archived or moved to another IP
- Provider catalog: Aeza and LandVPS are in, along with monthly MVPS plans in the Netherlands, and live plans show when they were fetched. If a source returns an empty or sharply cut list, the panel rejects it and shows the last verified prices
- New AmneziaWG installs are built from pinned image versions. The protocol's advanced details show the AWG profile, export format and compatibility. Unknown AWG 3.1 parameters are refused instead of being exported as 2.0

## [0.14.1](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.14.0...v0.14.1) - 2026-11-13

- Fixed: the panel could offer an update before the new version's image was published, and in Kubernetes it stopped opening after clicking Update. While the image is being built, System now shows a "version … is on its way" badge, and the update becomes available once the image is in the registry

## [0.14.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.13.0...v0.14.0) - 2026-11-12

- Sign in with a passkey: your device's fingerprint, face or PIN instead of phone and password. Add, rename and remove passkeys in your profile; on the sign-in screen the browser offers a saved passkey on its own. Works when the panel is opened at the https address from VPNHUB_BASE_URL
- A group member can now be picked from users who are already registered, not only invited by phone. The panel admin sees everyone; a group owner sees people they already share a group with, with masked phone numbers
- Adding someone who is already in the group is refused instead of creating a second entry, and errors while adding a member now show up on screen
- Server archive: a server you switched off can be archived without losing its traffic, metrics and cost history. The panel stops connecting to it over SSH, polling and syncing it, members no longer see it, and it stops accruing cost. You can restore it at any time
- Configs on an archived server are kept and marked "Server archived"; they work again once the server is restored
- Fixed: the panel failed to start when the database password contained special characters such as % ( | } ?
- Fixed: sessions from iPhone and iPad were labelled as macOS
- The panel image picks up security fixes (zlib, certifi), and dependencies are updated

## [0.13.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.12.0...v0.13.0) - 2026-10-08

- The provider catalog now lists 762 VPS hosts in 115 countries: local hosts from the Philippines, Sri Lanka, Nepal, Cambodia, Mongolia, Ghana, Georgia, Azerbaijan and Kyrgyzstan are in, and payment methods for customers from Russia were checked against the providers' sites
- Providers that refuse customers from Russia (AWS, Hetzner, OVH, Oracle, Azure and others) carry a "Refuses customers from Russia" tag; hosts whose terms ban VPN or proxy use are gone from the catalog
- On a running panel the new providers are added to the catalog automatically; entries already in it stay as they are
- Live plans now come from 80 providers instead of 51: GreenCloud, AdminVPS, ITLDC, Rusonyx, SmokyHosts, WORLDBUS, iON Cloud by Krypt, Mynymbox and more
- When a provider sells plans from several datacenters in one line (GreenCloud, SmokyHosts, ITLDC), each plan shows its own city

## [0.12.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.11.0...v0.12.0) - 2026-10-08

- The provider catalog grows from 7 to 600+ VPS hosts in Russia and worldwide, each with locations, payment methods (Russian card, SBP, crypto…), company country and a bilingual description
- Catalog search and filters: by name and country, locations, payment methods, company country and live plans; cards show location flags and payment methods
- Live plans now come from 51 providers instead of 7: Timeweb Cloud, Beget, Hetzner, Vultr, Akamai (Linode), 4VPS, FirstVDS, ProfitServer, EDIS, FlokiNET and more
- Plan finder: search by plan, city and provider, filters for vCPU, disk, disk type, port speed and unmetered traffic, sorting by price per GB of RAM, and per-provider load progress
- The server form can search the whole catalog for a provider
- Plans whose provider doesn't publish a traffic quota now say "traffic not specified" instead of "unlimited"
- The catalog and plans load faster and use less memory, and catalog responses are compressed
- Security: anyio and cryptography updated with vulnerability fixes (including a critical one); the unneeded pip is removed from the image

## [0.11.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.10.1...v0.11.0) - 2026-07-12

- Site favicon in the browser tab — previously missing
- Documentation now includes screenshots of every screen and a product overview video

## [0.10.1](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.10.0...v0.10.1) - 2026-07-12

- UI polish: refined layout and styling on the System, Profile and Servers screens

## [0.10.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.9.0...v0.10.0) - 2026-07-12

- New providers UltaHost and 62YUN in the catalog; new default providers now reach existing users after an update, while their edits and deletions are kept
- Reworked Finance section: a single display currency for all servers (CBR conversion), spend and traffic trend charts, a who-uses-it breakdown with imputed cost, and a sale-price calculator (per GB and per device/month)
- Xray multi-hop now supports Xray XHTTP too — as entry and as exit, in any combination with plain Xray; the multi-hop card is always shown, with a hint to install Xray
- When issuing a single Amnezia protocol, the config name now includes the protocol (e.g. Server · Xray XHTTP), so a server's configs are no longer easy to mix up
- Reliable Docker install on Ubuntu: docker-ce is used when containerd.io is present (previously the conflicting docker.io failed silently), with a clear error on failure

## [0.9.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.8.0...v0.9.0) - 2026-07-12

- Full bilingual support: the entire UI and server responses switch between Russian and English
- Monitoring: traffic dashboards, server resources over SSH (CPU/RAM/disk/uptime) and accurate per-protocol online counts
- Per-client monitoring and tiered metrics storage with retention and a disk-usage cap
- Finance: server cost accounting, a spend overview, and a provider tariff finder with single-currency conversion at CBR rates
- Limits: on devices, on configs per protocol, and on traffic per period — with a real access cutoff when exceeded
- Protocols: added Hysteria2 and Xray XHTTP, multi-hop chains via Xray, per-protocol Amnezia install and single-protocol issuance, and obfuscation/Reality settings in the UI
- In-panel updates across all deploy modes (compose/scripts/k8s), with hints and auto-fix for provisioning errors
- An action audit log, real-time updates (SSE), an onboarding checklist, a super-app home screen, and a device setup guide
- A curated bilingual changelog in the panel and a theme selector: system, dark, or light
- Administration: a System section showing the deployment method and disk usage, plus backups
- Infrastructure: migration testing, an arm64 image, security hardening (sessions, rate limiting, CSRF/CSP, master-key secret encryption), and moving the frontend to TypeScript 6 and Vite 8

## [0.8.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.7.0...v0.8.0) - 2026-07-05

- A device's issued configs are grouped by server
- Fixed: server names no longer show %5B/%5D in share links

## [0.7.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.6.0...v0.7.0) - 2026-07-05

- The Kubernetes update button appears only when patch permission is granted (RBAC pre-check)
- Xray XHTTP configs are tagged "XHTTP" in the server name

## [0.6.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.5.0...v0.6.0) - 2026-07-05

- Bundlable Amnezia protocols are issued as a single choice
- Fixed: the bundle no longer leads when Xray XHTTP is chosen
- Fixed: each issued config stays on one line
- Official Android, Linux and Windows platform icons

## [0.5.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.4.0...v0.5.0) - 2026-07-05

- Apply updates from the panel across all deploy modes
- A distinct icon per device platform
- Official vendor logos on VPN software cards
- Fixed: the pool badge no longer overlaps the server name on mobile
- Server protocol management redesigned into a clean vertical card
- Fixed: the Hysteria2 accent dot in protocol cards

## [0.4.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.3.0...v0.4.0) - 2026-07-04

- Members can revoke their own issued configs
- A server's Amnezia protocols bundle into one vpn://
- Install Amnezia protocols individually, with add/remove
- Start/stop individual Amnezia protocols
- Fixed: require an explicit device and protocol before issuing a config

## [0.3.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.2.0...v0.3.0) - 2026-07-04

- Check official GitHub Releases for updates by default (zero-config)

## [0.2.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.1.1...v0.2.0) - 2026-07-04

- Added the Hysteria2 and Xray XHTTP protocols
- Auto-fix for failed VPN installs
- Required location with a picker, plus auto-named servers

## [0.1.1](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.1.0...v0.1.1) - 2026-07-04

- Fixed external Postgres behind PgBouncer: transaction-mode migrations and DSN credential encoding

## 0.1.0 - 2026-07-03

- Initial public release
- Fixed the Kubernetes crashloop from an injected VPNHUB_PORT; hardened install-smoke stdin
