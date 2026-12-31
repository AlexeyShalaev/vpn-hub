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

For yourself and a couple of relatives the computer is enough. For a large family a server is handier. You do not choose for
ever: the hub [moves](#move) both ways with everything it has.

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

## Moving {#move}

The hub moves as a whole: people, servers, keys and settings. The keys you have given go on working, and the VPN does not
stop. It takes the app 0.29 and a hub 0.36 or newer. All of it is in "Settings" → **"Move and copy"**, a line that the
administrator of a hub has.

**From a server to the computer.** Press **"From the server to this computer"**, enter your password of the panel and the
[recovery key](../admin/backups.md#master-key). After that the panel on the server tells that the hub has moved, and changes
nothing. The apps of your family still take their settings from it, so new servers do not reach them by themselves: you
hand over a key.

**Back to the server.** **"Back to the server"** turns the old panel on again with everything that has changed on the
computer.

**From the computer to a server.** Press **"From the computer to a server"** and enter the access to it, as for
[a usual installation](app.md). The app puts a hub there and moves everything into it. If you had no phone number and
password for the panel yet, it asks you to think of them.

If the move was cut off, open "Move and copy": there you go on with it or call it off. The hub is safe, and the VPN works.
Before it calls a move off, the app asks the server whether the hub works there already. When the server does not answer, the
hub here stays off until you try again or confirm that the server is gone.

!!! warning "The hub works in one place"
    Two hubs with the same servers erase the keys of each other. The app takes care of that itself, and you should not turn
    the old hub on by hand.

## A copy of the hub on a server {#copy}

The hub lives on a server, and its copy can lie on the computer: if the server is lost, the hub comes back from it.

1. In "Settings" → "Move and copy" turn on **"Keep a copy of the hub here"** and enter your password of the panel. If the app
   on this computer has installed the hub, the copy is on already.
2. A copy is saved once a day, while the app is open. The last 14 are kept.
3. The server is lost? Press **"Bring it back from a copy"**, choose the day and enter the recovery key. The hub works on this
   computer then, or on a new server.

A `.vhb` file that you have downloaded from [the panel](../admin/backups.md) will do too. What has changed after the copy has
to be done again.

## Where the data is {#files}

| System | Folder |
|---|---|
| Windows | `%LOCALAPPDATA%\VPN Hub\Hub` |
| macOS | `~/Library/Application Support/VPN Hub/Hub` |
| Linux | `~/.local/share/vpn-hub/hub` |

The copies of hubs on servers are next to it, in the folder `Copies`. Only the recovery key opens them.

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
$ vpnhub home move 203.0.113.7
$ vpnhub copies on
```

More in [Terminal](../member/terminal.md#home).
