import 'dart:convert';
import 'dart:io';

import 'package:file_selector_platform_interface/file_selector_platform_interface.dart';
import 'package:flutter/services.dart';

import 'bridge.dart';

/// A computer has a service for the VPN, a phone has it inside the app.
bool onComputer = Platform.isWindows;

/// Everything that only the operating system can do. The other side is MainActivity.kt on Android and
/// core/desktop on a computer.
class Native {
  static const _channel = MethodChannel('vpnhub');
  static final _bridge = Bridge();

  static Future<T?> _call<T>(String method, [Object? args]) async =>
      onComputer ? await _bridge.call(method, args) as T? : await _channel.invokeMethod<T>(method, args);

  static void onLink(void Function(String link) handler) {
    _channel.setMethodCallHandler((call) async {
      if (call.method == 'link') handler(call.arguments as String);
    });
  }

  /// The link that opened the app. A computer passes it in the command line, see main().
  static String? startLink;
  static Future<String?> firstLink() async => onComputer ? startLink : await _call('link');

  static Future<Map<String, String>> device() async => (await _call<Map>('device'))!.cast<String, String>();

  static Future<String?> read(String name) => _call('read', name);
  static Future<void> save(String state) => _call('save', state);
  static Future<void> forget(String hubId) => _call('forget', hubId);

  /// 'updated', 'same', 'revoked' or 'offline'.
  static Future<String> refresh(String hubId) async => (await _call<String>('refresh', hubId))!;

  /// False when the person did not allow the VPN.
  static Future<bool> start() async => await _call<bool>('start') ?? false;
  static Future<void> stop() => _call('stop');
  static Future<void> restart() => _call('restart');
  static Future<Map<String, dynamic>> status() async =>
      jsonDecode((await _call<String>('status'))!) as Map<String, dynamic>;

  /// Loads 64 KB through one connection: {"ms": 120} or {"error": "connect" | "frozen"}.
  static Future<Map<String, dynamic>> probe(String hubId, String name) async {
    try {
      final text = await _call<String>('probe', {'hub': hubId, 'name': name});
      return jsonDecode(text!) as Map<String, dynamic>;
    } on PlatformException {
      return const {'error': 'connect'};
    }
  }

  /// The clean form of what was typed, or null when it is not a site.
  static Future<String?> site(String text) => _call('site', text);
  static Future<String?> dns(String text) => _call('dns', text);

  static Future<List<({String id, String name})>> apps() async => [
    for (final app in ((await _call<List>('apps')) ?? const []).cast<Map>())
      (id: app['id'] as String, name: app['name'] as String),
  ];
  static Future<Uint8List?> icon(String id) async => switch (await _call<Object>('icon', id)) {
    final String text => base64Decode(text),
    final Uint8List bytes => bytes,
    _ => null,
  };

  static Future<void> openVpnSettings() => _call('alwaysOn');
  static Future<void> openUrl(String url) => _call('url', url);

  static Future<bool> exportFile(String text) async {
    if (!onComputer) return await _call<bool>('exportFile', text) ?? false;
    final place = await FileSelectorPlatform.instance.getSaveLocation(
      options: const SaveDialogOptions(suggestedName: 'vpn-hub-sites.txt'),
    );
    if (place == null) return false;
    await File(place.path).writeAsString(text);
    return true;
  }

  static Future<String?> importFile() async {
    if (!onComputer) return _call('importFile');
    final file = await FileSelectorPlatform.instance.openFile();
    if (file == null || await file.length() > 4 << 20) return null;
    return utf8.decode(await file.readAsBytes(), allowMalformed: true);
  }
}
