# Proxy for Telegram

The proxy opens Telegram without the VPN. The Hub installs it on your server with one button and gives everybody who has
access to the server a link of their own. No apps or devices are needed: Telegram itself is enough.

Messages, photos, videos and files go through the proxy. **Calls do not go through it**: turn the VPN on for them.

!!! danger "The proxy can cost the server its address"
    Proxies for Telegram are searched for and blocked. If the address of the server gets blocked, the VPN on it stops
    working too. Put the proxy where you can live with losing the address. The Hub never installs it by itself, neither on
    a new server nor on the others.

## How to install it

1. Open the server, the tab **"Protocols"**, the block **"Proxy for Telegram"** at the bottom of the page.
2. Press **"Install"** and read the warning.
3. Check the port and the site. Usually there is nothing to change.
4. Tick "I understand…" and press **"Install"**.

The installation takes a couple of minutes, and you can close the page. If it was interrupted, press **"Install again"**.

### Port

The best port is 443: ordinary sites live there. If Xray has taken it, the Hub suggests 2053, 2083 or 2096. The proxy works
there just as well but looks more suspicious, because sites on these ports are rare.

The port has to be open at the hosting provider too. If their network settings close it, the panel says that the port does
not open from outside.

### Which site it looks like

The proxy pretends to be an ordinary site. A stranger who opens the address of the server in a browser gets a real site,
`www.bing.com` by default. Any large foreign site with HTTPS that opens from your server will do. The Hub checks it before
the installation.

The site does not belong to your server, and the address can give that away. A proxy cannot be hidden completely.

## How people connect

A person opens **"My VPN"** and presses the button in the block **"Telegram without the VPN"**. The details are on the page
[Telegram without the VPN](../member/telegram.md).

The owner and the members of groups that have access to this server see the block. Access works the same way as for the
VPN: [pools and individual servers](../owner/access.md).

## Who uses it

The block of the proxy lists the people with access. Next to each one you see whether they have a link and when they last
used it. The time is approximate: the Hub notices new traffic when it syncs with the server.

- **"Replace the link"**: use it if a link got to strangers. The old one stops working at once, and the person gets a new
  one with the button in their panel.
- A person has left the group, was blocked or deleted, or the server was taken out of the pool: their link is switched off
  by itself. The others stay connected. If the server does not respond at that moment, the Hub switches the link off when
  the server is back.

The proxy does not count as a device and does not use up the VPN limits. It is not included in the settings for VPN apps
either.

## Update, move, remove

- **Update.** When a new version of the Hub has a new version of the proxy, the button **"Update to …"** appears. The
  connection drops for a few seconds, the links stay the same.
- **Port and site.** You can change them at any time, but the old links stop working.
- **A new address of the server.** When you [change the address](../owner/servers.md#address) or move to another VPS, the
  Hub keeps the proxy, but the links lead to the old address. The panel shows who has to connect again.
- **Removal.** The Hub removes the program, its settings and the port from the server. The VPN is not affected.

The links are kept encrypted in the database of the Hub, just like the VPN keys, and they are included in the
[backup](../admin/backups.md).

## What to expect from the proxy

- In Russia such proxies are searched for. According to reports from November 29, 2026, private proxies freeze too with
  some operators: Telegram connects, and a few minutes later the connection stops. There are no independent measurements.
- Only a try will show whether the proxy helps in your network. Keep the VPN at hand.
- The link is a secret. The more strangers use the proxy, the sooner it is found.

## What is installed on the server

The program [telemt](https://github.com/telemt/telemt) 3.5.17 in the container `vpnhub-telegram`. The server downloads it
from the official releases page, and the Hub checks the checksum. The proxy has no sponsored channel, sends no statistics
anywhere and keeps no log.
