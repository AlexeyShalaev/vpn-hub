import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'dart:typed_data';

import 'package:pointycastle/export.dart';

import 'browser.dart';
import 'pairing.dart';

/// What the code on the screen of a television holds: what the hub is asked with, see [BrowserSignIn], where the
/// television listens in the home network, and the key for the one message that it takes.
///
/// Who photographs the code can offer the television a hub, and the person at the television says no to it. The code
/// gives no access to any hub: for that somebody has to sign in on the page of the hub, and the secret behind
/// [challenge] never leaves the television.
typedef TvCall = ({String challenge, String name, List<(String, int)> at, Uint8List key});

/// The camera of a phone opens only addresses of sites, so the code is one. The page has a button that opens the app
/// with the same text. All of it stands after #, which a browser does not send.
const tvPage = 'https://alexeyshalaev.github.io/vpn-hub/tv/';

String tvCode(TvCall call) =>
    '$tvPage#${Uri(queryParameters: {
      'c': call.challenge, 'k': _text(call.key), //
      'a': [for (final (host, port) in call.at) '$host:$port'].join(','), 'n': call.name,
    }).query}';

/// The page of the hub for a television that waits for the answer at the hub itself, see [Api.waiting].
String tvHubPage(String hub, String challenge, String name) =>
    '$hub/connect#${Uri(queryParameters: {
      'challenge': challenge, 'name': name, 'platform': 'android', 'tv': '1', 'wait': '1', //
    }).query}';

/// Whether this is [tvHubPage] of one of these hubs. Such a code goes to the browser, like from any camera.
bool isTvHubPage(String text, Iterable<String> hubs) =>
    hubs.any((hub) => text.startsWith('$hub/connect#')) && Uri.splitQueryString(text.split('#').last)['wait'] == '1';

/// Understands [tvCode] and the link of the page, vpnhub://tv?…. Null for anything else.
TvCall? parseTv(String text) {
  final uri = Uri.tryParse(text.trim());
  if (uri == null) return null;
  final page = uri.scheme == 'https' && '$uri'.startsWith('$tvPage#');
  if (!page && !(uri.scheme == 'vpnhub' && uri.host == 'tv')) return null;
  try {
    final parts = page ? Uri.splitQueryString(uri.fragment) : uri.queryParameters;
    final challenge = parts['c'] ?? '', key = base64Url.decode(base64Url.normalize(parts['k'] ?? ''));
    final at = [for (final one in (parts['a'] ?? '').split(',').take(3)) ?_place(one)];
    if (!RegExp(r'^[\w-]{43}$').hasMatch(challenge) || key.length != 32 || at.isEmpty) return null;
    final name = (parts['n'] ?? '').replaceAll(RegExp(r'\s+'), ' ').trim();
    return (challenge: challenge, name: name.substring(0, min(name.length, 60)), at: at, key: key);
  } on FormatException {
    return null;
  }
}

/// Only the home network: a code from a stranger must not send anything of this phone to the internet.
(String, int)? _place(String text) {
  final [host, ...rest] = text.split(':');
  final port = rest.length == 1 ? int.tryParse(rest.single) : null, address = InternetAddress.tryParse(host);
  return port == null || port < 1024 || port > 65535 || address == null || !atHome(address) ? null : (host, port);
}

bool atHome(InternetAddress address) {
  if (address.type != InternetAddressType.IPv4) return false;
  final [a, b, ...] = address.rawAddress;
  return a == 10 || (a == 172 && b >= 16 && b < 32) || (a == 192 && b == 168) || (a == 169 && b == 254);
}

/// The same number on the television and on the page of the hub, "47 21": the person sees that both mean one thing.
String tvNumber(String challenge) {
  final [a, b, c, ...] = base64Url.decode(base64Url.normalize(challenge));
  final n = '${((a << 16) + (b << 8) + c) % 10000}'.padLeft(4, '0');
  return '${n.substring(0, 2)} ${n.substring(2)}';
}

String _text(List<int> bytes) => base64UrlEncode(bytes).replaceAll('=', '');

GCMBlockCipher _cipher(bool seal, TvCall call, Uint8List nonce) =>
    GCMBlockCipher(AESEngine())
      ..init(seal, AEADParameters(KeyParameter(call.key), 128, nonce, utf8.encode('vpnhub-tv-1 ${call.challenge}')));

/// The one line that the phone sends: where the hub is and the code of the browser.
String sealForTv(TvCall call, Invitation answer) {
  final random = Random.secure(), nonce = Uint8List.fromList([for (var i = 0; i < 12; i++) random.nextInt(256)]);
  final text = utf8.encode(jsonEncode({'url': answer.url, 'code': answer.code}));
  return _text([...nonce, ..._cipher(true, call, nonce).process(text)]);
}

