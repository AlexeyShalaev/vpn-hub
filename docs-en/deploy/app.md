# From the app

The VPN Hub app puts a hub on your server by itself: it checks the server, starts the panel with a real certificate, adds
a VPN and connects this device to it. No commands and no domain are needed. It takes the app 0.27 or newer for Windows,
macOS, Linux or Android.

## What you need

- **A server with a public IPv4 address**, Ubuntu 22.04 or newer or Debian 12 or newer, with 1 GB of memory or more and 4 GB
  of free disk. Best of all a new and empty one. No server yet? The app lists hosting companies by country and way of
  payment, and you rent the server on their site.
- **The access from the letter of the hosting company**: an address, a user and a password, or an SSH key. Paste the
  text of the whole key, or choose its file.

## Install

1. Press **"Make a VPN of your own"** on the first screen. If you use the app already: "Settings" → "Connect to a hub", or
   "Hubs" → "Add a hub", then **"Make a VPN of your own"**. On a computer the app asks where to manage it
   from: choose **"On the server"**. The other choice is [a hub on the computer itself](computer.md).
2. Choose **"I have a server"** and paste the whole letter of the hosting company into the address field. The other fields
   fill in by themselves.
3. Press **"Check the server"**. The app only looks and changes nothing, then it shows what it has found. When something
   runs on the server already and the installation touches it, the app asks for your consent.
4. Think of a login for the panel: a phone number (nothing is sent to it) and a password.
5. Press **"Install"** and wait 5–10 minutes. The server works by itself, so you may close the app. To come back to the
   installation, enter the access to the server once more.
6. Copy the **recovery key** to a password manager. It is the [master key](../admin/backups.md#master-key) of the hub: with
   it and a backup the hub can be set up on another server, and without it the backup cannot be read.

On a computer the app also keeps [a copy of the hub](computer.md#copy), a new one every day.

You add your family in the panel. The app shows its address at the end, it looks like `https://203.0.113.7:8443`.

## If the installation stops

The app tells the reason and the steps to take. What was done is not lost: the button below goes on from the same place.
Most often the hosting company closes ports in its account. Open incoming TCP 80, 443, 2087 and 8443 and UDP 443, 55424
and 8443.

Is the reason not clear? **"Copy for an AI assistant"** copies a description and the log without the address of the
server. Paste them into any chat.

## What appears on the server

- Docker, if it was not there, and the panel with its database in `/root/vpn-hub`, the same that the
  [script](scripts.md#ip) installs. A button in the panel updates it.
- The VPN: Xray on port 443, or on 2087 when that one is taken, and AmneziaWG on 55424.
- An SSH key that the hub uses to come in to its own server, so you can change the password of the server at any time.
  When root may not come in, your user gets `sudo` without a password.
- A swap file of 1 GB when there is little memory.
- The log of the installation in `/var/lib/vpnhub-setup`.

The password of the server stays in the memory of the app during the installation and is not written down anywhere.

## From a terminal

```console
$ vpnhub hosters nl --pay card
$ vpnhub setup 203.0.113.7 --check
$ vpnhub setup 203.0.113.7
```

The command asks for the passwords itself. More in [Terminal](../member/terminal.md#setup).
