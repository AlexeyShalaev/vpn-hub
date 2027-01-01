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

You take a key for an app on your device:

1. Open [My VPN](devices.md) and click the device. If it is not there yet, add it first.
2. Press **"Add an app"** and choose what you use: AmneziaVPN, Outline, OpenVPN or another one. At the top there is a link
   to download it.
3. Choose the **server**. If it has several protocols, AmneziaVPN takes all of them with one key, so there is nothing to
   change.
4. Press **"Get a key"**.

You can start from a server as well: press **"Get a key"** in the section "Servers" and choose the device and the app.

You can pass the key to the app like this:

- **QR code**: the fastest way, just point the camera of the app at it. Click the QR code to make it larger.
- **Open in the app**: if the panel is open on the same device.
- **Copy**: the text of the key.
- **File**: for a router and for programs that open files.
- **Share**: if the device supports it.

Need one more server? Press **"Another server"** and get its key. Where you already have one, it says "has a key".

!!! info "Every app has keys of its own"
    When you open a key again, the panel shows the same one. For another app on the same device it makes a separate key:
    two apps do not get in each other's way, and you can disconnect each of them on its own.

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
