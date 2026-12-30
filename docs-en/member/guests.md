# A console, a television and a guest without the app

A console cannot have the app, and a guest does not want one for a single evening. They can go online through your computer
while its VPN is on. For them the computer becomes a proxy in the home network. You need the [VPN Hub app](app.md) 0.26 or
newer on Windows, macOS or Linux.

A television with Android TV needs no proxy, put [the app itself](app.md#tv) on it.

## Turn it on

1. On the computer open **"Settings" → "Connection" → "Share the VPN"** and turn on **"Share in the home network"**.
2. On the other device set a proxy: the address, the port, the login and the password from this screen. Where to enter them
   is [below](#where).
3. Turn on the VPN of the computer and test the connection on the device.

The device and the computer have to be in the same home network. A guest Wi-Fi will not do when the router keeps it apart
from the rest.

## When there is no place for a password {#let}

A PlayStation asks only for the address and the port. Enter them and start the test of the connection: it fails, and the
address of the console appears on the screen **"Share the VPN"** with **"Let it in"**. Press it, name the device and test
again.

The computer remembers the device by the number of its network card, so a new address from the router changes nothing. To
close the door, press the cross next to the name.

!!! warning "Only let your own in"
    Not sure whose address it is? Compare it with the network settings of the console itself.

## Where to enter it {#where}

| Device | Path | Password |
|---|---|---|
| PlayStation 5 and 4 | Network settings, your connection, "Advanced Settings" (on a PS4 the "Custom" way), "Proxy Server" | No place, [let it in](#let) |
| Nintendo Switch | "System Settings", "Internet", "Internet Settings", your network, "Change Settings", "Proxy Settings" | Turn on the authentication there |
| iPhone and iPad | "Settings", "Wi-Fi", the "i" of the network, "Configure Proxy", "Manual" | Turn on "Authentication" there |
| Android phone | Settings of the Wi-Fi network, "Advanced", "Proxy", "Manual" | The browser asks. Other apps do not, so [let the phone in](#let) |
| Mac | "System Settings", "Network", "Details" of your network, "Proxies", HTTP and HTTPS | It has a place |
| Windows | "Settings", "Network & internet", "Proxy", "Manual proxy setup" | The browser asks |

The names depend on the version of the system. An Xbox and many televisions of Samsung and LG have no setting for a proxy.

When the VPN of the computer is off, the proxy does not answer, and the device has no internet. Do you not need it any more?
Turn it off on the device itself.

## What works through the proxy {#what}

- Sites, videos, the store and downloads **work**: all that can use an HTTP proxy.
- Online games and voice chat **do not use it**: they go to the internet directly.
- Sites are divided as on the computer: Russian ones and [your exceptions](app.md#direct) go direct, fraud is closed. Rules
  for programs of the computer do not concern guests.

## What a guest can see {#safety}

- The computer, the router and other devices at home do not open through the proxy, and neither do the networks inside
  [your WireGuard files](app.md#own).
- The proxy answers only in the network where you turned it on. Take the laptop to a cafe, and sharing is closed there until
  you press **"Allow in this network too"**.
- Guests use the traffic of your device. Has the guest left? Press **"Change the password"**.

## When it does not work {#help}

- **The device does not see the proxy.** Check that the VPN of the computer is on, and that the address and the port are those
  of the screen "Share the VPN". The address of the computer may change after a restart of the router: make it permanent in the
  settings of the router.
- **A firewall is in the way.** On Windows the app takes care of it. On a Mac and Linux allow incoming connections for VPN Hub
  or the port 11090, for example `sudo ufw allow from 192.168.1.0/24 to any port 11090 proto tcp`.
- **"Another program uses it".** Press the port and enter another one, such as 11091.

The [command `vpnhub guests`](terminal.md#guests) can do the same.
