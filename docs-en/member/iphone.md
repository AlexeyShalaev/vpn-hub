# VPN on iPhone

There is no VPN Hub app for iPhone yet. The free **Clash Mi** works instead: it takes all your servers from one link of the
hub, and new ones appear in it by themselves. It needs iOS 15 or newer.

Clash Mi is made by other people, and we do not answer for it. It is open source, the code is
[on GitHub](https://github.com/KaringX/clashmi).

## Connect

1. Install [Clash Mi from the App Store](https://apps.apple.com/app/clash-mi/id6744321968). The developer in the store is
   Supernova Nebula LLC.
2. Open the panel on the iPhone and [add a device](devices.md): the system **"iPhone / iPad"**, the app
   **"Clash Mi"**. Press **"Get the link"**.
3. Press **"Open in Clash Mi"**. If the panel is open on another screen, scan the QR code from Clash Mi: **+** next to "My
   Profiles", then "Scan QR Code".
4. Wait about a minute: the hub is creating the keys.
5. Turn on the switch on the main screen of Clash Mi. The first time iPhone asks whether it may add a VPN configuration:
   allow it.

!!! warning "Keep the mode as it is"
    The main screen has the buttons "Rule", "Global" and "Direct". Keep **"Rule"**. In "Global" Clash Mi
    [sends everything past the VPN at first](https://clashmi.app/guide/faq), and "Direct" always does.

## Choose a city

1. Turn the VPN on: without it this line is not there.
2. On the main screen press **"Proxy"**.
3. Press the line **"VPN"** and choose a city or **"Automatic"**.

"Automatic" stays on one server and moves to the next one only when that server stops responding. If you do not know what
to choose, leave it.

The cities also stand in the "Proxy" list as separate lines. Inside such a line are the ways of connecting to that city,
and the app tries them by itself.

## Turn it on with one tap

### A button in Control Center: iOS 18 and newer

Clash Mi has a button of its own:

1. Open Control Center: swipe down from the top-right corner. On an iPhone with a Home button swipe up from the bottom.
2. Press **+** at the top, then [**"Add a Control"**](https://support.apple.com/guide/iphone/iph59095ec58/ios).
3. Find Clash Mi in the list and press its button.

Now it turns the VPN on and off without opening the app. Turn the VPN on at least once in Clash Mi itself first.

### Shortcuts: iOS 16.4 and newer

The Shortcuts app has the action **"Set VPN"**,
[it connects and disconnects any VPN on the iPhone](https://www.macrumors.com/2023/03/27/ios-16-4-macos-13-3-shortcut-actions).

1. Open Shortcuts, press **+** and find the action by the word **VPN**.
2. Choose "Connect" in it, and the VPN **Clash Mi**.
3. Make a second shortcut, with "Disconnect".

You can put the shortcuts on the Home Screen. On the "Automation" tab the iPhone can run them by itself, for example when a
certain app opens.

## If you need another app {#others}

Clash Mi suits almost everybody. The others help when you have a single key or the app is already there. All of them are free, we
looked into the store on 2 January 2027.

| App | What it takes from the hub | Russian App Store | Chosen sites past the VPN | New servers by themselves |
|---|---|---|---|---|
| [Clash Mi](https://apps.apple.com/app/clash-mi/id6744321968) | One link to all servers | Yes | Yes | Yes |
| [INCY](https://apps.apple.com/app/incy/id6756943388) | [One link](devices.md#incy) to all servers | No, it takes an account of another country | Yes | Yes |
| [Karing](https://apps.apple.com/app/karing/id6472431552) | `vless://` and `hysteria2://` keys | Yes | Yes, you set it up yourself | No |
| [DefaultVPN](https://apps.apple.com/ru/app/defaultvpn/id6744725017) | An Amnezia key, `vpn://` | Yes | No | No |
| [AmneziaWG](https://apps.apple.com/app/amneziawg/id6478942365) | A WireGuard file, `.conf` | Yes | No | No |
| [Outline](https://apps.apple.com/app/outline-app/id1356177741) | An Outline key, `ss://` | Yes | No | No |
| [OpenVPN Connect](https://apps.apple.com/app/openvpn-connect/id590379981) | An `.ovpn` file | Yes | No | No |

A key is one server. When the owner adds a new one, you have to take one more key. How to take them is described in
[“Servers and keys”](get-config.md#iphone).

Use the links from here instead of searching by name: the store has similar apps by other people.

## If it does not work

- **There are no servers.** Less than a minute has passed? Open "My Profiles" and press the update icon at the top.
- **A new city is missing.** The app takes changes by itself once an hour. To avoid waiting, update the profile in the same
  place.
- **It is on, but sites do not open.** Check that "Rule" is chosen, and "Automatic" in "Proxy" → "VPN". It did not help?
  Choose another city by hand.
- **It goes off at once.** iPhone gives any VPN little memory and closes it when that is not enough. Turn it on again and
  update Clash Mi. If it happens again, write to the owner of the hub.
- **The phone is lost, or a stranger has the link.** Delete the device in the panel: its keys stop working.

## What the VPN Hub app has and Clash Mi does not

Clash Mi has no [pause](app.md#pause) and no request for help to the owner: only our app does that. The sites that the panel
allows past the VPN come to Clash Mi together with the servers.
