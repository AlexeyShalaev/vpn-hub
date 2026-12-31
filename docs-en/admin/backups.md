# Backups and the master key

Backups protect you from losing data, and the master key encrypts them. The administrator sets up both
in the **System** section, in the **"Database backups"** block.

## What a backup is

A backup is a **logical snapshot of the database**: the panel itself exports the rows of all its tables (together with
the schema version), compresses them and encrypts them with a key (AES-256-GCM) into a `.vhb` file. This is **not** `pg_dump`.
The panel owns its schema, so a backup **does not depend on the PostgreSQL version** and
can be restored on any of them. The file holds the whole model: users, servers (with encrypted
SSH credentials), groups, access rights, devices and configs.
The cache of provider plans and the load charts of the panel itself are not included, and restoring does not change them.

!!! warning "Backups are on the container's volume"
    The backup files are stored on the volume of the panel's container. If the volume is lost together with the host, so are
    the backups. Set up a **copy of the volume to external storage** (or download important backups with the button
    below). Then a backup really will save you when the server fails.

## Creating backups

- **"Create backup"**: make a backup right now (manual).
- **Automatic backup**: a schedule, "Off", "Daily", "Weekly" or "Monthly".

Finished backups are listed with their date, size and type. Each one has **download** and
**delete** buttons.

## Restoring from a backup

There are two ways to restore.

### Import into a running instance

In the backups block press **"Import"**, choose a `.vhb` file and enter the **master key the
backup was made with**. Confirm:

> The current data will be replaced with the backup's contents. Only another backup can bring it back.

A backup of the same or an earlier version will do: the hub brings it up to its own by itself. It does not take a backup of a
later version, so update the hub first. Does the hub have a master key of its own? It stays, and the credentials of the
servers from the backup are closed with it.

### During the first setup

If you are deploying the instance from scratch (an empty database), you can restore right on the
[first setup](../guide/first-run.md#restore) screen, on the "From backup" tab.

!!! danger "You need the same key to restore"
    A backup is encrypted with the master key. You can restore it on another host (or after a reset)
    **only with the same key** it was made with. Without the key the file is useless.

## The hub has moved {#moved}

The VPN Hub app can take the hub to the computer of the administrator. Then **"The hub has moved"** appears here: the panel
opens and shows everything as it was, but changes nothing and does not enter the servers. The VPN works, and the apps of
your family still take their settings from here.

The app brings the hub back too, with everything that has changed on the computer. If that computer is gone, press **"Manage
from here again"**: this place then has what it had before the move.

!!! warning "The hub works in one place"
    Do not run both at once. Two hubs that change one server erase the keys of each other.

## Copies on computers {#computers}

The app on the computer of an administrator can take a copy of the hub once a day. To allow this, the app asks for the
password of the panel once. The backups block lists such computers, and you can turn them off there. Without the master key
a copy cannot be opened.

## Master key {#master-key}

The master key is the central secret of the instance. It encrypts:

- the **SSH credentials of the servers** (passwords and keys);
- the **backups** of the database.

### Key status

The master key is **required** and is set once, with an environment variable or on the
[first setup](../guide/first-run.md) screen. There is no separate "working default value" for the
key: on an `https` address the panel **does not start** with the insecure built-in key. The backups
block shows where the key comes from:

| Status | Meaning |
|---|---|
| **from env** | The key is set with the environment variable `VPNHUB_MASTER_KEY` and cannot be changed in the panel |
| **set** | The key was set at the first start and is stored in the database; you change it with the button below |
| **not set** | The master key was never set: you cannot create backups, and on a fresh instance the secrets stay under the built-in key from the repository. This is not a normal state (on `https` the panel does not start with the built-in key). Set a key immediately |

### Set or change the key {#set-key}

If the key did not come from the environment, there is a **"Set"** / **"Change"** button next to it:

1. Enter a key (at least 8 characters).
2. Be sure to **download it** with the "Download key (.txt)" button and keep it away from the server.
3. Save.

!!! note "What happens when you change the key"
    The secrets of the servers are encrypted again with the new key. But **old backups stay under the previous
    key**. To be able to restore them later, keep the old key too.

### If the key is lost

The panel never shows the master key again in the interface, and if you lose the instance itself (the database and the environment),
there is nowhere to get it from. Then you can neither restore from a backup nor decrypt the SSH credentials
of the servers (for example, when moving). So:

- set a strong key right at the [first start](../guide/first-run.md);
- keep a copy of it in a safe place, away from the instance;
- when you change the key, also keep the previous one for as long as you have backups made with it.