/// Null for a message with another key, for a changed one, and when it does not lead to a hub.
Invitation? openOnTv(TvCall call, String line) {
  try {
    final bytes = base64Url.decode(base64Url.normalize(line.trim()));
    if (bytes.length < 12 + 16) return null;
    final text = _cipher(false, call, Uint8List.sublistView(bytes, 0, 12)).process(Uint8List.sublistView(bytes, 12));
    if (jsonDecode(utf8.decode(text)) case {'url': final String url, 'code': final String code}
        when code.isNotEmpty && code.length <= 64 && hubAddresses(url).contains(url)) {
      return (url: url, code: code);
    }
  } on FormatException {
    // below
  } on InvalidCipherTextException {
    // below
  } on ArgumentError {
    // below
  }
  return null;
}

/// What came of [tellTv].
enum TvReply { taken, refused, silent }

/// Hands the answer of the hub to the television, or only looks whether it is there when there is no [answer] yet.
Future<TvReply> tellTv(TvCall call, Invitation? answer) async {
  for (final (host, port) in call.at) {
    Socket? socket;
    try {
      socket = await Socket.connect(host, port, timeout: const Duration(seconds: 4));
      if (answer == null) return TvReply.taken;
      socket.write('${sealForTv(call, answer)}\n');
      await socket.flush();
      final said = await ascii.decoder.bind(socket).join().timeout(const Duration(seconds: 6));
      return said.trim() == 'ok' ? TvReply.taken : TvReply.refused;
    } on IOException {
      continue; // the television may have two networks
    } on TimeoutException {
      continue;
    } finally {
      socket?.destroy();
    }
  }
  return TvReply.silent;
}

/// A television that shows its code and waits for the phone. It listens only until the first good message or [close].
class TvWait {
  TvWait._(this._server, this.call, this._secret, this._onAnswer) {
    _server.listen(_take, onError: (Object _) {});
  }

  /// [addresses] are those of the television in the home network.
  static Future<TvWait> open(String name, List<String> addresses, void Function(BrowserAnswer answer) onAnswer) async {
    final server = await ServerSocket.bind(InternetAddress.anyIPv4, 0), secret = newSecret();
    return TvWait._(
      server,
      (
        challenge: challengeOf(secret),
        name: name.substring(0, min(name.length, 40)), // a longer one makes the picture too fine
        at: [for (final address in addresses.take(3)) (address, server.port)],
        key: base64Url.decode(base64Url.normalize(newSecret())),
      ),
      secret,
      onAnswer,
    );
  }

  static const _atOnce = 16, _longest = 2048;

  final ServerSocket _server;
  final TvCall call;
  final String _secret;
  final void Function(BrowserAnswer answer) _onAnswer;
  final _open = <Socket>{};
  bool _done = false;

  void close() {
    _done = true;
    _server.close();
    for (final socket in [..._open]) {
      socket.destroy();
    }
  }

  /// Anybody at home can connect, so nobody gets much time, memory or an explanation.
  Future<void> _take(Socket socket) async {
    if (_done || _open.length >= _atOnce) return socket.destroy();
    _open.add(socket);
    try {
      final line = await _line(socket).timeout(const Duration(seconds: 5));
      final answer = _done ? null : openOnTv(call, line);
      if (answer != null) _done = true; // before anything else can come in between
      socket.write(answer == null ? 'no\n' : 'ok\n');
      await socket.flush();
      await socket.close();
      if (answer != null) {
        _onAnswer((url: answer.url, code: answer.code, secret: _secret));
        close();
      }
    } on IOException {
      // gone
    } on TimeoutException {
      // too slow
    } finally {
      _open.remove(socket);
      socket.destroy();
    }
  }

  static Future<String> _line(Socket socket) async {
    final got = <int>[];
    await for (final part in socket) {
      got.addAll(part);
      final end = got.indexOf(10);
      if (end >= 0) return latin1.decode(got.sublist(0, end));
      if (got.length > _longest) break;
    }
    return '';
  }
}

/// The addresses of this device at home, without those of a VPN.
Future<List<String>> homeAddresses() async {
  try {
    return [
      for (final card in await NetworkInterface.list(type: InternetAddressType.IPv4))
        if (!RegExp('^(tun|ppp|dummy|rmnet|p2p)').hasMatch(card.name))
          for (final address in card.addresses)
            if (atHome(address)) address.address,
    ];
  } on SocketException {
    return const [];
  }
}
