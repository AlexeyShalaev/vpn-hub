import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/foundation.dart';

import 'api.dart';
import 'i18n.dart';
import 'native.dart';
import 'pairing.dart';
import 'tv.dart';

final _random = Random.secure();

List<int> randomBytes(int length) => [for (var i = 0; i < length; i++) _random.nextInt(256)];

/// 32 random bytes as text.
String newSecret() => base64UrlEncode(randomBytes(32)).replaceAll('=', '');

/// What the browser is shown instead of [secret]: S256 of RFC 7636.
String challengeOf(String secret) => base64UrlEncode(sha256.convert(ascii.encode(secret)).bytes).replaceAll('=', '');

/// Signing in on the page of the hub in the browser, where the passkeys of the person work.
///
/// The browser answers with a link vpnhub://signin, and any app of the phone may catch it or send such a link
/// itself. So the code in it works only together with a secret that never leaves this app, and a link that
/// nobody here waits for is not used.
class BrowserSignIn {
  BrowserSignIn(this.hub, {@visibleForTesting String? secret}) : _secret = secret ?? newSecret(), _tv = null;

  /// For the television whose code this phone has read. Its secret is not here, so the code of the hub goes there.
  BrowserSignIn.forTv(this.hub, TvCall this._tv) : _secret = '';

  static BrowserSignIn? _waiting;

  final String hub, _secret;
  final TvCall? _tv;
  late void Function(Object answer) _onAnswer;

  Uri page(String deviceName) => Uri.parse('$hub/connect').replace(
    fragment: Uri(
      queryParameters: {
        'challenge': _tv?.challenge ?? challengeOf(_secret),
        'name': _tv?.name ?? deviceName,
        'platform': _tv != null
            ? 'android'
            : Platform.isMacOS
            ? 'mac'
            : Platform.operatingSystem,
        if (_tv != null) 'tv': '1', // an older hub does not know it and asks about "this device"
      },
    ).query,
  );

  /// Opens the page. [onAnswer] gets what [Api.pair] needs, or an [ApiError]. It is safe to open it once more:
  /// both pages lead to the same place.
  Future<void> open(String deviceName, void Function(Object answer) onAnswer) async {
    _onAnswer = onAnswer;
    _waiting = this;
    final link = await Native.signIn('${page(deviceName)}');
    if (link != null) answer(link);
  }

  void cancel() {
    if (_waiting == this) _waiting = null;
  }

  static bool isAnswer(String link) => link.startsWith('vpnhub://signin');

  /// False when nobody waits for this link.
  static bool answer(String link) {
    final waiting = _waiting, uri = Uri.tryParse(link);
    if (waiting == null || uri == null) return false;
    final code = uri.queryParameters['code'] ?? '', from = Uri.tryParse(uri.queryParameters['url'] ?? '');
    if (code.isEmpty || from == null || from.host.isEmpty || !from.isScheme('https') && !from.isScheme('http')) {
      return false;
    }
    // A page that sends the person on to sign in at another hub must not get the code of that hub.
    if (from.origin != Uri.parse(waiting.hub).origin) {
      waiting._onAnswer(
        ApiError(
          tr(
            'Панель открылась по другому адресу: ${hostOf('$from')}. Если это ваш хаб, вернитесь и введите этот адрес',
            'The panel opened at another address: ${hostOf('$from')}. If this is your hub, go back and enter that address',
          ),
        ),
      );
      return true;
    }
    _waiting = null;
    waiting._onAnswer((url: waiting.hub, code: code, secret: waiting._secret));
    return true;
  }
}
