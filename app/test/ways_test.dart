import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/own.dart';
import 'package:vpnhub/report.dart';
import 'package:vpnhub/screens/apps.dart';
import 'package:vpnhub/screens/needs.dart';
import 'package:vpnhub/screens/routes.dart';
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
      'services': (text) => 'youtube'.startsWith((text! as String).toLowerCase())
          ? '[{"id": "youtube", "kind": "video", "name": "YouTube"}]'
          : '[]',
      'service': (what) => jsonEncode(
        what == 'youtube'
            ? {
                'id': 'youtube',
                'kind': 'video',
                'name': 'YouTube',
                'sites': ['youtube.com', 'ytimg.com'],
              }
            : {
                'id': what,
                'kind': 'site',
                'name': what,
                'sites': [what],
              },
      ),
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

  Future<void> look(WidgetTester tester, String text) async {
    await tester.enterText(find.byType(TextField), text);
    await settle(tester);
  }

  testWidgets('a service, a site and an app get their cities', (tester) async {
    final p = phone([]);
    final model = await open(tester, const RoutesScreen());
    await look(tester, 'you');
    await tap(tester, 'YouTube');
    await tap(tester, 'Через один город');
    await tap(tester, 'Хельсинки');
    expect(
      saved(p).single,
      allOf(containsPair('set', 'youtube'), containsPair('server', 's2'), containsPair('proto', '')),
    );
    expect(p.calls, containsAllInOrder(['save', 'restart']));
    expect(find.text('Через: Хельсинки'), findsOneWidget, reason: 'the page of the service tells it');
    navigator.currentState!.pop();
    await settle(tester);
    expect(find.text('Своим городом'), findsOneWidget);
    expect(find.text('YouTube'), findsOneWidget);

    await look(tester, 'Lab.example');
    await tap(tester, 'lab.example');
    await tap(tester, 'Через один город');
    expect(find.text('Кластер'), findsNothing, reason: 'this file is only for its networks');
    await tap(tester, 'Дача');
    expect(saved(p).last, allOf(containsPair('sites', ['lab.example']), containsPair('server', 'own-bbbb')));
    expect((p.state!['own'] as List).last['on'], true, reason: 'its sites would be closed otherwise');
    navigator.currentState!.pop();
    await settle(tester);
    expect(find.textContaining('другим путём они не пойдут'), findsOneWidget);

    await model.change(() => model.apps.add('org.example.tv'));
    await settle(tester);
    await look(tester, 'кин');
    await tap(tester, 'Кино');
    await tap(tester, 'Через один город');
    await tap(tester, 'Амстердам');
    expect(saved(p).last, allOf(containsPair('app', 'org.example.tv'), containsPair('server', 's1')));
    expect(model.apps, isEmpty, reason: 'past the VPN there are no cities');
    expect(saved(p), hasLength(3));

    // and back: one tap, no second list to look for
    await tap(tester, 'Напрямую');
    expect(saved(p), hasLength(2));
    expect(model.apps, ['org.example.tv']);
    navigator.currentState!.pop();
    await settle(tester);
    await tap(tester, 'YouTube');
    await tap(tester, 'Напрямую');
    expect(saved(p), hasLength(1));
    expect(model.needs, {'youtube': Need.direct});
  });

  testWidgets('everything else goes one way or the other', (tester) async {
    final p = phone(
      [],
      more: {
        'sites': ['bank.example', '10.8.0.0/16'],
        'vpnSites': ['video.org.example'],
        'inside': ['news.example'],
      },
    );
    final model = await open(tester, const RoutesScreen());
    expect(find.text('Российские сайты'), findsOneWidget);
    expect(find.text('bank.example'), findsOneWidget);
    expect(find.text('news.example'), findsOneWidget);
    expect(find.text('video.org.example'), findsNothing);

    // a site has one way, wherever it was chosen before
    await tap(tester, 'bank.example');
    await tap(tester, 'Через VPN');
    expect(model.sites, ['10.8.0.0/16']);
    expect(model.needs, {'bank.example': Need.vpn});
    await tap(tester, 'Как в общих настройках');
    expect(model.needs, isEmpty);
    navigator.currentState!.pop();
    await settle(tester);
    expect(find.text('bank.example'), findsNothing);

    await tap(tester, 'Всё остальное');
    await tap(tester, 'Напрямую');
    expect(p.state!['onlySites'], true);
    expect(find.text('Российские сайты'), findsNothing, reason: 'they go direct anyway');
    expect(find.text('video.org.example'), findsOneWidget);
    expect(find.text('news.example'), findsNothing);
    await tap(tester, 'Всё остальное');
    await tap(tester, 'Через VPN');
    expect(p.state!['onlySites'], false);
  });

  testWidgets('several sites at once, and what is found nowhere', (tester) async {
    phone([]);
    final model = await open(tester, const RoutesScreen());
    await look(tester, 'one.example, two.example');
    await tap(tester, 'Добавить сайты: 2');
    expect(model.sites, ['one.example', 'two.example']);
    expect(find.text('two.example'), findsOneWidget);
    await look(tester, 'ничего');
    expect(find.textContaining('Ничего не нашлось'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('the only app in the VPN goes direct, and the others stay in it', (tester) async {
    phone(
      [],
      more: {
        'onlyApps': true,
        'vpnApps': ['org.example.tv'],
      },
    );
    final model = await open(tester, const AppScreen('org.example.tv', 'Кино'));
    await tap(tester, 'Напрямую');
    expect(model.onlyApps, false);
    expect(model.vpnApps, isEmpty);
    expect(model.apps, ['org.example.tv']);
    await tap(tester, 'Через VPN');
    expect(model.apps, isEmpty);
  });

  testWidgets('another city, a protocol, fewer sites and the end of a way', (tester) async {
    final p = phone([
      way('one', 's1', sites: ['video.example', 'lab.example']),
      way('two', 's1', set: 'telegram'),
    ]);
    final model = await open(tester, const RoutesScreen());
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
    final model = await open(tester, const RoutesScreen());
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
    await open(tester, const RoutesScreen());
    expect(find.text('Напрямую'), findsOneWidget);
    expect(find.text('Своим городом'), findsNothing);
    expect(find.text('Приложения'), findsNothing);
    expect(find.textContaining('YouTube'), findsNothing);
    await look(tester, 'you');
    await tap(tester, 'YouTube');
    expect(find.text('Через один город'), findsNothing);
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
      const RoutesScreen(),
      const WayScreen('one'),
      WhereScreen(model.way('two')!),
      const AppScreen('org.example.tv', 'Кино'),
      const ServiceScreen('youtube', 'YouTube'),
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
