import 'dart:convert';

import 'package:flutter/services.dart';

/// Everything that only the operating system can do. The other side is MainActivity.kt.
class Native {
  static const _channel = MethodChannel('vpnhub');

  static void onLink(void Function(String link) handler) {
    _channel.setMethodCallHandler((call) async {
      if (call.method == 'link') handler(call.arguments as String);
    });
  }

  static Future<String?> firstLink() => _channel.invokeMethod('link');
  static Future<Map<String, String>> device() async => (await _channel.invokeMapMethod<String, String>('device'))!;

  static Future<String?> read(String name) => _channel.invokeMethod('read', name);
  static Future<void> save(String state) => _channel.invokeMethod('save', state);
  static Future<void> forget(String hubId) => _channel.invokeMethod('forget', hubId);

  /// 'updated', 'same', 'revoked' or 'offline'.
  static Future<String> refresh(String hubId) async => (await _channel.invokeMethod<String>('refresh', hubId))!;

  /// False when the person did not allow the VPN.
  static Future<bool> start() async => await _channel.invokeMethod<bool>('start') ?? false;
  static Future<void> stop() => _channel.invokeMethod('stop');
  static Future<void> restart() => _channel.invokeMethod('restart');
  static Future<Map<String, dynamic>> status() async =>
      jsonDecode((await _channel.invokeMethod<String>('status'))!) as Map<String, dynamic>;

  /// Loads 64 KB through one connection: {"ms": 120} or {"error": "connect" | "frozen"}.
  static Future<Map<String, dynamic>> probe(String hubId, String name) async {
    try {
      final text = await _channel.invokeMethod<String>('probe', {'hub': hubId, 'name': name});
      return jsonDecode(text!) as Map<String, dynamic>;
    } on PlatformException {
      return const {'error': 'connect'};
    }
  }

  /// The clean form of what was typed, or null when it is not a site.
  static Future<String?> site(String text) => _channel.invokeMethod('site', text);
  static Future<String?> dns(String text) => _channel.invokeMethod('dns', text);

  static Future<List<({String id, String name})>> apps() async => [
    for (final app in (await _channel.invokeListMethod<Map>('apps'))!)
      (id: app['id'] as String, name: app['name'] as String),
  ];
  static Future<Uint8List?> icon(String id) => _channel.invokeMethod('icon', id);

  static Future<void> openVpnSettings() => _channel.invokeMethod('alwaysOn');
  static Future<void> openUrl(String url) => _channel.invokeMethod('url', url);
  static Future<bool> exportFile(String text) async => await _channel.invokeMethod<bool>('exportFile', text) ?? false;
  static Future<String?> importFile() => _channel.invokeMethod('importFile');
}
