# Provider catalog

![Catalog of VPS providers](../assets/screenshots/catalog.png)

The provider catalog is a collection of places where you can rent a VPS for a VPN. It helps owners quickly
find a provider and add a server. To open the catalog, go to **Servers → "Catalog"**.

## Search and filters

Above the cards there is a search box and filters. The search covers the name, site, description, tags and country
names: for example, "Germany" finds all providers with servers in Germany.

- **Locations**: countries where you can rent a VPS (each shows how many providers are there).
- **Payment**: ways to pay, such as a Russian card, SBP (the Russian system of instant bank transfers), crypto and others. If you choose several, it means "at least one of them".
- **Company country**: where the provider is registered.
- **With live plans**: only providers whose current plans the panel can load by itself.
- **Sorting**: catalog order, by name or by number of locations.

A card shows the flags of the location countries (hover over them to see the names), the ways to pay and a line with
the panel's capabilities, for example **"catalog · price refresh · manual import"**. If the panel does not refresh the prices
itself, the line is just **"catalog · manual import"**. The ways to pay were checked against the providers' sites. If a provider's rules directly
refuse customers from Russia, the card has the tag **"Refuses customers from Russia"**.
The cards load in portions; the **"Show more"** button is at the bottom.

## Finding a plan across all providers

The **"Find a plan"** button collects the current plans of all providers with live plans into one
list. The plans load in parallel, and at the bottom you see how many providers have answered and which have not.

- **Search**: by plan name, city or provider.
- **Locations, providers, disk type**: you can choose several. Locations are grouped by country ("Dubai" and "UAE" are one option).
- **RAM, vCPU, disk, port**: lower limits (and an upper one for RAM). The port filter hides plans
  whose port speed is not published.
- **Unmetered traffic** and **in stock only**: switches.
- **Monthly budget**: in the currency you choose. Provider prices in rubles, dollars and euros, hourly and
  daily ones included, are converted to a month and to your currency at the Bank of Russia rate.
- **Sorting**: cheapest first, by price per GB of RAM, by amount of RAM or by number of vCPUs.

At the bottom of the list you see the Bank of Russia rate and its date. The panel does not trust a rate older than 7 days: currency
conversion is turned off, and plans in other currencies go to the end of the list without a monthly estimate.

Under the specs of a plan you see the terms the provider has published: the promo price, the renewal price,
the term the price is given for, setup, VAT, IPv4, CPU architecture, the period of the traffic quota. If
a term is not in the line, the provider does not publish it. This does not mean that there is no charge.

**"Buy"** opens the plan's page at the provider. **"Select"** opens the form for adding a server with the
provider, plan, location, price and traffic quota already filled in.

## Live plans

For providers with the **"price refresh"** capability the panel itself loads the current plans: specs,
price, location, availability. This is what the **"Plans"** button on the card, **"Find a plan"** and
the automatic filling of price and quota in the server form work from. In the **"Plans"** window the **"Select"** button in a row opens
the server form with that plan, and the button at the bottom of the window opens it with the provider only. There are 83 such providers now:

- **Public cloud APIs:** Vultr, Akamai (Linode), Hetzner, Cherry Servers.
- **Provider sites:** MVPS.net (the Netherlands only), FirstByte, UFO Hosting, ISHOSTING, AHost, Serverspace, UltaHost, 62YUN, Timeweb Cloud, Beget, 4VPS, netcup, Aeza.
- **Public APIs of hosting providers:** BinaryLane, Mammoth Cloud.
- **Public price list of the BILLmanager billing system:** FirstVDS, ProfitServer, SmartApe, Cloud4box, KVMka, DataCheap, AskoHost, Skystark, VDS.SH, LNTech, 1BX.host, Coopertino, General iT, ITSOFT, MultiHOST, PlanetaHost, Simple-server, Appletec, ArtPlanet, Contell, ISPserver, IHOR Hosting, SpaceCore, XorekCloud, U1 HOST, Retzor, MEGAHOST, ITLDC, Rusonyx, Senko Digital, Optibit.
- **Storefronts of the WHMCS billing system:** EDIS Global, FlokiNET, Zappie Host, iDHost (Kazakhtelecom), Hosteroid, Virtono, VM6 Networks, Casbay, HypeHost, Lyra Hosting, LetsHost, WebSouls, HostPro.by, Servarica, iHost.al, Baboon Hosting, WebTuga, GreenCloud, SmokyHosts, AdminVPS, Domishko, George Datacenter, WORLDBUS, Cloudfanatic, INIZ, iON Cloud by Krypt, Mynymbox, Napoleon, Noble VPS, Royal Server, Binary Racks, HostSlim, Datacom.

