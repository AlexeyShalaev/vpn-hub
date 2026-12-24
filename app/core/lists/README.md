Ready-made lists of the app. In the lists of sites `+.` means "with subdomains". December 2026.

| File | What | Source |
|---|---|---|
| `banks.txt`, `gov.txt`, `ads.txt` | Russian banks, government sites, advertising | `category-bank-ru`, `category-gov-ru`, `category-ads-all` of [meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat) (GPL-3.0) |
| `ru.txt` | Russian zones, and Russian services with other names | `category-ru` of the same source, and our own additions |
| `networks.txt` | Networks of VK with MAX and Mail, and of Yandex | `asn` of the same source |
| `blocked.txt` | Sites with Russian names that do not open in Russia, or not from there | [Re-filter](https://github.com/1andrevich/Re-filter-lists) (MIT) and the community list of [antifilter](https://github.com/runetfreedom/russia-blocked-geosite) (GPL-3.0) |
| `apps.txt` | Russian apps for Android; `*` is any end, `-` takes back | Our own, each entry checked in RuStore or Google Play |
| `sets.txt` | YouTube, Telegram and AI services for "Own ways": the main names, and the networks of Telegram | [domain-list-community](https://github.com/v2fly/domain-list-community) (MIT), [the list of Telegram](https://core.telegram.org/resources/cidr.txt) |

`tool/site_lists.py` makes `ru.txt`, `networks.txt` and `blocked.txt` anew. Do it before a release and look at the difference.

Re-filter knows 23,000 blocked names in the Russian zones, most of them abandoned or of tiny firms. `blocked.txt` has only
those that people really open, by the [counts of Chrome](https://github.com/zakird/crux-top-lists) (CC BY-SA 4.0), and all that
the two sources have added by hand. So a rarely visited or a newly blocked site is missing until the next version of the app.
A person can send such a site through the VPN in "What uses the VPN".
