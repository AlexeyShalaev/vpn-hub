import 'dart:async';
import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/moving.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/connect.dart';
import 'package:vpnhub/screens/move.dart';
import 'package:vpnhub/screens/settings.dart';
import 'package:vpnhub/screens/tv.dart';

import 'app_test.dart' show Phone, hub, profile, server;
import 'own_test.dart' show file, key;

const _place = 'k=MDEyMzQ1Njc4OWFiY2RlZg&a=192.168.1.5%3A40000&n=Living+room';

/// The core of this device and the other device behind it, see core/move/do.go.
class _Other {
  _Other(Phone phone) {
    phone.answers['move'] = (text) async {
      final ask = jsonDecode(text! as String) as Map<String, dynamic>;
      asked.add(ask);
      return jsonEncode(switch (ask['do']) {
        'show' => {'code': '$movePage#$_place${ask['gives'] == true ? '&g=1' : ''}'},
        'next' => await came.future,
        'meet' => await met.future,
        _ => answer,
      });
    };
    phone.answers['ownMerge'] = (text) {
      merged = jsonDecode(text! as String) as Map<String, dynamic>;
      final from = merged!['from'] as Map<String, dynamic>, own = (merged!['own'] as List);
      return jsonEncode({
        'own': [...own, ...?(from['own'] as List?)],
        'subs': from['subs'] ?? const <Object>[],
        'added': [for (final o in (from['own'] as List).cast<Map<String, dynamic>>()) o['name']],
        'renewed': renewed,
        'off': off,
      });
    };
  }

  final asked = <Map<String, dynamic>>[];
  final came = Completer<Map<String, Object?>>(), met = Completer<Map<String, Object?>>();
  Map<String, Object?> answer = {};
  Map<String, dynamic>? merged;
  List<String> renewed = [], off = [];

  Map<String, dynamic> last(String what) => asked.lastWhere((a) => a['do'] == what);
}

class _Television extends Phone {
  _Television()
    : super(
        {
          'hubs': [hub('a', 'Дом')],
          'active': 'a',
        },
        {
          'a': profile([server('s1', 'Амстердам')]),
        },
      );

  @override
  Future<Object?> answer(MethodCall call) async => call.method == 'device'
      ? {'name': 'TV', 'os': 'Android 12', 'version': '0.18.0', 'tv': 'yes', 'lacks': 'vpn files browser'}
      : await super.answer(call);
}