A snapshot is refreshed on request, at most once every 30 minutes. If the source is unavailable,
the page has changed its format, the answer is empty, there are conflicting records or at least half of the previous
"ID and region" pairs have disappeared, the panel keeps the previous snapshot, marks it as stale and shows the time
of the last successful load. If a provider has several pages and some of them did not load,
the panel also keeps the previous snapshot. If there is no previous snapshot, it shows the part that loaded, marked as an
incomplete list. The source can be asked again after five minutes.

A mass disappearance does not block a provider forever. It happens when the provider has renamed
its plans. If the same new list comes in three rejected loads in a row, the panel
accepts it. A new list is also accepted when the previous snapshot is older than 7 days. Such a snapshot is marked:
"The provider's previous plans disappeared. The new list was confirmed by repeated fetches". The mark is visible until
the next ordinary refresh. The count of rejected loads is stored in the database and is not reset by a restart.

The last successful snapshot of each provider is stored in the panel's database, so it is not lost after a restart or
an update. This is a cache: it is not included in backups, and restoring a backup does not change it.
The first load after a restart is compared with this snapshot. A snapshot larger than 4 MB is kept only
until a restart. Until there is at least one successful load, the plans of that provider are not shown in the search.

The panel makes no more than 12 requests to provider sites at a time. Long BILLmanager price
exports run separately, no more than three at once, and do not hold up the other pages. The Bank of Russia rate for
the finance section is loaded outside this limit. An answer that is too big (a page over 2.5 MB, an API answer
over 20 MB) counts as a source error and is not cut short.

If a provider does not publish a traffic quota, the plan says so: "traffic not specified".

!!! note "This is a reference, not a shop"
    Prices and availability come from the providers' sites and may differ from the final ones in the order: taxes,
    discounts for a long period, extra charges for IPv4 or a control panel. Check the site before you buy.

## Sources and checking costs

The public pages were checked on December 21, 2026. The "Source" mark refers to the link and the note
on the card. The date when a price was loaded is shown separately. When the Hub is updated, the old descriptions and countries
in your catalog are kept, so compare them with the provider's page.

The link to the source, the check date, the link to the network test, the panel's capabilities and the reason for manual prices
are stored in the provider's card (the fields `sourceUrl`, `checkedAt`, `testUrl`, `capabilities`,
`noDataReason`). The card shows the mark **"Source checked …"** with a link. The mark and the network test are not
shown if the card leads to another site.

Capabilities: **catalog** is a card with countries and ways to pay; **price refresh** means that the panel loads
the plans itself; **manual import** means that you paste the VPS details with "I already have one"; **management API** means
managing machines through the provider's API. The panel does not have a management API for any provider.

