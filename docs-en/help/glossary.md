# Glossary

Short definitions of VPN Hub terms.

**Administrator**: an account with administrator rights. It sees the "Users" and "System" sections and
manages the instance itself. See [Users](../admin/users.md).

**Owner**: a user who has at least one server or group. Gives access to others.

**Member**: a person who has been given access; gets configs and connects.

**Server**: a VPS you rent, on which the panel installs a VPN over SSH. See
[Servers](../owner/servers.md).

**VPN (vendor)**: the type of VPN software on a server: **Amnezia**, **OpenVPN** or **Outline**.

**Protocol**: a particular implementation within a vendor. Amnezia has several: **AmneziaWG**,
**AmneziaWG Legacy**, **Xray**. Each protocol is a separate container on the server.

**Amnezia**: a VPN that disguises itself as ordinary traffic; the best one against blocking.

**OpenVPN**: a classic VPN with wide compatibility.

**Outline**: a simple VPN based on Shadowsocks: one short key.

**Device**: a member's phone, computer or router that a config is issued for. See
[My VPN and devices](../member/devices.md).

**VPN Hub app**: our app for Android, Windows, macOS and Linux. Servers and keys appear in it by themselves. See
[The VPN Hub app](../member/app.md).

**Config**: personal access to one VPN on one server for one device; you load it
into a VPN app. See [Getting a config](../member/get-config.md).

**Group**: a set of people an owner gives access to. See [Groups](../owner/groups.md).

**Group member**: a person in a group; has the role "member" or "group admin" (a mark
inside the group).

**Pool**: a named set of servers, handy for giving access to many at once. See [Access](../owner/access.md).

**Access**: what is open to a group: pools and/or individual servers with the chosen VPNs.

**Effective access**: the resulting set of servers and VPNs a member can use: the access
of all their groups put together.

**Master key**: the main secret of the instance. It encrypts the SSH access to servers and the backups.
It cannot be recovered. See [Master key](../admin/backups.md#master-key).

**Backup**: an encrypted copy of the database (a `.vhb` file). See
[Backups](../admin/backups.md).

**Synchronization**: comparing the real state of a server (containers, clients) with the panel's database.
It picks up changes made outside the panel. See
[Servers](../owner/servers.md#sync).

**Revoking a config**: removing a particular client (peer) on the server; access through this config
ends. See [Who uses a server](../owner/clients.md).

**External client**: a client added on the server outside the panel (for example, in the official Amnezia
client). The panel sees it but does not change it.

**Invitation (invite)**: a link or a QR code for joining a group. See
[Joining a group](../member/join.md).

**Passkey**: a way to sign in with your fingerprint, face or device PIN instead of a
phone number and password. You add and remove it in your [Profile](profile.md#passkeys).

**Session**: an active sign-in to an account from a particular device; you can see and end sessions in your
[Profile](profile.md#sessions).
