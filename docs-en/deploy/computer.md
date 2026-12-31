# A hub on your own computer

The VPN Hub app keeps a hub right on your computer: no Docker, no domain and no panel on the internet. The VPN itself works
on a rented server, and everything else lives on the computer: the access to the servers, the list of people and the keys.
It takes the app 0.28 or newer for Windows, macOS or Linux.

## Here or on a server? {#where}

| | On this computer | [On a server](app.md) |
|---|---|---|
| Where the settings and the keys are | only with you | on a rented server |
| The computer is off | the VPN works, while new keys, limits and watching the servers wait | everything works |
| The panel | opens only on this computer | opens from anywhere |
| Your family | gets a ready key. Another server means another key | connects with a code, and the app takes new keys by itself |

For yourself and a couple of relatives the computer is enough. For a large family a server is handier.

## Turn it on {#start}

1. Press **"Make a VPN of your own"** on the first screen, or, if you use the app already, "Settings" → "Connect to a hub" →
   "Make a VPN of your own". Choose **"On this computer"**.
2. Wait a minute or two. About 60 MB are downloaded, once.
3. Press **"Add a server"** and paste the letter of the hosting company. The app checks the server, asks for your consent and
   puts a VPN on it, which takes 3–7 minutes. Ubuntu 22.04 or newer and Debian 12 or newer will do. No server yet? The list of
   hosting companies is there too.
4. The computer connects by itself, and all that is left is to turn the VPN on.

After that everything is in "Settings" → **"My VPN"**.

## Give a key {#give}

1. In "My VPN" press **"Give a key"**, name the device and choose what it is.
2. Point the camera of that device at the code, or send the key as a text or a file. The apps that open it are listed
   below it, VPN Hub among them.

Every device needs a key of its own. Has a phone been lost? Open it in "My VPN" and delete it, the others will not notice.

## Good to know {#limits}

- **The hub runs while the app is open.** You can close the window, the icon near the clock stays. The app is closed from there.
- **The computer is off, and the VPN works.** New keys, limits and watching the servers wait.
- **Only this computer sees the panel.** "The whole panel" opens it in the browser without a password: protocols, limits and
  costs are there.
- **Copy the recovery key** to a password manager. It opens [the copies of the hub](../admin/backups.md), and without it they
  cannot be read.
- **An update** appears in "My VPN" as the line **"Update the hub"**. The data is copied first, and if the new version does not
  start, the old one comes back. The VPN does not stop meanwhile.

## Where the data is {#files}

| System | Folder |
|---|---|
| Windows | `%LOCALAPPDATA%\VPN Hub\Hub` |
| macOS | `~/Library/Application Support/VPN Hub/Hub` |
| Linux | `~/.local/share/vpn-hub/hub` |

The access to the servers is stored encrypted. On Windows only your account can open it. On macOS and Linux the key lies in the
same folder, which is closed to other users, so turn on the encryption of the disk: FileVault or LUKS.

If you uninstall the app, the folder stays, and after a new installation the hub goes on from the same place. **"Delete the
hub"** in "My VPN" erases it. The VPN on the servers and the keys you have given work after that, but nothing manages them.

## If it does not work

- **"Try again"** goes on from the same place, the data is not lost.
- **Your antivirus asks about `python` or `postgres` from this folder?** They are parts of the hub, allow them.
- The logs are in the same folder, inside `home`: `hub.log` and `base.log`.

## From a terminal

```console
$ vpnhub home start
$ vpnhub home add 203.0.113.7
$ vpnhub home api GET /servers
```

More in [Terminal](../member/terminal.md#home).
