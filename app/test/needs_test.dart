import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/needs.dart';
import 'package:vpnhub/report.dart';
import 'package:vpnhub/screens/needs.dart';
import 'package:vpnhub/screens/settings.dart';
import 'package:vpnhub/screens/traffic.dart';
import 'package:vpnhub/transfer.dart';
import 'package:vpnhub/words.dart';

import 'app_test.dart' show Phone, hub, profile, server;

const _gb = 1 << 30;

/// A phone whose core knows some services. What the check finds is in [here].
class Net {
  Net({Map<String, Object> more = const {'usage': true}, List<(String, String, String, num, num)>? used}) {
    items =
        used ??
        [
          ('steam', 'games', 'Steam', 41, 0),
          ('kinopoisk', 'video', 'Кинопоиск', 0, 12.6),
          ('youtube', 'video', 'YouTube', 10.2, 0),
          ('microsoft', 'work', 'Microsoft', 4, 2.3),
          ('cloudflare', 'cdn', 'Cloudflare', 0.5, 0),
          ('akamai', 'cdn', 'Akamai', 0.2, 0),
          ('knigi.example', 'site', 'knigi.example', 0, 1),
          ('Torrent', 'program', 'Torrent', 0.3, 0),
          ('', 'noname', '', 0.2, 0),
        ];
    phone =
        Phone(
            {
              'hubs': [hub('a', 'Дом')],
              'active': 'a',
              ...more,
            },
            {
              'a': profile([server('s1', 'Амстердам')]),
            },
          )
          ..status = {
            'state': 'on', 'hub': 'a', //
            'core': {
              'health': 'ok',
              'chain': ['VPN', 's1/xray'],
            },
          };
    phone.answers.addAll({
      'used': (_) => jsonEncode({
        'from': '2026-12-01',
        'items': [
          for (final (id, kind, name, vpn, direct) in items)
            {
              'id': id,
              'kind': kind,
              'name': name,
              'vpn': (vpn * _gb).round(),
              'direct': (direct * _gb).round(), //
            },
        ],
      }),
      'forgetUsed': (_) {
        items = [];
        here.clear();
        return null;
      },
      'openedPast': (_) => jsonEncode(here),
      'opensPast': (id) async {
        checked.add(id! as String);
        await gate?.future;
        final one = {'result': finds.$1, 'why': finds.$2, 'at': DateTime.now().toUtc().toIso8601String()};
        if (finds.$1 != 'unsure') here[id as String] = one;
        return jsonEncode({'id': id, ...one});
      },
      'service': (what) => switch (what) {
        'steam' || 'store.steampowered.com' => jsonEncode({
          'id': 'steam',
          'kind': 'games',
          'name': 'Steam',
          'sites': ['steampowered.com', 'steamcommunity.com'],
        }),
        'youtube' => jsonEncode({
          'id': 'youtube',
          'kind': 'video',
          'name': 'YouTube',
          'sites': ['youtube.com', 'ytimg.com'],
        }),
        _ => jsonEncode({
          'id': what,
          'kind': 'site',
          'name': what,
          'sites': [what],
        }),
      },
      'led': (_) => led,
      'guard': (_) => null,
    });
  }

  late List<(String, String, String, num, num)> items;
  late final Phone phone;
  final here = <String, Map<String, Object>>{}, checked = <String>[];
  (String, String) finds = ('opens', '');
  Completer<void>? gate;
  String led = '{}';

  void opens(String id, [String result = 'opens', String why = '']) =>
      here[id] = {'result': result, 'why': why, 'at': DateTime.now().toUtc().toIso8601String()};
}

Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

Future<void> tap(WidgetTester tester, Finder what) async {
  await tester.ensureVisible(what);
  await settle(tester);
  await tester.tap(what);
  await settle(tester);
}

Future<AppModel> open(WidgetTester tester, [Widget? screen]) async {
  tester.view.physicalSize = Size(390 * 2, screen == null ? 844 * 2 : 1700 * 2); // a list builds only what is seen
  tester.view.devicePixelRatio = 2;
  addTearDown(tester.view.reset);
  final model = AppModel();
  await model.load();
  chosenLanguage = 'ru';
  await tester.pumpWidget(VpnHubApp(model));
  addTearDown(() => tester.pumpWidget(const SizedBox()));
  await settle(tester);
  if (screen != null) {
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => screen));
    await settle(tester);
  }
  return model;
}

