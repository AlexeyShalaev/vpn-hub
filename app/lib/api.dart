import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'help.dart';
import 'i18n.dart';
import 'model.dart';
import 'pairing.dart';
import 'shared.dart';
import 'web.dart';

/// Has a text for the person.
class ApiError implements Exception {
  ApiError(this.message, {this.refused = false, this.understood = false});
  final String message;

  /// The hub understood the request and said no.
  final bool refused;

  /// The hub has answered, so asking by another way makes no sense.
  final bool understood;
}

/// Connecting to a hub and leaving it. Profiles are loaded by the system part, because it also has to do
/// that when this interface is closed (HubApi.kt).
class Api {
  /// The address where the hub answers, and whether it lets the person sign in on its page: a hub before 0.21
  /// has no such page. With [waiting] a television can ask it for the answer itself, since 0.27.
  static Future<({String url, bool browser, bool waiting})> find(String typed) async {
    final addresses = hubAddresses(typed);
    if (addresses.isEmpty) {
      throw ApiError(tr('Это не похоже на адрес хаба', 'This does not look like a hub address'));
    }
    ApiError? unreachable;
    for (final url in addresses) {
      try {
        final info = await _send('GET', '$url/api/v1/client/info');
        if (info['app'] == 'vpn-hub') {
          final ways = info['login'];
          bool has(String way) => ways is List && ways.contains(way);
          return (url: url, browser: has('browser'), waiting: has('waiting'));
        }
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

  /// The address in [typed] when this very hub is there: it knows the token of this device.
  static Future<String> sameHub(Hub hub, String typed) async {
    final found = await find(typed);
    try {
      final profile = await _send('GET', '${found.url}/api/v1/client/profile', token: hub.token);
      if (profile['servers'] is List) return found.url;
    } on ApiError catch (e) {
      if (!e.understood) rethrow;
    }
    throw ApiError(
      tr(
        'По этому адресу другой хаб: он не знает это устройство. Подключите его кнопкой «Добавить хаб»',
        'Another hub is at this address: it does not know this device. Connect it with the button “Add a hub”',
      ),
    );
  }

  /// Whether the hub at [url] is the same one: it knows the token of this device.
  static Future<bool> knows(Hub hub, String url) async {
    try {
      return (await _send('GET', '$url/api/v1/client/profile', token: hub.token))['servers'] is List;
    } on Exception {
      return false;
    }
  }

  static Future<({String user, String device})> preview(Invitation invitation, {String secret = ''}) async {
    final r = await _send(
      'POST',
      '${invitation.url}/api/v1/client/pair/preview',
      body: {'code': invitation.code, if (secret.isNotEmpty) 'verifier': secret},
    );
    return (user: r['userName'] as String? ?? '', device: r['deviceName'] as String? ?? '');
  }

  static Future<Hub> pair(Invitation invitation, Map<String, String> device, {String user = ''}) =>
      _connect(invitation.url, 'pair', {'code': invitation.code}, device, user);

  /// With the answer of the browser, see [BrowserSignIn].
  static Future<Hub> pairFromBrowser(BrowserAnswer answer, Map<String, String> device, {String user = ''}) =>
      _connect(answer.url, 'pair', {'code': answer.code, 'verifier': answer.secret}, device, user);

  /// The code for this television, null until the person has said yes on the page of the hub.
  static Future<String?> waiting(String url, String secret) async {
    final r = await _send('POST', '$url/api/v1/client/pair/waiting', body: {'verifier': secret});
    return r['code'] as String?;
  }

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
        'platform': Platform.isMacOS ? 'mac' : Platform.operatingSystem,
        'name': device['name'],
        'appVersion': device['version'],
        'osVersion': device['os'],
      },
    );
    final token = r['token'];
    if (token is! String) throw _NotAHub();
    return Hub(url: url, name: hostOf(url), user: user, token: token);
  }

  static Future<void> disconnect(Hub hub) async {
    await _send('DELETE', '${hub.at}/api/v1/client/device', token: hub.token);
  }

  static Future<HelpRequest?> askForHelp(Hub hub, String kind, String text, Map<String, Object> facts) async {
    final r = await _send(
      'POST',
      '${hub.at}/api/v1/client/help',
      body: {'kind': kind, 'text': text, 'seen': facts},
      token: hub.token,
    );
    return HelpRequest.read(r['request']);
  }

  static Future<void> closeHelp(Hub hub) async {
    await _send('DELETE', '${hub.at}/api/v1/client/help', token: hub.token);
  }

  /// The common choice of what goes past the VPN. With [lines] or [on] the hub takes the changes first. Null when the hub is
  /// too old to keep it.
  static Future<Common?> choice(Hub hub, {List<Map<String, Object?>>? lines, bool? on}) async {
    final body = lines == null && on == null ? null : {'on': ?on, 'items': lines ?? const []};
    try {
      final got = await _send(
        body == null ? 'GET' : 'PUT',
        '${hub.at}/api/v1/client/rules',
        body: body,
        token: hub.token,
      );
      return got['revision'] is int && got['items'] is List ? commonOf(got) : null;
    } on _NotAHub {
      return null;
    }
  }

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
    try {
      final (:code, :text) = await web(
        method,
        url,
        headers: {
          'Accept': 'application/json',
          'Accept-Language': language,
          'X-Requested-With': 'vpnhub',
          if (token != null) 'Authorization': 'Bearer $token',
          if (body != null) 'Content-Type': 'application/json',
        },
        body: body == null ? '' : jsonEncode(body),
      );
      Object? json;
      try {
        json = jsonDecode(text);
      } on FormatException {
        json = null;
      }
      final message = json is Map<String, dynamic> ? json['message'] : null;
      if (json is Map<String, dynamic> && code >= 200 && code < 300) return json;
      if (message is String && message.isNotEmpty) {
        throw ApiError(message, refused: code == 400, understood: code < 500);
      }
      if (code >= 500) {
        throw ApiError(
          tr(
            'Хаб сейчас не работает. Попробуйте через пару минут',
            'The hub is not working right now. Try again in a few minutes',
          ),
        );
      }
      throw _NotAHub();
    } on IOException catch (e) {
      throw ApiError(
        '$e'.contains(badCertificate)
            ? trDevice(
                'У хаба недействительный сертификат, подключаться опасно. Проверьте и дату на телефоне: с неверной датой сертификаты не подходят',
                'The hub has an invalid certificate, connecting is not safe. Check the date of the phone too: certificates do not fit a wrong date',
              )
            : tr(
                'Хаб не отвечает. Проверьте адрес и интернет',
                'The hub does not answer. Check the address and your internet',
              ),
      );
    } on TimeoutException {
      throw ApiError(tr('Хаб отвечает слишком долго', 'The hub takes too long to answer'));
    }
  }
}

class _NotAHub extends ApiError {
  _NotAHub() : super(tr('По этому адресу отвечает не VPN Hub', 'This address belongs to something else, not VPN Hub'));
}
