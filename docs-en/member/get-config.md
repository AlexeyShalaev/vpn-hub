# Set it up by hand

![Set it up by hand: servers from your groups](../assets/screenshots/available.png)

Once you have access and have added a [device](devices.md), you can get a config and connect.
The section **Set it up by hand** opens from the link at the bottom of the screen **My VPN** and from **Help**.

!!! tip "With the VPN Hub app you do not need configs"
    [The VPN Hub app](app.md) gets servers and keys by itself. This page is for those who use AmneziaVPN, Outline or
    OpenVPN, or set up a router.

## Which servers are available

This is the list of servers from your groups. For each one you see:

- its name, whether it is reachable, and its location;
- the **group** that gives you access to it;
- the kinds of VPN on it, with a short explanation and the button **"Get"**.

If the section is empty, the owner has not given your group access yet or has not installed a VPN on the servers.

## How to get a config

Press **"Get"** next to the VPN you need and go through two steps.

### Step 1. Device and app

1. Choose the **device** you are installing the config on. If you have no devices yet, the panel suggests that you
   [add a device](devices.md) first.
2. If the VPN has several **protocols**, choose the one you need (the first one is fine by default).
3. The panel shows suitable **client apps** with links to the stores. Install one of them beforehand.
4. Press **"Show config"**.

### Step 2. Config

The panel creates a personal config for your device and shows it. You can use:

- **QR code**: the fastest way, just point the camera of the VPN app at it. Click the QR code to make it larger.
- **Copy**: copies the text of the config or the key link.
- **Download**: saves the config file.
- **Share**: if the device supports it (for example, to send the file to an app).

At the bottom there is a **hint** for this particular VPN that tells you how to import the config.

!!! info "A config belongs to a device"
    The first time you get a config for a device, the panel creates a personal client for you on the server. When you open
    it again, you get the same config and not a new one. If the config was revoked, the next time you get it a new one is
    issued.

## Differences between the kinds of VPN

### Amnezia

The most flexible one. Several formats are available (it depends on the protocol):

- **AmneziaVPN**: a `.vpn` file for the AmneziaVPN app. Import it with the QR code or as a file.
- **WireGuard**: a native `.conf` for a WireGuard app or a router.
- **Xray**: a link for AmneziaVPN / v2RayTun.

!!! tip "The Amnezia QR code keeps changing, and that is normal"
    Large AmneziaVPN configs are split into a **series of QR codes** that replace each other automatically. Point the
    AmneziaVPN camera at them and hold it there: the app puts the code together piece by piece.

??? question "Xray works in the VPN Hub app but not in AmneziaVPN"
    The server is the same. The difference is what the program looks like to the internet provider. Before version 0.27.0
    the hub made AmneziaVPN look like the Chrome browser, and some providers in Russia do not let that through. Get the
    config again and import it instead of the old one: now it looks like Firefox, as in the VPN Hub app.

    Did not help? Choose the AmneziaWG protocol in AmneziaVPN or install [the VPN Hub app](app.md).

### OpenVPN

There is one format, an **`.ovpn`** file (for OpenVPN Connect or a router). It is too large for a QR code, so use
**"Download"** or **"Copy"** and import the file into the app.

### Outline

One short **`ss://`** key for the Outline app. It is easy to pass it with the QR code, or to copy it and paste it into
Outline: the app adds the server by itself.

## Connecting: the usual order

![Setting up a device step by step: the app and the instructions](../assets/screenshots/setup.png)

1. Install the client app (the panel gave you the links in step 1).
2. Import the config: point the camera at the QR code, **or** open the downloaded file, **or** paste the key or text you
   have copied.
3. Press "Connect" in the app.

After the import the config stays in the app. You do not have to open the panel again to connect.

## If something does not work

- **The server is "not responding".** Wait or tell the owner: the VPS may be down for a while.
- **The QR code does not scan.** With OpenVPN this is expected, use the file. With Amnezia, wait for the next frames or
  click the QR code to make it larger.
- **The config no longer connects.** The owner may have revoked it or narrowed your access. Check whether you still see
  the server in "Set it up by hand". If you do, get the config again. If not, your access is closed: ask the owner.
- **The VPN is connected, but sites do not open or downloads break off.** Do not change the settings of the app at
  random. Tell the owner the time when you tried, your network (home internet, mobile operator) and the protocol. The
  owner may ask you to run a transfer check once; [diagnosing a failure](../owner/diagnostics.md) describes how it goes.
  The check does not read your keys and does not change the settings of the device.