void main() {
  setUp(() => onComputer = onIPhone = false);

  testWidgets('nothing is counted before the person agrees', (tester) async {
    final net = Net(more: const {});
    final model = await open(tester, const SettingsScreen());
    await tap(tester, find.text('Что куда идёт'));
    await tap(tester, find.text('Трафик по сервисам'));
    expect(net.phone.calls, isNot(contains('used')));
    expect(find.text('Steam'), findsNothing);
    expect(find.textContaining('на хаб не уходят'), findsOneWidget);
    await tap(tester, find.text('Считать трафик по сервисам'));
    expect((model.usage, net.phone.state!['usage']), (true, true));
    expect(net.phone.calls, contains('guard'));
    expect(net.phone.calls, isNot(contains('restart')));
    expect(find.text('Steam'), findsOneWidget);
    expect(find.text('41,0 ГБ'), findsOneWidget);
  });

  testWidgets('the list tells what took how much and which way it goes', (tester) async {
    final net = Net(
      more: const {
        'usage': true,
        'services': {'microsoft': 'auto', 'youtube': 'direct', 'work.example': 'vpn'},
      },
    );
    await open(tester, const NeedsScreen());
    expect(find.text('56,4 ГБ'), findsOneWidget);
    expect(find.text('15,9 ГБ'), findsOneWidget);
    Finder about(String name) => find.descendant(
      of: find.ancestor(of: find.text(name), matching: find.byType(InkWell)).first,
      matching: find.byType(Text),
    );
    String line(String name) => [for (final t in tester.widgetList<Text>(about(name))) t.data].join(' | ');
    expect(line('Steam'), 'Steam | Через VPN | 41,0 ГБ');
    expect(line('Кинопоиск'), 'Кинопоиск | Напрямую | 12,6 ГБ');
    expect(line('YouTube'), 'YouTube | Напрямую | 10,2 ГБ');
    expect(line('Microsoft'), 'Microsoft | Само, сейчас через VPN | 6,3 ГБ');
    expect(line('work.example'), 'work.example | Через VPN', reason: 'chosen on another day and not used yet');
    expect(line('Общие серверы'), 'Общие серверы | Одни и те же у многих сайтов | 717 МБ');
    expect(line('Программы'), 'Программы | Torrent | 307 МБ');
    expect(find.text('С вашим выбором через VPN пойдёт около 48,5 ГБ за 30 дней'), findsOneWidget);
    net.opens('microsoft');
    await tester.pump(const Duration(seconds: 10));
    await settle(tester);
    expect(line('Microsoft'), 'Microsoft | Само, сейчас напрямую | 6,3 ГБ');
  });

  testWidgets('a way of a service works at once and can be taken back', (tester) async {
    final net = Net();
    final model = await open(tester, const NeedsScreen());
    await tap(tester, find.text('Steam'));
    expect(find.text('41,0 ГБ за 30 дней, через VPN'), findsOneWidget);
    expect(find.text('Как в общих настройках'), findsNothing);
    expect(net.checked, isEmpty, reason: 'the provider would see the name');
    await tap(tester, find.text('Напрямую'));
    expect(net.phone.state!['services'], {'steam': 'direct'});
    expect(directText(model), 'Российские сайты и ещё\u00a01 напрямую');
    await tap(tester, find.text('Проверить'));
    expect(net.checked, ['steam']);
    expect(find.text('Открывается'), findsOneWidget);
    net.finds = ('closed', 'frozen');
    await tap(tester, find.text('Проверить ещё раз'));
    expect(find.text('Открывается, но замирает'), findsOneWidget);
    expect(find.textContaining('Лучше «Само»'), findsOneWidget);
    await tap(tester, find.text('Само'));
    expect(net.phone.state!['services'], {'steam': 'auto'});
    expect(find.textContaining('В этой сети: через VPN'), findsOneWidget);
    await tap(tester, find.text('Как в общих настройках'));
    expect(net.phone.state!.containsKey('services'), isFalse);
    await tap(tester, find.text('Сайты сервиса'));
    expect(find.text('steamcommunity.com'), findsOneWidget);
    expect(net.phone.calls, isNot(contains('restart')));
  });

  testWidgets('a doubt is shown and not remembered', (tester) async {
    final net = Net()..finds = ('unsure', 'network');
    await open(tester, const ServiceScreen('steam', 'Steam'));
    await tap(tester, find.text('Проверить'));
    expect(find.text('Не получилось проверить'), findsOneWidget);
    expect(net.here, isEmpty);
  });

  testWidgets('a service with a city of its own', (tester) async {
    final net = Net(
      more: const {
        'ways': [
          {
            'id': 'one',
            'server': 's1',
            'sites': ['steampowered.com', 'lab.example'],
          },
        ],
      },
    );
    final model = await open(tester, const ServiceScreen('steam', 'Steam'));
    expect(find.text('Через: Амстердам'), findsOneWidget);
    await tap(tester, find.text('Напрямую'));
    expect(net.phone.state!['services'], {'steam': 'direct'});
    expect(model.ways.single.sites, ['lab.example'], reason: 'the other site keeps its city');
    expect(find.text('Через: Амстердам'), findsNothing);
    await tester.pump(const Duration(seconds: 1)); // the VPN takes the city away
  });

  testWidgets('a service inside a wider way leads to it', (tester) async {
    Net(
      more: const {
        'ways': [
          {'id': 'one', 'server': 's1', 'set': 'ai'},
        ],
      },
    ).led = '{"steampowered.com": "s1"}';
    await open(tester, const ServiceScreen('steam', 'Steam'));
    expect(find.text('Идёт своим путём'), findsOneWidget);
    expect(find.text('Само'), findsNothing);
    await tap(tester, find.text('Идёт своим путём'));
    expect(find.text('Убрать свой путь'), findsOneWidget);
  });

  testWidgets('a site that is open now leads to its service', (tester) async {
    Net().phone.connections = [
      {'id': '1', 'site': 'store.steampowered.com', 'way': 's1/xray', 'bytes': 5000},
    ];
    await open(tester, const TrafficScreen());
    await tap(tester, find.text('store.steampowered.com'));
    expect(find.text('Куда пускать'), findsOneWidget);
    expect(find.text('Steam'), findsOneWidget);
  });

  group('the advice', () {
    testWidgets('asks before it checks, and nothing changes until the person agrees', (tester) async {
      final net = Net()..gate = Completer();
      final model = await open(tester);
      final line = find.text('Steam занял 41,0 ГБ из 56,4 ГБ. Нужен ли ему VPN?');
      expect(line, findsOneWidget);
      expect(net.checked, isEmpty);
      await tap(tester, line);
      expect(find.text('Нужен ли Steam VPN?'), findsOneWidget);
      await tap(tester, find.text('Проверить'));
      net.gate!.complete();
      await settle(tester);
      expect(find.text('Пустить Steam напрямую?'), findsOneWidget);
      expect(find.text('≈ 15,4 ГБ'), findsOneWidget);
      expect(model.needs, isEmpty);
      await tap(tester, find.text('Пустить напрямую'));
      expect(net.phone.state!['services'], {'steam': 'auto'});
      expect(find.textContaining('Steam теперь идёт напрямую'), findsOneWidget);
      expect(find.byType(AdviceLine), findsNothing);
      expect(net.phone.calls, isNot(contains('restart')));
    });

    testWidgets('what needs the VPN stays in it and is not asked about again', (tester) async {
      final net = Net()..finds = ('refuses', '');
      final model = await open(tester);
      await tap(tester, find.byType(AdviceLine));
      await tap(tester, find.text('Проверить'));
      expect(find.text('Оставляем Steam в VPN'), findsOneWidget);
      await tap(tester, find.text('Понятно'));
      expect(model.quiet, ['steam']);
      expect(model.needs, isEmpty);
      expect(find.byType(AdviceLine), findsNothing);
      expect(net.checked, ['steam']);
    });

    for (final (button, quiet) in [
      ('Не сейчас', <String>[]),
      ('Больше не советовать про Steam', ['steam']),
    ]) {
      testWidgets('"$button"', (tester) async {
        final net = Net();
        final model = await open(tester);
        await tap(tester, find.byType(AdviceLine));
        await tap(tester, find.text(button));
        expect(find.byType(AdviceLine), findsNothing);
        expect(net.phone.state!['quiet'] ?? <String>[], quiet);
        await model.seekAdvice();
        expect(model.adviceNow, isNull, reason: 'not more often than once a week');
        expect(net.checked, isEmpty);
      });
    }

    for (final (what, more, items) in [
      ('the counting is off', <String, Object>{}, null),
      (
        'only the chosen sites use the VPN',
        <String, Object>{
          'usage': true,
          'onlySites': true,
          'vpnSites': ['a.example'],
        },
        null,
      ),
      (
        'the way is chosen',
        <String, Object>{
          'usage': true,
          'services': {'steam': 'vpn'},
        },
        null,
      ),
      ('it is small', <String, Object>{'usage': true}, [('steam', 'games', 'Steam', 1, 0)]),
      ('nobody can choose it', <String, Object>{'usage': true}, [('akamai', 'cdn', 'Akamai', 50, 0)]),
      ('the site is in no service', <String, Object>{'usage': true}, [('a.example', 'site', 'a.example', 50, 0)]),
      (
        'there was one this week',
        <String, Object>{
          'usage': true,
          'advice': Advice(
            id: 'youtube',
            name: 'YouTube',
            vpn: 1,
            all: 2,
            at: DateTime.now().subtract(const Duration(days: 5)),
          ).toJson(),
        },
        null,
      ),
    ]) {
      testWidgets('is silent when $what', (tester) async {
        Net(more: more, used: items);
        final model = await open(tester);
        expect(model.adviceNow?.id, isNot('steam'));
        expect(find.byType(AdviceLine), findsNothing);
      });
    }

    testWidgets('comes again after a week, about the next one', (tester) async {
      final old = DateTime.now().subtract(const Duration(days: 8));
      final net = Net(
        more: {
          'usage': true,
          'quiet': ['steam'],
          'advice': Advice(id: 'steam', name: 'Steam', vpn: 1, all: 2, at: old, answered: true).toJson(),
        },
        used: [('steam', 'games', 'Steam', 41, 0), ('youtube', 'video', 'YouTube', 30, 0)],
      )..opens('youtube');
      await open(tester);
      expect(find.text('YouTube занял 30,0 ГБ из 71,0 ГБ. Без VPN он здесь открывается'), findsOneWidget);
      expect(net.checked, isEmpty);
    });

    testWidgets('does not offer what is known to be closed here', (tester) async {
      Net(used: [('youtube', 'video', 'YouTube', 30, 0)]).opens('youtube', 'closed', 'connect');
      await open(tester);
      expect(find.byType(AdviceLine), findsNothing);
    });
  });

  testWidgets('turning the counting off and clearing it ask first', (tester) async {
    final net = Net();
    final model = await open(tester, const CountingScreen());
    await tap(tester, find.text('Очистить учёт'));
    await tap(tester, find.text('Отмена'));
    expect(net.phone.calls, isNot(contains('forgetUsed')));
    await tap(tester, find.text('Очистить учёт'));
    await tap(tester, find.text('Очистить'));
    expect(net.phone.calls, contains('forgetUsed'));
    expect(model.advice, isNull);
    await tap(tester, find.text('Считать трафик по сервисам'));
    await tap(tester, find.text('Выключить'));
    expect((model.usage, net.phone.state!['usage']), (false, false));
  });

  testWidgets('nothing overflows on a small phone with large text', (tester) async {
    tester.platformDispatcher.textScaleFactorTestValue = 1.6;
    addTearDown(tester.platformDispatcher.clearAllTestValues);
    final net = Net(
      more: {
        'usage': true,
        'services': {'steam': 'auto'},
      },
    )..opens('steam', 'closed', 'frozen');
    await open(tester);
    tester.view.physicalSize = const Size(320 * 2, 560 * 2);
    final advice = Advice(id: 'youtube', name: 'YouTube', vpn: 41 * _gb, all: 60 * _gb, at: DateTime.now());
    for (final ready in [false, true]) {
      if (ready) net.opens('youtube');
      for (final screen in [
        const NeedsScreen(),
        const ServiceScreen('steam', 'Steam'),
        const CountingScreen(),
        Material(child: AdviceSheet(advice)),
      ]) {
        navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => screen));
        await settle(tester);
        expect(tester.takeException(), isNull);
      }
    }
  });

  test('the numbers stay on the device', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final net = Net(
      more: {
        'usage': true,
        'services': {'steam': 'auto', 'private.example': 'direct'},
        'advice': Advice(id: 'steam', name: 'Steam', vpn: 7, all: 9, at: DateTime.now()).toJson(),
      },
    );
    net.phone.answers['journal'] = (_) => null;
    final model = AppModel();
    await model.load();
    final about = await report(model, const {});
    expect(about, contains('Counting: true, chosen for services: 0 vpn, 1 direct, 1 auto'));
    expect(about, isNot(contains('private.example')));
    final text = settingsFile(model), file = jsonDecode(text) as Map<String, dynamic>;
    expect(file['services'], {'steam': 'auto', 'private.example': 'direct'});
    expect(file.keys, isNot(contains('advice')));
    expect(file.keys, isNot(contains('usage')));
    Net(more: const {});
    final there = AppModel();
    await there.load();
    await takeSettings(there, text);
    expect((there.usage, there.needs['steam']), (false, Need.auto));
  });
}
