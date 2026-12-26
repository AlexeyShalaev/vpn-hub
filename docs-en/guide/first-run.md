# First start and signing in

![The sign-in screen of the panel](../assets/screenshots/login.png)

This page describes the first visit to a panel that is already running. If the panel is not up yet, start with the
section [Installation](../deploy/index.md).

## Initial setup

When the panel opens on an **empty database** and no administrator is set with environment variables, it shows **Initial
setup** instead of the sign-in screen. There are two ways to go:

- **New installation**: create an administrator from scratch;
- **From backup**: restore the system from a backup made earlier.

### New installation

Fill in the form of the administrator:

- **Name**: how others see you in the panel.
- **Phone**: this is also your login.
- **Password**: at least 8 characters, and once more to check it.
- **Recovery master key**: at least 8 characters (only if it is not set through the environment, see below).

If the master key field is shown, be sure to **save the key with the button "Download key (.txt)"** and tick "I've saved
the recovery key somewhere safe". Without the tick you cannot press the button that creates the administrator. Then press
**"Create administrator"**: you are signed in at once and land in the section **System**.

!!! danger "The master key cannot be recovered"
    The master key encrypts the SSH access to your servers and your backups. If you lose it, you can neither decrypt the
    secrets of the servers (for example, when you move to another host) nor restore from a backup. The panel **does not
    show** the key again, and if the instance is lost, there is nowhere to get it from. Keep a copy apart from the server.
    More about it: [Master key](../admin/backups.md#master-key).

### From backup {#restore}

If you are moving an instance or restoring it after a failure:

1. Switch to the tab **"From backup"**.
2. Choose the backup file (`.vhb`).
3. Enter the **encryption key**: the same master key that the backup was made with.
4. Press **"Restore system"**.

After that, sign in with an account from the restored backup. More about the format and about making copies:
[Backups](../admin/backups.md).

## Master key in an environment variable

If the variable `VPNHUB_MASTER_KEY` was set when the panel was installed, the form has no master key field: the panel says
that the key is already set. In this case you do not have to enter or download it on the setup screen, it is taken from
the environment. You can manage the key later in the section
[Backups and the master key](../admin/backups.md#master-key).

## Signing in

On the sign-in screen, enter your **phone** and **password**. After that:

- an owner lands in **Overview**,
- a member lands in **My VPN**.

If you have added a passkey in your [profile](../help/profile.md#passkeys), you can press **"Sign in with a passkey"**
instead of using the phone and password, or pick the passkey from the suggestions of the phone field.

!!! note "Too many attempts"
    The sign-in is protected against guessing: after several failed attempts in a row the panel asks you to wait for a
    while. Just try again a little later.

## Registering a new account

If the panel lets people register by themselves, the sign-in screen has **"Create account"**. Enter your name, phone and
password (at least 8 characters).

What happens next depends on whether an invitation is waiting for you:

- **You were invited to a group** (you register from an invitation link): you can sign in at once, and you get the access
  of a member automatically.
- **There is no invitation**: the account is created with the status "Pending", and you can sign in only after an
  [administrator](../admin/users.md) approves it.

!!! tip "The easiest way for a member"
    A member usually does not have to register beforehand. It is enough to open the
    [invitation link](../member/join.md): registering and signing in happen right on the screen where you join the group.

## Changing the password and signing out

The password, active sessions and signing out are described in the section
[Profile and security](../help/profile.md).
