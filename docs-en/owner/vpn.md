# Installing a VPN on a server

![Installing VPN protocols on a server](../assets/screenshots/server-protocols.png)

Until VPN software is installed on a server, you cannot give anyone access through it. You install it
on the server's page, in the **"VPN software on the server"** block.

!!! note "Not to be confused with installing the panel itself"
    This page is about installing VPN software on your **VPS** from inside the panel. How to set up the panel itself is
    described in [Installation](../deploy/index.md).

## Which VPN to choose

There are four options. You can install several of them on one server.

| VPN | When to choose it | What is special |
|---|---|---|
| **Amnezia** | VPNs are being blocked and you need the most resistant one | Disguises itself as ordinary traffic. Protocols to choose from: AmneziaWG, AmneziaWG Legacy, Xray Reality and Xray XHTTP |
| **Hysteria2** | The connection is unstable, often mobile | A fast protocol on top of QUIC |
| **OpenVPN** | You need wide compatibility with devices and routers | A classic, proven protocol |
| **Outline** | You need the simplest option, "for Grandma" | One short key, a simple app |

!!! tip "If you are not sure"
    Start with **Amnezia**: it gets around blocking better than the others. You can add
    OpenVPN or Outline for devices where compatibility or simplicity matters more.

!!! note "Only for Telegram"
    Apart from the VPN, you can install a [proxy for Telegram](../guide/telegram.md) on a server.

## How to install

1. In the "VPN software on the server" block press **"Install"** next to the option you need. For Amnezia, tick the protocols you want.
2. The installation runs **in the background** and takes a couple of minutes (longer for Amnezia, where every protocol has its own container).
3. The status changes: "installing…" → "running". The page refreshes by itself.

