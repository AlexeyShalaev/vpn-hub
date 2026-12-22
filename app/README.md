# VPN Hub app

One switch for all servers of your hubs. The person connects the app to a hub once, by a QR code, a link or an
address, and servers and keys then appear by themselves. Android is ready first; computers and iOS come later.

- **Several hubs** in one app, each with its own token, keys and settings.
- **Automatic choice**: if a protocol or a server stops answering, the app moves to the next one.
- **Past the VPN**: sites, apps, ready-made lists of Russian banks and government sites, and the list of the hub.
- **Works without the hub**: the last profile is stored on the phone, encrypted with a key from the Android Keystore.
- **No leaks**: DNS goes through the VPN, IPv6 is refused, and the core opens no local ports.

## Parts

| Folder | What it is |
|---|---|
| `core/` | Go library around [mihomo](https://github.com/MetaCubeX/mihomo). Turns the profile of a hub and the settings of a person into a config, and runs it |
| `android/` | Kotlin: the VPN service, the tile, encrypted storage, refreshing the profile |
| `lib/` | Flutter: the screens |

The API of the hub is in `backend/src/vpnhub/api/routers/client.py`.

## Build

Needs Flutter, Go, JDK 17, and the Android SDK with an NDK (`ANDROID_HOME`, `ANDROID_NDK_HOME`).

```sh
./tool/build_core.sh                                         # build/core.aar
flutter build apk --release --target-platform android-arm64  # build/app/outputs/flutter-apk/app-release.apk
```

Without `android/key.properties` a release build is signed with the debug key. Android updates an app only when the
key stays the same, so such a build cannot replace the published one.

```sh
(cd core && go vet . && go test -tags cmfa,with_gvisor,no_easytier,no_tailscale,no_zerotier .)
flutter analyze && flutter test
```

Debug and profile builds also accept `http://` addresses, so a hub on your computer is reachable from the emulator as
`http://10.0.2.2:8000`.

## Licence

[GPL-3.0](LICENSE), because the core is GPL-3.0. The rest of the repository stays under Apache-2.0.
