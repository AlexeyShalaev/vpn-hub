import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';

import 'native.dart';

/// What the exceptions for a bad certificate have in their text. A connection that was cut has another one.
const badCertificate = 'CERTIFICATE_VERIFY_FAILED';

/// One request. Throws [HandshakeException] with [badCertificate] for a bad certificate, and [IOException] or [TimeoutException]
/// when there is no answer. Redirects are followed only with [follow]: a password must not travel to
/// another address.
Future<({int code, String text})> web(
  String method,
  String url, {
  Map<String, String> headers = const {},
  String body = '',
  bool follow = false,
}) async {
  if (onComputer) return _throughHelper(method, url, headers, body, follow);
  final client = HttpClient()..connectionTimeout = const Duration(seconds: 10);
  try {
    final request = await client.openUrl(method, Uri.parse(url));
    request.followRedirects = follow;
    headers.forEach(request.headers.set);
    if (body.isNotEmpty) request.add(utf8.encode(body));
    final response = await request.close().timeout(const Duration(seconds: 30));
    final text = await response
        .transform(const Utf8Decoder(allowMalformed: true))
        .join()
        .timeout(const Duration(seconds: 30));
    return (code: response.statusCode, text: text);
  } finally {
    client.close(force: true);
  }
}

Future<({int code, String text})> _throughHelper(
  String method,
  String url,
  Map<String, String> headers,
  String body,
  bool follow,
) async {
  try {
    final got = await Native.web({'method': method, 'url': url, 'headers': headers, 'body': body, 'follow': follow});
    return (code: got['code'] as int, text: got['body'] as String);
  } on PlatformException catch (e) {
    throw e.message == 'certificate' ? const HandshakeException(badCertificate) : const SocketException('no answer');
  }
}
