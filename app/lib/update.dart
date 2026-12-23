import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';

import 'web.dart';

const _files = 'https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest';
final _file = switch (Platform.operatingSystem) {
  'windows' => 'vpn-hub-setup.exe',
  'macos' => 'vpn-hub.pkg',
  'linux' => 'vpn-hub.deb',
  _ => 'vpn-hub.apk',
};

/// A version offered for download, such as "0.2.0", and where its file is.
typedef Offer = ({String version, String page});

/// Asks GitHub, and where it does not open, the hub that the person uses: a hub since 0.19 hands out the same
/// files. Null when nobody answers. Nothing about the person is sent.
Future<Offer?> latestVersion(String? hub) async {
  for (final from in [_files, if (hub != null) '$hub/api/v1/client/files']) {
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