| Provider and official source | Catalog | Price refresh | Manual import | Management API | Network test | What to check |
|---|---|---|---|---|---|---|
| [FirstByte](https://firstbyte.ru/vps-vds/) | yes | yes, site adapter | yes | no | not confirmed | A separate provider, not to be confused with FirstVDS. Price and availability come from the plan tables. |
| [FirstVDS](https://firstvds.ru/products/vds_vps_cloud) | yes | yes, BILLmanager price list | yes | no | not confirmed | Moscow, Amsterdam, Almaty. The plan shows whether IPv4 is included, if the price list says so. |
| [XorekCloud](https://xorek.cloud/ru/vps) | yes | yes, BILLmanager price list | yes | no | not confirmed | Germany, the Netherlands, Finland, Moscow. |
| [EDIS Global](https://www.edisglobal.com/vps-hosting/kvm-vps) | yes | yes, WHMCS storefronts | yes | no | not confirmed | 17 storefronts with cities. The yearly price is converted to a month; the term and setup are shown with the plan. |
| [MVPS.net](https://www.mvps.net/vps/netherlands) | yes | yes, NL only | yes | no | [Netherlands](https://www.mvps.net/speedtest/snl) | Monthly prices in EUR, VAT depends on the country. The port speed given is shared. |
| [netcup](https://www.netcup.com/en/server/vps) | yes | yes, site storefront | yes | no | not confirmed | Vienna, Nuremberg, Amsterdam, Manassas, Singapore and "any location in Europe". Each term (1, 12, 24 months) is a separate plan. The price is without VAT and IPv4; the VAT rate and the surcharge are shown next to it. |
| [Fornex](https://fornex.com/virtual-private-servers/) | yes | no | yes | no | [Looking Glass](https://fornex.com/help/look-glass-fornex/) | x86-64 and ARM plans, monthly payment. A test for Germany, the Netherlands, Switzerland, Sweden, the USA and Spain. |
| [BlueVPS](https://bluevps.com/vps-estonia) | yes | no | yes | no | [Looking Glass](https://lg.bluevps.com/) | Prices in USD per month; the OS and IPv4 change the price. Test files from Amsterdam, London, Stockholm and Frankfurt. |
| [LandVPS](https://landvps.ru/) | yes | no | yes | no | not confirmed | Moscow, RUB per month. [Terms and discounts](https://wiki.landvps.ru/virtualnye-servery/zakaz-virtualnogo-servera) are chosen when you order. |
| [Aeza](https://aeza.net/virtual-servers) | yes | yes, site storefront | yes | no | not confirmed | Price per month in EUR for the Shared, Dedicated and Promo classes. Unavailable locations are marked. Hourly payment, term discounts and VAT are on the site. |

All the sources were checked on December 21, 2026. The other providers in the catalog have not been checked this way:
their capabilities line comes from the registry of live plans.

Fornex, BlueVPS and LandVPS stay manual. Their sites reject automatic requests or show a
CAPTCHA, and the panel does not work around that. The reason is shown on the card. The links to network tests
open the providers' sites in your browser. The panel does not send them the addresses of your servers.
A provider's network test does not confirm that a VPN will work.

**"Compare costs"** works locally for two offers. Choose the same currency and period
in both storefronts. Enter the price of the first period with the discount, the renewal price, the one-time setup
fee and the IPv4 surcharge per period. Enter amounts with taxes. Zero means there is no charge;
an empty field leaves that total unknown. For example, with 4.50 for the first month, 6 for
renewal, 2 for setup and 1 for IPv4, the totals are 7.50 and 7.00. The data is not saved.
To convert different currencies automatically in the plan search and in finance, the panel needs a Bank of Russia rate with the date it was received.
If there is no such rate, choose the original currency.

Enter the details of your own VPS with **"I already have one"** and check the recognized fields before
saving. To have the name recognized for sure, paste a separate line `Provider: MVPS.net`
or `Provider: netcup`. If the region did not match or the plan is ambiguous, choose the plan by hand.
For MVPS, write `Location: Netherlands` or `Location: NL`, otherwise the form does not fill in the price from the
Dutch storefront. For all the providers listed, the import is manual. The catalog has no access to your account at a provider,
does not buy anything and does not manage machines through a provider's API.

### Contract for API clients

The answer to `GET /api/v1/providers/{pid}/plans` is still a list. In each record, `fetchedAt` is the time
when the accepted snapshot was received, in Unix seconds. The field `staleReason` is `null` for an accepted snapshot,
`empty` for an empty answer, `source_error` for a source error or conflicting records,
`missing_plans` when offers disappear en masse, `partial` if some of the source's pages did not
load, `plans_replaced` for a new list accepted after repeated loads or after 7 days.
With every adapter, a load or parse error gives `source_error`, not an empty answer. Without
an old snapshot, the answer to a failed load is `[]`, and to a partial one, the loaded part with `partial`.

Money: the numeric field `price` is kept for compatibility; the exact amount is the string `priceDecimal`
(`"4.15"`, `"490"`), which all plans have. Optional fields are in a record only if the source
publishes them. A missing field means "unknown", not zero.

| Field | Meaning |
|---|---|
| `renewPrice`, `promoPrice` | Renewal price and promo price per period, an exact string in `currency` |
| `minTermMonths` | The term in months the price is published for |
| `setupFee` | One-time setup fee, an exact string; `"0"` means the provider says there is no fee |
| `vatIncluded`, `vatRate` | Whether VAT is included; the rate in percent as a string |
| `ipv4Included`, `ipv4Price` | Whether a public IPv4 is included; the surcharge per period |
| `trafficPeriod` | The period of the `trafficTb` quota, now `month` |
| `cpuArch` | CPU architecture, for example `x86-64` or `arm64` |
| `portKnown` | `false` means the port speed is not published; `portMbps` is then 0 |

At the moment none of the connected sources publishes the renewal price, promo price, VAT, IPv4 surcharge or architecture
in a form that can be parsed, so these fields do not occur yet.

In the answer to `GET /api/v1/providers`, a card may have the fields `sourceUrl`, `checkedAt` (`YYYY-MM-DD`),
`testUrl`, `capabilities` (`catalog`, `priceRefresh`, `import`, `managementApi`), `noDataReason` and
`noDataReasonEn`. Fields that are not set are missing from the answer.

## What owners see

Each provider is shown as a card with a name, a description, tags and two buttons:

- **"Go and buy"** opens the provider's site.
- **"I already have one"** opens the form for [adding a server](../owner/servers.md#add)
  with the provider already chosen.

Everybody can browse the catalog, but only the administrator can edit it.

## Managing the catalog (administrator)

The administrator has buttons for adding, editing and deleting.

### Add or change a provider

The **"Add"** button (or the pencil on a card) opens a form:

| Field | Description |
|---|---|
| **Name** | The provider's name |
| **Purchase link** | URL of the page the "Go and buy" button leads to |
| **Description** | A short text on the card |
| **Description in English** | Shown when the interface is switched to English; if it is empty, the Russian one is shown |
| **Locations** | Country codes separated by commas (ISO 3166), for example `DE, NL, FI`; the "Locations" filter uses them |
| **Company country** | Code of the country where the provider is registered, for example `RU` |
| **Payment methods** | Russian card, SBP, YooMoney / WebMoney (Russian e-wallets), crypto, international card, PayPal, bank transfer, local methods; the "Payment" filter uses them |
| **Tags** | Separated by commas, for example `Cheap, Europe` |

Press **"Save"**.

### Delete a provider

The button with the trash can deletes a provider. Confirm:

> The provider will disappear from the catalog. Existing servers are not affected.

!!! note "The catalog is a hint, not a binding"
    The catalog only helps you choose a provider and fill in the form. Servers you have already added are not
    linked to a provider in the catalog, so changing or deleting a catalog entry does not affect them.
    You can also add a server with the provider "Other", which is not in the catalog.

!!! info "Updating the version"
    New providers that come with a release get into the catalog after you update the panel. If a provider from
    the release still has no locations, country, ways to pay or source details in your catalog
    (the catalog was created by an old version), they are filled in automatically. Fields that you have already edited or cleared do not change.