void main() {
  setUp(() {
    chosenLanguage = 'ru';
    onComputer = onIPhone = onTv = false;
    lacks = const {};
  });
  tearDown(() {
    onComputer = onTv = false;
    lacks = const {};
  });

  Phone phone({List<Map<String, dynamic>> own = const [], bool empty = false}) => empty
      ? Phone(null, {})
      : Phone(
          {
            'hubs': [hub('a', 'Дом')],
            'active': 'a',
            'sites': ['bank.example'],
            if (own.isNotEmpty) 'own': own,
          },
          {
            'a': profile([server('s1', 'Амстердам')]),
          },
        );

  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 10; i++) {
      // the phone looks at its real networks
      await tester.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 2)));
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Future<AppModel> open(WidgetTester tester, Widget? screen, {Size size = const Size(390, 844)}) async {
    tester.view.physicalSize = size * 3;
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    await tester.pump(const Duration(milliseconds: 100));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    if (screen != null) {
      unawaited(
        tester
            .state<NavigatorState>(find.byType(Navigator).first)
            .push(MaterialPageRoute<void>(builder: (_) => screen)),
      );
    }
    await settle(tester);
    return model;
  }

  Future<void> tap(WidgetTester tester, String text) async {
    if (find.text(text).evaluate().isEmpty) {
      await tester.scrollUntilVisible(find.text(text), 200, scrollable: find.byType(Scrollable).last);
    }
    await tester.ensureVisible(find.text(text).last);
    await tester.pump();
    await tester.tap(find.text(text).last);
    await settle(tester);
  }

  final gives = parseMove('$movePage#$_place&g=1')!, waits = parseMove('vpnhub://move?$_place')!;

  test('a code of another device', () {
    expect((gives.name, gives.gives, waits.name, waits.gives), ('Living room', true, 'Living room', false));
    for (final text in [
      '',
      'https://hub.example',
      'https://evil.example/move/#$_place',
      '$movePage#n=x',
      'vpnhub://tv?$_place',
      'vpnhub://move?%',
    ]) {
      expect(parseMove(text), isNull, reason: text);
    }
  });

  testWidgets('a phone gives to a television that shows a code', (tester) async {
    final other = _Other(phone(own: [file('own-1', 'Работа'), file('own-2', 'Дача', on: false)]));
    await open(tester, MoveScreen.met(waits));
    expect(find.text('Передать на «Living room»?'), findsOneWidget);
    expect(find.text('2 подключения'), findsOneWidget);
    expect(find.textContaining('рассчитан на одно устройство'), findsOneWidget);
    await tap(tester, 'Настройки');
    await tap(tester, 'Передать');
    expect(find.text('Подтвердите на «Living room»'), findsOneWidget);
    final bundle = other.last('meet')['bundle'] as Map<String, dynamic>;
    expect([for (final o in bundle['own'] as List) (o as Map)['name']], ['Работа', 'Дача']);
    expect(jsonEncode(bundle), contains(key));
    expect(bundle.containsKey('settings'), isFalse);
    expect(jsonEncode(bundle), isNot(contains('t-a')), reason: 'the token of the hub stays');
    expect(other.last('meet')['code'], waits.code);
    other.met.complete({'name': 'Living room'});
    await settle(tester);
    expect(find.text('Теперь это есть и на «Living room».'), findsOneWidget);
  });

  testWidgets('nothing chosen is nothing to give', (tester) async {
    final other = _Other(phone());
    await open(tester, const MoveScreen(gives: true));
    expect(find.text('Свои подключения'), findsNothing);
    await tap(tester, 'Настройки');
    await tap(tester, 'Показать код');
    expect(other.asked, isEmpty);
  });

  testWidgets('a phone takes from another one', (tester) async {
    final it = phone(own: [file('own-1', 'Работа')]), other = _Other(it)..off = ['Дача'];
    final model = await open(tester, const MoveScreen(gives: false));
    expect(find.byType(CodePicture), findsOneWidget);
    expect((other.last('show')['gives'], other.last('show')['name']), (false, 'Телефон'));
    other.came.complete({
      'name': 'Pixel 8',
      'bundle': {
        'vpnHubParcel': 1,
        'own': [file('own-9', 'Дача')],
        'subs': [
          {'id': 'sub-1', 'name': 'Продавец', 'url': 'https://seller.example/a'},
        ],
        'settings': {
          'vpnHubSettings': 1,
          'sites': ['shop.example'],
          'theme': 'dark',
          'language': 'ru',
        },
        'hubs': [
          {'name': 'Дом', 'url': 'https://a.example'},
        ],
      },
    });
    await settle(tester);
    expect(find.text('Взять с «Pixel 8»?'), findsOneWidget);
    expect(find.text('Дача'), findsOneWidget);
    expect(model.own, hasLength(1), reason: 'nobody has said yes');
    await tap(tester, 'Взять');
    expect(other.last('answer')['yes'], isTrue);
    expect([for (final o in model.own) o.name], ['Работа', 'Дача']);
    expect(model.subs.single.url, 'https://seller.example/a');
    expect(model.sites, ['shop.example']);
    expect(find.text('Готово'), findsWidgets);
    expect(find.textContaining('те же сети уже идут'), findsOneWidget);
    expect(find.textContaining('Войти в'), findsNothing);
    expect(jsonEncode(it.state), contains('own-9'));
  });

  testWidgets('only the connections, and the settings stay', (tester) async {
    final other = _Other(phone());
    final model = await open(tester, MoveScreen.met(gives));
    expect(find.text('Подтвердите на «Living room»'), findsOneWidget);
    other.met.complete({
      'name': 'Computer',
      'bundle': {
        'own': [file('own-9', 'Дача')],
        'settings': {
          'vpnHubSettings': 1,
          'sites': ['shop.example'],
        },
      },
    });
    await settle(tester);
    await tap(tester, 'Настройки');
    await tap(tester, 'Взять');
    expect(model.own.single.name, 'Дача');
    expect(model.sites, ['bank.example']);
    expect(other.asked.map((a) => a['do']), isNot(contains('answer')), reason: 'the other device has its answer');
  });

  testWidgets('no is no', (tester) async {
    final other = _Other(phone());
    final model = await open(tester, const MoveScreen(gives: false));
    other.came.complete({
      'name': 'X',
      'bundle': {
        'own': [file('own-9', 'Дача')],
      },
    });
    await settle(tester);
    await tap(tester, 'Нет');
    expect(other.last('answer')['yes'], isFalse);
    expect(find.byType(MoveScreen), findsNothing);
    expect(model.own, isEmpty);
    expect(other.asked.last['do'], 'close');
  });

  testWidgets('a new phone gets everything and then signs in', (tester) async {
    final it = phone(empty: true), other = _Other(it);
    final model = await open(tester, null);
    await tap(tester, 'Перенести с другого устройства');
    other.came.complete({
      'name': 'Старый телефон',
      'bundle': {
        'own': [file('own-9', 'Дача')],
        'hubs': [
          {'name': 'Дом', 'url': 'https://hub.example'},
        ],
      },
    });
    await settle(tester);
    await tap(tester, 'Взять');
    expect(model.own.single.name, 'Дача');
    await tap(tester, 'Войти в hub.example');
    expect(tester.widget<AddressScreen>(find.byType(AddressScreen)).start, 'https://hub.example');
  });

  testWidgets('what may go wrong is told', (tester) async {
    for (final (failed, text) in [
      ('silent', 'не видит «Living room»'),
      ('refused', 'нажали «Нет»'),
      ('lost', 'отключилось раньше времени'),
      ('closed', 'уже не действует'),
    ]) {
      final other = _Other(phone());
      await open(tester, MoveScreen.met(gives));
      other.met.complete({'failed': failed});
      await settle(tester);
      expect(find.textContaining(text), findsOneWidget, reason: failed);
      await tap(tester, 'Понятно');
      expect(find.byType(MoveScreen), findsNothing);
      await tester.pumpWidget(const SizedBox());
    }
    final it = phone()..answers['move'] = (_) => throw PlatformException(code: 'failed');
    expect(it.calls, isEmpty);
    await open(tester, const MoveScreen(gives: false));
    expect(find.text('Не получилось. Попробуйте ещё раз.'), findsOneWidget);
  });

  testWidgets('an old code makes room for a new one', (tester) async {
    final it = phone();
    var shown = 0;
    final waiting = Completer<String>();
    it.answers['move'] = (text) {
      switch ((jsonDecode(text! as String) as Map)['do']) {
        case 'show':
          return '{"code": "$movePage#$_place&n=${++shown}"}';
        case 'next':
          return shown == 1 ? '{"failed": "closed"}' : waiting.future;
      }
      return '{}';
    };
    await open(tester, const MoveScreen(gives: false));
    expect(shown, 2);
    expect(find.byType(CodePicture), findsOneWidget);
  });

  testWidgets('a computer shows a code and has a link for another computer', (tester) async {
    final it = phone(own: [file('own-1', 'Работа')]), usual = Native.service;
    addTearDown(() => Native.service = usual);
    Native.service = const MethodChannel('vpnhub').invokeMethod;
    onComputer = true;
    final other = _Other(it);
    String? copied;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') copied = (call.arguments as Map)['text'] as String;
      return null;
    });
    await open(tester, const MoveScreen(gives: true), size: const Size(420, 700));
    expect(find.text('Сканировать код'), findsNothing);
    await tap(tester, 'Показать код');
    expect(other.last('show')['at'], isEmpty, reason: 'the core knows the cards of a computer better');
    await tap(tester, 'Скопировать ссылку');
    expect(copied, startsWith('$movePage#'));
    other.came.complete({'name': 'Pixel 8'});
    await settle(tester);
    expect(find.text('Передать на «Pixel 8»?'), findsOneWidget);
    expect(other.asked.map((a) => a['do']), isNot(contains('answer')));
    await tap(tester, 'Передать');
    expect(jsonEncode(other.last('answer')['bundle']), contains(key));
    expect(find.text('Теперь это есть и на «Pixel 8».'), findsOneWidget);
    onComputer = false;
  });

  testWidgets('a television gets by its code', (tester) async {
    final other = _Other(_Television());
    await open(tester, const MovingScreen(), size: const Size(960, 540));
    expect(find.text('Сохранить настройки в файл'), findsNothing);
    await tap(tester, 'Получить с другого устройства');
    expect(find.byType(CodeScreen), findsOneWidget);
    expect(find.text('Наведите камеру телефона на код'), findsOneWidget);
    other.came.complete({
      'name': 'Pixel 8',
      'bundle': {
        'own': [file('own-9', 'Дача')],
      },
    });
    await settle(tester);
    expect(find.text('Взять с «Pixel 8»?'), findsOneWidget);
  });
}
