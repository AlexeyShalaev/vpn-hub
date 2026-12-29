import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/report.dart';
import 'package:vpnhub/transfer.dart';

import 'app_test.dart' show Phone, hub, profile, server;

int _ago(Duration time) => DateTime.now().subtract(time).millisecondsSinceEpoch;

/// Ads and fraud: the screen of core/guard.go.
void main() {
  setUp(() => onComputer = onIPhone = false);

  Phone phone({bool lists = true, Map<String, Object> more = const {}}) {
    final answer = profile([server('s1', 'Амстердам')]);
    if (lists) {
      (answer['profile'] as Map)['lists'] = {
        'ads': {'digest': 'a', 'count': 103991, 'at': _ago(const Duration(hours: 5)) ~/ 1000},
        'fraud': {'digest': 'b', 'count': 158092, 'at': _ago(const Duration(hours: 5)) ~/ 1000},
        'strange': 'from a newer hub',
      };
    }
    return Phone(
        {
          'hubs': [hub('a', 'Дом')],
          'active': 'a',
          ...more,
        },
        {'a': answer},
      )
      ..status = {
        'state': 'on', 'hub': 'a', //
        'core': {
          'health': 'ok',
          'chain': ['VPN', 's1/xray'],
        },
      };
  }

  void closes(Phone phone, List<(String, String)> sites) => phone.answers['closed'] = (_) => jsonEncode([
    for (final (site, list) in sites) {'site': site, 'list': list, 'count': 2, 'at': _ago(const Duration(minutes: 3))},
  ]);

  Future<AppModel> open(WidgetTester tester, Phone phone) async {
    tester.view.physicalSize = const Size(390 * 3, 844 * 3);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    await tester.pump(const Duration(milliseconds: 100));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    return model;
  }

  Future<void> tap(WidgetTester tester, Finder what) async {
    if (what.evaluate().isEmpty) await tester.scrollUntilVisible(what, 200, scrollable: find.byType(Scrollable).last);
    await tester.ensureVisible(what);
    await tester.pump();
    await tester.tap(what);
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Future<void> openBlocked(WidgetTester tester) async {
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Защита'));
    await tap(tester, find.text('Закрытые и разрешённые сайты'));
  }

  Finder allow(int i) => find.text('Разрешить').at(i);

  testWidgets('a choice takes effect without a new connection', (tester) async {
    final it = phone();
    final model = await open(tester, it);
    await openBlocked(tester);
    expect(find.textContaining('158\u00a0092 имени, обновлён 5 часов назад'), findsOneWidget);
    expect(find.text('Пока ничего'), findsOneWidget);
    expect((model.fraud, model.noAds), (true, false));
    await tap(tester, find.text('Блокировать рекламу'));
    await tap(tester, find.text('Защита от мошенников'));
    expect((it.state!['fraud'], it.state!['noAds']), (false, true));
    await tester.pump(const Duration(seconds: 2));
    expect(it.calls.where((c) => c == 'guard'), hasLength(2));
    expect(it.calls, isNot(contains('restart')));
  });

  testWidgets('ads are allowed with one tap, fraud with a question', (tester) async {
    final it = phone(more: {'noAds': true});
    closes(it, [('ads.example', 'ads'), ('swindle.ru', 'fraud')]);
    final model = await open(tester, it);
    await openBlocked(tester);
    expect(tester.getTopLeft(find.text('swindle.ru')).dy, lessThan(tester.getTopLeft(find.text('ads.example')).dy));
    expect(find.text('Мошенники, 3 минуты назад'), findsOneWidget);

    await tap(tester, allow(0));
    expect(find.text('Открыть swindle.ru?'), findsOneWidget);
    await tap(tester, find.text('Отмена'));
    expect(model.allowed, isEmpty);
    await tap(tester, allow(1));
    expect(it.state!['allowed'], ['ads.example']);
    await tap(tester, allow(0));
    await tap(tester, find.text('Всё равно открыть'));
    expect(it.state!['allowed'], ['swindle.ru', 'ads.example']);
    expect(find.text('Пока ничего'), findsOneWidget);

    await tap(tester, find.byTooltip('Убрать ads.example'));
    expect(it.state!['allowed'], ['swindle.ru']);
    expect(find.text('ads.example'), findsOneWidget, reason: 'it was closed since the VPN is on');
    await tap(tester, find.text('Добавить'));
    await tester.enterText(find.byType(TextField), 'One.example two.example');
    await tap(tester, find.text('Добавить').last);
    expect(it.state!['allowed'], ['one.example', 'two.example', 'swindle.ru']);
    await tap(tester, find.text('Убрать все'));
    expect(it.state!['allowed'], isEmpty);
    expect(it.calls, isNot(contains('restart')));
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('without lists of the hub there is no promise', (tester) async {
    final model = await open(tester, phone(lists: false));
    expect(model.closesFraud, isFalse);
    await openBlocked(tester);
    expect(find.text('Защита от мошенников'), findsNothing);
    expect(find.textContaining('Списка мошенников нет'), findsOneWidget);
    expect(find.textContaining('встроен в приложение'), findsOneWidget);
  });

  testWidgets('a closed site of fraud is on the main screen until somebody looks', (tester) async {
    final it = phone();
    final model = await open(tester, it);
    void news(Duration time) => it.status = {
      ...it.status,
      'core': {
        ...it.status['core'] as Map,
        'guard': {
          'closed': {'fraud': 1},
          'news': {'site': 'swindle.ru', 'at': _ago(time)},
        },
      },
    };
    news(const Duration(hours: 1));
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(model.closedNews, isNull, reason: 'it is old');
    news(const Duration(seconds: 5));
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    await tap(tester, find.text('Закрыт сайт мошенников: swindle.ru'));
    expect(find.text('Реклама и мошенники'), findsOneWidget);
    navigator.currentState!.pop();
    await tester.pump(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('Закрыт сайт мошенников: swindle.ru'), findsNothing);
  });

  testWidgets('a computer tells once, and the message leads to the screen', (tester) async {
    final it = phone();
    onComputer = true;
    final former = Native.service;
    Native.service = (method, args) => const MethodChannel('vpnhub').invokeMethod(method, args);
    addTearDown(() => Native.service = former);
    await open(tester, it);
    it.status = {
      ...it.status,
      'core': {
        ...it.status['core'] as Map,
        'guard': {
          'news': {'site': 'swindle.ru', 'at': _ago(const Duration(seconds: 1))},
        },
      },
    };
    await tester.pump(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(it.messages.map((m) => m['title']), ['Закрыт сайт swindle.ru']);
    await tester.binding.defaultBinaryMessenger.handlePlatformMessage(
      'vpnhub',
      const StandardMethodCodec().encodeMethodCall(const MethodCall('do', 'closed')),
      (_) {},
    );
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text('Защита от мошенников'), findsOneWidget);
  });

  testWidgets('a closed site among the open ones leads to allowing it', (tester) async {
    final it = phone(more: {'noAds': true})
      ..connections = [
        {'id': '1', 'site': 'ads.example', 'way': 'REJECT', 'bytes': 0},
        {'id': '2', 'site': 'lost.example', 'way': 'REJECT', 'bytes': 0},
      ];
    closes(it, [('ads.example', 'ads')]);
    await open(tester, it);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Что куда идёт'));
    await tap(tester, find.text('Что идёт через VPN'));
    await tap(tester, find.text('Открыто сейчас'));
    await tap(tester, find.text('lost.example'));
    expect(find.text('Для этого сайта сейчас нет пути'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5));
    await tap(tester, find.text('ads.example'));
    expect(find.text('Защита от мошенников'), findsOneWidget);
  });

  testWidgets('the choice moves to another device, and the report has only numbers', (tester) async {
    final it = phone(
      more: {
        'fraud': false,
        'allowed': <Object>['secret.example'],
      },
    );
    it.status = {
      ...it.status,
      'core': {
        ...it.status['core'] as Map,
        'guard': {
          'closed': {'fraud': 3},
          'news': {'site': 'secret.ru', 'at': 5},
        },
      },
    };
    final model = await open(tester, it);
    final text = await report(model, const {});
    expect(text, contains('Fraud: false, closed 3 times'));
    expect(text, contains('fraud 158092'));
    expect(text, contains('allowed: 1'));
    expect(text, isNot(contains('secret')));

    final file = settingsFile(model);
    await model.change(() {
      model.fraud = true;
      model.allowed.clear();
    });
    expect(await takeSettings(model, file), isTrue);
    expect([model.fraud, ...model.allowed], [false, 'secret.example']);
    expect(await takeSettings(model, '{"vpnHubSettings": 1}'), isTrue);
    expect([model.fraud, ...model.allowed], [true], reason: 'a file of an older app');
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('an iPhone has only the list that is built in', (tester) async {
    onIPhone = true;
    await open(tester, phone());
    await openBlocked(tester);
    expect(find.text('Защита от мошенников'), findsNothing);
    expect(find.text('Список рекламы встроен в приложение.'), findsOneWidget);
  });

  testWidgets('nothing overflows on a small phone with large text', (tester) async {
    final it = phone(
      more: {
        'noAds': true,
        'allowed': <Object>['a-very-long-name-of-a-site.example.com', 'b.example'],
      },
    );
    closes(it, [('another-very-long-name-of-a-site.example.com', 'fraud'), ('ads.example', 'ads')]);
    final model = await open(tester, it);
    tester.view.physicalSize = const Size(320 * 2, 568 * 2);
    tester.view.devicePixelRatio = 2;
    tester.platformDispatcher.textScaleFactorTestValue = 1.5;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    await openBlocked(tester);
    for (final lang in ['en', 'ru']) {
      await model.change(() => chosenLanguage = lang);
      await tester.pump(const Duration(seconds: 1));
      await tester.drag(find.byType(Scrollable).last, const Offset(0, -600));
      await tester.pump(const Duration(seconds: 1));
    }
  });
}
