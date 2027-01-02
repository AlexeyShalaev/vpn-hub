# How the files are signed

A signature shows who has built a file and whether somebody has replaced it on the way. This page tells what is signed in
VPN Hub now and who is responsible for it.

## What is signed now

| File | Signature | What you see |
|---|---|---|
| Updates on all systems | The key of the author of the app, Ed25519. The app installs no other files | Nothing: the check runs by itself |
| Android, `vpn-hub.apk` | The key of the author of the app. Android does not install a file with another key over it | A question about installing from outside the store |
| Windows, `vpn-hub-setup.exe` | No signature that Windows knows yet | “Unrecognized app”, [what to press](../member/app.md#download) |
| macOS, `vpn-hub.pkg` | No signature of Apple: it costs money | A warning, [what to press](../member/app.md#download) |
| Linux, `.deb` and `.rpm` | The package itself is not signed | openSUSE asks you to allow such a package |

## Check a file yourself {#check}

The [release page](https://github.com/AlexeyShalaev/vpn-hub/releases/tag/app-latest) shows the SHA-256 sum next to every file.
Compare it with the sum of the file that you have loaded. On Windows open PowerShell:

```powershell
Get-FileHash .\vpn-hub-setup.exe
```

On Linux the command is `sha256sum vpn-hub.deb`. On a Mac open the Terminal:

```bash
shasum -a 256 vpn-hub.pkg
```

## Code signing policy {#policy}

For Windows we want to get the free signature of the SignPath Foundation, which helps open source projects. Until then the
files for Windows come without it. Once we have it, these rules apply:

- Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).
  Windows will show SignPath Foundation as the publisher in the properties of the file.
- Only programs built from the [open code of the project](https://github.com/AlexeyShalaev/vpn-hub) in GitHub Actions are signed.
  Libraries of others inside keep the signatures of their authors.
- A person approves every release before it is signed.

Who is responsible for what:

- Committer and reviewer: [Alexey Shalaev](https://github.com/AlexeyShalaev). Changes by others get into the code only after a review.
- Approver of signed releases: [Alexey Shalaev](https://github.com/AlexeyShalaev).

What the app sends and where is described in [“What leaves your device”](privacy.md).

## If something is wrong

Does a file not match its sum, or has somebody else signed it? Do not run it and
[tell us](https://github.com/AlexeyShalaev/vpn-hub/security/policy).
