# VPN Hub on an iPhone

The app, and an extension that holds the VPN. Both have the core from `core/iphone` and share one folder.

| Part | What it does |
| --- | --- |
| `Runner/Bridge.swift` | answers `lib/native.dart`, takes the `vpnhub://` links |
| `Runner/Vpn.swift` | the switch; passes questions to the extension while the VPN is on |
| `Tunnel/PacketTunnelProvider.swift` | the extension: makes the VPN interface and starts the core |
| `Shared/Shared.swift` | the shared folder and the way to call the core |
| `RunnerUITests` | the trial in a simulator |

Build on a Mac with Xcode: `tool/build_core_ios.sh`, then `flutter build ios --no-codesign`. `app-ios.yml` does the same,
tries the app in simulators of iOS 18, 26 and 27, and runs what the extension runs on the Mac itself, because a simulator
has no VPN.

## What only a real iPhone can tell

- whether the extension stays below about 50 MB; the report of the app ends with the least memory that was left;
- the question about adding a VPN, the return of the VPN after a restart, sleep, Wi-Fi and mobile data;
- the camera, and whether the DNS servers of the network can be read (`core/iphone/system.go`, private function of Apple).

Xray XHTTP is switched off here: it takes 60 to 150 MB (`core/iphone/fit.go`). Three connections are loaded at a time.

## What the account of Apple is needed for

Without a paid account the extension cannot be signed. The app goes to people as an Ad Hoc build, not through the App Store.

1. Identifiers `io.github.alexeyshalaev.vpnhub` and `io.github.alexeyshalaev.vpnhub.tunnel`, both with Network Extensions and
   App Groups, and the group `group.io.github.alexeyshalaev.vpnhub`.
2. An Apple Distribution certificate, kept like the other keys outside of the repository.
3. The UDID of every iPhone. A page of the hub can learn it with a temporary profile, without a computer. Up to 100 iPhones in a
   year of the membership.
4. Two Ad Hoc profiles, one for each identifier, with these iPhones. They are made again for every new iPhone.
5. A signed build: `flutter build ipa --export-options-plist=…` with the method `release-testing`. It works until the profile ends,
   up to a year.
6. The IPA holds the UDIDs of all iPhones, so it never goes to GitHub. The hub has to hand it out itself, to people who are signed
   in, together with the manifest for `itms-services://`. iOS installs only from an address with a valid certificate.
