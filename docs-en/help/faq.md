# Questions and troubleshooting

Common situations and what to do about them. If you don't find an answer here, look in the [Glossary](glossary.md) or
in the section for your role.

## Servers and VPN

**A server shows "SSH port failed (TCP)".**
The panel could not connect to it over SSH. Check that the VPS is on, that the access details (IP, port, login,
key or password) are right and have not changed, and that the server responds. Then press
**"Check"** on the server's page. More in [Servers](../owner/servers.md#status).

**The status is "error" when installing a VPN.**
The text of the error is shown next to the protocol. Usually the reason is that the server cannot be reached, there are not
enough rights (you need `root`/`sudo`) or the port is taken. Fix the cause and start the installation again. See
[Installing a VPN on a server](../owner/vpn.md).

**The installation has been "installing…" for a long time.**
This is normal: the panel builds containers right on the server (for Amnezia, one per protocol). It usually takes minutes.
If the status is stuck for long, press **"Synchronize"** on the server's page, and the panel will compare
it with the real state.

**The "Start" / "Stop" buttons are not available.**
They work only while the server is online. First press "Check" and get the status "SSH port open (TCP)".

**What are "external" clients?**
These are clients added on the server outside the panel, for example in the official Amnezia client.
The panel sees and counts them but does not touch them. More in
[Installing a VPN on a server](../owner/vpn.md#external).

## Members and configs

**The "My VPN" screen says "Nothing available yet".**
Your group has not been given access to any servers yet, or there is no VPN on the servers. This is up to
the owner: see [Pools and access](../owner/access.md).

**The app does not open sites.**
Press **"Help me"** in it: it finds the reason and offers a button, and if that does not help, sends a request to the owner.
[What exactly they will see](../member/app.md#help-sent).

**A config has stopped connecting.**
The owner may have revoked it or narrowed the access of your group. Check whether you still see the server on the "My VPN"
screen. If you do, [get the config again](../member/get-config.md). If the server is gone, access is closed:
ask the owner.

**The QR code does not scan.**
For OpenVPN this is expected: an `.ovpn` file is too big for a QR code, so use "Download" or
"Copy". For Amnezia the QR code may be shown as a **series** of changing frames: point the camera of
AmneziaVPN at it and hold it there. You can also press the QR code to enlarge it.

## Signing in and accounts

**I registered but cannot sign in.**
If you registered without an invitation, your account has the status "Pending". An
[administrator](../admin/users.md#approve) has to approve it. Or join with an
[invitation link](../member/join.md): then access is turned on at once.

**"Too many attempts" when signing in.**
Signing in is protected against password guessing. Wait a little and try again.

**I forgot my password.**
You cannot reset the password yourself. Ask an administrator to set a new one for you in
[Users](../admin/users.md#edit).

**How to see the panel the way a member does.**
An owner switches in **Profile → View mode**. If you need the switch often, you can also put it in the menu
there. See [Profile](profile.md#mode).

## Maintenance

**How to move an instance to another server.**
Make a [backup](../admin/backups.md), [install the panel](../deploy/index.md) on the new
host and restore from the backup with the same **master key**. Without the key you cannot restore.

**I lost the master key.**
The panel does not show the key again, so you cannot look it up there. Without the key you cannot
decrypt the SSH access to your servers or restore from a backup. If you can still get into a working
panel, [set a new key](../admin/backups.md#set-key) (the secrets are encrypted again) and save a copy of it.
If the instance itself is lost too, there is nowhere to recover the key from.

**A warning about an insecure master key.**
No master key is set, and the secrets are encrypted with the default key. Set your own key: see
[Master key](../admin/backups.md#master-key).