!!! note "Why it is not instant"
    The panel downloads and builds Docker images over SSH right on your server. You can safely leave the
    page: the installation goes on, and you will see the result the next time you open the page or after a
    [synchronization](servers.md#sync).

### Protocols and their statuses

![A protocol with the error status and a hint on how to fix it](../assets/screenshots/server-protocols-error.png)

With Amnezia, one "vendor" covers several protocols, and each has its own status:

| Status | Meaning |
|---|---|
| **none** | The protocol is not installed |
| **installing…** | It is being installed in the background |
| **ready** | The protocol is installed and managed by the panel |
| **external** | The protocol was found on the server but was not installed by the panel (it is being watched) |
| **error** | The installation failed; the text of the error is shown next to it |
| **3.1 detected, not supported** | The server has an AmneziaWG 3.1 configuration. The panel does not take it under management and does not issue configs for it |

When you install AmneziaWG, you can choose an **AmneziaWG build** in the window where you select protocols. The default
is the build pinned in this release of the panel. Builds marked "unverified" are available only
after you tick "I understand the risk and choose the experimental build": next to it you see what has not been
confirmed for that build (installation, import into a client, issuing again, restoring).

Before installing AmneziaWG the panel checks the architecture of the server (`uname -m`). If the chosen
build has no image for this architecture, the installation stops at once with the error "No AmneziaWG image
for the server architecture". At the moment all published AmneziaWG images are built only for
linux/amd64, so AmneziaWG will not install on ARM servers (aarch64).

## Managing an installed VPN

Once a VPN is installed, these appear instead of the "Install" button:

- **"Start" / "Stop"** turn the VPN containers on or off. They are available only while the server is
  online. Before stopping, the panel asks you to confirm: connected clients lose their connection at once.
- **Trash button**: remove the VPN from the server.

When you remove a VPN, you see a warning:

> All protocols of this VPN will be torn down, and its related configs and group access revoked.

## Hysteria2: the update and the spare ports {#hysteria2}

When the panel has a newer version of Hysteria2 than the server, an **"Update"** button appears next to
the protocol. The new version is built while the old one works, then they change places: the connection
through Hysteria2 breaks for a few seconds. People's keys, the certificate and the pauses stay, so there
is no need to hand out connections again. If the new version does not start, the panel puts the old one back.

**Spare ports.** Some internet providers cut a long connection to a single port. So after an installation
or an update the server accepts Hysteria2 not only on port 443 but also on a thousand UDP ports, usually
20000–20999. If something on the server already uses them, the panel takes the next thousand. A program
that can do it changes the port as it goes. The others work through 443, as before.

The panel hands out the spare ports only after it has reached them from outside. The
**"Hysteria2 · details"** window says which ones they are and whether they are open. If it says that the
hub got no answer from them, open this range of UDP ports in the firewall of the hosting provider. The
panel checks the ports at every [sync](servers.md#sync) and turns them on by itself.

- The VPN Hub app and the subscription link get the spare ports without you. A `hysteria2://` link given
  out earlier may stay as it is: it works through 443. To have the ports in it too (the `mport`
  parameter), hand it out again.
- The rule for the ports survives a restart of the server and goes away together with Hysteria2.
- Nothing changes on a server that you have not updated.

## More about a VPN (containers, keys, clients)

Click an installed VPN to open the **"… · details"** window. It helps with diagnostics and with
managing clients by hand.

### Containers / protocols

For each protocol you see:

- the status, the name of the container and the port;
- **server keys** (for example, the public key), which you can copy;
- **obfuscation parameters** (for AmneziaWG) under an expandable block;
- the text of the error, if the protocol is in the "error" state.

### Peers / clients {#peers}

A list of all the configs issued through this server: to whom and for which device, the protocol, the IP address
of the client, the status. Here you can **copy a config's ID** or **revoke** it (the trash button):
after that the peer is removed on the server and access through it is gone.

You can also revoke configs in the [Users with access](clients.md) block on the server's
page: it is the same action seen from a different side.

## External clients {#external}

If you (or somebody with access to the server) added clients **directly in the official Amnezia
client**, the panel finds them during a synchronization and shows them as **external** (for example, "+2 external").

- The panel **does not touch them by itself**: it does not revoke them or issue them again.
- The **"Show external"** button in the details window lists them.
- This way you see the full picture even if the server was managed outside the panel.

A key that stayed on the server after its config was deleted in the panel also counts as external. In
monitoring such a row is labeled "outside panel" and shows the name from clientsTable, if it is still
there. Previously such keys appeared in the monitoring table as a row with the public key
instead of a name.

For AmneziaWG and AWG Legacy the list is built from the keys in the server's configuration file and on the running
interface (`awg show`/`wg show`), so it also includes keys that have no row in clientsTable. Next to
each such key there is a revoke button. It removes the key from the server and writes an event to the log.
A key issued by the panel cannot be revoked this way: use the ordinary revocation of its config. On a protected
server revoking is forbidden, like all other changes.

The panel checks that a change has reached the running interface. If `syncconf` did not work and
the key is still active, the revocation does not count as done. When you revoke a config, it stays in the panel, and
you see an error. When a device or a user is deleted, the key stays on the list of pending revocations, and
the next synchronization removes it. Previously such a revocation counted as successful, and the key worked until
the container restarted. Deleting a user now also revokes the keys of all their devices.

One reason for such failures: after a revocation, earlier versions of the panel wrote the configuration file without
a line break at the end, and the next key issued was glued to the last line
(`AllowedIPs = 10.8.1.3/32[Peer]`). After that `syncconf` rejected the file, and no change
reached the running interface: revoked keys went on working, and new ones did not start.
Restarting the container with such a file will not bring the interface up. Now the panel corrects the file at
the very first change.

!!! warning "The first AmneziaWG change after an update"
    The first successful change (issuing, revoking, obfuscation parameters) applies the whole file to the running
    interface. Keys that are not in the file stop working, and keys from the file that did not
    work before start to. Before you do this, open "Show external": keys marked "Missing
    from the config file" will be cut off. If somebody still uses such a key, issue them
    a config again.

!!! warning "Reinstalling Outline"
    When you remove Outline and install it again, its state (the keys) is cleared on the server, so
    the old keys stop working and you will need to issue them again.

## How to check an AmneziaWG profile

In the advanced settings of the protocol open "Compatibility and 3.1 migration". The card
shows separately:

- **Profile fields in Hub**: which profile is stored in the panel (Legacy, 2.0 or "No data");
- **vpn://**: the export format the panel gives to clients;
- **Build at install**: the AmneziaWG build the panel installed the protocol with. For protocols
  installed before builds were tracked, or outside the panel, it says "No record";
- **Running container image**: what the synchronization read from the container on the server
  (`docker inspect`, read-only). Next to it is "Matches the record", "Does not match the record"
  or "Cannot compare" if one of the sides is unknown;
- **Base image for new builds** and the list of platforms it has an image for.

If an AmneziaWG 3.1 configuration is found on the server, the protocol is marked "3.1 detected, not
supported". The panel does not take such a configuration under management and does not issue configs for it.

!!! note "Why the 2.0 profile runs on an image tagged 3.1"
    A profile is a set of configuration fields, not a version of the program. For the 2.0 profile the panel installs
    the image `amneziavpn/amneziawg-go` with the tag `3.1.20261116`. This is a 3.1.x build of the server
    program. The panel writes a configuration with the 2.0 fields into it (S3/S4, ranges H1–H4) and uses export
    format 2. The panel does not write 3.1 fields.

| Profile | What has been checked | What the check does not prove |
|---|---|---|
| Legacy | Reading a synthetic server config without S3/S4; the vpn:// export matches the reference | Import on a device |
| 2.0 | Reading a synthetic config with S3/S4 and H ranges; the vpn:// export in format 2 matches the reference | Import on a device and work on a real server |
| 3.1 | Recognizing the 3.1 fields and refusing to take the config under management | Installing, issuing and restoring |

The references are in `backend/tests/unit/infra/provisioning/fixtures/awg/`. They are synthetic:
configs in the form the panel's templates write them, and the export the panel built for them.
They are not snapshots from real Amnezia clients. The check of the 3.1 fields was compared with the
[code of amnezia-client 5.1.1.10](https://github.com/amnezia-vpn/amnezia-client/blob/5.1.1.10/client/core/models/protocols/awgProtocolConfig.cpp).

### Clients and routers

Import, issuing again and traffic have not been checked on any real device as part of the panel's
checks. In the table, "Documented" only means what the official Amnezia
documentation said on December 21, 2026.

| Platform | Checked by the panel | Documented | Unknown |
|---|---|---|---|
| Android | No | 3.1 needs the [AmneziaVPN](https://amnezia.org/downloads) app 5.0.2.1 or newer ([guide](https://docs.amnezia.org/documentation/instructions/new-amneziawg-selfhosted/)). There is a separate [AmneziaWG](https://play.google.com/store/apps/details?id=org.amnezia.awg) app for .conf files ([list of apps](https://docs.amnezia.org/documentation/alternative-clients/)) | The minimum app version for the Legacy and 2.0 profiles |
| iOS | No | AmneziaVPN 5.0.2.1+ for 3.1, it is [not in the Russian App Store](../member/get-config.md#iphone); the [AmneziaWG](https://apps.apple.com/app/amneziawg/id6478942365) app | The minimum version for Legacy and 2.0 |
| Windows | No | AmneziaVPN 5.0.2.1+ for 3.1; the [amneziawg-windows-client](https://github.com/amnezia-vpn/amneziawg-windows-client/releases/latest) client | The minimum version for Legacy and 2.0 |
| macOS | No | AmneziaVPN 5.0.2.1+ for 3.1; the AmneziaWG app from the App Store (the same one as for iOS) | The minimum version for Legacy and 2.0 |
| Keenetic / Netcraze | No | For 3.1, KeeneticOS or NDMS 5.2 and newer are recommended ([guide](https://docs.amnezia.org/documentation/instructions/keenetic-os-awg/)) | Support for the Legacy and 2.0 profiles by firmware version |
| OpenWrt | No | 3.1 needs OpenWrt 24.10.8 or 25.12.5 and the [awg-openwrt](https://github.com/Slava-Shchipunov/awg-openwrt) packages ([guide](https://docs.amnezia.org/documentation/instructions/openwrt-os-awg/)) | Support for Legacy and 2.0 by version |
| MikroTik | No | There is no official Amnezia guide | Whether RouterOS supports the AmneziaWG fields |

## AmneziaWG builds {#awg-builds}

The panel installs AmneziaWG from pinned builds. The list of them is the manifest
`backend/src/vpnhub/infra/provisioning/awg_builds.py`. Each build has a repository, a tag,
the digest of the image index, a digest for each platform, a profile, the date the registry was read, an explanation and
a status:

| Status | Meaning |
|---|---|
| default | Installed if the owner has not chosen another build |
| verified | Has passed installation, import into a client, issuing again and restoring on a test stand |
| unverified | There is only a digest from the registry. You can choose it only by ticking the box for the experimental build |

The build `3.1.20261221` is verified. On 28 December 2026 the panel rebuilt the protocol to it on a clean Ubuntu 24.04
and then back. The old keys worked, a revoked one and a paused one did not. The clients were the core of the
VPN Hub app and `awg-quick`, the speed was the same as with the default build. AmneziaVPN was not a part of this
check. There is no reason to update the servers: the new build differs only by a feature that the panel does not use.

The `FROM` line in `scripts/awg/Dockerfile` and `scripts/awg_legacy/Dockerfile` is filled in from the
manifest at every installation. Labels with the name of the base image and the id of the build are written there too.
From them the synchronization learns what the container was built from. The build runs with `--platform` for the
architecture that `uname -m` returned.

linux/amd64 is the only platform the Amnezia images are built for (registry data
as of December 21, 2026). The Legacy build (`amneziavpn/amnezia-wg`) exists in a single version.

### Updating a protocol to another build {#awg-update}

On a server with AmneziaWG installed, open "Compatibility and 3.1 migration" →
"Another build of the same profile":

1. Choose a build and press **"Preview"**. The panel shows which image will be replaced by which,
   that the container will be rebuilt with a short break, that the server keys, peers and obfuscation
   parameters are kept, and how to go back (a rebuild with the previous build). For protocols without
   a record of the build there is no exact way back.
2. For an unverified build tick "I understand the risk and choose the experimental build".
3. Press **"Rebuild"**.

How the rebuild goes: the panel builds the new image while the old container is running. Then it copies
the AmneziaWG state folder from the container to the server (`/opt/amnezia/<container>-hub-restore`),
replaces the container, puts the state back and compares the list of peers and the server key. After that
the panel again closes access for clients paused by the traffic limit or by hand. If
building or downloading the image fails, the old container keeps running. If something fails
after the container has been replaced, the protocol is marked as stopped with an error, and the copy of the state
stays on the server so that it can be restored by hand. While this copy is on the server, a new
rebuild will not start: the error shows the path to the copy. Delete it after you have restored the state.

If at the moment of the start the panel is already issuing a config or revoking or pausing a client, the rebuild
first waits for that operation to end, so a new key is not lost and a removed one does not come back.
An operation that has not ended within 3 minutes cancels the rebuild: the protocol goes on running with
the previous build, and the card shows the error "An operation with an AmneziaWG client did not finish".

While a protocol is being rebuilt, the panel does not issue new configs for it, does not revoke,
pause or resume clients, and does not change the obfuscation parameters: such actions
return the error "The protocol is being installed or rebuilt". Revocations caused by deleting a device
are put in a queue and carried out by the synchronization after the rebuild.

A rebuild is forbidden on servers protected with "SSH port TCP only" or "Full isolation", for a stopped
protocol, on an offline server and when a 3.1 configuration has been detected. The `--platform` flag is passed
only if the installed Docker supports it.

### Switching to another profile

Changing the profile (Legacy → 2.0, 2.0 → 3.1) is available in the panel only as a preview. It
shows how many configs and users will need to be issued again, how many external clients
are affected, whether the container is in use, whether current access will be lost, whether you can go back and which
version of the app is needed.

The [Amnezia guide](https://docs.amnezia.org/documentation/instructions/new-amneziawg-selfhosted/)
requires AmneziaVPN 5.0.2.1 or newer to move to 3.1. The 2.0 and 3.1 profiles use the same
container, `amnezia-awg2`. When it is replaced, the users are deleted and new keys are needed. The panel stores
only the public part of the server keys, so the old state cannot be restored from its
backups. Legacy runs in a separate container, so when you move away from it, the old protocol
stays until you remove it.

### How to update the build manifest

1. Read the tags and digests in the registry: the tags page of
   [amneziawg-go](https://hub.docker.com/r/amneziavpn/amneziawg-go/tags) or
   `docker buildx imagetools inspect amneziavpn/amneziawg-go:<tag>`. Write down the digest of the index and
   the digest of each platform. The `unknown/unknown` entries are attestations, not platforms.
2. Add an entry to `BUILDS` in `awg_builds.py` with the status "unverified", the date of reading and
   an honest explanation. Do not change the default build in the same step.
3. Run `pytest tests/unit/infra/provisioning/test_awg_builds.py`. The test checks the format of
   the digests, that there is one default build per profile, that a verified build has nothing missing and
   that the Dockerfile is built from the manifest.
4. On a disposable stand install the build, import a config into a client, issue it again and
   restore the state. Only then change the status to "verified" and clear the list of
   missing steps. Change the default build in a separate PR.

Pinning the base image does not pin the apk packages that are installed during the build on the server.
