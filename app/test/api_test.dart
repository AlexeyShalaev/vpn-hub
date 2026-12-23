import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:vpnhub/api.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/native.dart';

/// Real requests to a server in this process, so this file must not start the widgets of Flutter.
void main() {
  late HttpServer server;
  late String url;
  var answer = (200, '');

  setUp(() async {
    chosenLanguage = 'en';
    onComputer = false;
    server = await HttpServer.bind('127.0.0.1', 0);
    url = 'http://127.0.0.1:${server.port}';
    server.listen((request) {
      request.response
        ..statusCode = answer.$1
        ..headers.contentType = ContentType('application', 'json', charset: 'utf-8')
        ..write(answer.$2)
        ..close();
    });
  });
  tearDown(() => server.close(force: true));

  Future<ApiError> failure() async {
    try {
      await Api.login(url, '1', '2', const {});
    } on ApiError catch (e) {
      return e;
    }
    throw StateError('no error');
  }

  test('the text tells a hub that is down from another site', () async {
    answer = (502, '<html>Bad Gateway</html>');
    expect((await failure()).message, startsWith('The hub is not working right now'));
    answer = (404, '<html>nothing here</html>');
    expect((await failure()).message, startsWith('This address belongs to something else'));
    answer = (200, '[]');
    expect((await failure()).message, startsWith('This address belongs to something else'));
  });

  test('a refusal of the hub is shown in its words', () async {
    answer = (400, jsonEncode({'code': 'BAD_REQUEST', 'message': 'Лимит устройств'}));
    final e = await failure();
    expect((e.message, e.refused), ('Лимит устройств', true));
    answer = (401, jsonEncode({'code': 'UNAUTHORIZED', 'message': 'Wrong password'}));
    expect((await failure()).refused, isFalse);
  });

  test('a connection that is cut is not a bad certificate', () async {
    await server.close(force: true);
    final cut = await ServerSocket.bind('127.0.0.1', 0);
    cut.listen((socket) => socket.destroy());
    url = 'https://127.0.0.1:${cut.port}';
    expect((await failure()).message, startsWith('The hub does not answer'));
    await cut.close();
  });
}
