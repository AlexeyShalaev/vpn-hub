# VPN Hub app

One switch for all servers of your hubs. The person connects the app to a hub once, by a QR code, a link or an
address, and servers and keys then appear by themselves. It runs on Android, Windows, macOS and Linux;
the one for the iPhone is written and waits for an account of Apple, see [ios/README.md](ios/README.md).

- **Several hubs** in one app, each with its own token, keys and settings.
- **Automatic choice**: if a protocol or a server stops answering, the app moves to the next one, in about seven seconds
  while something is loading (`core/failover.go`). The person decides which cities it uses and in what order, and the
  same for the protocols of each server. A protocol that is turned off is never used, even when nothing else answers.
- **A blocked server**: the app tells its hub which servers of that hub answer, a few numbers in a header of the usual
  refresh (`core/reach.go`, header `X-Reach`), and only if the person has not switched it off. The hub decides by several
  devices, the automatic choice takes such a server last, and a new address of a server arrives with the profile.
- **Settings that work here**: when no connection works with its usual settings, the app tries a few others, slowly and one
  at a time (`core/variants.go`, `core/pick.go`), and remembers for this network what has helped (`core/picked.go`). The
  hub hears the id of it with the same header, and the other devices try it first in the same kind of network.
- **What goes where** (`lib/screens/routes.dart`): one list of sites, services and programs, each of them in the VPN, direct,
  by itself or through a city of its own (`core/ways.go`), and one line for everything else. Russian sites and (on Android)
  Russian apps go direct from the first start, and so does the list of the hub. See `core/lists/README.md`.
- **An AI assistant** (computers only, `core/cli/plan.go`, `mcp.go`, `assistants.go`, `lib/screens/ai.dart`): it sees everything in
  one answer without keys and addresses, proposes a plan of ordinary commands, and the person sees what changes. The command
  line does it all, the window asks it through the helper.
- **Ads and fraud**: names from two lists are refused on the device itself, and the person can let a name through. The hub
  loads the lists once a day (`backend/src/vpnhub/infra/blocklists.py`), the app takes a new one without a new start of the
  VPN (`core/guard.go`). A hub without lists leaves only the list of ads inside the app.
- **Traffic of services**: how much every service has taken in 30 days (`core/usage.go`, `core/services.go`; off until the
  person turns it on, and the numbers stay on the device), and its way: in the VPN, direct, or by itself, which means
  direct wherever it opens without the VPN (`core/past.go`, `core/needs.go`). The app advises on the largest one, once a
  week at most (`lib/needs.dart`). The hub keeps the choice, encrypted, for all devices of the person (`lib/shared.dart`,
  `backend/src/vpnhub/services/route_choices.py`). The sites open now are there too; a tap changes the way of a site.
- **Works while the hub is away**: the last profile is stored on the device, encrypted with a key that the system keeps.
- **Works with no hub at all** (not on the iPhone): the person's own keys, files and subscriptions are the servers, with the
  same automatic choice. Everything treats them as a place with the id `own` (`core/alone.go`, `AppModel.alone`), which
  exists only while no hub is connected.
- **Television**: the same APK on Android TV. The television shows a code, a phone takes it to the page of the hub and
  hands the answer over the home network, sealed with the key from the code (`lib/tv.dart`), or the television fetches it
  from the hub (`POST /api/v1/client/pair/waiting`). `lib/remote.dart` makes every screen work with arrows, OK and Back.
- **No leaks**: DNS goes through the VPN, IPv6 is refused, and the core opens no local ports.

## Parts

