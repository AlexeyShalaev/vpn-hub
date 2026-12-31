import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/api.dart';
import 'package:vpnhub/browser.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/pairing.dart';
import 'package:vpnhub/screens/connect.dart';

const secret = 'dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk', challenge = 'E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  final opened = <String>[];
  String? atOnce;

  setUp(() {
    chosenLanguage = 'ru';
    onComputer = false;
    opened.clear();
    atOnce = null;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
      const MethodChannel('vpnhub'),
      (call) async {
        if (call.method == 'signIn') {
          opened.add(call.arguments as String);
          return atOnce;
        }
        return switch (call.method) {
          'device' => {'name': 'Телефон мамы', 'os': 'Android 16', 'version': '0.9.0'},
          'status' => '{"state": "off"}',
          'refresh' => 'same',
          _ => null,
        };
      },
    );
  });

  test('the browser never sees the secret', () async {
    // the example of RFC 7636, the hub has the same one in its tests
    expect(challengeOf(secret), challenge);
    final signIn = BrowserSignIn('https://hub.example:8443', secret: secret);
    await signIn.open('Телефон мамы & Ко', (_) {});
    final page = Uri.parse(opened.single);
    expect((page.origin, page.path, page.query), ('https://hub.example:8443', '/connect', ''));
    final asked = Uri.splitQueryString(page.fragment);
    expect((asked['challenge'], asked['name']), (challenge, 'Телефон мамы & Ко'));
    expect(opened.single, isNot(contains(secret)));
    signIn.cancel();
  });

  test('every sign-in has its own secret', () {
    String of(BrowserSignIn s) => Uri.splitQueryString(s.page('').fragment)['challenge']!;
    final some = {for (var i = 0; i < 50; i++) of(BrowserSignIn('https://hub.example'))};
    expect(some, hasLength(50));
    expect(some.every((c) => RegExp(r'^[\w-]{43}$').hasMatch(c)), isTrue);
  });

  test('the answer is taken once, and only from the hub that was asked', () async {
    final answers = <Object>[];
    expect(BrowserSignIn.answer('vpnhub://signin?url=https%3A%2F%2Fhub.example&code=c1'), isFalse);
    await BrowserSignIn('https://hub.example', secret: secret).open('', answers.add);
    for (final broken in [
      '',
      '?code=c1',
      '?url=https%3A%2F%2Fhub.example',
      '?url=javascript%3Ax&code=c1',
      '?url=https%3A&code=1',
    ]) {
      expect(BrowserSignIn.answer('vpnhub://signin$broken'), isFalse, reason: broken);
    }
    // an evil hub sent the person on to sign in at an honest one: the code must not reach the evil hub
    expect(BrowserSignIn.answer('vpnhub://signin?url=https%3A%2F%2Fother.example&code=c1'), isTrue);
    expect((answers.single as ApiError).message, contains('other.example'));
    expect(BrowserSignIn.answer('vpnhub://signin?url=https%3A%2F%2Fhub.example&code=c2'), isTrue);
    expect(answers.last, (url: 'https://hub.example', code: 'c2', secret: secret));
    expect(BrowserSignIn.answer('vpnhub://signin?url=https%3A%2F%2Fhub.example&code=c2'), isFalse);
  });

  test('a system that gives the answer at once, and a closed screen', () async {
    final answers = <Object>[];
    atOnce = 'vpnhub://signin?url=https%3A%2F%2Fhub.example&code=c1';
    await BrowserSignIn('https://hub.example', secret: secret).open('', answers.add);
    expect((answers.single as BrowserAnswer).code, 'c1');
    atOnce = null;
    final signIn = BrowserSignIn('https://hub.example');
    await signIn.open('', answers.add);
    signIn.cancel();
    expect(BrowserSignIn.answer('vpnhub://signin?url=https%3A%2F%2Fhub.example&code=c2'), isFalse);
  });

  group('the screen of the address', () {
    late HttpServer hub;
    late List<String> ways;
    final asked = <(String, Map<String, dynamic>)>[];

    setUp(() async {
      asked.clear();
      hub = await HttpServer.bind('127.0.0.1', 0);
      hub.listen((request) async {
        final text = await utf8.decodeStream(request);
        if (text.isNotEmpty) asked.add((request.uri.path, jsonDecode(text) as Map<String, dynamic>));
        request.response
          ..headers.contentType = ContentType.json
          ..write(
            request.uri.path.endsWith('/info')
                ? jsonEncode({'app': 'vpn-hub', 'login': ways})
                : jsonEncode({'token': 't', 'deviceId': 'd'}),
          );
        await request.response.close();
      });
    });
    tearDown(() => hub.close(force: true));

    Future<void> until(WidgetTester tester, bool Function() done) async {
      for (var i = 0; i < 100 && !done(); i++) {
        await tester.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 20)));
        await tester.pump(const Duration(milliseconds: 50));
      }
      expect(done(), isTrue);
    }

    Future<void> atHub(WidgetTester tester) => HttpOverrides.runZoned(() async {
      final model = AppModel();
      await model.load();
      chosenLanguage = 'ru';
      await tester.pumpWidget(VpnHubApp(model));
      await tester.pump(const Duration(milliseconds: 100));
      addTearDown(() => tester.pumpWidget(const SizedBox()));
      await tester.tap(find.text('Подключиться к хабу'));
      await until(tester, () => find.byType(AddressScreen).evaluate().isNotEmpty);
      await tester.enterText(find.byType(EditableText), 'http://localhost:${hub.port}');
      await tester.tap(find.text('Продолжить'));
      await until(tester, () => find.text('Пароль').evaluate().isNotEmpty);
    }, createHttpClient: (_) => _RealHttp().createHttpClient(null));

    testWidgets('an older hub offers the phone and the password only', (tester) async {
      ways = ['code', 'password'];
      await atHub(tester);
      expect(find.text('Войти через браузер'), findsNothing);
      expect(find.text('Телефон'), findsOneWidget);
    });

    testWidgets('the browser signs the person in', (tester) async {
      ways = ['code', 'password', 'browser'];
      await atHub(tester);
      expect(find.text('Телефон'), findsOneWidget);
      await tester.tap(find.text('Войти через браузер'));
      await until(tester, () => opened.isNotEmpty);
      await tester.pump(const Duration(milliseconds: 300));
      expect(find.text('Открыть браузер ещё раз'), findsOneWidget);
      final sent = Uri.splitQueryString(Uri.parse(opened.single).fragment)['challenge'];
      await HttpOverrides.runZoned(() async {
        BrowserSignIn.answer('vpnhub://signin?url=${Uri.encodeQueryComponent('http://localhost:${hub.port}')}&code=c1');
        await until(tester, () => asked.any((a) => a.$1.endsWith('/client/pair')));
      }, createHttpClient: (_) => _RealHttp().createHttpClient(null));
      final body = asked.firstWhere((a) => a.$1.endsWith('/client/pair')).$2;
      expect(body['code'], 'c1');
      expect(challengeOf(body['verifier'] as String), sent);
      expect(find.byType(ConfirmScreen), findsNothing);
      await until(tester, () => find.byType(PreparingScreen).evaluate().isNotEmpty);
    });
  });
}

class _RealHttp extends HttpOverrides {}
