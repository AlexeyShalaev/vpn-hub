import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/check.dart';
import 'package:vpnhub/help.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/own.dart';
import 'package:vpnhub/report.dart';
import 'package:vpnhub/screens/blocked.dart';
import 'package:vpnhub/screens/check.dart';
import 'package:vpnhub/screens/help.dart';
import 'package:vpnhub/screens/home.dart';
import 'package:vpnhub/screens/own.dart';
import 'package:vpnhub/screens/servers.dart';
import 'package:vpnhub/screens/settings.dart';
import 'package:vpnhub/screens/tv.dart';
import 'package:vpnhub/screens/ways.dart';
import 'package:vpnhub/transfer.dart';
import 'package:vpnhub/tray.dart';
import 'package:vpnhub/ways.dart';

import 'app_test.dart' show Phone, hub, profile, server;
import 'own_test.dart' show file, key;

const everything = [Own.everything];

/// A device without a hub: the servers are the person's own keys.
void main() {
  final usual = Native.service;
  setUp(() {
    chosenLanguage = 'ru';
    onComputer = onIPhone = onTv = false;
    lacks = const {};
  });
  tearDown(() {
    onComputer = onTv = false;
    Native.service = usual;
  });

  Map<String, dynamic> rome({bool on = true}) => file('own-rome', 'Рим', on: on, networks: everything);
  Map<String, dynamic> oslo({bool on = true}) => file('own-oslo', 'Осло', on: on, networks: everything);

  Phone phone(List<Map<String, dynamic>> files, {String chosen = '', bool on = false}) {
    final phone = Phone({
      'hubs': <Object>[],
      'active': '',
      'own': files,
      if (chosen.isNotEmpty) 'alone': {'id': 'own', 'server': chosen},
    }, {});
    if (on) {
      phone.status = {
        'state': 'on', 'hub': 'own', //
        'core': {
          'health': 'ok',
          'chain': ['VPN', 'own-rome/wireguard'],
          'delays': {'own-rome/wireguard': 40, 'own-oslo/wireguard': 0},
        },
      };
    }
    phone.answers.addAll({
      'ownLook': (_) => '{"clash": [], "home": []}',
      'ownProbe': (_) => '{"ms": 30}',
      'closed': (_) => '[]',
      'own': (_) => jsonEncode({
        'own': {
          ...file('', '', networks: everything),
          'core': {'type': 'vless', 'server': 'vpn.example.com', 'port': 443, 'uuid': key},
        },
        'ignored': <String>[],
      }),
    });
    return phone;
  }

  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Future<AppModel> open(WidgetTester tester, {Widget? screen, Size size = const Size(400, 1000)}) async {
    tester.view.physicalSize = size * 2;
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

  Future<void> paste(WidgetTester tester) async {
    await tap(tester, 'Вставить текст');
    await tester.enterText(find.byType(TextField), 'vless://');
    await tap(tester, 'Дальше');
  }

  testWidgets('a key is enough to turn the VPN on', (tester) async {
    final p = phone([])..state = null;
    final model = await open(tester);
    expect(find.text('С чего начнём?'), findsOneWidget);
    await tap(tester, 'Добавить ключ или подписку');
    await paste(tester);
    expect(find.textContaining('«Авто»'), findsNothing);
    await tester.enterText(find.byType(TextField), 'Рим');
    await tap(tester, 'Добавить');
    expect(find.text('Отвечает'), findsOneWidget);
    await tap(tester, 'Продолжить');

    expect(find.text('VPN выключен'), findsOneWidget);
    expect(find.text('Рим'), findsOneWidget, reason: 'the only city');
    expect(p.state, allOf(containsPair('hubs', isEmpty), containsPair('active', ''), isNot(contains('alone'))));
    await tap(tester, 'Включить VPN');
    expect(p.calls, contains('start'));
    expect(model.active, same(model.alone));
  });

  testWidgets('a file with a few networks is not enough, and the screens say so', (tester) async {
    phone([file('own-work', 'Работа')]);
    await open(tester);
    expect(find.textContaining('ведёт только в свои сети'), findsOneWidget);
    expect(find.text('Включить VPN'), findsNothing);
    await tap(tester, 'Добавить ключ или подписку');
    expect(find.text('Вставить текст'), findsOneWidget);
    navigator.currentState!.pop();
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => const OwnFileScreen('own-work')));
    await settle(tester);
    expect(find.textContaining('ведёт только в свои сети'), findsOneWidget);
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => const HelpScreen()));
    await settle(tester);
    expect(find.text('Открыть свои подключения'), findsOneWidget);
    expect(find.text(writeText), findsNothing);
  });

  testWidgets('a server that is off can be turned on again', (tester) async {
    phone([rome(on: false)]);
    await open(tester);
    expect(find.textContaining('Свой сервер выключен'), findsOneWidget);
    await tap(tester, 'Открыть свои подключения');
    expect(find.byType(OwnScreen), findsOneWidget);
  });

  testWidgets('the servers are chosen, ordered and left out like the cities of a hub', (tester) async {
    final p = phone([rome(), oslo()], on: true);
    final model = await open(tester, screen: const ServersScreen());
    expect(find.text('Ваши серверы'), findsOneWidget);
    expect(find.text('Первый, кто отвечает: Рим, Осло'), findsOneWidget);
    expect(find.text('40 мс'), findsOneWidget);
    expect(find.text('не отвечает'), findsOneWidget);
    expect(find.text('Осло'), findsOneWidget, reason: 'it is not among the own ones once more');
    expect(find.text('Добавить хаб'), findsNothing);

    await tap(tester, 'Осло');
    expect(p.state!['alone'], containsPair('server', 'own-oslo'));
    expect(p.state!['active'], '');
    await tester.pump(const Duration(seconds: 1));
    expect(p.calls, contains('restart'));

    await tap(tester, 'Порядок');
    expect(find.text('Новые серверы встают в конец списка.'), findsOneWidget);
    await tester.tap(find.byType(Switch).last);
    await settle(tester);
    expect(p.state!['alone'], containsPair('skipped', ['own-oslo']));
    await tap(tester, 'Вернуть обычный порядок');
    expect(model.alone.skipped, isEmpty);

    model.alone.server = '';
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => const ThroughScreen()));
    await settle(tester);
    await tap(tester, 'Рим');
    expect(p.state!['alone'], containsPair('through', 'own-rome'));
    expect(find.text('Без первого сервера до второго ничего не дойдёт.'), findsOneWidget);
  });

  testWidgets('the main screen and the menu name the server in use', (tester) async {
    phone([rome(), oslo()], on: true);
    final model = await open(tester);
    expect(find.text('VPN включён'), findsOneWidget);
    expect(find.text('Рим'), findsOneWidget);
    expect(find.textContaining('40 мс'), findsOneWidget);
    expect(find.text('Сайты видят адрес: Рим'), findsOneWidget);
    final cities = [...trayMenu(model).where((line) => line.does.startsWith('city'))];
    expect([for (final line in cities) line.does], ['city own ', 'city own own-rome', 'city own own-oslo']);
    expect(cities.first, allOf(isA<Object>(), predicate((MenuLine line) => line.tick == true && line.hint == 'Рим')));
  });

  test('the VPN takes a new server, and ends with the last one', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final p = phone([rome()], on: true);
    final model = AppModel();
    await model.load();
    Future<void> restarted(bool yes) async {
      await Future<void>.delayed(const Duration(seconds: 1));
      expect(p.calls.contains('restart'), yes);
      p.calls.clear();
    }

    await model.addOwn(Own.fromJson(oslo()));
    await restarted(true); // "Automatic" has one more
    await model.choose(model.alone, 'own-rome');
    await restarted(true);
    await model.turnOwn('own-oslo', false);
    await restarted(false);
    await model.removeOwn('own-rome');
    expect(p.calls, contains('stop'));
    expect(p.state, isNot(contains('alone')));
    expect(model.active, isNull);
    expect(model.started, isTrue, reason: 'the other one is off');
  });

  test('a server that is gone is not used any more', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final p = phone([rome(), oslo()], on: true);
    final model = AppModel();
    await model.load();
    model.alone.skipped.add('own-oslo');
    await model.removeOwn('own-rome');
    expect(model.alone.skipped, isEmpty, reason: 'the other one takes its place');
    expect(p.calls, isNot(contains('stop')));

    await model.addOwn(Own.fromJson(rome()));
    await model.addOwn(Own.fromJson(file('own-riga', 'Рига', networks: everything)));
    model.alone
      ..server = 'own-rome'
      ..through = 'own-oslo';
    await model.turnOwn('own-oslo', false);
    expect(model.alone.through, Hub.anyServer, reason: 'the way stays one through another');
    model.alone.through = 'own-riga';
    await model.removeOwn('own-riga');
    expect(model.alone.through, '');
    await Future<void>.delayed(const Duration(seconds: 1));
    expect(p.calls, contains('restart'));

    // instead of the last one comes a file for a few networks
    await model.addOwn(Own.fromJson(file('own-work', 'Работа')), instead: [model.ownFile('own-rome')!]);
    expect(model.active, isNull);
    expect(p.calls, contains('stop'));
  });

  test('a new hub with nothing ready does not keep a key that is gone', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final p = phone([rome()], on: true);
    final model = AppModel();
    await model.load();
    await model.add(Hub.fromJson(hub('a', 'Дом')));
    await Future<void>.delayed(const Duration(seconds: 1));
    p.calls.clear();
    await model.removeOwn('own-rome');
    await Future<void>.delayed(const Duration(seconds: 1));
    expect(p.calls, contains('restart'), reason: 'the service sees that it is gone');
  });

  test('what a former hub said means nothing', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final p = phone([rome()])..status = {'state': 'off', 'error': 'no_hub'};
    final model = AppModel();
    await model.load();
    await model.poll();
    expect(p.status['error'], model.status.error);
    expect(model.cutOff, isFalse);
    expect(SwitchView.of(model).text, isNot(contains('хаб')));
    expect(knownTrouble(model), isNull);
  });

  test('the first hub takes the place, and gives it back', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final p = phone([rome(), oslo()], chosen: 'own-oslo', on: true);
    final model = AppModel();
    await model.load();
    final home = Hub.fromJson(hub('a', 'Дом'));
    await model.add(home);
    expect((model.active, home.server), (home, 'own-oslo'));
    expect(model.serverInUse?.name, 'Рим', reason: 'the VPN goes on as it was');
    expect([for (final line in trayMenu(model)) line.title], contains('Осло'));

    p.profiles['a'] = {
      ...profile([server('s1', 'Амстердам')]),
      'revoked': true,
    }; // nobody has to be told
    await model.refresh(home);
    model.alone.server = '';
    await model.remove(home);
    expect((model.active, model.alone.server, p.state!['active']), (model.alone, 'own-oslo', ''));
  });

  test('help looks for the reason without a hub', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    onComputer = true;
    final p = phone([rome(), oslo()], on: true);
    Native.service = (method, args) => const MethodChannel('vpnhub').invokeMethod(method, args);
    final model = AppModel(), check = ConnectionCheck();
    await model.load();
    await check.run(model);
    expect((check.hub, check.worked(model), check.usable(model)), (null, 2, true));
    expect(p.calls, isNot(contains('web')));
    expect(findTrouble(model, check).trouble, Trouble.fine);
    p.answers['ownProbe'] = (_) => '{"error": "connect"}';
    await check.run(model);
    final found = findTrouble(model, check);
    expect((found.trouble, found.repair), (Trouble.silent, Repair.again));
    expect(found.text, isNot(contains('хаб')));
    p.answers['ownProbe'] = (own) => (own! as String).contains('own-oslo') ? '{"ms": 30}' : '{"error": "connect"}';
    model.alone.server = 'own-rome';
    await check.run(model);
    final other = findTrouble(model, check);
    expect((other.trouble, other.server), (Trouble.city, 'own-oslo'));
    await repair(model, other, check);
    expect(p.state!['alone'], containsPair('server', 'own-oslo'));
    await Future<void>.delayed(const Duration(seconds: 1)); // the VPN connects again
  });

  test('a report and a file with settings keep the names and the keys out', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final p = phone([rome(), oslo()], chosen: 'own-rome', on: true);
    p.answers['journal'] = (_) => null;
    final model = AppModel();
    await model.load();
    final about = await report(model, const {
      'own-oslo/wireguard': {'ms': 30},
    });
    expect(about, contains('Without a hub'));
    expect(about, contains('Server: own connection 1'));
    expect(about, contains('works, 30 ms'));
    final text = settingsFile(model);
    for (final secret in [key, 'Рим', 'Осло', '192.0.2.7']) {
      expect(about, isNot(contains(secret)));
      expect(text, isNot(contains(secret)));
    }
    expect(text, isNot(contains('own-rome')));
    p.status = {'state': 'off'};
    await model.poll();
    await takeSettings(model, text);
    await resetSettings(model);
    expect((model.alone.server, model.own.length), ('own-rome', 2));
  });

  test('a new version is not asked from a hub that is not there', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    phone([rome()]);
    final model = AppModel();
    await model.load();
    String? asked = 'nobody';
    await model.checkUpdate(
      again: true,
      ask: (hub) async {
        asked = hub;
        return null;
      },
    );
    expect(asked, isNull);
  });

  testWidgets('sites get one of the servers as their own', (tester) async {
    final p = phone([rome(), oslo()], on: true);
    p.answers['led'] = (_) => '{}';
    final model = await open(
      tester,
      screen: WhereScreen(Way(id: 'w', server: '', sites: ['a.example'])),
    );
    expect(find.text('Осло'), findsOneWidget);
    await tap(tester, 'Осло');
    expect(model.placeOf(model.ways.single), 'Осло');
  });

  testWidgets('the settings lead to the servers and to a hub', (tester) async {
    phone([rome()]);
    await open(tester, screen: const SettingsScreen());
    expect(find.text('Свои подключения'), findsOneWidget);
    expect(find.text('Хабы'), findsNothing);
    await tap(tester, 'Подключиться к хабу');
    expect(find.text('Подключите хаб'), findsOneWidget);
    expect(find.byType(OwnScreen), findsNothing);
  });

  testWidgets('a television without a hub gets the servers from a phone', (tester) async {
    final p = phone([])..state = null;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
      const MethodChannel('vpnhub'),
      (call) async {
        if (call.method != 'device') return p.answer(call);
        return {'name': 'TV', 'os': 'Android 12', 'version': '0.27.0', 'tv': 'yes', 'lacks': 'vpn files browser'};
      },
    );
    await open(tester, size: const Size(960, 540));
    expect(tester.takeException(), isNull);
    await tap(tester, 'Хаба нет');
    expect(find.byType(WithoutHubScreen), findsOneWidget);
    await tap(tester, 'Добавить ключ или подписку');
    expect(find.text('Вставить текст'), findsOneWidget);
    expect(find.text('Выбрать файл'), findsNothing);
    expect(find.text('Сканировать QR-код'), findsNothing);
  });

  for (final (name, files) in [
    ('the start', <Map<String, dynamic>>[]),
    ('half a start', [file('own-work', 'Очень длинное название подключения к сети')]),
    ('two servers', [rome(), oslo()]),
  ]) {
    testWidgets('nothing overflows on a small phone with large text: $name', (tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 1.6;
      addTearDown(tester.platformDispatcher.clearAllTestValues);
      phone(files);
      await open(tester, size: const Size(320, 560));
      expect(tester.takeException(), isNull);
      for (final screen in const [
        ServersScreen(),
        AutomaticScreen('own'),
        CheckScreen(),
        BlockedScreen(),
        HelpScreen(),
        SettingsScreen(),
      ]) {
        navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => screen));
        await settle(tester);
        expect(tester.takeException(), isNull, reason: '$screen');
        navigator.currentState!.pop();
        await settle(tester);
      }
    });
  }
}
