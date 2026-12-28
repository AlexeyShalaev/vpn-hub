Ready-made lists of the app. In the lists of sites `+.` means "with subdomains". December 2026.

| File | What | Source |
|---|---|---|
| `banks.txt`, `gov.txt`, `ads.txt` | Russian banks, government sites, advertising | `category-bank-ru`, `category-gov-ru`, `category-ads-all` of [meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat) (GPL-3.0) |
| `ru.txt` | Russian zones, and Russian services with other names | `category-ru` of the same source, and our own additions |
| `networks.txt` | Networks of VK with MAX and Mail, and of Yandex | `asn` of the same source |
| `blocked.txt` | Sites with Russian names that do not open in Russia, or not from there | [Re-filter](https://github.com/1andrevich/Re-filter-lists) (MIT) and the community list of [antifilter](https://github.com/runetfreedom/russia-blocked-geosite) (GPL-3.0) |
| `apps.txt` | Russian apps for Android; `*` is any end, `-` takes back | Our own, each entry checked in RuStore or Google Play |
| `sets.txt` | YouTube, Telegram and AI services for "Own ways": the main names, and the networks of Telegram | [domain-list-community](https://github.com/v2fly/domain-list-community) (MIT), [the list of Telegram](https://core.telegram.org/resources/cidr.txt) |
| `services.txt`, `service_names.txt` | Which service a name belongs to, see below | [domain-list-community](https://github.com/v2fly/domain-list-community) (MIT, © 2018-2019 V2Ray), [the list of Telegram](https://core.telegram.org/resources/cidr.txt), and our own additions |

`tool/site_lists.py` makes `ru.txt`, `networks.txt` and `blocked.txt` anew. Do it before a release and look at the difference.

Re-filter knows 23,000 blocked names in the Russian zones, most of them abandoned or of tiny firms. `blocked.txt` has only
those that people really open, by the [counts of Chrome](https://github.com/zakird/crux-top-lists) (CC BY-SA 4.0), and all that
the two sources have added by hand. So a rarely visited or a newly blocked site is missing until the next version of the app.
A person can send such a site through the VPN in "What uses the VPN" → "Open now".

## Services

`tool/services.py` makes the two files of services out of the table inside it: 149 services that take much traffic or that many
people use, and 5,400 names. Do it before a release too. The app counts traffic by service (`usage.go`) and looks whether one opens
without the VPN (`past.go`).

- `services.txt`: `id|kind|name|what to open to see whether it works|networks`. `~` stands before an address that only has to answer.
- `service_names.txt`: `name id`, sorted, because the app looks a name up in the text itself. A name stands with all its subdomains,
  and the longest one wins: `play.googleapis.com` is Google Play, the rest of `googleapis.com` is Google.
- The kind `cdn` is for networks that carry sites of everybody. The app counts them and must never offer to send them another way.
- Left out are names marked as Chinese only, advertising and telemetry, and rules that are not plain names.
- An id is written into the file of the person's traffic, and later into rules. Do not rename one.

## Lists of the hub

`ads.txt` is a spare for a hub that gives no lists, and for the iPhone. Otherwise the hub loads public lists once a day, joins
and checks them (`backend/src/vpnhub/infra/blocklists.py`), and the app closes those names (`core/guard.go`). They are not in
this repository.

| List | Source | Names | Among the most visited sites in Russia: first 1,000 / 10,000 / 100,000 |
|---|---|---|---|
| ads | [HaGeZi](https://github.com/hagezi/dns-blocklists) Multi Light (GPL-3.0) | 104,000 | 2 / 22 / 173, mostly advertising networks |
| fraud | HaGeZi Threat Intelligence Mini and Fake (GPL-3.0), financial pyramids of the [Bank of Russia](https://cbr.ru/inside/warning-list/) | 158,000 | 4 / 31 / 153 |

A closed honest site is worse than an open bad one, so sources were chosen by how many visited sites they close, by the counts of
Chrome of November 2026. The four of the first thousand are names that the Bank of Russia calls pyramids. Left out:

| Source | Why |
|---|---|
| Phishing.Database, 388,000 names | Closes a university, `help.mail.ru`, `sites.google.com`, `telegra.ph` |
| All of the warning list of the Bank of Russia | It also has foreign brokers that only lack a Russian licence |
| HaGeZi Threat Intelligence Medium, 279,000 | Twice as long, and closes hardly more of the visited sites |
| AdGuard DNS filter, 208,000, and OISD small, 70,000 | Close fewer of 87 well-known advertising hosts (55 and 40, Light 67) |
| URLhaus | Gives no public list any more |

`backend/src/vpnhub/data/protected_sites.txt` has names that no list may close.
