# System and updates

![System: version, status, updates and backups](../assets/screenshots/system.png)

The **System** section is available to the administrator. It has the product version, updates, the state of the
instance and backups.

Backups and the master key have their own page,
[Backups and the master key](backups.md). Below is everything else.

## Version and updates

At the top you see the current version, the image and a mark: **"up to date"** or **"update
… available"**.

- **"Check for updates"**: ask whether there is a new version. The **update channel** is shown next to it.
- If an update is available, an **"Update"** button appears and opens the release window.

!!! note "“Version … is on its way”"
    A release appears on GitHub 10–15 minutes before its image is built. While the image of the new
    version is not in the registry, the panel shows the mark **"version … is on its way"** and does not offer
    to update. Otherwise the container or pod would switch to an image that does not exist and could not
    start. As soon as the image is published, the mark changes to **"update … available"**.
    If the panel cannot reach the registry (a private registry, no network), the check does not block
    the update.

### The update window

The update window shows:

- **"What's new"**: the list of changes in the release.
- **"How to update the image"**: the command for a manual update on the host:

    ```sh
    docker compose pull && docker compose up -d
    ```

- **"Update now"**: appears if updating from the panel is configured on the server. The button
  runs the update command set in advance. If it is not configured, update the image by hand with the command
  above.

!!! info "Your data is kept during an update"
    The app image is updated, and the data in PostgreSQL stays in place. The database migrations that are needed
    are applied automatically when the new version starts.

## System status

This block shows the health of the instance:

- **Database**: connected or unavailable, the engine, the host and name of the database, the latency. If the database
  is unavailable, the panel cannot work; check PostgreSQL.
- **Uptime**: how long the current process has been running.
- **Last database backup**: when the last backup was made.

## Sites without VPN

A shared list of sites that devices [with a link](../member/devices.md#link)
open directly, without the VPN. Usually these are banks and government services that do not let in foreign addresses.

- One per line: a domain (it also covers its subdomains), an IP address or a subnet. Up to 500 lines.
- There is one list for everybody. The apps pick up changes the next time they refresh the subscription.
- The list does not affect separate AmneziaVPN, Outline and OpenVPN configs.

## Ads and fraud {#guard}

Once a day the hub loads public lists of ad networks and fraud sites, checks them and gives them to the
[VPN Hub app](../member/app.md#guard). Here you see how many names they have and when they were loaded.

- **"Give the lists to the apps"** is on from the start. If you turn it off, the apps lose their protection from
  fraud sites, and they block ads using the short list they have inside.
- The lists come from `raw.githubusercontent.com` (HaGeZi) and `cbr.ru` (the Bank of Russia, financial pyramids).
  If they cannot be reached, the hub gives out the last ones it loaded. If there are none, the apps work as before.
- The hub does not know which sites people open: the names are checked on their devices.
- The lists do not affect subscriptions or AmneziaVPN, Outline and OpenVPN configs.

## Announcement {#notice}

About to update the servers, or want to warn that the VPN goes away for a while? Write the text in **"Write to everybody"**
and choose how long to show it: from 6 hours to a month.

- In the VPN Hub app the announcement is on the main screen, and Android and computers show a notification too. In the panel
  it is in "My VPN".
- In the app, whoever has read it closes it. A new announcement replaces the old one, and everybody sees it, also those who have closed
  the one before.
- The app hears about it within five minutes when it is open, and within an hour when only the VPN works. With the VPN off and
  the app closed nothing is shown, so write to your usual chat too when it is urgent.
- People with other programs do not see it. The app has to be version 0.26 or newer.

## Addresses of the hub, and moving {#addresses}

The apps take servers and keys from the hub. When its address no longer opens, the VPN goes on working, but the devices do not
hear about new servers and keys. A spare address solves this in advance: the app tries it by itself, and nobody has to sign in
again.

1. Set up a [second domain](../deploy/reverse-proxy.md#second-domain) that leads to the same hub.
2. Enter it in **"Spare address"**. The hub opens it and checks that it is there itself and not another site. You can add up to
   four.
3. **"Works"** appears next to it. "The hub cannot open it" also happens to a good address, when the server cannot reach
   itself by its outside name: open such an address in the browser of a phone.

!!! note "The server is blocked, not the name?"
    If providers block the IP address of the hub, a second name at the same address does not help. You need a domain that leads
    to the hub another way, for example through a CDN.

**Moving to a new domain.** First add the new address as a spare one and wait a week or two: the app hears about it when
somebody opens it or while the VPN works. Then put the new address into `VPNHUB_BASE_URL`, restart the hub, and add the old one
as a spare. The apps move to the new one by themselves. Turn the old domain off when everybody has opened the app at least once.

Whoever was late changes the address by hand: "Settings" → "Hubs" → "Address" in the app, without a code or a password. Signing
in by face or fingerprint belongs to one domain, so add it again in the panel at the new address. The apps have to be version
0.26 or newer, others stay at the old address. Subscription links for other programs also lead to the address where they were
copied.

## Check from other networks {#outside}

When the hub stops seeing a server, its owner can press ["Check from Russia and Europe"](../owner/servers.md#outside).
The switch **"Check automatically"** does this without the button, for the servers of all owners. It is off from the start.

- A check starts when the hub has failed to reach a server three times in a row, once for every such silence. If there is no
  conclusion, the hub tries again, three times at most and not more often than once an hour.
- The address and the port of the server go to the open service [Globalping](https://globalping.io), without names of servers or
  people. The result there is open to anybody who has the number of the check, and the service may publish it.
- One address of a hub gets 250 answers an hour, and one check takes 11 to 22 of them.
- The [terms of Globalping](https://globalping.io/terms) allow personal, non-commercial use.
- The hub changes nothing by itself: it shows the conclusion on Overview and on the server's page.

## About instance

A reference block: the edition, the image, the build date and the address of the instance. This data is useful when you ask
for support or look for a problem.

## Master key warning

If the master key is not set (the insecure default key is used), a red warning appears at the top of the
section. It is important to fix this: otherwise the SSH credentials of your servers are in effect not protected.
What to do is described in [Master key](backups.md#master-key).
