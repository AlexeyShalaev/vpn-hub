import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'i18n.dart';
import 'model.dart';
import 'pairing.dart';

/// Has a text for the person.
class ApiError implements Exception {
  ApiError(this.message);
  final String message;
}

/// Connecting to a hub and leaving it. Profiles are loaded by the system part, because it also has to do
/// that when this interface is closed (HubApi.kt).
class Api {
  /// The address where the hub answers.
  static Future<String> find(String typed) async {
    final addresses = hubAddresses(typed);
    if (addresses.isEmpty) {
      throw ApiError(tr('Это не похоже на адрес хаба', 'This does not look like a hub address'));
    }
    ApiError? unreachable;
    for (final url in addresses) {
      try {
        final info = await _send('GET', '$url/api/v1/client/info');
        if (info['app'] == 'vpn-hub') return url;
      } on _NotAHub {
        continue;
      } on ApiError catch (e) {
        unreachable ??= e;
      }
    }
    throw unreachable ??
        ApiError(
          tr(
            'По этому адресу нет VPN Hub или он старой версии. Нужна версия 0.18 или новее',
            'There is no VPN Hub at this address, or it is too old. Version 0.18 or newer is needed',
          ),
        );
  }

  static Future<({String user, String device})> preview(Invitation invitation) async {
    final r = await _send('POST', '${invitation.url}/api/v1/client/pair/preview', body: {'code': invitation.code});
    return (user: r['userName'] as String? ?? '', device: r['deviceName'] as String? ?? '');
  }

  static Future<Hub> pair(Invitation invitation, Map<String, String> device, {String user = ''}) =>
      _connect(invitation.url, 'pair', {'code': invitation.code}, device, user);

  static Future<Hub> login(String url, String phone, String password, Map<String, String> device) =>
      _connect(url, 'login', {'phone': phone, 'password': password}, device, '');

  static Future<Hub> _connect(
    String url,
    String method,
    Map<String, String> proof,
    Map<String, String> device,
    String user,
  ) async {
    final r = await _send(
      'POST',
      '$url/api/v1/client/$method',
      body: {
        ...proof,
        'platform': Platform.operatingSystem,
        'name': device['name'],
        'appVersion': device['version'],
        'osVersion': device['os'],
      },
    );
    final token = r['token'];
    if (token is! String) throw _NotAHub();
    return Hub(url: url, name: hostOf(url), user: user, token: token);
  }

  static Future<void> disconnect(Hub hub) => _send('DELETE', '${hub.url}/api/v1/client/device', token: hub.token);

  /// Whether the hub answers at all, for the connection check.
  static Future<bool> answers(String url) async {
    try {
      await _send('GET', '$url/api/v1/client/info');
      return true;
    } catch (_) {
      return false;
    }
  }

  static Future<Map<String, dynamic>> _send(
    String method,
    String url, {
    Map<String, Object?>? body,
    String? token,
  }) async {
    final client = HttpClient()..connectionTimeout = const Duration(seconds: 10);
    try {
      final request = await client.openUrl(method, Uri.parse(url));
      request.followRedirects = false; // a password must not travel to another address
      request.headers
        ..set('Accept', 'application/json')
        ..set('Accept-Language', language)
        ..set('X-Requested-With', 'vpnhub');
      if (token != null) request.headers.set('Authorization', 'Bearer $token');
      if (body != null) {
        request.headers.contentType = ContentType.json;
        request.write(jsonEncode(body));
      }
      final response = await request.close().timeout(const Duration(seconds: 30));
      final text = await response
          .transform(const Utf8Decoder(allowMalformed: true))
          .join()
          .timeout(const Duration(seconds: 30));
      Object? json;
      try {
        json = jsonDecode(text);
      } on FormatException {
        throw _NotAHub();
      }
      if (json is! Map<String, dynamic>) throw _NotAHub();
      if (response.statusCode >= 200 && response.statusCode < 300) return json;
      final message = json['message'];
      if (message is String && message.isNotEmpty) throw ApiError(message);
      throw _NotAHub();
    } on HandshakeException {
      throw ApiError(
        tr(
          'У хаба недействительный сертификат, подключаться опасно',
          'The hub has an invalid certificate, connecting is not safe',
        ),
      );
    } on IOException {
      throw ApiError(
        tr(
          'Хаб не отвечает. Проверьте адрес и интернет',
          'The hub does not answer. Check the address and your internet',
        ),
      );
    } on TimeoutException {
      throw ApiError(tr('Хаб отвечает слишком долго', 'The hub takes too long to answer'));
    } finally {
      client.close(force: true);
    }
  }
}

class _NotAHub extends ApiError {
  _NotAHub() : super(tr('По этому адресу отвечает не VPN Hub', 'This address belongs to something else, not VPN Hub'));
}
