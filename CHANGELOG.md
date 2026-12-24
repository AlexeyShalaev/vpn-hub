# Changelog

All notable changes to this project are documented here.

Generated from `backend/src/vpnhub/infra/changelog.py` via `make changelog` — do not edit by hand.
Release notes are hand-written and bilingual (RU/EN); the panel shows them in the selected language.

## [0.22.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.21.0...v0.22.0) (2026-12-24)


### Features

* **app:** move to another server within seconds when the one in use dies ([dffe4e1](https://github.com/AlexeyShalaev/vpn-hub/commit/dffe4e1f93d53792d96986059f89a74f614ad6d6))
* **app:** the way of the internet on the main screen, own order of cities, a small window ([b0092b3](https://github.com/AlexeyShalaev/vpn-hub/commit/b0092b39be70c611ea09ac3bd0bbc0985dc09c17))
* **app:** widgets, a long press on the icon and buttons in the notification on Android ([4b3363a](https://github.com/AlexeyShalaev/vpn-hub/commit/4b3363ad18e92a9aa70f2349f6fa4e206614325b))
* **app:** widgets, a long press on the icon and buttons in the notification on Android ([87ecb2b](https://github.com/AlexeyShalaev/vpn-hub/commit/87ecb2b5ec59f361fb19c0d597586c2f1d54a6d6))
* **app:** work beside another VPN on a computer ([248037e](https://github.com/AlexeyShalaev/vpn-hub/commit/248037e7f400bcad0a0659c60cdd51c1bcab7b5b))
* **app:** work beside another VPN on a computer ([f510fbe](https://github.com/AlexeyShalaev/vpn-hub/commit/f510fbebb98c37c83426bec4aa96ac6eacf6c0c0))
* protect servers from CVE-2026-98432 and update their systems ([6b3b0e2](https://github.com/AlexeyShalaev/vpn-hub/commit/6b3b0e28511ff1c6f4635bc6873255cadf423401))
* the hub knows the system of a server, protects and updates it ([02af9c1](https://github.com/AlexeyShalaev/vpn-hub/commit/02af9c19e73db22742f92853a425852c3085b1ec))
* the system of a server in the panel ([b3859d8](https://github.com/AlexeyShalaev/vpn-hub/commit/b3859d8510fec289e04f0e1a5fc4b09617015e1a))


### Bug Fixes

* **app:** names stay away from the other VPN on Windows, its DNS on a Mac, two VPNs that want everything ([6844af5](https://github.com/AlexeyShalaev/vpn-hub/commit/6844af51b3a4276d654dda7f8bb8fd98c2392b0f))
* **app:** old and new versions of every system ([1ec9bfb](https://github.com/AlexeyShalaev/vpn-hub/commit/1ec9bfb6c9fdbffac4dc296f9be0c16eb9f1bc64))
* **app:** tell when another VPN takes the names of all sites ([ac014fd](https://github.com/AlexeyShalaev/vpn-hub/commit/ac014fdbc8e2b123d5dd8c432b3723718232c1ba))
* **app:** who has the internet, right after the start ([dfaeb8a](https://github.com/AlexeyShalaev/vpn-hub/commit/dfaeb8ae91fafd136b3c36f0239784751625b21b))
* do not guess about updates before the package lists are read ([005f74a](https://github.com/AlexeyShalaev/vpn-hub/commit/005f74a63ac9b661a0d7231295530f7144e021ca))
* say plainly when the kernel cannot be judged ([3f155c8](https://github.com/AlexeyShalaev/vpn-hub/commit/3f155c8fe337d290245fffabecaac079193ed610))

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
