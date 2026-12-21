# Changelog

All notable changes to this project are documented here.

Generated from `backend/src/vpnhub/infra/changelog.py` via `make changelog` — do not edit by hand.
Release notes are hand-written and bilingual (RU/EN); the panel shows them in the selected language.

## [0.15.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.14.1...v0.15.0) (2026-12-21)


### Features

* add opt-in client transfer checks and owner report imports ([7df1e0b](https://github.com/AlexeyShalaev/vpn-hub/commit/7df1e0bcadb8ef6715e86698b12ec285e1f43c24))
* compare observation history and overlapping failures ([8c1f8e3](https://github.com/AlexeyShalaev/vpn-hub/commit/8c1f8e332cd3ca1d7a5c75dd78d6f8a29400aa35))
* compare owner observation histories and concurrent failures ([ed1b6ca](https://github.com/AlexeyShalaev/vpn-hub/commit/ed1b6ca67d66e8202154ec56671407a870d6146a))
* distinguish panel, container and owner VPN observations ([15e5916](https://github.com/AlexeyShalaev/vpn-hub/commit/15e5916a54e713475c5e8b9f8519b06cfb3e6f51))
* enforce owner-controlled server protection across jobs, access and SSH ([a1781f1](https://github.com/AlexeyShalaev/vpn-hub/commit/a1781f12c5205b56459a71031614ca5f075c2b1c))
* opt-in client transfer checks and owner report import ([1522eb4](https://github.com/AlexeyShalaev/vpn-hub/commit/1522eb4ec807e11be77ae56f83e159a1b7e5ef48))
* pin AWG base images and disclose profile compatibility ([f49192d](https://github.com/AlexeyShalaev/vpn-hub/commit/f49192dc8ec31662cd44067b14977060b6ade7ab))
* pin AWG base images and disclose profile compatibility ([18804ae](https://github.com/AlexeyShalaev/vpn-hub/commit/18804ae1a7c039693f3b20385627a072c2a3c1af))
* protect servers across jobs, SSH and access changes ([1085a9b](https://github.com/AlexeyShalaev/vpn-hub/commit/1085a9b72152afc5004eaf093328b63ccdde5cf1))
* separate TCP, SSH banner, service and VPN observations ([40281a6](https://github.com/AlexeyShalaev/vpn-hub/commit/40281a6d3c94ad462e1bdb34f80a8ee0e7e536f8))
* switch between owner and member views from the main navigation ([2744dab](https://github.com/AlexeyShalaev/vpn-hub/commit/2744dab6fb3ad1631abcb9424de0aee69e3ae905))
* switch between owner and member views from the main navigation ([5da2af2](https://github.com/AlexeyShalaev/vpn-hub/commit/5da2af278125628fef5e6b22916034bf32369d0d))
* verify catalog sources and retain last good provider prices ([adcd0ad](https://github.com/AlexeyShalaev/vpn-hub/commit/adcd0ad6d4eea14af09551ac4c9b1155a17f0fcb))
* verify catalog sources and retain last good provider prices ([b924b2f](https://github.com/AlexeyShalaev/vpn-hub/commit/b924b2fdb0f55f5dc7fc070bc9632b8bc2920ed6))


### Bug Fixes

* keep client report import available under protection and record early transfer failures ([52a44ed](https://github.com/AlexeyShalaev/vpn-hub/commit/52a44ed2c6a56c1407d110ca387a4f6890acb656))
* keep multihop links until both endpoints confirm cleanup ([87d77b6](https://github.com/AlexeyShalaev/vpn-hub/commit/87d77b65585178c8978af82bfbccb628ac28f3bf))
* keep system diagnostics available without Unix resource module ([4d2eccb](https://github.com/AlexeyShalaev/vpn-hub/commit/4d2eccb058e5b5b85eadfe905907c0075eea2695))
* keep system diagnostics available without Unix resource module ([4794d7f](https://github.com/AlexeyShalaev/vpn-hub/commit/4794d7ffcf5790787722fd49aebe131019237d55))
* narrow Unix resource usage for Windows type checking ([1d43313](https://github.com/AlexeyShalaev/vpn-hub/commit/1d43313cdc08769794a7cb255a9190cdf3d7c1a0))
* preserve multihop links until both endpoints confirm cleanup ([7a31ae3](https://github.com/AlexeyShalaev/vpn-hub/commit/7a31ae367902272480cb35da46fa24709fda473c))
* validate and serialize Xray updates and batch access changes ([a127276](https://github.com/AlexeyShalaev/vpn-hub/commit/a127276edaf42a142d3bd7e9dc2629f9b1071a2c))
* validate Xray updates and batch access changes per container ([49d7a06](https://github.com/AlexeyShalaev/vpn-hub/commit/49d7a067b64346bf3a49aabc49c11a64b3cd0ad9))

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
