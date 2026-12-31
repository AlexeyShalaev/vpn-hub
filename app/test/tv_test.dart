import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/pairing.dart';
import 'package:vpnhub/browser.dart';
import 'package:vpnhub/check.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/apps.dart';
import 'package:vpnhub/screens/blocked.dart';
import 'package:vpnhub/screens/check.dart';
import 'package:vpnhub/screens/connect.dart';
import 'package:vpnhub/screens/help.dart';
import 'package:vpnhub/screens/servers.dart';
import 'package:vpnhub/screens/hubs.dart';
import 'package:vpnhub/screens/settings.dart';
import 'package:vpnhub/screens/sites.dart';
import 'package:vpnhub/screens/traffic.dart';
import 'package:vpnhub/screens/tv.dart';
import 'package:vpnhub/screens/routes.dart';
import 'package:vpnhub/tv.dart';

import 'app_test.dart' show Phone, hub, profile, server;

const answer = (url: 'https://hub.example', code: 'ABCDEFGH');

void main() {
  group('the code', () {
    final call = (
      challenge: challengeOf('secret'),
      name: 'Телевизор в зале',
      at: [('192.168.1.20', 40123), ('10.0.0.5', 40123)],
      key: Uint8List.fromList(List.generate(16, (i) => i)),
    );

    test('is understood by the camera of the app and by the link of the page', () {
      final code = tvCode(call);
      for (final text in [code, code.replaceFirst('$tvPage#', 'vpnhub://tv?')]) {
        final read = parseTv(text)!;
        expect((read.challenge, read.name), (call.challenge, call.name));
        expect(read.at, call.at);
        expect(read.key, call.key);
      }
    });

    test('leads only to the home network', () {
      TvCall? at(String place) => parseTv('vpnhub://tv?c=${call.challenge}&k=${'A' * 22}&a=$place&n=x');
      for (final place in ['8.8.8.8:5000', 'hub.example:5000', '[::1]:5000', '172.32.0.1:5000', '127.0.0.1:5000']) {
        expect(at(place), isNull, reason: place);
      }
      for (final place in ['192.168.1.2:80', '192.168.1.2', '192.168.1.2:99999', '']) {
        expect(at(place), isNull, reason: place);
      }
      expect(at('8.8.8.8:5000,172.16.3.4:5000')!.at, [('172.16.3.4', 5000)]);
    });

    test('is nothing else', () {
      for (final text in [
        'https://evil.example/tv/#${tvCode(call).split('#').last}',
        'vpnhub://pair?url=https://hub.example&code=ABCD2345',
        'vpnhub://tv?c=short&k=${'A' * 22}&a=10.0.0.1:5000',
        'vpnhub://tv?c=${call.challenge}&k=AAAA&a=10.0.0.1:5000',
        'vpnhub://tv?c=${call.challenge}&k=***&a=10.0.0.1:5000',
        'https://%',
        '',
      ]) {
        expect(parseTv(text), isNull, reason: text);
      }
    });

    test('of the hub is known only for the own hubs', () {
      final page = tvHubPage('https://hub.example', call.challenge, 'TV & co');
      expect(isTvHubPage(page, ['https://hub.example']), isTrue);
      expect(isTvHubPage(page, ['https://other.example']), isFalse);
      expect(isTvHubPage('https://hub.example/connect#challenge=x', ['https://hub.example']), isFalse);
      expect(Uri.splitQueryString(Uri.parse(page).fragment)['name'], 'TV & co');
    });

    test('has a number of four digits', () {
      expect(tvNumber(call.challenge), matches(r'^\d\d \d\d$'));
      // the page of the hub counts the same: frontend/src/lib/pairing.test.ts
      expect(tvNumber('E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM'), '92 30');
      expect(tvNumber('-_${'A' * 41}'), '09 76');
    });
  });

  group('the message', () {
    Future<(TvWait, List<BrowserAnswer>)> television() async {
      final got = <BrowserAnswer>[];
      final wait = await TvWait.open('TV', ['127.0.0.1'], got.add);
      addTearDown(wait.close);
      return (wait, got);
    }

    Future<String> raw(TvWait wait, List<int> bytes) async {
      final socket = await Socket.connect('127.0.0.1', wait.call.at.first.$2);
      try {
        socket.add(bytes);
        return await ascii.decoder.bind(socket).join();
      } on SocketException {
        return '';
      } finally {
        socket.destroy();
      }
    }

    test('of the phone is taken once, with the secret that only the television has', () async {
      final (wait, got) = await television();
      expect(await tellTv(wait.call, null), TvReply.taken, reason: 'only a look');
      expect(got, isEmpty);
      expect(await tellTv(wait.call, answer), TvReply.taken);
      expect(got.single.url, answer.url);
      expect(got.single.code, answer.code);
      expect(challengeOf(got.single.secret), wait.call.challenge);
      expect(await tellTv(wait.call, answer), TvReply.silent, reason: 'nobody listens any more');
      expect(got, hasLength(1));
    });

    test('of a stranger is refused, and the phone still gets through', () async {
      final (wait, got) = await television();
      final (other, _) = await television();
      final wrongKey = (challenge: wait.call.challenge, name: '', at: wait.call.at, key: other.call.key);
      final otherCode = (challenge: other.call.challenge, name: '', at: wait.call.at, key: wait.call.key);
      expect(await tellTv(wrongKey, answer), TvReply.refused);
      expect(await tellTv(otherCode, answer), TvReply.refused);
      expect(await raw(wait, utf8.encode('GET / HTTP/1.1\r\n\r\n')), 'no\n');
      expect(await raw(wait, [for (var i = 0; i < 5000; i++) 65]), isNot('ok\n'));
      final changed = sealForTv(wait.call, answer);
      expect(
        await raw(wait, ascii.encode('${changed.replaceRange(20, 21, changed[20] == 'A' ? 'B' : 'A')}\n')),
        'no\n',
      );
      expect(got, isEmpty);
      expect(await tellTv(wait.call, answer), TvReply.taken);
      expect(got, hasLength(1));
    });

    test('must lead to a hub', () {
      final call = (challenge: 'A' * 43, name: '', at: [('10.0.0.1', 5000)], key: Uint8List(16));
      expect(openOnTv(call, sealForTv(call, answer)), answer);
      for (final bad in [
        (url: 'javascript:alert(1)', code: 'ABCDEFGH'),
        (url: 'https://hub.example', code: ''),
        (url: 'https://hub.example', code: 'A' * 65),
      ]) {
        expect(openOnTv(call, sealForTv(call, bad)), isNull, reason: '$bad');
      }
      expect(openOnTv(call, ''), isNull);
      expect(openOnTv(call, '*'), isNull);
    });

    test('is too late when the code is not on the screen any more', () async {
      final (wait, got) = await television();
      wait.close();
      expect(await tellTv(wait.call, answer), TvReply.silent);
      expect(got, isEmpty);
    });
  });

  group('the remote', () {
    setUp(() {
      chosenLanguage = 'ru';
      onComputer = onIPhone = false;
    });
    tearDown(() {
      onTv = false;
      lacks = const {};
    });

    Phone television({Map<String, dynamic>? state, List<Map<String, dynamic>>? servers}) {
      final phone = Phone(
        state ??
            {
              'hubs': [hub('a', 'Дом')],
              'active': 'a',
            },
        {
          'a': profile(
            servers ??
                [
                  for (final (i, city) in ['Амстердам', 'Осло', 'Лондон', 'Рига', 'Прага'].indexed) server('s$i', city),
                ],
            sites: ['a.example'],
          ),
        },
      );
      phone.answers['guard'] = (_) => null;
      phone.answers['led'] = (_) => '{}';
      phone.answers['closed'] = (_) => '[]';
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
        const MethodChannel('vpnhub'),
        ((old) => (MethodCall call) async {
          if (call.method != 'device') return old(call);
          return {'name': 'TV', 'os': 'Android 12', 'version': '0.18.0', 'tv': 'yes', 'lacks': 'vpn files browser'};
        })(phone.answer),
      );
      return phone;
    }

    Future<AppModel> open(WidgetTester tester, {double height = 540, Phone? phone}) async {
      tester.view.physicalSize = Size(960 * 2, height * 2);
      tester.view.devicePixelRatio = 2;
      addTearDown(tester.view.reset);
      phone ?? television();
      final model = AppModel();
      await model.load();
      chosenLanguage = 'ru';
      await tester.pumpWidget(VpnHubApp(model));
      addTearDown(() => tester.pumpWidget(const SizedBox()));
      return model;
    }

    Future<void> wait(WidgetTester tester) async {
      for (var i = 0; i < 5; i++) {
        await tester.pump(const Duration(milliseconds: 100));
      }
    }

    FocusNode now() => FocusManager.instance.primaryFocus!;

    String nameOf(BuildContext context) {
      String? text;
      void look(Element e) {
        if (text != null) return;
        text = switch (e.widget) {
          Text(:final data?) => data,
          Text(:final textSpan?) => textSpan.toPlainText(),
          TextField(:final decoration?) => decoration.hintText ?? decoration.labelText,
          _ => null,
        };
        e.visitChildren(look);
      }

      look(context as Element);
      return text ??
          context.findAncestorWidgetOfExactType<TextField>()?.decoration?.hintText ??
          context.findAncestorWidgetOfExactType<TextField>()?.decoration?.labelText ??
          '?';
    }

    Set<String> everything() => {
      for (final node in now().nearestScope!.traversalDescendants)
        if (node.context != null) nameOf(node.context!),
    };

    /// Presses the arrow until the focus stands somewhere else, or nothing moves any more.
    Future<String> press(WidgetTester tester, LogicalKeyboardKey key) async {
      final from = now();
      for (var i = 0; i < 12 && now() == from; i++) {
        await tester.sendKeyEvent(key);
        await wait(tester);
      }
      return nameOf(now().context!);
    }

    final screens = <String, Widget? Function(AppModel)>{
      'home': (_) => null,
      'cities': (_) => const ServersScreen(),
      'order': (model) => AutomaticScreen(model.hubs.first.id),
      'protocols': (model) => ProtocolsScreen(model.hubs.first.id, 's0'),
      'home with a city': (model) {
        model.hubs.first.server = 's0';
        return null;
      },
      'through': (_) => const ThroughScreen(),
      'settings': (_) => const SettingsScreen(),
      for (final part in Part.values) 'settings: ${part.name}': (_) => PartScreen(part),
      'hubs': (_) => const HubsScreen(),
      'sites': (_) => const SitesScreen(),
      'apps': (_) => const AppsScreen(),
      'blocked': (_) => const BlockedScreen(),
      'help': (_) => const HelpScreen(),
      'write': (_) => WriteScreen(check: ConnectionCheck()),
      'check': (_) => const CheckScreen(),
      'traffic': (_) => const TrafficScreen(),
      'routes': (_) => const RoutesScreen(),
      'address': (_) => const AddressScreen(),
      'code': (_) => const AddressScreen(known: 'https://hub.example'),
      'code of the hub': (_) => const TvHubScreen('https://hub.example'),
      'confirm': (_) => const ConfirmScreen(answer, secret: 'x'),
      'first': (_) => const TvScreen(),
      'without a hub': (_) => const WithoutHubScreen(),
    };

    for (final MapEntry(key: name, value: screen) in screens.entries) {
      testWidgets('reaches everything: $name', (tester) async {
        Future<void> show(double height) async {
          final model = await open(tester, height: height);
          model
            ..sites.addAll(['one.example', 'two.example'])
            ..allowed.add('three.example');
          await wait(tester);
          if (screen(model) case final page?) {
            navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => page));
          }
          for (var i = 0; i < 8; i++) {
            await wait(tester); // the connection check ends by then
          }
        }

        await show(6000);
        final all = everything();
        expect(all, name == 'traffic' ? isEmpty : isNotEmpty); // nothing to press while the VPN is off
        if (all.isEmpty) return;
        await tester.pumpWidget(const SizedBox());

        await show(540);
        expect(tester.takeException(), isNull);
        final reached = {nameOf(now().context!)};
        final screenArea = Offset.zero & const Size(960, 540);
        for (final (turn, way) in [
          LogicalKeyboardKey.arrowUp, LogicalKeyboardKey.arrowDown, LogicalKeyboardKey.arrowUp, //
        ].indexed) {
          for (var i = 0; i < 80; i++) {
            final from = now();
            for (final (side, back) in [
              (LogicalKeyboardKey.arrowRight, LogicalKeyboardKey.arrowLeft),
              (LogicalKeyboardKey.arrowLeft, LogicalKeyboardKey.arrowRight),
            ]) {
              if (from.context!.findAncestorWidgetOfExactType<EditableText>() != null) continue; // moves the cursor
              await tester.sendKeyEvent(side);
              await wait(tester);
              if (now() == from) continue;
              for (var j = 0; j < 6; j++) {
                reached.add(nameOf(now().context!));
                await press(tester, LogicalKeyboardKey.arrowDown);
              }
              for (var j = 0; j < 6; j++) {
                reached.add(nameOf(now().context!));
                await press(tester, LogicalKeyboardKey.arrowUp);
              }
              await tester.sendKeyEvent(back);
              await wait(tester);
              from.requestFocus();
              await wait(tester);
            }
            reached.add(await press(tester, way));
            if (now() == from) break; // at the end, where there may be more to read
            if (from is FocusScopeNode) continue; // the first thing has just come near
            final place = now().rect;
            expect(
              turn == 0 || place.top >= screenArea.top - 1 && place.bottom <= screenArea.bottom + 1,
              isTrue,
              reason: '${nameOf(now().context!)} is not fully seen: $place',
            );
          }
        }
        expect(all.difference(reached), isEmpty, reason: 'reached: $reached');
      });
    }

    testWidgets('starts at the switch, and OK turns the VPN on', (tester) async {
      final phone = television();
      await open(tester, phone: phone);
      await wait(tester);
      expect(nameOf(now().context!), 'Включить VPN');
      await tester.sendKeyEvent(LogicalKeyboardKey.select);
      await wait(tester);
      expect(phone.calls, contains('start'));
    });

    testWidgets('moves a city, because it cannot drag', (tester) async {
      final model = await open(tester);
      await wait(tester);
      navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => AutomaticScreen(model.hubs.first.id)));
      await wait(tester);
      expect(nameOf(now().context!), 'Амстердам');
      await tester.sendKeyEvent(LogicalKeyboardKey.select);
      await wait(tester);
      expect(nameOf(now().context!), 'Опустить ниже');
      await tester.sendKeyEvent(LogicalKeyboardKey.select);
      await wait(tester);
      expect(model.hubs.first.order.take(2), ['s1', 's0']);
    });

    testWidgets('chooses the protocol of a city, and its order', (tester) async {
      final model = await open(tester);
      await model.choose(model.hubs.first, 's0');
      await wait(tester);
      navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => const ServersScreen()));
      await wait(tester);
      for (var i = 0; i < 20 && nameOf(now().context!) != 'Способ подключения'; i++) {
        await press(tester, LogicalKeyboardKey.arrowDown);
      }
      expect(nameOf(now().context!), 'Способ подключения');
      await tester.sendKeyEvent(LogicalKeyboardKey.select);
      await wait(tester);
      if (find.byType(ProtocolSheet).evaluate().isEmpty) {
        await tester.sendKeyEvent(LogicalKeyboardKey.select); // which city
        await wait(tester);
      }
      for (var i = 0; i < 6 && nameOf(now().context!) != 'Порядок для «Авто»'; i++) {
        await press(tester, LogicalKeyboardKey.arrowDown);
      }
      await tester.sendKeyEvent(LogicalKeyboardKey.select);
      await wait(tester);
      await wait(tester);
      expect(nameOf(now().context!), 'Xray Reality');
      await tester.sendKeyEvent(LogicalKeyboardKey.select);
      await wait(tester);
      await press(tester, LogicalKeyboardKey.arrowDown);
      expect(nameOf(now().context!), 'Не использовать');
      await tester.sendKeyEvent(LogicalKeyboardKey.select);
      await wait(tester);
      expect(model.hubs.first.protocolSkipped, {
        's0': {'xray'},
      });
    });

    testWidgets('settings offer nothing that this television does not have', (tester) async {
      final model = await open(tester, height: 6000);
      await wait(tester);
      expect(onTv, isTrue);
      expect(lacks, {'vpn', 'files', 'browser'});
      Future<void> show(Widget screen) async {
        navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => screen));
        await wait(tester);
      }

      for (final screen in [
        const SettingsScreen(),
        const HubsScreen(),
        for (final part in Part.values) PartScreen(part),
      ]) {
        await show(screen);
        for (final text in [
          'Держать VPN включённым',
          'Виджет на экран телефона',
          'Сохранить настройки в файл',
          'Взять настройки из файла', //
          'Свои подключения', 'Подключить телевизор', 'Как в системе',
        ]) {
          expect(find.text(text), findsNothing, reason: text);
        }
      }
      await show(const PartScreen(Part.app));
      expect(find.text('Тёмная'), findsOneWidget, reason: 'the theme of a television');
      await show(const PartScreen(Part.connection));
      await tester.tap(find.text('Включать вместе с телевизором'));
      await wait(tester);
      expect(model.autoStart, isFalse);
    });

    test('texts speak about a television', () {
      onTv = true;
      expect(trDevice('Этот телефон', 'This phone'), 'Этот телевизор');
    });
  });
}