| Folder | What it is |
|---|---|
| `core/` | Go library around [mihomo](https://github.com/MetaCubeX/mihomo). Turns the profile of a hub and the settings of a person into a config, and runs it |
| `android/` | Kotlin: the VPN service, the tile, encrypted storage, refreshing the profile |
| `core/desktop/` | Go: the same for a computer, as a system service (`core/cmd/vpnhub-service`). The window talks to it through a named pipe on Windows and a socket elsewhere |
| `core/cli/` | Go: `vpnhub`, the command for a terminal (`core/cmd/vpnhub`). It asks the same service as the window, through `core/desktop/client`, and keeps nothing itself. The window learns of its changes by a revision in the status |
| `core/hub/` | Go: the saved hubs and choices, refreshing the profile. Computers and the iPhone share it |
| `core/iphone/`, `ios/` | Go and Swift: the VPN extension, as many connections as fit into its memory |
| `windows/` | C++: the window and the icon next to the clock; `setup.iss` is the installer |
| `macos/` | Swift: the window and the icon in the menu bar; `Widget/` is the widget for the desktop; `setup/` is the installer |
| `linux/` | C++: the window and the icon in the panel; `setup/` is the package |
| `lib/` | Flutter: the screens |

The API of the hub is in `backend/src/vpnhub/api/routers/client.py`.

## Build

Needs Flutter, Go, JDK 17, and the Android SDK with an NDK (`ANDROID_HOME`, `ANDROID_NDK_HOME`).

```sh
./tool/build_core.sh                                         # build/core.aar
flutter build apk --release --target-platform android-arm64,android-arm  # build/app/outputs/flutter-apk/app-release.apk
```

Without `android/key.properties` a release build is signed with the debug key. Android updates an app only when the
key stays the same, so such a build cannot replace the published one.

```sh
(cd core && go vet ./... && go test -tags with_gvisor,no_easytier,no_tailscale,no_zerotier ./...)
flutter analyze && flutter test
```

Computers may have another VPN on at the same time. `core/beside.go` leaves it its networks, its names and its own
connection; the trials check this with a second WireGuard. The names of VPN programs are listed there.

"No internet without the VPN" is a switch for computers. `core/desktop/lock.go` decides when the internet is closed,
`core/lock.go` who gets through, `core/lock_<system>.go` how: filters of Windows, pf on a Mac, nftables on Linux. The rules
outlive the service, so `vpnhub-service open` and every uninstaller must remove them. The trial (`lock_test.go`) watches
the network card like the provider does.

`core/reach.go` remembers what the failover has seen anyway and probes nothing for the report. A silence counts only while
another server or an ordinary site answers. It is told before the usual hour when it has lasted ten minutes, or when the
server is back. The hub is asked for a new address as soon as no server answers, then at growing intervals up to five minutes; if it does not
answer either, `core/fetch.go` asks it through a server that is not in use.

Where the internet works and no connection does, `core/pick.go` tries the values of `core/variants.go`: another browser
with ML-KEM for Xray, other first packets for AmneziaWG. Nothing on the server has to know them. A filter counts what it
stops, so there is one try at a time, 30 seconds apart for an address and 130 after a freeze, and what has failed rests for
hours. Only 64 KB loaded is a success, and the usual settings always win. `core/picked.go` keeps what has worked for each
network, known by its router, DNS servers or operator: a phone gives the name of a Wi-Fi network only with a permission for
the location. A closed address and a list of permitted sites stay closed. `BENCH=pick` in `quiet_test.go` shows how long it
takes with the real pauses.

A pause turns the VPN off until a moment and brings it back without the window: `core/desktop/pause.go` in the service,
`Pause.kt` on Android, where the service stays in the foreground meanwhile. `--dart-define=PAUSE=45` makes every pause of
an Android build last 45 seconds, for the trial.

A computer has one VPN for everybody who uses it: any account on it can turn the VPN on and off and read its settings,
keys included. On a computer shared with people you do not trust, do not connect a hub.

The installer for Windows is built on Windows, in Git Bash, with Visual Studio and Inno Setup 6:
`./tool/build_windows.sh`. `.github/workflows/app-windows.yml` does the same for every change, installs the result and
tries it: the VPN itself, splitting by programs and sites, a silent server, a crash, an update, removal.

The installer for macOS is built on a Mac with Xcode: `./tool/build_macos.sh`. `.github/workflows/app-macos.yml` builds and
tries it in the same way. Both installers are not signed, so the systems warn about them once.

The widget of macOS (`macos/Widget`, macOS 14 and newer) is a project of its own for Xcode, and `build_macos.sh` puts it
into the app. WidgetKit takes an extension that is only signed ad hoc, as long as it is in a sandbox. The sandbox is
open for one socket, `/var/run/vpnhub-widget.sock`, where the service tells what the widget draws and takes only "on",
"off", "pause" and a city (`core/desktop/widget_darwin.go`): no choices, keys or sites. App groups would need a team of
Apple, and without one macOS asks the person about them. The app asks macOS to draw the widget again after a change.

The packages for Linux need systemd: a `.deb` for Debian, Ubuntu and similar systems, a `.rpm` for Fedora and openSUSE.
`./tool/build_linux.sh` makes both for the processor it runs on, x64 or ARM64. `.github/workflows/app-linux.yml` tries the
`.deb` on Ubuntu, and the `.rpm` in Fedora on a virtual computer and in containers of Fedora for ARM64 and openSUSE. The
file `/opt/vpn-hub/package` tells the service which of them brings its next version. The list of programs there leaves out Flatpak, AppImage and scripts, because a running
one cannot be told from the others. The icon needs a panel that shows such icons; GNOME has them in Ubuntu, elsewhere with
the extension AppIndicator. Without it the cross closes the window, and the VPN goes on.

`.github/workflows/app-android.yml` goes the way of a person on an emulated phone, with the same VPN server and hub inside
the test (`core/desktop/trial`). The published APK is built by hand, because the signing key is not on GitHub.

`./tool/publish.sh` replaces the files that people download, and signs the installers for computers. The service of the
app installs a new version itself, but only with this signature (`core/desktop/update.go`). The key is not on GitHub
either.

Debug and profile builds also accept `http://` addresses, so a hub on your computer is reachable from the emulator as
`http://10.0.2.2:8000`.

## Licence

[GPL-3.0](LICENSE), because the core is GPL-3.0. The rest of the repository stays under Apache-2.0.
