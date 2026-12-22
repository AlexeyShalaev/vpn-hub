import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';

const _files = 'https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest';

/// Where the latest app for this device is. The address is written here, so nobody can send a person to
/// another file.
final downloadPage = Platform.isWindows ? '$_files/vpn-hub-setup.exe' : '$_files/vpn-hub.apk';

/// The version offered for download, such as "0.2.0", or null when it cannot be learned. Nothing about the
/// person or the hub is sent.
Future<String?> latestVersion() async {
  final client = HttpClient()..connectionTimeout = const Duration(seconds: 10);
  try {
    final request = await client.getUrl(Uri.parse('$_files/app.json'));
    final response = await request.close().timeout(const Duration(seconds: 20));
    if (response.statusCode != 200) return null;
    final text = await response.transform(utf8.decoder).join().timeout(const Duration(seconds: 20));
    final version = (jsonDecode(text) as Map<String, dynamic>)[Platform.operatingSystem];
    return version is String ? version : null;
  } catch (e) {
    debugPrint('update: $e');
    return null;
  } finally {
    client.close(force: true);
  }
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
