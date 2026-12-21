# Changelog

All notable changes to this project are documented here.

Generated from `backend/src/vpnhub/infra/changelog.py` via `make changelog` — do not edit by hand.
Release notes are hand-written and bilingual (RU/EN); the panel shows them in the selected language.

## [0.16.0](https://github.com/AlexeyShalaev/vpn-hub/compare/v0.15.0...v0.16.0) (2026-12-21)


### Features

* AmneziaWG build manifest, build choice and explicit updates ([ac34b8c](https://github.com/AlexeyShalaev/vpn-hub/commit/ac34b8c7e3f5a03ec65f7335049e717a2ce24833))
* **catalog:** exact plan money, persisted snapshots and honest source errors ([605f87f](https://github.com/AlexeyShalaev/vpn-hub/commit/605f87fcd527b83266b264858d8fe59051d26ebd))
* **catalog:** source metadata, plan terms and exact finder math ([ed55cbc](https://github.com/AlexeyShalaev/vpn-hub/commit/ed55cbc8836673b93a38f583219de2793c5cca1f))
* choose AmneziaWG builds and preview build or profile changes ([a7f059f](https://github.com/AlexeyShalaev/vpn-hub/commit/a7f059f188e00860e61e841eace0e8befc6bb739))
* client reports in the diagnostic map and next safe step ([9c49c8c](https://github.com/AlexeyShalaev/vpn-hub/commit/9c49c8c3e4b23f7e8b37bfc71c04414cb075daaf))
* confirm group access changes with the server preview ([d866935](https://github.com/AlexeyShalaev/vpn-hub/commit/d866935fd9c2927fbff890c2183d5244dfdd0010))
* exact plan prices, persisted snapshots and honest catalog sources ([4ba69ee](https://github.com/AlexeyShalaev/vpn-hub/commit/4ba69ee23302ca400da825a0bf85e6fbb752ab13))
* feed client reports into the diagnostic map and add next safe step ([4333100](https://github.com/AlexeyShalaev/vpn-hub/commit/4333100d300d7fae88bb505f0fb0cac6b6db86e5))
* hourly observation aggregates, confirmed incidents and backup choice ([088fc7d](https://github.com/AlexeyShalaev/vpn-hub/commit/088fc7d8f727662caa7bef557375394909bc1996))
* hourly observation aggregates, confirmed incidents and backup choice ([2224121](https://github.com/AlexeyShalaev/vpn-hub/commit/2224121b526e8a7b6de10da96d6ab400e6107934))
* pin AmneziaWG builds in a manifest and update them explicitly ([968531a](https://github.com/AlexeyShalaev/vpn-hub/commit/968531a2bae01ead30af51a176974cce288a0773))
* revoke debt, server-side access preview and protection follow-ups ([601e846](https://github.com/AlexeyShalaev/vpn-hub/commit/601e8469ebce7ec8e5904d769d379c03368d0999))
* show availability, incidents, maintenance controls and backup choice ([121e3d5](https://github.com/AlexeyShalaev/vpn-hub/commit/121e3d5bb70fe33fd7b97f014470949c44be9a31))
* show revoke debt and preview group access changes ([64e7129](https://github.com/AlexeyShalaev/vpn-hub/commit/64e712938695edc90f41c4c87c6240de211e8497))


### Bug Fixes

* **catalog:** recover from replaced plan lists and isolate outbound limits ([fe7a75e](https://github.com/AlexeyShalaev/vpn-hub/commit/fe7a75e9c2e6750d8ef6ff3c1295cd5f439316c2))
* keep AmneziaWG rebuilds consistent with client operations and pauses ([2783ea2](https://github.com/AlexeyShalaev/vpn-hub/commit/2783ea28adf77712943e6d032c24bfd426c9b108))
* keep the diagnostic summary to what the map shows ([326ebdf](https://github.com/AlexeyShalaev/vpn-hub/commit/326ebdfbb438d37511fdc4687eff411d76775bb1))
* merge late client reports into their own hourly series ([f44ffc4](https://github.com/AlexeyShalaev/vpn-hub/commit/f44ffc449bee92c07ae8c76dbc685f9608316db8))
* re-apply AmneziaWG traffic-limit suspension lost with the container ([7ec34c2](https://github.com/AlexeyShalaev/vpn-hub/commit/7ec34c2c965271696476698cf096eed0414ef8ac))
* scope group revocations to the servers the operation changes ([084f7dd](https://github.com/AlexeyShalaev/vpn-hub/commit/084f7ddf1939a4fa9618903e2f27d307b4163c59))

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
