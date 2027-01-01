import 'dart:convert';
import 'dart:ffi' show Abi;
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import 'native.dart';
import 'web.dart';

const _files = String.fromEnvironment(
  'FILES', // for the trial on a phone
  defaultValue: 'https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest',
);
final looksForUpdates = !onIPhone && (kReleaseMode || const bool.hasEnvironment('FILES'));

final _file = switch (Platform.operatingSystem) {
  'windows' => 'vpn-hub-setup.exe',
  'macos' => 'vpn-hub.pkg',
  'linux' => linuxFile(arm: Abi.current() == Abi.linuxArm64, kind: _packageKind()),
  _ => 'vpn-hub.apk',
};

/// The names are the same as in core/desktop/update.go.
String linuxFile({required bool arm, required String kind}) =>
    'vpn-hub${arm ? '-arm64' : ''}.${kind.trim() == 'rpm' ? 'rpm' : 'deb'}';

/// Written by tool/build_linux.sh. The packages before it were all .deb.
String _packageKind() {
  try {
    return File('/opt/vpn-hub/package').readAsStringSync();
  } on FileSystemException {
    return 'deb';
  }
}

/// A version offered for download, such as "0.2.0", and where its file is.
typedef Offer = ({String version, String page});

List<String> _places(String? hub) => [_files, if (hub != null) '$hub/api/v1/client/files'];

/// Where the file of this system is.
List<String> updateFiles(String? hub) => [for (final from in _places(hub)) '$from/$_file'];

/// Asks GitHub, and where it does not open, the hub that the person uses: a hub since 0.19 hands out the same
/// files. Null when nobody answers. Nothing about the person is sent.
Future<Offer?> latestVersion(String? hub) async {
  if (onComputer) {
    try {
      return (version: await Native.offer() ?? '', page: '$_files/$_file');
    } on PlatformException catch (e) {
      debugPrint('update: $e');
      return null;
    }
  }
  for (final from in _places(hub)) {
    try {
      final (:code, :text) = await web('GET', '$from/app.json', follow: from == _files);
      if (code != 200) continue;
      final version = (jsonDecode(text) as Map<String, dynamic>)[Platform.operatingSystem];
      return version is String ? (version: version, page: '$from/$_file') : null;
    } catch (e) {
      debugPrint('update: $e');
    }
  }
  return null;
}

/// Opens the window again after the installer has replaced it. A small script of the system waits for that: this
/// program ends, and the service does not see the desktop of the person. A [hidden] one comes back as the icon
/// next to the clock.
Future<void> openAfterUpdate({bool hidden = false}) async {
  final me = Platform.resolvedExecutable;
  if (Platform.isWindows) {
    // It must hold this program before the installer ends it: Windows soon gives the number of an ended program to
    // another one, and the script would wait for that. By the end of this program the installer is running.
    final wait =
        "\$me = Get-Process -Id $pid; [void]\$me.Handle; [Console]::Out.WriteLine('ready'); "
        'if (-not \$me.WaitForExit(240000)) { exit }; '
        "while (Get-Process 'vpn-hub-setup*' -ErrorAction SilentlyContinue) { Start-Sleep 1 }; Start-Sleep 1; ";
    // in the mode "detached" PowerShell gets no console and never starts; this one outlives the program too
    final script = await Process.start('powershell.exe', [
      '-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', //
      "${wait}Start-Process '${me.replaceAll("'", "''")}'${hidden ? ' -ArgumentList --tray' : ''}",
    ]);
    try {
      await script.stdout.first.timeout(const Duration(seconds: 30));
    } catch (e) {
      debugPrint('update: $e'); // the new version matters more than its window
    }
    return;
  }
  // An installer never writes into the old file, it puts a new one in its place. On openSUSE it leaves a file that has
  // not changed, as this program often has not: the service has the version inside and is another one every time.
  final changes = Platform.isLinux ? '${File(me).parent.path}/vpnhub-service' : me;
  // Which file it is must be known before the installer starts. Once a Mac was so busy that the script first looked
  // after the new file was there, and the window came back only after four minutes.
  final old = (await Process.run('/bin/sh', ['-c', r'ls -di "$1"', me, changes])).stdout as String;
  const wait =
      r'v() { ls -di "$1" 2>/dev/null; }; old=$2; i=0; '
      r'while [ $i -lt 240 ]; do sleep 1; i=$((i+1)); new=$(v "$1"); '
      r'[ -n "$new" ] && [ "${new%% *}" != "${old%% *}" ] && break; done; sleep 5; ';
  final open = Platform.isMacOS
      ? 'open "/Applications/VPN Hub.app"${hidden ? ' --args --tray' : ''}'
      : 'exec "\$0"${hidden ? ' --tray' : ''}';
  await Process.start('/bin/sh', ['-c', '$wait$open', me, changes, old], mode: ProcessStartMode.detached);
}

bool isNewer(String? offered, String current) {
  List<int>? parts(String? text) {
    final numbers = [for (final part in (text ?? '').split('.')) int.tryParse(part)];
    return numbers.length != 3 || numbers.contains(null) ? null : numbers.cast<int>();
  }

  final a = parts(offered), b = parts(current);
  if (a == null || b == null) return false;
  for (var i = 0; i < 3; i++) {
    if (a[i] != b[i]) return a[i] > b[i];
  }
  return false;
}
