import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/own.dart';
import 'package:vpnhub/report.dart';
import 'package:vpnhub/screens/own.dart';
import 'package:vpnhub/screens/servers.dart';
import 'package:vpnhub/screens/subs.dart';
import 'package:vpnhub/transfer.dart';

import 'app_test.dart' show Phone, hub, profile, server;

const key = 'the-private-key';

Map<String, dynamic> file(
  String id,
  String name, {
  bool on = true,
  List<String> networks = const ['10.66.0.0/24'],
  List<String> names = const [],
  List<String> dns = const [],
}) => {
  'id': id, 'name': name, 'on': on, 'networks': networks, 'names': names, 'dns': dns, //
  'core': {'type': 'wireguard', 'private-key': key, 'server': '192.0.2.7', 'port': 51820},
};

/// The WireGuard files of the person: the screens of core/own.go.
void main() {
  setUp(() {
    onComputer = false;
    onIPhone = false;
  });

  Phone phone(List<Map<String, dynamic>> files, {String chosen = '', Map<String, dynamic> health = const {}}) {
    final phone =
        Phone(
            {
              'hubs': [
                {...hub('a', 'Дом'), 'server': chosen},
              ],
              'active': 'a',
              'own': files,
            },
            {
              'a': profile([server('s1', 'Амстердам'), server('s2', 'Варшава')]),
            },
          )
          ..status = {
            'state': 'on', 'hub': 'a', //
            'core': {
              'health': 'ok',
              'chain': ['VPN', 's1/xray'],
              'own': health,
            },
          };
    phone.answers.addAll({
      'ownLook': (_) => '{"clash": [], "home": []}',
      'ownProbe': (_) => '{"ms": 30}',
      'ownName': (text) => text == 'com' ? null : text,
    });
    return phone;
  }

  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Future<AppModel> open(WidgetTester tester, [Widget? screen]) async {
    tester.view.physicalSize = const Size(400 * 2, 1000 * 2);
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

  List<dynamic> saved(Phone phone) => phone.state!['own'] as List? ?? const [];

  testWidgets('a file is added by its text, and its server is checked at once', (tester) async {
    final p = phone([]);
    p.answers['own'] = (text) => (text! as String).contains('[Interface]')
        ? jsonEncode({
            'own': file('', '')..['names'] = ['cluster.example'],
            'ignored': ['PostUp', 'IPv6'],
          })
        : jsonEncode({
            'error': {'ru': 'Это не файл WireGuard', 'en': 'This is not a WireGuard file'},
          });
    await open(tester, const OwnScreen());
    await tap(tester, 'Добавить');
    await tap(tester, 'Вставить текст');
    await tester.enterText(find.byType(TextField), 'hello');
    await tap(tester, 'Дальше');
    expect(find.text('Это не файл WireGuard'), findsOneWidget);
    await tester.enterText(find.byType(TextField), '[Interface]');
    await tap(tester, 'Дальше');

    expect(find.text('10.66.0.0/24'), findsOneWidget);
    expect(find.textContaining('Команды из файла (PostUp) приложение не выполняет'), findsOneWidget);
    expect(find.textContaining('пропущено: IPv6'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'Кластер');
    await tap(tester, 'Добавить');
    expect(saved(p).single, containsPair('name', 'Кластер'));
    expect(saved(p).single['on'], true);
    expect(saved(p).single['id'], matches(RegExp(r'^own-[a-z0-9]{10}$')));
    expect(saved(p).single['core']['private-key'], key);
    expect(find.text('Отвечает'), findsOneWidget);
    expect(p.calls, containsAllInOrder(['save', 'restart']));
  });

  testWidgets('a key of Xray becomes a city', (tester) async {
    final p = phone([]);
    p.answers['own'] = (_) => jsonEncode({
      'own': {
        ...file('', '', networks: ['0.0.0.0/0']),
        'core': {'type': 'vless', 'server': 'vpn.example.com', 'port': 443, 'uuid': key},
      },
      'ignored': <String>[],
    });
    final model = await open(tester, const OwnScreen());
    await tap(tester, 'Добавить');
    await tap(tester, 'Вставить текст');
    await tester.enterText(find.byType(TextField), 'vless://key');
    await tap(tester, 'Дальше');
    expect(find.widgetWithText(TextField, 'Свой сервер'), findsOneWidget);
    expect(find.text('Весь интернет'), findsOneWidget);
    p.answers['ownProbe'] = (_) => '{"error": "connect"}';
    await tap(tester, 'Добавить');
    expect(find.textContaining('ключ ещё действует'), findsOneWidget);
    expect(model.ownCities.single.city.connections.single.proto, 'vless');
    expect(await report(model, const {}), isNot(contains('vpn.example.com')));
  });

  testWidgets('a file from the phone brings its name, a bad one tells what is wrong', (tester) async {
    final p = phone([file('own-aaaa', 'cluster')])..file = 'x';
    p.answers['importFile'] = (_) => null;
    p.answers['own'] = (_) => jsonEncode({
      'error': {'ru': 'В файле несколько серверов', 'en': ''},
    });
    await open(tester, const OwnScreen());
    await tap(tester, 'Добавить');
    await tap(tester, 'Выбрать файл');
    expect(find.text('Не подходит'), findsOneWidget);
    expect(find.text('В файле несколько серверов'), findsOneWidget);
    await tap(tester, 'Понятно');
    expect(saved(p), hasLength(1));
  });

  testWidgets('of two files with the same networks the person chooses one', (tester) async {
    final p = phone([file('own-aaaa', 'Кластер'), file('own-bbbb', 'Стенд', on: false)]);
    p.answers['ownLook'] = (text) => (jsonDecode(text! as String) as Map)['id'] == 'own-bbbb'
        ? '{"clash": [{"id": "own-aaaa", "what": ["10.66.0.0/24"]}], "home": []}'
        : '{"clash": [], "home": []}';
    await open(tester, const OwnScreen());
    await tester.tap(find.byType(Switch).last);
    await settle(tester);
    expect(find.textContaining('10.66.0.0/24 уже идёт через «Кластер»'), findsOneWidget);
    await tap(tester, 'Отмена');
    expect([for (final o in saved(p)) o['on']], [true, false]);
    await tester.tap(find.byType(Switch).last);
    await settle(tester);
    await tap(tester, 'Включить «Стенд»');
    expect([for (final o in saved(p)) o['on']], [false, true]);
  });

  testWidgets('the main screen has a quiet line, also when the server is silent', (tester) async {
    final p = phone([file('own-aaaa', 'Кластер')]);
    await open(tester);
    expect(find.text('Кластер: через свой файл'), findsOneWidget);
    expect(find.text('VPN включён'), findsOneWidget);
    p.status = {
      ...p.status,
      'core': {
        ...p.status['core'] as Map,
        'own': {'own-aaaa': 'down'},
      },
    };
    await settle(tester);
    expect(find.text('Кластер: сервер не отвечает'), findsOneWidget);
    expect(find.text('VPN включён'), findsOneWidget, reason: 'the rest works');
    p.status = {'state': 'off'};
    await settle(tester);
    expect(find.textContaining('Кластер'), findsNothing);
  });

  testWidgets('a file for the whole internet is a city that only the person chooses', (tester) async {
    final p = phone([
      file('own-aaaa', 'Дача', networks: ['0.0.0.0/0']),
    ]);
    final model = await open(tester, const ServersScreen());
    expect(model.active!.automatic(model.profile(model.active)).map((s) => s.name), ['Амстердам', 'Варшава']);
    await tap(tester, 'Дача');
    expect((p.state!['hubs'] as List).single['server'], 'own-aaaa');
    p.status = {
      'state': 'on', 'hub': 'a', //
      'core': {
        'health': 'ok',
        'chain': ['VPN', 'own-aaaa', 'own-aaaa/wireguard'],
        'delays': {'own-aaaa/wireguard': 25},
      },
    };
    await settle(tester);
    expect(find.text('25 мс'), findsOneWidget);
    expect(model.serverInUse!.name, 'Дача');

    await model.turnOwn('own-aaaa', false);
    await settle(tester);
    expect((p.state!['hubs'] as List).single['server'], '', reason: 'this city is gone');
    expect(find.text('Дача'), findsNothing);
  });

  testWidgets('a city of an own file stands behind a server of the hub', (tester) async {
    final city = file('own-bbbb', 'Дача', networks: ['0.0.0.0/0']);
    final device = phone([city, file('own-aaaa', 'Кластер')], chosen: 'own-bbbb');
    device.profiles['a'] = profile([server('s1', 'Амстердам')]); // one is enough
    final model = await open(tester, const ServersScreen());
    await tester.tap(find.text('Через другой сервер'));
    await settle(tester);
    expect(find.text('Дача'), findsNothing, reason: 'an own file never stands first');
    expect(find.textContaining('только на первом сервере'), findsOneWidget);
    expect(find.textContaining('открываются сразу'), findsOneWidget);
    await tester.tap(find.text('Амстердам'));
    await settle(tester);
    expect((device.state!['hubs'] as List).first['through'], 's1');

    model.status = Status(const {
      'state': 'on', 'hub': 'a', //
      'core': {
        'health': 'ok', 'entry': 's1/xray', //
        'chain': ['VPN', 'own-bbbb', 'own-bbbb/wireguard'],
      },
    });
    final about = await report(model, const {});
    expect(about, contains('VPN: on, ok, Амстердам, Xray Reality → own connection 1'));
    expect(about, contains('Server: own connection 1, through: Амстердам'));
    expect(about, isNot(contains('Дача')));
  });

  testWidgets('names, another title and the end of a file', (tester) async {
    final p = phone([
      file('own-aaaa', 'Кластер', dns: ['10.66.0.53']),
    ]);
    await open(tester, const OwnFileScreen('own-aaaa'));
    await tap(tester, 'Добавить');
    await tester.enterText(find.byType(TextField), 'com');
    await tap(tester, 'Добавить');
    expect(find.text('Здесь нет имени сети'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'cluster.local lab.example');
    await tap(tester, 'Добавить');
    expect(saved(p).single['names'], ['cluster.local', 'lab.example']);
    await tester.tap(find.byTooltip('Убрать lab.example'));
    await settle(tester);
    expect(saved(p).single['names'], ['cluster.local']);
    await tap(tester, 'Удалить');
    await tap(tester, 'Удалить');
    expect(jsonEncode(p.state), isNot(contains(key)), reason: 'the key goes with the file');
  });

  const link = 'https://seller.example/sub/secret-link';

  Map<String, dynamic> listed(String name, {String password = key}) => {
    ...file('', name, networks: ['0.0.0.0/0'])..remove('id'), 'item': name, //
    'core': {'type': 'trojan', 'server': '$name.example.com', 'port': 443, 'password': password},
  };

  /// Answers like the core, see LoadOwn in core/own_list.go.
  String loaded(Object? text, List<Map<String, dynamic>> list) {
    final ask = jsonDecode(text! as String) as Map<String, dynamic>;
    expect(ask['url'], link);
    final files = (ask['own'] as List).cast<Map<String, dynamic>>(), now = {for (final one in list) one['item']: one};
    bool changed(Map<String, dynamic> o) =>
        now[o['item']] != null && jsonEncode(now[o['item']]!['core']) != jsonEncode(o['core']);
    return jsonEncode({
      'title': 'Продавец', 'list': list, //
      'skipped': [
        {
          'name': 'Осло',
          'why': {'ru': 'Такое подключение приложение не умеет: tuic', 'en': ''},
        },
      ],
      'used': 1 << 30,
      'limit': 10 << 30,
      'expires': 1900000000,
      'site': '',
      'support': 'https://seller.example/help', //
      'own': [
        for (final o in files) {...o, 'core': now[o['item']]?['core'] ?? o['core']},
      ],
      'gone': [
        for (final o in files)
          if (now[o['item']] == null) o['id'],
      ],
      'changed': [
        for (final o in files)
          if (changed(o)) o['id'],
      ],
    });
  }

  testWidgets('a subscription: servers are chosen, new keys come by themselves', (tester) async {
    final p = phone([file('own-aaaa', 'Кластер')]);
    var list = [listed('Берлин'), listed('Рига')];
    p.answers['own'] = (_) => jsonEncode({'link': link});
    p.answers['ownLoad'] = (text) => loaded(text, list);
    final model = await open(tester, const OwnScreen());
    tester.view.physicalSize = const Size(400 * 2, 1600 * 2);
    await tap(tester, 'Добавить');
    await tap(tester, 'Вставить текст');
    await tester.enterText(find.byType(TextField), link);
    await tap(tester, 'Дальше');

    expect(find.widgetWithText(TextField, 'Продавец'), findsOneWidget);
    await tap(tester, 'Не подходят: 1');
    expect(find.text('Такое подключение приложение не умеет: tuic'), findsOneWidget);
    navigator.currentState!.pop();
    await settle(tester);
    await tap(tester, 'Рига');
    await tap(tester, 'Добавить: 1');
    expect(saved(p).map((o) => o['name']), ['Кластер', 'Берлин']);
    expect(saved(p).last['id'], matches(RegExp(r'^own-[a-z0-9]{10}$')));
    expect((p.state!['subs'] as List).single, containsPair('url', link));
    expect(find.text('1,0 ГБ из 10,0 ГБ'), findsOneWidget);
    expect(find.text('До 17 марта 2030'), findsOneWidget);

    // the same link once more opens what is there
    unawaited(addSub(navigator.currentContext!, link));
    await settle(tester);
    expect(model.subs, hasLength(1));

    final berlin = model.own.last;
    await model.choose(model.active!, berlin.id);
    await model.renameOwn(berlin.id, 'Мой Берлин');
    p.calls.clear();
    await model.refreshSubs();
    expect(p.calls, isNot(contains('ownLoad')), reason: 'it was loaded a moment ago');
    list = [listed('Берлин', password: 'another'), listed('Рига')];
    model.subs.single.at = DateTime.now().subtract(const Duration(hours: 13));
    model.subTried.clear();
    await model.refreshSubs();
    await settle(tester);
    expect(saved(p).last, allOf(containsPair('name', 'Мой Берлин'), containsPair('from', model.subs.single.id)));
    expect(saved(p).last['core']['password'], 'another');
    expect(p.calls, containsAllInOrder(['ownLoad', 'save', 'restart']));

    // the server is gone, but its keys stay until the person removes them
    list = [listed('Рига')];
    await tap(tester, 'Обновить');
    expect(find.text('В подписке этого сервера больше нет'), findsOneWidget);
    await tap(tester, 'Выбрать серверы');
    await tap(tester, 'Рига');
    await tap(tester, 'Готово');
    expect(saved(p).map((o) => o['name']), ['Кластер', 'Мой Берлин', 'Рига']);
    await tap(tester, 'Выбрать серверы');
    await tap(tester, 'Рига');
    await tap(tester, 'Готово');
    expect(saved(p).map((o) => o['name']), ['Кластер', 'Мой Берлин']);

    p.answers['ownLoad'] = (_) => jsonEncode({
      'error': {'ru': 'Ссылка не открывается', 'en': ''},
    });
    await tap(tester, 'Обновить');
    expect(find.text('Ссылка не открывается'), findsOneWidget);
    for (final text in [settingsFile(model), await report(model, const {})]) {
      for (final secret in ['secret-link', 'seller.example', 'Продавец', 'another']) {
        expect(text, isNot(contains(secret)));
      }
    }
    await resetSettings(model);
    expect(model.subs, hasLength(1));
    chosenLanguage = 'ru'; // it is a setting too

    await tap(tester, 'Удалить');
    await tap(tester, 'Удалить');
    expect(jsonEncode(p.state), isNot(contains('seller.example')));
    expect(saved(p).map((o) => o['name']), ['Кластер']);
    expect((p.state!['hubs'] as List).single['server'], '', reason: 'this city is gone');
  });

  testWidgets('several keys at once, and a link that does not open', (tester) async {
    final p = phone([]);
    p.answers['own'] = (_) => jsonEncode({
      'title': '', 'skipped': <Object>[], //
      'list': [for (var i = 1; i < 15; i++) listed('Город $i')],
    });
    await open(tester, const OwnScreen());
    await tap(tester, 'Добавить');
    await tap(tester, 'Вставить текст');
    await tester.enterText(find.byType(TextField), 'trojan://a\ntrojan://b');
    await tap(tester, 'Дальше');
    expect(find.text('Выберите хотя бы один'), findsOneWidget, reason: 'many are not taken by themselves');
    await tester.enterText(find.byType(TextField), 'город 14');
    await settle(tester);
    await tap(tester, 'Город 14');
    await tap(tester, 'Добавить: 1');
    expect(saved(p).single, allOf(containsPair('name', 'Город 14'), isNot(contains('from')), isNot(contains('item'))));
    expect(p.state, isNot(contains('subs')));

    p.answers['own'] = (_) => jsonEncode({'link': link});
    p.answers['ownLoad'] = (_) => jsonEncode({
      'error': {'ru': 'Ссылка не открывается', 'en': ''},
    });
    await tap(tester, 'Добавить');
    await tap(tester, 'Вставить текст');
    await tester.enterText(find.byType(TextField), link);
    await tap(tester, 'Дальше');
    expect(find.text('Не подходит'), findsOneWidget);
    expect(find.text('Ссылка не открывается'), findsOneWidget);
  });

  testWidgets('nothing overflows on a small phone with large text', (tester) async {
    tester.platformDispatcher.textScaleFactorTestValue = 1.6;
    addTearDown(tester.platformDispatcher.clearAllTestValues);
    final long = OwnList(
      jsonDecode(
        loaded(jsonEncode({'url': link, 'own': <Object>[]}), [
          for (var i = 1; i < 15; i++) listed('Очень длинное название сервера $i'),
        ]),
      ) as Map<String, dynamic>,
    );
    final p = phone(
      [
        file('own-aaaa', 'Очень длинное название подключения к сети', dns: ['10.66.0.53'], names: ['cluster.example']),
        file('own-bbbb', 'Дача', networks: ['0.0.0.0/0']),
      ],
      health: {'own-aaaa': 'down'},
    );
    p.answers['ownLook'] = (_) => '{"clash": [], "home": ["10.66.0.0/24"]}';
    await open(tester);
    tester.view.physicalSize = const Size(320 * 2, 560 * 2);
    for (final screen in [
      const OwnScreen(),
      const OwnFileScreen('own-aaaa', check: true),
      const OwnFileScreen('own-bbbb'),
      ListScreen(
        long,
        sub: Sub(id: 'sub-a', name: 'Подписка', url: link),
      ),
    ]) {
      navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => screen));
      await settle(tester);
      expect(tester.takeException(), isNull);
    }
  });

  test('the keys and the names stay on the device', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final p = phone([
      file('own-aaaa', 'Кластер'),
      file('own-bbbb', 'Дача', networks: ['0.0.0.0/0']),
    ], chosen: 'own-bbbb');
    p.answers['journal'] = (_) => null;
    final model = AppModel();
    await model.load();
    final text = settingsFile(model), about = await report(model, const {});
    for (final secret in [key, 'Кластер', 'Дача', '192.0.2.7', '10.66.0.0']) {
      expect(text, isNot(contains(secret)));
      expect(about, isNot(contains(secret)));
    }
    expect(about, contains('Own connections: 2, on: 2'));
    await takeSettings(model, text);
    expect(model.own, hasLength(2), reason: 'a file with settings must not take them away');
    await resetSettings(model);
    expect(model.own, hasLength(2));
    expect(Own.fromJson(model.own.first.toJson()).core['private-key'], key);
  });
}
