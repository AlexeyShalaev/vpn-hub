# Servers and keys

![Servers: what is open to you and whether it works](../assets/screenshots/available.png)

The section **Servers** shows the servers of your groups. For each of them you see:

- its name, whether it is **working** now and where it is;
- which of your devices go through it at this moment;
- the group, if you have several, and the button **"Get a key"**.

If the section is empty, the owner has not given your group access yet or has not installed a VPN on the servers.

!!! tip "With the VPN Hub app you need no keys"
    [The VPN Hub app](app.md) gets the servers and keys by itself. A key is for a router, AmneziaVPN, Outline, OpenVPN and
    other programs. They often call it a config.

## How to get a key

Press **"Get a key"** next to the server you want. If it has several VPNs, the panel asks which one you need. Then there
are two steps.

### Step 1. Device and app

1. Choose the **device** the key is for. If you have no devices yet, the panel suggests
   [adding a device](devices.md) first.
2. If the VPN has several **protocols**, choose the one you need (the first one is fine by default).
3. The panel shows suitable **apps** with links to the stores. Install one of them beforehand.
4. Press **"Show the key"**.

### Step 2. The key

The panel creates a personal key for your device and shows it. You can use:

- **QR code**: the fastest way, just point the camera of the VPN app at it. Click the QR code to make it larger.
- **Copy**: copies the text of the key or the link.
- **Download**: saves the file.
- **Share**: if the device supports it (for example, to send the file to an app).

At the bottom there is a **hint** for this particular VPN that tells you how to import the key.

!!! info "A key belongs to a device"
    The first time you get a key for a device, the panel creates a personal client for you on the server. When you open
    it again, you get the same key and not a new one. If the key was revoked, the next time you get it a new one is
    issued.

## What opens a key on iPhone {#iphone}

The easiest way is [one link for all servers](iphone.md): you need no keys then. For separate keys not everything that other
systems have will do: some of the apps are not in the Russian App Store. We checked on 30 December 2026.

| Key | In the Russian App Store | Not there |
|---|---|---|
| Amnezia, `vpn://` | [DefaultVPN](https://apps.apple.com/ru/app/defaultvpn/id6744725017) | AmneziaVPN |
| WireGuard, `.conf` | [AmneziaWG](https://apps.apple.com/app/amneziawg/id6478942365) | |
| `vless://` and `hysteria2://` | [Karing](https://apps.apple.com/app/karing/id6472431552) | Hiddify, Streisand, v2RayTun |
| Outline, `ss://` | [Outline](https://apps.apple.com/app/outline-app/id1356177741) | |
| OpenVPN, `.ovpn` | [OpenVPN Connect](https://apps.apple.com/app/openvpn-connect/id590379981) | |

## Differences between the kinds of VPN

### Amnezia

The most flexible one. Several formats are available (it depends on the protocol):

- **AmneziaVPN**: a `.vpn` file for the AmneziaVPN app. Import it with the QR code or as a file.
- **WireGuard**: a native `.conf` for a WireGuard app or a router.
- **Xray**: a link for AmneziaVPN / v2RayTun.

!!! tip "The Amnezia QR code keeps changing, and that is normal"
    Large AmneziaVPN keys are split into a **series of QR codes** that replace each other automatically. Point the
    AmneziaVPN camera at them and hold it there: the app puts the code together piece by piece.

??? question "Xray works in the VPN Hub app but not in AmneziaVPN"
    The server is the same. The difference is what the program looks like to the internet provider. Before version 0.27.0
    the hub made AmneziaVPN look like the Chrome browser, and some providers in Russia do not let that through. Get the
    key again and import it instead of the old one: now it looks like Firefox, as in the VPN Hub app.

    Did not help? Choose the AmneziaWG protocol in AmneziaVPN or install [the VPN Hub app](app.md).

### OpenVPN

There is one format, an **`.ovpn`** file (for OpenVPN Connect or a router). It is too large for a QR code, so use
**"Download"** or **"Copy"** and import the file into the app.

### Outline

One short **`ss://`** key for the Outline app. It is easy to pass it with the QR code, or to copy it and paste it into
Outline: the app adds the server by itself.

## Connecting: the usual order

![Apps: VPN Hub for each system and other programs](../assets/screenshots/apps.png)

1. Install the program. The links are in step 1 and in the section **Apps**.
2. Import the key: point the camera at the QR code, **or** open the downloaded file, **or** paste the key or text you
   have copied.
3. Press "Connect" in the app.

After the import the key stays in the app. You do not have to open the panel again to connect.

## If something does not work

- **The server is "not responding".** Wait or tell the owner: the VPS may be down for a while.
- **The QR code does not scan.** With OpenVPN this is expected, use the file. With Amnezia, wait for the next frames or
  click the QR code to make it larger.
- **The key no longer connects.** The owner may have revoked it or narrowed your access. Check whether you still see
  the server in "Servers". If you do, get the key again. If not, your access is closed: ask the owner.
- **The VPN is connected, but sites do not open or downloads break off.** Do not change the settings of the app at
  random. Tell the owner the time when you tried, your network (home internet, mobile operator) and the protocol. The
  owner may ask you to run a transfer check once; [diagnosing a failure](../owner/diagnostics.md) describes how it goes.
  The check does not read your keys and does not change the settings of the device.
