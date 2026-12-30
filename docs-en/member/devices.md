# My VPN and devices

![My VPN: which device is online now and through which city](../assets/screenshots/devices.png)

**My VPN** is the main screen of a member. There are three more sections in the menu:

| Section | What is in it |
|---|---|
| [Servers](get-config.md) | Which servers are open to you, whether they work, and a key for a router and other programs |
| **Apps** | [VPN Hub](app.md) for each system, iPhone and router, other programs and [Telegram without the VPN](telegram.md) |
| **Help** | What to do when sites do not open, everything is slow, or you have changed or lost a phone |

The first line tells you whether everything is fine, and the picture below it
shows the way your internet goes: your devices are on the left, the servers open to you are on the right. A line connects
a device with the server it is using now.

- **"via …"**: the device is online, and this is its server.
- **"offline"**: the VPN on the device is off, or the hub does not see it. The data is refreshed every few minutes.
  The hub sees OpenVPN and Outline connections only if the owner has turned on statistics on the server.
- **"not connected yet"**: the device has been added, but it has no settings on it yet.

When you have opened the panel through one of your servers, a line above the picture says **"This page is open through …"**.
It means that the VPN on this device works. No line does not mean that the VPN is off: the app may open the hub past it.

Click a device to see what is installed on it, connect it again or remove it.

A device is a phone, tablet, computer or router of yours that you put the VPN on. In VPN Hub every key is issued
**for one particular device**. This makes keys easy to tell apart and, when needed, to revoke one by one.

## The panel on the screen of a phone {#home-screen}

You can open the panel from the Home Screen like an app, without the address bar:

- **iPhone and iPad:** open the panel in Safari, tap Share, then "Add to Home Screen".
- **Android:** open the panel in Chrome and choose "Add to Home screen" in the "⋮" menu.

The first time you open the panel from this icon, it may ask you to sign in again. The icon does not turn the VPN on: the
app does that.

## Why add a device

Before you get a key, you have to say **where** you are going to install it. So the order is this: first add a device,
then connect the app or take a key from the section [Servers](get-config.md).

## Add a device

1. Press **"Add device"**.
2. Enter a **name** that makes sense to you, such as "Work laptop" or "iPhone".
3. Choose the **platform**:

    | Platform | What it is for |
    |---|---|
    | iPhone / iPad | Apple phones and tablets |
    | Android | Android phones and tablets |
    | macOS | Mac computers |
    | Windows | Windows computers |
    | Linux | Linux computers |
    | Router | Home routers that support a VPN |

4. Choose **how to set up** the device:

    | Way | When to choose it |
    |---|---|
    | [VPN Hub app](app.md) | An Android phone or a computer. The easiest way: a code, one button, and the rest happens by itself |
    | One link for all servers | You want to set it up once. New servers and keys appear by themselves |
    | Separate keys | You use AmneziaVPN, Outline or OpenVPN and install the keys yourself. This is the only way for a router |

5. Press **"Get the code"**, **"Get the link"** or **"Add"**.

With separate keys, the platform decides which apps the panel suggests.

## The VPN Hub app

This is the easiest way for Android, Windows, macOS and Linux: servers and keys in the app are always up to date, and you
do not need separate keys. The page [The VPN Hub app](app.md) tells how to download and connect it.

## One link for all servers {#link}

These apps understand the link:

| Platform | App |
|---|---|
| iPhone / iPad | Clash Mi, [step by step](iphone.md), or [INCY](#incy) |
| Android | Clash Mi, FlClash, [INCY](#incy) |
| macOS, Windows, Linux | Clash Verge Rev, FlClash, [INCY](#incy) |

1. Install the app.
2. Scan the QR code in it, or open the link on the device itself.
3. Wait about a minute while the hub creates the keys. If there are no servers yet, refresh the subscription in the app.

All your servers appear in the app, and with them the item **"Automatic"**. It stays on one server and moves to the next
one only when that server stops responding.

If the owner has limited your traffic, the app shows next to the link how much you have used and how much there is. The
limit counts on every server apart, and here you see the sum for all your servers.

!!! warning "The link is your access"
    The panel shows it once. Anyone who has it uses the VPN in your name. If the link gets lost or into the wrong hands,
    delete the device and create a new one.

### INCY {#incy}

[INCY](https://github.com/INCY-DEV/incy-platforms#downloads) is made by other people, and we do not answer for it. It takes
the very same link: the hub recognises INCY and gives it the servers in a form it understands. The Russian App Store does
not have INCY: with such an account take Clash Mi on an iPhone.

1. Press **"Open in INCY"** in the panel. Or copy the link and press "Paste" in INCY.
2. Wait about a minute: INCY may be empty while the hub creates the keys. The servers appear by themselves.
3. Choose the line with the city you need and turn the VPN on.

How it differs from Clash:

- **You choose the city yourself.** Every protocol is a line of its own, and there is no "Automatic". If a server stops
  responding, choose another line.
- **The lines with AmneziaWG are meant for a phone.** If one does not connect on a computer, take Xray. OpenVPN is not in the
  list: INCY does not support it.
- Sites that the panel allows past the VPN come together with the servers: INCY turns them on as the set of rules
  "VPN Hub".

An administrator can create a code or a link for another person: choose that person in the field **"For whom"**.

## The device is already added {#existing}

There is no need to delete it. Click the device, then **"Connect the app"**, and get a code or a link: the name, the keys
and the place in the limit stay the same. When the VPN works in the new app, turn it off in the old one: two apps with the
same key get in each other's way.

If the app was installed again or you have a new phone, there is also **"Connect again"**. After that the previous
connection no longer gets updates.

## The device card

The card shows the **issued keys**: from which server and with which protocol. While there are none, it tells you to
get them in "Servers".

The mark **"Server archived"** next to a server means that the owner has turned it off and moved it to the archive. Such
keys do not work, but they are not deleted either. If the owner brings the server back, they work again.

A device with the VPN Hub app or with a link says **"Updates itself"** and when the app last fetched its settings. You
cannot delete a single key on it: the hub would create the key again. Delete the whole device, or ask the owner of the
server to pause the key.

## Telegram without the VPN

If the owner has installed a proxy for Telegram on a server, there is a block **"Telegram without the VPN"** in the
section **Apps**: one button, and messages go without the VPN. The page [Telegram without the VPN](telegram.md) tells
how to turn it on and off.

## Removing a device

Click the device, then **"Delete"**. Confirm:

> "…" will be removed, and its keys will stop working.

!!! note "Is this the right thing to delete?"
    Removing a device takes it out of the panel together with its keys. If you want to end the access of one particular
    device, such as a lost phone, this is the right thing to do: its keys are removed as well. Delete the VPN app
    itself on the device separately.
