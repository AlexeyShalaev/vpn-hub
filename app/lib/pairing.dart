import 'package:flutter/foundation.dart';

/// What a QR code or a link from the panel carries: the address of the hub and a one-time code.
typedef Invitation = ({String url, String code});

/// What the browser sent back after the person has signed in on the page of the hub.
typedef BrowserAnswer = ({String url, String code, String secret});

/// Understands the page of the hub, https://hub.example.com/pair#CODE, which is what the QR code holds,
/// and the button on it, vpnhub://pair?url=…&code=…. Null for anything else.
Invitation? parseInvitation(String text) {
  final uri = Uri.tryParse(text.trim());
  if (uri == null) return null;
  if (uri.scheme == 'vpnhub' && uri.host == 'pair') {
    final code = uri.queryParameters['code'] ?? '';
    final base = hubAddresses(uri.queryParameters['url'] ?? '').firstOrNull;
    return base == null || code.isEmpty ? null : (url: base, code: code);
  }
  if (!_allowed(uri.scheme) || uri.host.isEmpty || uri.fragment.isEmpty) return null;
  final path = uri.path.replaceFirst(RegExp(r'/$'), '');
  if (!path.endsWith('/pair')) return null;
  return (
    url: '${uri.scheme}://${uri.authority}${path.substring(0, path.length - 5)}',
    code: Uri.decodeComponent(uri.fragment),
  );
}

/// Where the hub may live for what the person typed or copied from the browser: the site itself first,
/// then the folders of the path. Empty when the text is not an address or the connection would be open.
List<String> hubAddresses(String text) {
  var s = text.trim();
  if (s.isEmpty || s.contains(RegExp(r'\s'))) return [];
  if (!s.contains('://')) s = 'https://$s';
  final uri = Uri.tryParse(s);
  if (uri == null || !_allowed(uri.scheme) || uri.host.isEmpty || uri.userInfo.isNotEmpty) return [];
  if (!uri.host.contains('.') && uri.host != 'localhost') return [];
  final origin = '${uri.scheme}://${uri.authority}';
  final out = [origin];
  for (final part in uri.pathSegments.where((p) => p.isNotEmpty)) {
    out.add('${out.last}/$part');
  }
  return out;
}

// The keys of the VPN come over this connection. Plain http is only for a hub on the developer's own computer.
bool _allowed(String scheme) => scheme == 'https' || (!kReleaseMode && scheme == 'http');

/// Host of the hub, as people know it.
String hostOf(String url) {
  final uri = Uri.parse(url);
  return uri.hasPort ? '${uri.host}:${uri.port}' : uri.host;
}
