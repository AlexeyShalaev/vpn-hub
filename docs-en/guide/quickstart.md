# Quick start for an owner

This walkthrough takes an **owner** from an empty panel to a VPN that works for family and friends. It takes a few
minutes, plus the time while the VPN installs in the background (usually a couple of minutes per server).

It assumes that the panel is already [installed](../deploy/index.md) and that you have [signed in](first-run.md).

!!! info "What you need"
    A rented VPS that you can reach over SSH (with a key or a password), with `root` or `sudo` rights. The built-in
    [provider catalog](../admin/catalog.md) helps you find one.

## Step 1. Add a server

1. Open **Servers → "Add server"**.
2. Enter a name, the IP address and the SSH access. The fastest way is to paste the email from your hosting provider into
   the field **"Autofill from email"**: the IP, login and password are filled in for you.
3. Press **"Save"**.

The panel checks that it can reach the server. All the fields and ways to add a server are described in
[Servers](../owner/servers.md).

## Step 2. Install a VPN

1. On the server page, in the block **"VPN software on the server"**, choose an option and press **"Install"**.
2. If you are not sure, start with **Amnezia**: it is the best at getting around blocking.
3. The installation runs in the background (a few minutes). The status changes from "installing…" to "running".

How Amnezia, OpenVPN and Outline differ and which one to choose:
[Installing a VPN on a server](../owner/vpn.md).

## Step 3. Create a group

1. Open **People → Groups → "Create group"**.
2. Give it a clear name, such as "Family".

A group is the people you share access with. More about it: [Groups and members](../owner/groups.md).

## Step 4. Give the group access

1. Open **People → Access** (or, on the group page, "Group access → Configure").
2. Make sure that the right group is selected at the top.
3. The easiest way is to turn on the switch next to the server you need in the block **"Individual servers"**, and then
   mark which VPNs on it are open to the group.

If you have many servers, it is easier to put them into a **pool** and give access to the whole pool. Then a new server
added to the pool appears for all the groups automatically. See [Pools and access](../owner/access.md).

## Step 5. Invite members

1. On the group page, press **"Invite member"**.
2. Show the **QR code** or send the **link**, and the member joins without your help.

You can replace the link at any time with the button "New link" (the old one stops working). Details:
[Groups and members](../owner/groups.md#invite).

## Step 6. The member gets a config

From here on, the member acts (or you do, after switching to the
[member view](../help/profile.md#mode)):

1. Join with the link.
2. Install [the VPN Hub app](../member/app.md) from the page `/app` of your panel, sign in to it and turn the VPN on.

For other apps and for a router, instead of the second step:

1. On the screen **My VPN**, add your device.
2. In the section **Set it up by hand**, choose a server, press **"Get"**, choose the device and get the config: a QR
   code, a file or a link for the app.

The whole path of a member: [Set it up by hand](../member/get-config.md).

## Done

The VPN works. What is useful to do next:

- Set up [backups](../admin/backups.md) and make sure that you have saved the
  [master key](../admin/backups.md#master-key).
- See [who uses what](../owner/clients.md) on each server.
- If you expect people to register by themselves, learn how to [approve users](../admin/users.md).
