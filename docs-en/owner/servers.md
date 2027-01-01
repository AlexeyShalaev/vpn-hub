# Servers

![The "Servers" section: your VPSs and the VPN software installed on them](../assets/screenshots/servers.png)

A server in VPN Hub is a VPS you rent. The panel stores its address and SSH access and uses them to
install and maintain the VPN by itself. The **Servers** section is the owner's starting page.

## The list of servers

Every server is shown as a card:

- name, provider and location;
- IP address;
- **status** and response latency;
- the VPN software installed (or "VPN not installed yet").

Once you have three servers or more, a search box appears at the top. It searches by name, IP,
provider and location.

If some servers are in the [archive](#archive), a switch appears above the list,
**Active / Archive**, with the number of servers in each.

### Server statuses {#status}

| Status | Meaning |
|---|---|
| **SSH port open (TCP)** | The panel opened a TCP connection to the SSH port |
| **SSH port failed (TCP)** | The panel could not connect to the port |
| **Answers now and then** | The server works, but some connections to it are lost: [more](#shaky) |
| **No data** | There is no result yet |
| **Stale** | The snapshot is three check periods old or older |
| **Disabled** | Protection is on, the server is archived, or background checks are off and there are no measurements |

### Answers now and then {#shaky}

The hub checks a server every two minutes and counts not only the answers but also the connections that were lost. If the
losses repeat, the server is marked **"Answers now and then"**, and its page says how many of the last checks passed without
losses. One long silence (a restart, maintenance at the provider) does not count.

- The server is on. The way between it and the hub is bad, and the cause is usually neither the server nor the hub.
- People may not notice: they connect by their own route. Whether they have trouble is shown in
  ["Can the family reach the server"](#reach).
- Actions in the panel may fail the first time. The hub repeats connections by itself, but sometimes you will have to repeat too.
- If people complain as well, [change the address of the server](#address) or the hosting provider.

After three checks in a row without an answer the server counts as unavailable again.

### Diagnostic map

Open **Servers → the server you need → Monitoring**. First compare the times of the observations.
The panel shows TCP and the SSH banner separately. An open port may stay silent. Even a received
banner does not confirm that you can log in. For the container you see the last result of reading the
Docker list over SSH. A running container by itself says nothing about data passing through the VPN.

After you try to connect, choose **Record a VPN attempt** and enter the network, protocol and result.
For example, at home the session dropped, but over mobile internet the connection was established. The record reflects
what you observed at the moment you made it. For each pair of network and protocol only the last record
and the time of the last success are kept. A record goes stale after 15 minutes. It starts no checks and changes
nothing on the VPS. When the server moves to a new address or port, the records are reset.

No recent activity from a client does not prove a failure. Response integrity and the route
come from the last [report from a device](#check-from-device) for each network and protocol.
Such a report goes stale after 15 minutes. The time the device took to resolve
the name of the panel (the "DNS" row) comes from there too. Reports from an old version of the tool do not have it.
In the list of servers the card briefly shows the transfer by network, for example
"Transfer: home OK · mobile cut off". Above the map the panel writes what is known and one next
safe step. Compare the client log with the time of the attempt before you change any settings.
If TCP fails, start by checking the saved address and port. A single error does not point
to a particular cause.

??? info "API contract for the owner"
    Responses to GET `/api/v1/servers` and `/api/v1/servers/{sid}` now include the array `observations`.
    `source`, `stage`, `protocol` and `transport` describe the point and the stage. `at` and `lastSuccessAt` are
    Unix time in seconds, `ageSeconds` is calculated on reading. `result` and `reason` describe
    the measurement, `state` takes into account its age and the archive. `latencyMs` is filled in for TCP and DNS.
    The rows `dns`, `transfer` and `route` with `source` = `home` or `mobile` are built from imported
    client reports. `transfer` has `receivedBytes` and `expectedBytes` of the last download.
    Runs without the VPN come with `protocol` = `baseline`, and there is no `route` row for them. In `route`,
    `lastSuccessAt` refers only to the last report: earlier matches of the route are not
    stored. Without reports
    for a network, the rows come with `state` = `unknown`. The `dns` row concerns only the name of the panel
    and exists only for reports with the `dns` field. Previously it came with `source` = `client` and no data.
    Unknown values are `null`. The old fields `status`, `lastCheck` and `latency` are kept.
    POST `/api/v1/servers/{sid}/sync` also returns `syncSucceeded` with the outcome of the synchronization.
    POST `/api/v1/servers/{sid}/vpn-report` accepts, for example,
    `{"network":"home","protocol":"awg","result":"connection_failed"}` for an installed protocol.
    `mobile`, `session_established` and `session_interrupted` are possible too. The response is `{"ok":true}`.
    Only the owner has access to the records; they do not affect automation or status events.

## Adding a server {#add}

![The form for adding a server: provider, autofill, price and quota](../assets/screenshots/server-form.png)

Press **"Add server"**. There are three ways to fill in the form, and you can combine them.

### Way 1. From the provider catalog

The **"Catalog"** button leads to the [provider catalog](../admin/catalog.md), a selection of places to rent a
VPS. The card of a provider has two buttons: **"Go and buy"** (opens the site) and
**"I already have one"** (opens the form with this provider already chosen).

### Way 2. Autofill from an email

When you create a server, there is a field **"Autofill from email"**. Paste the provider's
email with the server details into it, and the panel recognizes and fills in the IP, login, password, port and location.
The recognized data is marked with ticks; if nothing was recognized, fill in the fields by hand.

### Way 3. By hand

Fill in the fields of the form:

| Field | Description |
|---|---|
| **Provider** | Choose from the list, or choose "Other" and type your own name. If the catalog is large, providers with live prices are shown as chips, and you can find the others by searching the catalog |
| **Name** | A clear name, for example "Amsterdam-1" |
| **IP address** | The public address of the server (required) |
| **Location** | For example, "Netherlands", for your convenience |
| **Authentication method** | "SSH key" or "Password" |
| **SSH user / Login** | Usually `root` |
| **Port** | Usually `22` |
| **SSH key / Password** | The text of the whole private key, with the lines `BEGIN` and `END`, or a password. The key must not have a password of its own |

**Name** and **IP address** are required. Press **"Save"**: the panel opens the page of the server
and checks at once whether it can be reached.

!!! warning "You need root or sudo"
    The panel installs the VPN in Docker containers and edits system files, so the account
    needs `root` or `sudo` rights. For real use, access with an SSH key is preferable.

!!! warning "The provider asks for a new password at the first login"
    Some providers, HOSTKEY for example, give a one-time password. Until it is changed, the server
    answers, but does not run the commands of the panel. Add the server with the password from the letter and
    press **"Set a new password"** at the top of its page: the panel changes the password and remembers the
    new one. If the panel logs in with a key, change the password in a terminal: `ssh root@address`.

!!! info "Where SSH access is kept"
    The password or key is stored **encrypted** with the
    [master key](../admin/backups.md#master-key). That is why it is so important to set a strong master key
    and keep a copy of it.

## The page of a server

![The "Overview" tab: SSH access, traffic, quota and cost](../assets/screenshots/server-connection.png)

![The "Monitoring" tab: CPU, memory, disk and recently active clients by protocol](../assets/screenshots/server-monitoring.png)

When you open a server, you see several blocks.

- **Status**: the current state, latency and the time of the last check, plus the buttons
  "Synchronize" and "Check".
- **SSH connection**: the IP (you can copy it), user and port, key or password (press
  "Show").
- **Can the family reach it**: whether the server answers the devices and which address it has, see
  [below](#reach). The ["Change the address"](#address) button is here too.
- **VPN software on the server**: installing and managing the VPN, see [Installing a VPN on a server](vpn.md).
- **Where used** and **Users with access**: see [Who uses a server](clients.md).

At the top of the page are the **"Edit"** button and the one that deletes the server.

### Check and Synchronize {#sync}

These are two different operations:

- **Check** tests TCP to the SSH port from the panel, the connection latency and the SSH banner.
- **Synchronize** compares the whole state: which VPN containers are really there and running,
  which configs are still alive. It picks up changes made **outside the panel**
  (for example, in the official Amnezia client) and updates the statuses. It also runs
  periodically in the background.

!!! note "Synchronizing is safe"
    If the server cannot be reached over SSH during a synchronization, the panel **skips it completely** and
    changes nothing, so that working configs don't "fall off" because of a temporary outage.

## The server's system {#system}

A server runs an operating system of its own, and it needs updates too. During a synchronization the panel
finds out which system it is, which kernel it runs and whether it is waiting for a restart. Once a day it also
looks at which updates have come out. All of this is shown in the **Server system** card on the **Overview** tab.
If something is needed from you, the main **Overview** screen says so.

### The CVE-2026-98432 hole

A dangerous hole was found in the Linux kernel: a server can be broken into through it straight from the internet. The
panel compares the kernel with the fixed versions of Ubuntu 22.04, 24.04, 26.04 and Debian 12, 13. If the kernel was built
by the hosting provider or the system is a different one, the panel says that it cannot check.

1. **Turn on the filter.** The server starts dropping the packets used to break in. It
   takes a few seconds, and the VPN is not interrupted. On servers where you install a VPN now, the filter
   turns on by itself.
2. **Update and restart.** Only this closes the hole itself.

### Update and restart

First the panel shows who will lose the VPN for that time. Then it installs the updates, restarts the server
and checks that the protocols work again. The settings of the server and the protocols you have stopped stay as
they were. The panel never does this by itself, without you pressing the button.

!!! warning "Check that you can sign in to your account at the hosting provider"
    Once in a while a server does not come back after a restart. The panel waits 10 minutes for it and tells you. Turn the
    server on in your account at the hosting provider, and if it does not boot, choose the previous kernel in the boot menu.

If the panel itself runs on this server, or it is a Kubernetes node, you see commands to
run yourself instead of the button.

??? info "What exactly changes on the server"
    The filter is a service called `vpnhub-guard`. It drops incoming TCP packets over IPv4 that carry IP options: ordinary
    programs do not send them. The nftables rule (or iptables, if there is no nftables) comes before Docker translates
    addresses, so it covers both the server itself and the containers. You can remove it with the command
    `sudo systemctl disable vpnhub-guard`: after the server restarts, the rule will be gone.
    The filter does not see what comes inside the VPN itself from your own users.

    The update is `apt-get --with-new-pkgs upgrade` in a separate service, `vpnhub-update`. The log is in
    `/var/lib/vpnhub/update.log`.

## Can the family reach the server {#reach}

Internet providers block servers by address. The hub still sees such a server as usual, because it is in a different
network. So the VPN Hub apps, version 0.16 and newer, tell the hub about such servers. The hub puts their answers together
and says on Overview and on the server's page what happened, since when and on how many devices.

| What it says | What it means | What to do |
|---|---|---|
| **It seems to be blocked** | The server answers the hub, but not a single device of the family. It can also be "on mobile internet only" or "on Wi-Fi and by cable only" | [Change the address](#address) |
| **Not everybody can reach it** | The server answers some devices and not others. Usually one operator has blocked it | Nothing urgent: the apps will take another city |
| **Closed:** and the name of a protocol | The server can be reached, but not this way | It is too early to change the address. The apps will take another protocol by themselves; give another one to those who use a file with this protocol |
| **Does not answer one device** | The reason may be the device itself or its network | Wait: if others get the same, the hub will say so |
| **Answers nobody** | Neither the hub nor the devices see the server. It is off, or its address is blocked | [Check from Russia and Europe](#outside): then it is clear which of the two |
| **The VPN is stopped on the server** | The server is on, but the protocols on it are not running | Start them on the "Protocols" tab |

While a server is blocked, the apps in "Automatic" take it last, and only in the network where it is blocked. It does not
disappear from the list of cities. The hub itself does not change addresses or switch servers.

If the usual settings do not get through in some network, the app tries others by itself: Xray passes for another browser,
AmneziaWG starts the conversation in another way. The hub shows what worked on the server's page under **"What helped to
get through"**: the protocol, the settings, the network and the number of devices within a day. There is nothing to press,
the other apps will try it first.

??? info "How the hub decides, and where it can be wrong"
    Silence only counts if the device saw it itself within 10 minutes while another server or an ordinary site
    answered it. If there is no internet, or the operator only lets permitted sites through, it does not count.

    The hub says "blocked" if two or more devices see the same, the server has not answered anybody else in such a network
    since then, and the hub itself sees the server. Reports older than a day are ignored. Things to keep in mind:

    - Two devices at home are in one network, but for the hub they are two devices. Is the home router broken? The hub may
      say "blocked" for nothing. Check over mobile internet.
    - The hub learns about blocking about 10–20 minutes after the devices tried to connect. If nobody turned the VPN
      on, it will not find out.
    - Is the hub itself in a network where the server is blocked? Then it will say "Answers nobody", and a
      [check from other networks](#outside) tells this from a server that is off.
    - A family of one person with one device will always see "Does not answer one device".

What exactly the app reports and how to turn it off is described [on the page about the app](../member/app.md#reports).

## Check from Russia and Europe {#outside}

When the hub does not see a server, there are two possible reasons: the server is off, or its address is blocked where the hub
stands. From there they look the same, but they need different things done. The button **"Check from Russia and Europe"** on the
server's page asks other people's networks about it: six home networks and three data centres in Russia, one network in Germany
and one in the Netherlands. The answer comes within a minute.

| What it says | Who got an answer | What to do |
|---|---|---|
| **It seems to be closed in Russia** | The server answers abroad and nobody in Russia | [Change the address](#address) |
| **Closed in some networks of Russia** | Two operators or more in Russia get no answer, the others do. The silent ones are named | Change the address if somebody in the family uses these networks |
| **The server works** | It answers both in Russia and abroad | Nothing: only the hub does not see it. One silent network does not count |
| **Answers nowhere** | Nobody | Look in your account at the hosting provider whether the server is on and the port is open |
| **Could not check** | Too few answers: fewer than four networks in Russia, or none abroad | Try again in a few minutes |

Under **"Who got an answer"** there is a list: the city, the operator, whether it is a home network or a data centre, the answer
and the time. The hub asks the silent networks once more before it draws a conclusion. The conclusion is valid for a day, and only
for the silence of the server during which it was made. It does not affect the apps: the order of cities in them depends on what
they see themselves.

**What goes out.** The hub sends the address and the port of the server to the open service [Globalping](https://globalping.io).
There are no names of servers or people in it. The results are open: anybody who has the number of the check can see them, and the
service may publish them. Until the button is pressed, the hub sends nothing there. Checks of every server that falls silent,
without the button, can be [turned on in System](../admin/system.md#outside).

??? info "What this check does not see"
    - **Protocols over UDP.** Only TCP can be asked: that is Xray and Outline. AmneziaWG and Hysteria2 cannot be checked this way.
      If a server has only those, the hub asks SSH: it shows whether the address can be reached. The protection of the server may
      close the SSH port for strangers, and then its silence means nothing.
    - **Mobile internet.** Globalping has almost no such networks in Russia, and some of the networks marked as home ones are in fact
      hosting providers. So the reports of the family's apps matter more.
    - **A cut after the start.** Sometimes a provider lets a connection open and then cuts the transfer. The check will say
      "answers".
    - **More than 250 answers an hour.** That is how many one address gets for free, and one check takes 11 to 22 of them. When they
      run out, the hub says at what time you can check again.

    The [terms of Globalping](https://globalping.io/terms) allow personal, non-commercial use.

## Changing the address {#address}

A new address helps a blocked server: the server itself, the keys and the protocols stay the same.

1. Ask the hosting provider for one more address (IP) **for this same server**. It is usually a paid service in their
   account area.
2. Wait until the provider has attached it. Sometimes the server has to be restarted.
3. Open the server and press **"Change the address"**, enter the new address and press **"Check"**.
4. Read what the hub has found, and confirm.

The check changes nothing. The hub uses the SSH key to see whether it is the same server: every server has its own key.
Then it logs in and looks whether the VPN works.

- **This is your server**: you can change the address.
- **This is another computer**: the key is different. The hub does not log in there and does not change the address, and
  there is no way around it. Check the address for a mistake. A new server, or one whose system was installed again, needs
  a different button: "Migrate to a new VPS".
- **Nothing to compare with**: the hub has not remembered the key of this server yet and cannot ask for it at the old
  address. It shows a fingerprint: compare it with what the hosting provider shows, and only then confirm.

**What changes by itself.** The VPN Hub apps take the new address without your help, and so do programs with a
[subscription link](../member/devices.md#link). The app asks the hub once an hour, and if no server answers it, right away and
then less and less often, down to once every five minutes. It can also reach the hub through another city. The hub also corrects
the address in Outline and in the [multihop chains](#multihop) that lead to this server.

**What has to be given out again.** Files, QR codes and links that people have put into other programs lead to the old
address. The hub shows a list: who, on which device, which protocol. The keys are the same, so it is enough to download the
file again. The person sees "needs a new file" on their own page of the hub. Give the new file yourself to those who were
added [outside the hub](vpn.md#external).

!!! warning "Does the hub run on this same server?"
    Then it needs the new address too: change the DNS record of its domain. While the record is old, the apps cannot ask
    the hub about the new address. And if people open the hub directly by address, without a name, the apps will have to be
    connected again.

**Did it get worse?** There is **"Go back to the old one"** in the same place. The old address must still be attached at the
hosting provider, and the hub checks it in the same way, so don't give it up right away.

## Editing

The **"Edit"** button opens the same form with the current values. Here you can change the name,
location, authentication method and SSH access (for example, after changing the password on the server). The address is
changed with [a separate button](#address). Autofill from an email is not shown when you edit.

## Archive {#archive}

If you have turned a server off and no longer use it, but don't want to delete it (you need the history of traffic and
expenses, or the server may still come in handy), send it to the archive: press **Archive** on the server's
page.

What happens to an archived server:

- the panel stops checking it, synchronizing it and collecting metrics from it, and it does not appear in
  monitoring or in the counters on the main screen;
- the panel does not log in to the server itself: archiving works even if the VPS has already been deleted at the
  provider;
- members do not see it on the "My VPN" screen and cannot get new configs on it, and configs already issued
  are marked "Server archived";
- the price stops accruing from the moment of archiving, and past expenses stay in
  [Finance](finance.md);
- pools, group access and issued configs are kept as they are;
- the server's page is read-only: the history and the card are available, operations on the
  server (protocols, clients, migration) are off. You can still edit the name, location and access details.

**You can restore it from the archive** on the server's page or from the **Archive** tab in the list. The panel immediately
checks the server, compares its state, goes on accruing the same price, and members see
it again among the servers they can use. If you narrowed somebody's access while the server was in the archive, the extra configs
are removed when it comes back.

## How to remove a multihop chain {#multihop}

In the **Multihop Xray → Xray** section on the entry server press the delete button. Xray may restart
on both servers. Once the chain is removed, the entry server sends traffic directly.
Then the panel checks and revokes the service key on the exit server.

While a chain exists, the following are blocked on both servers: deleting, archiving, changing the IP,
migrating, changing Reality, removing and reinstalling Xray. This also applies to Xray XHTTP
and to bulk Amnezia operations that affect Xray. First remove all the chains that involve this server.

If the removal was interrupted, open the page of the entry server. The method `GET /api/v1/servers/{sid}/chains`
returns the state `error` and the code of the last unfinished step.

- `entry_unconfirmed` means that the state of the route is unknown. When removing, the panel
  does not revoke the key until a direct exit is confirmed. Check Xray on the entry server.
- `exit_unconfirmed` means that the entry server is disconnected from the chain, but the exit key may still work.
  Check every Xray and Xray XHTTP installed on the exit server. The panel checks both containers
  because the record of a chain stores only the protocol of the entry.

Once both servers can be reached again, repeat the removal on the page of the entry server or with
`DELETE /api/v1/servers/{sid}/chains/{chain_id}`. With `exit_unconfirmed` the panel skips
setting up the entry. If both the entry setup and the rollback of the exit key failed while the chain was being created,
you can delete the saved record in the same way. Changes are forbidden for protected servers.

Creating a chain and deleting a server at the same time are synchronized inside the panel's
process. Run a single backend instance with a single worker process.

## Server protection {#protection}

The mode is shown as a label in the **"Server protection"** row of the card. Expand the row, choose a mode and
confirm it. Check the name and the consequences before you confirm.

| Mode | TCP to SSH | SSH and synchronization | Changes and issuing configs |
|---|---|---|---|
| Unprotected | Allowed | Allowed | Allowed |
| SSH port TCP only | Allowed | Forbidden | Forbidden |
| Full isolation | Forbidden | Forbidden | Forbidden |

Isolation leaves the saved data in the card. Keep in mind the time of the last check.
Collecting statistics over SSH can change the container, so it is off in both protected modes.
Groups and pools with a protected server cannot be changed even partly. Before you change the access of a
group, or remove a member or a group, the hub checks the consequences on the panel's own server, without writing anything
or connecting to the VPN servers. For each server the confirmation window shows the protection mode,
the number of configs and members that will lose access, and the protocols affected. If the revocation affects
Xray, the window warns that the container will restart and active connections will drop. If at least one
server is protected, the whole operation is refused before anything is written. Protection works by the ID of the record; it
does not protect duplicates with the same address. Do not create a second record for the same server.

Turning protection on does not cancel an operation already running on the server: it may finish.
Protection only refuses new operations.

### Keys that still work on the VPS

The hub deletes a config on its side at once, and removes the key on the server over SSH. If protection forbids SSH, or
the server did not answer, the key goes on a list of pending revocations. The protection block of the card then shows the row
"N keys may still work on the VPS", broken down by protocol. On a protected server, lift the
protection: the hub will revoke these keys at the next synchronization. On a server without protection the synchronization
repeats the revocation by itself.

After an operation on a group the hub shows the revocations the server has not confirmed. The reason "server
protected" means that the key is waiting for protection to be lifted. The reason "server did not confirm" means that
the config was kept. Check the server and revoke such a config on the server's **Clients and configs** tab.

If a member deletes their device while the server is being protected, the deletion is not interrupted.
The key stays on the list of pending revocations.

An invitation to a group with a protected server does not get in the way of registering and signing in. The person gets into
the panel, but joins the group only after protection is lifted.

!!! warning "Revoking and backups"
    Protection does not turn off keys that already work. To revoke them, the owner has to lift the protection,
    revoke, and check the result on the server. Keep in mind that background jobs and pending
    revocations will resume. A command already sent may finish after protection is turned on.
    While at least one server is isolated, automatic backups of the **whole panel** are paused.
    A manual encrypted backup of the local database is available. Restoring is blocked under any protection.

### Protection API

The response for a server includes `protectionMode`, `protectionRevision` and `pendingRevocations` (the number of
keys waiting to be revoked; each protocol has the same field). The owner calls
`POST /api/v1/servers/{sid}/protection` with the body
`{"mode":"isolated","revision":0,"confirmed":true}`, passing the current revision.
The modes are `normal`, `locked` and `isolated`. On HTTP 409, read the card again. Every change of
the mode goes into the audit log. Ordinary editing does not lift protection. The migration keeps
the previous behavior of existing records. Rolling the schema back requires lifting protection first.

`POST /api/v1/groups/{gid}/preview` with the body `{"action":"removeMember","memberId":"…"}`
does a dry run. The allowed actions are `delete`, `removeMember`, `togglePool` (`poolId`),
`toggleServer` (`serverId`) and `toggleServerVpn` (`serverId`, `vpn`). The response contains `allowed`,
`configs`, `xrayRestart` and the list `servers` with the fields `protectionMode`, `blocked`, `configs`,
`members`, `protocols` and `xrayRestart`. Deleting a group, removing a member and switching access
return `revokeFailed`. This is a list of unconfirmed revocations with the fields `serverId`, `serverName`,
`proto`, `configs` and `reason` (`protected` or `unconfirmed`).

## History and choosing a backup server {#history}

On the server's page open **Monitoring → History and fallback**. Choose a period (24 hours,
7 or 30 days), a network, a protocol and a transport. To compare, choose a second server of your own.
This card reads data that is already stored. Comparing does not switch clients,
start checks or send addresses to outside services.

- **Successful attempts** is the share of attempts that succeeded. Partial
  results are counted as attempts too. Missed measurements are not counted.
- **Availability over time** is how many 15-minute windows with data contained at least one
  success. This is a different value: three failures and one success in one window give 25% of attempts,
  but the window counts as available. Windows without data count neither as a success nor as a failure.
- **Window coverage** shows in how many 15-minute windows of the period there was any data at all.
  **Observed hours** is the same in whole hours: an hour with one attempt already counts as observed.
- **Hourly** shows only intervals with data. The boundaries follow whole hours in UTC,
  and the labels are in local time. The period starts at the beginning of an hour, so
  24 hours can give 25 intervals. The median needs three successful latency measurements,
  the p95 needs twenty. For 7 and 30 days the latency comes from hourly totals: the median and p95
  there are estimates, accurate to one interval of the histogram, as the label
  "Estimated from hourly aggregates" says.
- **Joint failures** only take into account the quarter-hours that have observations on both servers.
  At least one failed attempt in the same interval on each of them counts as a failure.
  Identical series are compared first. If the second server uses a different protocol in the same network and at the same
  stage, the windows are matched by network, and this is marked separately.
  The warning "Small sample" appears if there are fewer than twenty attempts or shared windows.
- If you like, enter the origin ASN, network prefix, site and source date by hand.
  These details are reset when the address or port changes. The history stays tied
  to the record of the server. Different brands or ASNs do not guarantee that the networks are independent.

### Failures and alerts

**Recent events** bring together up to 50 changes and results of both machines. A single failed
attempt is shown as "Check failed" and does not count as a failure of the server. A **Confirmed failure**
opens after two failed attempts in a row in one series, or if the same check of the same server
failed in another network within 15 minutes. The failure closes with the first successful
attempt in that series. An alert mark appears only on a confirmed failure, no more often than
once in 15 minutes per series. Observations without the tunnel do not raise alerts.

While you work on the server, choose a duration (15 minutes, an hour, 4 hours or a day) and press
**Mute alerts**. Pressing it again sets a new end of the window, counted from the present moment.
**End maintenance** closes the window at once. Both buttons are available only to the owner and
only for a server without protection. Data collection and history do not stop during the window.

On the **Servers** screen the block **Confirmed failures in the last day** lists the servers with an open
failure: since when, the network, the stage and the protocol. It is worked out from observations already
stored, without new checks, and is refreshed together with the list of servers. A failure during
a maintenance window is marked with the words "alerts muted". Archived servers are not included.
No outside notifications are sent.

Next to the failures you see version changes, start and stop commands, container restarts
done by the hub (when Xray clients change, when Hysteria2 statistics are turned on
and when an OpenVPN pause is used for the first time), the rebuild of a protocol during an update,
new access issued to a device, changes to group access, revocations and protection changes from the audit log.
Two things happening at the same time do not prove a cause. Restarts done outside the hub are not visible.

### Choosing a backup server

The **Backup candidates** section compares the current server with all your active servers
(up to 20) for the chosen period, in the networks where the current server was observed. For each
candidate you see a verdict and the reasons:

- **Suitable**: there is enough data, nothing in common with the current server was found, and the share of successes
  is not lower.
- **Weaker than current**: the share of successes in one of the networks you need is lower.
- **Shared-failure risk**: the same provider, the same ASN, an overlapping prefix, or failures
  together with the current server in half of its failures in shared windows or more.
- **Not enough data**: there are no observations in a network you need, there are fewer than 20 attempts or shared windows,
  or the current server has no data for the period.

The price is brought to a month. It is converted to the currency of the current server only at
a stored, dated rate of the Bank of Russia. Without such a rate the original currency stays.
The **Mark as backup** button only remembers your choice: you see it in the card and in the list of
servers. The hub does not switch clients, change configs or buy servers.

### API and how history is stored

Only the owner of the record can request
`GET /api/v1/servers/{sid}/observation-history?period=7d&compare={secondId}`.
The second ID is optional. The field `series[].hourly` contains the start of the hour in Unix seconds and
the number of attempts, successes and errors. New fields of a series: `windowsObserved`, `windowsUp`,
`latencyApprox`, `pairedBy` (`series` or `network`); in the response: `windows` (the number of windows in
the period) and `eventsFrom` (the moment from which detailed events exist). New kinds of events:
`check`, `restart`, `rebuild`, `grant`, `groupAccess`, `maintenanceEnd`.

- `PUT /api/v1/servers/{sid}/network-notes`: the fields `asn`, `prefix`, `site`, `sourceDate`;
  an empty object clears the data.
- `POST /api/v1/servers/{sid}/maintenance`: the body `{"minutes": 15…10080}` is optional,
  without a body the window lasts an hour. `DELETE` on the same path ends the window.
- `GET /api/v1/observation-incidents`: open confirmed failures in the last day.
- `GET /api/v1/servers/{sid}/backup-candidates?period=7d`: candidates with the verdict and reasons.
- `PUT /api/v1/servers/{sid}/preferred-backup` with the body `{"serverId": "…"}` or
  `{"serverId": null}`. The field `preferredBackupId` was added to the response for a server.

Methods that change something require permission to change the server.

Detailed rows are kept for 30 days (`VPNHUB_SERVER_OBSERVATIONS_RETENTION_DAYS`). If
the metrics settings define how long raw data is kept, that applies here too. The hourly job
that aggregates server metrics rolls closed hours up into the table
`server_observations_hourly`, then deletes the old rows. The totals are kept for 90 days
(`VPNHUB_SERVER_OBSERVATIONS_HOURLY_RETENTION_DAYS`). The last day and the event timeline
are read from the detailed rows, 7 and 30 days from the totals. The size limit for metrics deletes
detailed rows only in hours that have already been rolled up.

With a TCP interval of 120 s and synchronization every 300 s, one container that runs all the time
is expected to give up to 51,840 detailed rows in 30 days, about 15–25 MiB at
300–500 bytes per row including indexes. A total is one row per series and hour with data:
about 720 rows a month per series, 2,160 in 90 days, about 0.4–0.8 MiB per series.
Viewing 30 days for two servers with six series each reads about 8,600 total rows instead of
150,000 detailed ones. Indexes: for the detailed rows, the server, owner and time, the time for
cleanup, and the uniqueness of the run identifier; for the totals, the uniqueness of the series and hour, which
serves reading, and the hour for cleanup. Maintenance windows are a separate table with an index
on the server, owner and end of the window. History makes a constant number of queries (about
eight) regardless of the number of protocols. Above 250,000 rows the history is hidden;
choose a shorter period.

Migration `5b1f0c2e8a47` adds the totals, the maintenance windows and the column
`servers.preferred_backup_id`, and moves the earlier hourly maintenance windows to the new table.
It does not change the detailed rows. Rolling the schema back deletes the totals, the windows and the choice of a backup;
the detailed observations stay.

## Deleting

The trash button deletes the server. Confirm the action:

> The server will be removed from pools and group access. This action is irreversible.

What happens when you delete a server:

- the panel logs in to the server over SSH and deletes the containers of the VPNs it installed, and all the
  configs issued on them stop working. If the server cannot be reached, this step is skipped,
  and the deletion still completes;
- the server is taken out of all pools and group access;
- members lose access to it, and the issued configs are no longer tracked.

If the server is in the [archive](#archive), the panel does not log in to it and does not touch the containers: the record is
simply deleted from the panel.

!!! tip "Deleting a server in the panel ≠ deleting the VPS"
    The panel does not delete the VPS itself. If you no longer need it, cancel it with the provider
    separately.

## Check transfers from a device {#check-from-device}

Open the server's page, then "Monitoring" → "Check transfers from a device". Choose your own
panel with HTTPS and a public domain. Copy the command for Python 3.11+ from the card. The owner
creates a one-time code for three minutes. The tool hides the code as you type it. Do not paste it
into the command, a report or a chat. The tool does not ask for the panel password and does not change the VPN.

1. Without the VPN, run the command with the flags --mode baseline --network home --output before.json.
2. Choose the connection in your VPN client by hand. Get a new code and repeat with
   --mode tunnel --network home --output home.json. Repeat in another network with --network mobile.
3. Look through the local JSON. In the same card choose the file, check its contents
   and press "Import". Compare the modes, the size of the last response and the time to the first byte.

Files are not sent automatically. One run requests from the panel over HTTPS no more than
4096, 65536 and 1048576 bytes, one after another. Changing the protection cancels the code.
For DNS the tool measures only the resolution of the panel's name: the result and the time. Enter a Cyrillic domain
in punycode, for example https://hub.xn--p1ai.

If the panel has already confirmed the permission and the next request broke before the first byte
(TCP, TLS, timeout), the report contains the stage of the failure and 0 bytes. Such a report is imported
as usual. If the panel never answered (the name was not resolved, there is no TCP or TLS,
a timeout), the tool requests nothing more. It saves a report that can only be
viewed, marked permission=unconfirmed. The hub does not import it: without an answer from the panel
the failure cannot be put down to the server. When you preview such a file, the card explains the reason.

While the server is locked or isolated, no code is issued for a new run. Importing
reports collected earlier still works: it only saves data in the hub and does not
contact the server. For an archived server importing is closed.

Imported data is marked "Client report" in the list of reports and in the history.
Runs without the VPN (baseline) are shown in the history with the label "Baseline". They do not
raise alerts and are not counted among joint failures when backup
candidates are compared: such a measurement describes your network, not the server.

Comparing the expected address with the exit address does not rule out NAT, split tunneling or a mistake in the
proxy settings. The result of the transfer check does not confirm the VPN session itself.

### Diagnostics contract

The prefix is /api/v1/servers/{sid}/diagnostics. POST /grant issues a short-lived code to the current
owner. GET /permission and GET /payload/{size} accept X-Diagnostic-Token and the query nonce (UUID).
The server makes no outgoing requests. POST /reports accepts JSON v1 of up to 8 KiB for the last
30 days, including for a locked or isolated server. A report with
permission=unconfirmed is rejected with the error diagnostics.unconfirmed. The permission field
is optional and defaults to confirmed. In reason the allowed values are ok, timeout, interrupted,
corrupt, http, invalid_response, connection, tls and dns. The value dns is only possible
in an unconfirmed report. The optional field dns contains result (ok, timeout, failed) and ms
from 0 to 30000. The values timeout and failed are only allowed together with reason=dns. GET /reports shows the owner's last 20 runs.
A report does not change the state of the server and does not start any automation. Importing again with the same
runId within the retention period does not add a record. The data is kept together with the history.
An example of the format and the commands are in tools/diagnostics/README.md in the repository.
