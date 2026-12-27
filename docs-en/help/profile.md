# Profile and security

![Profile: your details, sessions and security](../assets/screenshots/profile.png)

Everybody has a **Profile** section; it opens when you click your name at the bottom of the menu. Here you find the settings
of the panel, your password, passkeys and the list of places where you are signed in.

## Account

At the top are your name and phone number and the **"Log out"** button, which ends this sign-in and takes you back to
the sign-in screen. Below are the settings of the panel and the **Sign-in and security** block.

## Sign-in and security

### Changing the password

Press **"Change password"**, then enter your current password, the new one (at least 8 characters) and the new one again.

!!! warning "Changing the password ends other sessions"
    After you change the password, all sessions except the current one end automatically. This protects
    your account if somebody has got hold of the old password.

### Where you are signed in {#sessions}

The row says how many sign-ins there are and which device you are using now. Press it to open the
list: device, IP and when it was last used. **This device** comes first, then the recent sign-ins.
A long list is not shown whole; **"Show more"** opens the rest.

- The cross button **ends** that particular sign-in.
- **"End other sessions"** closes all sign-ins except this one.

Use this if you signed in on somebody else's device or suspect that your access has leaked.

## Passkeys {#passkeys}

A passkey lets you sign in with your fingerprint, face or device PIN, without a
phone number and password. The key itself is stored in the password manager of the device (iCloud Keychain,
Google Password Manager, Windows Hello, 1Password, Bitwarden and so on); only the public part
gets to the server.

Press the **Passkeys** row to see your keys.

- **"Add passkey"**: the browser asks you to confirm with your fingerprint, face or PIN. The key
  gets a clear name (for example, "iCloud Keychain" or "Chrome · macOS"), and you can
  **rename** it with the pencil button.
- The label **"synced"** means that the key is stored in a cloud password manager and is available
  on your other devices.
- The trash button **removes** the key from the panel: you can no longer sign in with it. The entry stays in the
  password manager, and you can delete it there separately.

Once a passkey is added, press **"Sign in with a passkey"** on the sign-in screen, or simply
put the cursor in the phone field: the browser will offer the saved key itself. The password
keeps working: the passkey does not replace it, it is an addition.

!!! info "Where passkeys work"
    The browser ties a key to the address of the site, so the panel must be opened at exactly the address in
    [`VPNHUB_BASE_URL`](../deploy/configuration.md) and over `https` (the exception is `localhost`). On an IP address
    or another domain the add button is inactive, and a hint with the right address appears
    next to it. If you change the domain of the panel, keys added earlier no longer fit: you need
    to add them again.

## Mode {#mode}

An owner can switch between two modes:

- **Owner**: Overview, Servers, People, Finance, Monitoring, Events.
- **Member**: My VPN, Servers, Apps, Help.

Switching to the member mode shows the panel the way an invited person sees it. This is handy
for getting a config for yourself or checking what your group can use. Your data and rights do not
change, only the set of sections does.

You change the mode right here in the profile. If you do it often, turn on **Mode switch in the
menu**. The setting works on all your devices, and you can then change the mode without opening the profile:

- on a computer, with the **Owner / Member** switch under the logo in the side panel;
- on a phone, with the last button of the bottom navigation. It takes you to the member mode.
  Switch back in the profile: the sections of a member fill the bottom menu.

A member without servers or groups of their own does not see the switch, because there is nothing to choose from. Instead,
the profile has a row **Do you have a server?** that leads to adding the first server, after which the owner mode
appears by itself.

The profile stays on the screen when you switch. From any other section the panel takes you to the main screen
of the chosen mode: **Overview** or **My VPN**. A link
to a section of the other mode, for example to the page of a server, turns on the right mode by itself.

## Settings

- **Theme**: light, dark or the same as the system.
- **Language**: Russian or English.

The theme, the language and the currency of the [Finance](../owner/finance.md) section are kept in your account: what you
choose on one device appears on the others when you open the panel there.
