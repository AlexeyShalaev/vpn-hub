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
