import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/own.dart';
import 'package:vpnhub/report.dart';
import 'package:vpnhub/screens/settings.dart';
import 'package:vpnhub/screens/sites.dart';
import 'package:vpnhub/screens/own.dart';
import 'package:vpnhub/screens/ways.dart';
import 'package:vpnhub/transfer.dart';
import 'package:vpnhub/ways.dart';

import 'app_test.dart' show Phone, hub, profile, server;
import 'own_test.dart' show file;

Map<String, dynamic> way(
  String id,
  String server, {
  String set = '',
  List<String> sites = const [],
  String app = '',
  String name = '',
  String proto = '',
}) => {
  'id': id, 'server': server, 'set': set, 'sites': sites, 'app': app, 'title': app, 'name': name, 'proto': proto, //
};

/// Several ways at the same time: the screens of core/ways.go.
void main() {
  setUp(() {
    onComputer = false;
    onIPhone = false;
  });

  Phone phone(
    List<Map<String, dynamic>> ways, {
    Map<String, dynamic> health = const {},
    Map<String, Object> more = const {},
  }) {
    final phone =
        Phone(
            {
              'hubs': [hub('a', 'Дом')],
              'active': 'a',
              'own': [
                file('own-aaaa', 'Кластер'),
                file('own-bbbb', 'Дача', networks: ['0.0.0.0/0'], on: false),
              ],
              'ways': ways,
              ...more,
            },
            {
              'a': profile([server('s1', 'Амстердам'), server('s2', 'Хельсинки')]),
            },
          )
          ..status = {
            'state': 'on', 'hub': 'a', //
            'core': {
              'health': 'ok',
              'chain': ['VPN', 's1/xray'],
              'ways': health,
            },
          }
          ..apps = [
            {'id': 'org.example.tv', 'name': 'Кино', 'system': false},
          ];
    phone.answers.addAll({
      'ownLook': (_) => '{"clash": [], "home": []}',
      'ownProbe': (_) => '{"ms": 30}',
      'led': (text) => (text! as String).contains('video.example"') ? '{"video.example": "s2"}' : '{}',
    });
    return phone;
  }

  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Future<AppModel> open(WidgetTester tester, [Widget? screen]) async {
    tester.view.physicalSize = const Size(400 * 2, 1400 * 2);
    tester.view.devicePixelRatio = 2;
    addTearDown(tester.view.reset);
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    if (screen != null) navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => screen));
    await settle(tester);
    return model;
  }

  Future<void> tap(WidgetTester tester, String text) async {
    await tester.tap(find.text(text).last);
    await settle(tester);
  }

  List<dynamic> saved(Phone phone) => phone.state!['ways'] as List? ?? const [];

  testWidgets('a ready set, sites and an app get their servers', (tester) async {
    final p = phone([]);
    await open(tester, const WaysScreen());
    await tap(tester, 'Добавить');
    await tap(tester, 'YouTube');
    await tap(tester, 'Хельсинки');
    expect(
      saved(p).single,
      allOf(containsPair('set', 'youtube'), containsPair('server', 's2'), containsPair('proto', '')),
    );
    expect(find.text('Через: Хельсинки'), findsOneWidget);
    expect(p.calls, containsAllInOrder(['save', 'restart']));

    await tap(tester, 'Добавить');
    expect(find.text('YouTube'), findsOneWidget, reason: 'the set has a way already');
    await tap(tester, 'Сайты');
    await tester.enterText(find.byType(TextField), 'Video.example\nlab.example');
    await tap(tester, 'Добавить');
    expect(find.text('Кластер'), findsNothing, reason: 'this file is only for its networks');
    await tap(tester, 'Дача');
    expect(
      saved(p).last,
      allOf(containsPair('sites', ['video.example', 'lab.example']), containsPair('server', 'own-bbbb')),
    );
    expect((p.state!['own'] as List).last['on'], true, reason: 'its sites would be closed otherwise');
    expect(find.textContaining('другим путём они не пойдут'), findsOneWidget);

    await tap(tester, 'Добавить');
    await tap(tester, 'Приложение');
    await tap(tester, 'Кино');
    await tap(tester, 'Амстердам');
    expect(saved(p).last, allOf(containsPair('app', 'org.example.tv'), containsPair('server', 's1')));
    expect(saved(p), hasLength(3));
  });

  testWidgets('another city, a protocol, fewer sites and the end of a way', (tester) async {
    final p = phone([
      way('one', 's1', sites: ['video.example', 'lab.example']),
      way('two', 's1', set: 'telegram'),
    ]);
    final model = await open(tester, const WaysScreen());
    await tap(tester, 'video.example и ещё\u00a01');
    await tap(tester, 'Способ');
    await tap(tester, 'Outline');
    expect(saved(p).first['proto'], 'outline');
    await tap(tester, 'Куда');
    await tap(tester, 'Хельсинки');
    expect(saved(p).first, allOf(containsPair('server', 's2'), containsPair('proto', '')));
    await tester.tap(find.byTooltip('Убрать video.example'));
    await settle(tester);
    expect(saved(p).first['sites'], ['lab.example']);
    await model.siteInWay('one', ['new.example']);
    await model.addWay(model.way('two')!);
    expect(saved(p), hasLength(2));
    await settle(tester);
    await tap(tester, 'Убрать свой путь');
    expect(saved(p).single['set'], 'telegram');
  });

  testWidgets('one line on the main screen, and it warns', (tester) async {
    final p = phone([way('one', 's2', set: 'youtube'), way('two', 's1', set: 'telegram', proto: 'outline')]);
    await open(tester);
    // together with the own file, as nothing needs attention
    expect(find.text('Своим путём: YouTube, Кластер и ещё\u00a01'), findsOneWidget);
    expect(find.textContaining('Хельсинки'), findsNothing);
    Future<void> hear(Map<String, dynamic> ways) async {
      p.status = {
        ...p.status,
        'core': {...p.status['core'] as Map, 'ways': ways},
      };
      await settle(tester);
    }

    await hear({'s1/outline': 'away', 's2': 'ok'});
    expect(find.text('Telegram: Амстердам не отвечает, идёт обычным путём, и ещё\u00a01'), findsOneWidget);
    expect(find.text('VPN включён'), findsOneWidget, reason: 'the rest works');
    expect(find.textContaining('Кластер'), findsOneWidget, reason: 'each kind says its own then');
    await hear({'s1/outline': 'ok', 's2': 'ok'});
    await tester.tap(find.textContaining('Своим путём'));
    await settle(tester);
    expect(find.text('YouTube: через Хельсинки, и ещё\u00a01'), findsOneWidget);
    await tester.tap(find.text('Свои подключения'));
    await settle(tester);
    expect(find.byType(OwnScreen), findsOneWidget);
    navigator.currentState!.pop();
    await settle(tester);
    p.status = {'state': 'off'};
    await settle(tester);
    expect(find.textContaining('YouTube'), findsNothing);
  });

  testWidgets('the sites of a silent own file are closed', (tester) async {
    final p = phone([way('one', 'own-bbbb', set: 'ai')]);
    final model = await open(tester, const WaysScreen());
    expect(find.text('Дача: файл выключен, закрыто'), findsOneWidget);
    await model.turnOwn('own-bbbb', true);
    p.status = {
      ...p.status,
      'core': {
        ...p.status['core'] as Map,
        'own': {'own-bbbb': 'down'},
      },
    };
    await settle(tester);
    expect(find.text('Дача не отвечает, закрыто'), findsOneWidget);
  });

  testWidgets('a direct site with a way of its own says so', (tester) async {
    phone(
      [
        way('one', 's2', sites: ['video.example']),
      ],
      more: {
        'sites': ['video.example', 'bank.example'],
      },
    );
    final model = await open(tester);
    expect(find.text('Российские сайты и ещё\u00a01 напрямую'), findsOneWidget, reason: 'only the bank');
    await model.change(() => model.sites.remove('bank.example'));
    await settle(tester);
    expect(find.text('Российские сайты напрямую'), findsOneWidget);
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => const SitesScreen()));
    await settle(tester);
    expect(find.text('Свой путь: Хельсинки'), findsOneWidget);
  });

  testWidgets('where it does not work there is nothing to choose', (tester) async {
    phone([way('one', 's2', set: 'youtube')]);
    onIPhone = true;
    await open(tester, const PartScreen(Part.ways));
    expect(find.text('Напрямую'), findsOneWidget);
    expect(find.text('Свой путь'), findsNothing);
    expect(find.textContaining('YouTube'), findsNothing);
  });

  testWidgets('nothing overflows on a small phone with large text', (tester) async {
    tester.platformDispatcher.textScaleFactorTestValue = 1.6;
    addTearDown(tester.platformDispatcher.clearAllTestValues);
    phone(
      [
        way('one', 's2', sites: ['a-very-long-name-of-a-site.video.example', 'lab.example']),
        way('two', 'own-bbbb', set: 'ai'),
      ],
      health: {'s2': 'away'},
    );
    final model = await open(tester);
    tester.view.physicalSize = const Size(320 * 2, 560 * 2);
    for (final screen in [
      const WaysScreen(),
      const WayScreen('one'),
      WhereScreen(model.way('two')!),
      const ChooseAppScreen(),
    ]) {
      navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => screen));
      await settle(tester);
      expect(tester.takeException(), isNull);
    }
  });

  test('ways travel with the settings, and the report has no sites', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final p = phone([
      way('one', 's2', sites: ['video.example'], name: 'Хельсинки'),
      way('two', 'own-bbbb', set: 'ai', name: 'Дача'),
      way('three', 's1', app: 'org.example.tv', name: 'Амстердам'),
      way('four', 'gone', set: 'telegram', name: 'Рига'),
    ]);
    p.answers['journal'] = (_) => null;
    final model = AppModel();
    await model.load();
    final about = await report(model, const {});
    expect(about, contains('Own way: 1 sites → Хельсинки, automatic, fine'));
    expect(about, contains('Own way: ai → own connection 2, automatic, silent, closed'));
    expect(about, contains('Own way: an app → Амстердам, automatic, fine'));
    expect(about, contains('Own way: telegram → a server that is gone, automatic, silent, goes the usual way'));
    for (final private in ['video.example', 'org.example', 'Дача']) {
      expect(about, isNot(contains(private)));
    }

    final text = settingsFile(model);
    final other = phone([]);
    other.profiles['a'] = profile([server('z1', 'Хельсинки'), server('z2', 'Амстердам')]);
    final there = AppModel();
    await there.load();
    await takeSettings(there, text);
    expect(
      [for (final w in there.ways) w.server],
      ['z1', 'own-bbbb', 'z2', 'gone'],
      reason: 'the same cities under other ids',
    );
    await takeSettings(there, text, system: 'another');
    expect(there.ways.where((w) => w.app.isNotEmpty), isEmpty, reason: 'the apps of another system');
    await takeSettings(
      there,
      jsonEncode({
        ...jsonDecode(text) as Map,
        'ways': [
          'x',
          {'sites': 5},
          {'set': 'nothing', 'server': 's'},
        ],
      }),
    );
    expect(there.ways, isEmpty);
    await there.load();
    await resetSettings(model);
    expect(model.ways, isEmpty);
  });
}
