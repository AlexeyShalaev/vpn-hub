import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/others.dart';
import 'package:vpnhub/screens/help.dart';
import 'package:vpnhub/screens/others.dart';
import 'package:vpnhub/transfer.dart';
import 'package:vpnhub/ui.dart';

import 'app_test.dart' show Phone, hub, profile, server;

Map<String, dynamic> other(
  String name, {
  String tunnel = '',
  bool clashes = true,
  bool stops = false,
  String open = '',
  bool work = false,
  bool moves = true,
}) => {
  'id': '$name/$tunnel', 'card': 'card-$tunnel', 'name': name, 'tunnel': tunnel, 'system': false, //
  'clashes': clashes, 'stops': stops, 'open': open, 'work': work, 'moves': moves,
};

/// The other VPNs of a computer: what core/beside_name.go tells and what the person can do about it.
void main() {
  final usual = Native.service;
  setUp(() {
    chosenLanguage = 'ru';
    onComputer = true;
    onIPhone = false;
    Native.service = const MethodChannel('vpnhub').invokeMethod;
  });
  tearDown(() {
    onComputer = false;
    Native.service = usual;
  });

  Map<String, dynamic> on(List<Map<String, dynamic>> others, {String beside = 'both', String health = 'ok'}) => {
    'state': 'on', 'hub': 'a', //
    'core': {
      'health': health,
      'chain': ['VPN', 'auto', 's1', 's1/xray'],
      'beside': others.isEmpty ? '' : beside,
      'others': others,
    },
  };

  Phone computer(List<Map<String, dynamic>> others, {String beside = 'both', String health = 'ok'}) =>
      Phone(
          {
            'hubs': [hub('a', 'Дом')],
            'active': 'a',
          },
          {
            'a': profile([
              server('s1', 'Амстердам')
                ..['connections'] = [
                  {
                    'proto': 'xray',
                    'state': 'ready',
                    'core': {'server': '203.0.113.7'},
                  },
                ],
            ]),
          },
        )
        ..status = on(others, beside: beside, health: health)
        ..answers.addAll({'ownLook': (_) => '{"clash": [], "home": []}', 'ownProbe': (_) => '{"ms": 40}'});

  Future<void> wait(WidgetTester tester, [int seconds = 1]) async {
    for (var i = 0; i < seconds * 10; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Future<AppModel> open(WidgetTester tester, Phone phone) async {
    tester.view.physicalSize = const Size(340 * 2, 560 * 2);
    tester.view.devicePixelRatio = 2;
    addTearDown(tester.view.reset);
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    await wait(tester);
    return model;
  }

  Future<void> tap(WidgetTester tester, String text) async {
    final what = find.text(text).last;
    if (what.evaluate().isEmpty) await tester.scrollUntilVisible(what, 200, scrollable: find.byType(Scrollable).last);
    await tester.ensureVisible(what);
    await tester.pump();
    await tester.tap(what);
    await wait(tester);
  }

  Future<void> back(WidgetTester tester) async {
    tester.state<NavigatorState>(find.byType(Navigator)).pop();
    await wait(tester);
  }

  testWidgets('a VPN with networks of its own is named and nothing is offered', (tester) async {
    final phone = computer([other('Check Point', clashes: false, work: true, moves: false)], beside: 'split');
    final model = await open(tester, phone);
    expect(find.textContaining('сети Check Point — через него'), findsOneWidget);
    expect(find.textContaining('Что сделать'), findsNothing);
    expect(model.rival, isNull);
    await tester.tap(find.byIcon(Icons.tune_rounded));
    await wait(tester);
    await tap(tester, 'Подключение');
    await tap(tester, 'Другие VPN');
    expect(find.text('Работают вместе'), findsOneWidget);
    for (final button in ['Выключить', 'Перенести сюда', 'Оставить как есть']) {
      expect(find.text(button), findsNothing);
    }
  });

  testWidgets('a VPN that takes everything is turned off by the service', (tester) async {
    final phone = computer([other('WireGuard', tunnel: 'office', stops: true)], beside: 'theirs');
    final asked = <Object?>[];
    phone.answers['otherOff'] = (card) {
      asked.add(card);
      phone.status = on(const [], health: 'checking');
      return null;
    };
    await open(tester, phone);
    expect(find.text('Интернет идёт через WireGuard «office»'), findsOneWidget);
    await tap(tester, 'Что сделать с WireGuard «office»');
    expect(find.text('Забирает весь трафик'), findsOneWidget);
    expect(asked, isEmpty);
    await tap(tester, 'Выключить');
    expect(asked, ['card-office']);
    expect(find.text('Выключаем WireGuard «office»'), findsOneWidget);
    phone.status = on(const []);
    await wait(tester, 2);
    expect(find.text('WireGuard «office» выключен'), findsOneWidget);
    expect(find.text('Интернет идёт через VPN Hub.'), findsOneWidget);
    await back(tester);
    expect(find.textContaining('Что сделать'), findsNothing);
  });

  testWidgets('no internet after it is off: a Kill Switch; it does not go off: said too', (tester) async {
    final rival = other('WireGuard', tunnel: 'office', stops: true);
    final phone = computer([rival]);
    phone.answers['otherOff'] = (_) {
      phone.status = on(const [], health: 'down');
      return null;
    };
    await open(tester, phone);
    await tap(tester, 'Что сделать с WireGuard «office»');
    await tap(tester, 'Выключить');
    await wait(tester, 17);
    expect(find.text('WireGuard «office» выключен, но интернета нет'), findsOneWidget);
    expect(find.textContaining('Kill Switch'), findsOneWidget);

    phone.status = on([rival]);
    await wait(tester, 2);
    phone.answers['otherOff'] = (_) => null; // it comes back by itself
    await tap(tester, 'Выключить');
    await wait(tester, 17);
    expect(find.text('WireGuard «office» всё ещё включён'), findsOneWidget);

    phone.answers['otherOff'] = (_) => throw PlatformException(code: 'no');
    await tap(tester, 'Выключить');
    expect(find.text('Выключить не получилось'), findsOneWidget);
  });

  testWidgets('a program that only it can turn off is opened, never stopped', (tester) async {
    const file = r'C:\Program Files\AmneziaVPN\AmneziaVPN.exe';
    final phone = computer([other('AmneziaVPN', open: file)], beside: 'theirs');
    final opened = <Object?>[];
    phone.answers['program'] = (file) {
      opened.add(file);
      return null;
    };
    await open(tester, phone);
    await tap(tester, 'Что сделать с AmneziaVPN');
    await tap(tester, 'Выключить');
    expect(find.textContaining('большую круглую кнопку'), findsOneWidget);
    await tap(tester, 'Отмена');
    expect(opened, isEmpty);
    await tap(tester, 'Выключить');
    await tap(tester, 'Открыть AmneziaVPN');
    expect(opened, [file]);
    expect(phone.calls, isNot(contains('otherOff')));
    expect(find.text('Ждём, пока он выключится'), findsOneWidget);
    phone.status = on(const []);
    await wait(tester, 2);
    expect(find.text('AmneziaVPN выключен'), findsOneWidget);
  });

  testWidgets('a work VPN is not offered to be turned off first, and a warning comes before it', (tester) async {
    final phone = computer([other('FortiClient', work: true, moves: false, stops: true)]);
    await open(tester, phone);
    await tap(tester, 'Что сделать с FortiClient');
    expect(
      tester.getTopLeft(find.text('Оставить как есть')).dy,
      lessThan(tester.getTopLeft(find.text('Выключить')).dy),
    );
    expect(find.text('Перенести сюда'), findsNothing);
    await tap(tester, 'Выключить');
    expect(find.textContaining('рабочий VPN'), findsOneWidget);
    await tap(tester, 'Отмена');
    expect(phone.calls, isNot(contains('otherOff')));
  });

  testWidgets('left as it is: remembered for this VPN only, and can be taken back', (tester) async {
    final wireGuard = other('WireGuard', tunnel: 'office', stops: true);
    final phone = computer([wireGuard]);
    final model = await open(tester, phone);
    await tap(tester, 'Что сделать с WireGuard «office»');
    await tap(tester, 'Оставить как есть');
    expect(phone.state!['leftVpns'], ['WireGuard/office']);
    expect(phone.calls, isNot(contains('restart')));
    await back(tester);
    expect(find.textContaining('Что сделать'), findsNothing);
    expect(find.textContaining('забирает весь трафик'), findsNothing);
    expect((jsonDecode(settingsFile(model)) as Map)['settings'], isNot(contains('leftVpns')));

    final again = AppModel();
    await again.load();
    expect(again.leftVpns, ['WireGuard/office']);

    phone.status = on([other('WireGuard', tunnel: 'home', stops: true)]);
    await wait(tester, 2);
    expect(find.text('Что сделать с WireGuard «home»'), findsOneWidget);
    phone.status = on([wireGuard]);
    await wait(tester, 2);
    await tester.tap(find.byIcon(Icons.tune_rounded));
    await wait(tester);
    await tap(tester, 'Подключение');
    await tap(tester, 'Другие VPN');
    await tap(tester, 'Оставлен как есть');
    expect(phone.state!.containsKey('leftVpns'), isFalse);
    expect(model.rival, isNotNull);
  });

  testWidgets('a VPN without a name stays without a name', (tester) async {
    final phone = computer([other('')..['id'] = 'utun9']);
    phone.status['core']['others'][0]['card'] = 'utun9';
    await open(tester, phone);
    await tap(tester, 'Что сделать с другим VPN');
    expect(find.text('Другой VPN'), findsOneWidget);
    expect(find.textContaining('utun9'), findsOneWidget);
    await tap(tester, 'Выключить');
    expect(find.textContaining('не говорит, какая программа'), findsOneWidget);
    await tap(tester, 'Понятно');
    expect(phone.calls, isNot(contains('program')));
    phone.status = {'state': 'off'}; // nobody looks at the others now
    await wait(tester, 2);
    expect(find.text('Другой VPN выключен'), findsNothing);
    expect(find.text('Их видно, пока включён VPN Hub'), findsOneWidget);
  });

  testWidgets('the help and the message lead to the choice', (tester) async {
    final phone = computer([other('AmneziaVPN')], beside: 'theirs');
    await open(tester, phone);
    await wait(tester, 2);
    expect(phone.messages.single['title'], 'Интернет идёт через AmneziaVPN');
    expect([for (final b in phone.messages.single['buttons']! as List) (b as Map)['do']], ['others', 'off']);
    await tester.binding.defaultBinaryMessenger.handlePlatformMessage(
      'vpnhub',
      const StandardMethodCodec().encodeMethodCall(const MethodCall('do', 'others')),
      (_) {},
    );
    await wait(tester);
    expect(find.byType(OthersScreen), findsOneWidget);
    await back(tester);
    await tap(tester, 'Помогите мне');
    expect(find.byType(HelpScreen), findsOneWidget);
    await tester.tap(find.widgetWithText(BigButton, 'Что сделать с AmneziaVPN'));
    await wait(tester);
    expect(find.byType(OthersScreen), findsOneWidget);
  });

  String key(String server) => jsonEncode({
    'own': {
      'id': '', 'name': 'Дача', 'on': false, 'networks': ['0.0.0.0/0'], 'names': <String>[], 'dns': <String>[], //
      'core': {'type': 'wireguard', 'server': server, 'port': 4500},
    },
    'ignored': <String>[],
  });

  Future<void> paste(WidgetTester tester) async {
    await tap(tester, 'Что сделать с AmneziaVPN');
    await tap(tester, 'Перенести сюда');
    expect(find.textContaining('«Поделиться»'), findsOneWidget);
    await tap(tester, 'Вставить текст');
    await tester.enterText(find.byType(TextField), 'vpn://key');
    await tap(tester, 'Дальше');
  }

  testWidgets('moving: the new connection is checked first, then the old one may go', (tester) async {
    final phone = computer([other('AmneziaVPN', stops: true)]);
    phone.answers['own'] = (_) => key('192.0.2.7');
    var answers = false;
    phone.answers['ownProbe'] = (_) => answers ? '{"ms": 40}' : '{"error": "connect"}';
    phone.answers['otherOff'] = (_) {
      phone.status = on(const []);
      return null;
    };
    final model = await open(tester, phone);
    await paste(tester);
    expect(find.widgetWithText(TextField, 'Дача'), findsOneWidget);
    await tester.tap(find.widgetWithText(BigButton, 'Добавить'));
    await wait(tester, 2);
    expect(model.own.single.name, 'Дача');
    expect(find.textContaining('Не отвечает'), findsOneWidget);
    expect(find.text('Выключить AmneziaVPN'), findsNothing);
    answers = true;
    await tap(tester, 'Проверить сервер');
    expect(phone.calls, isNot(contains('otherOff')));
    await tap(tester, 'Выключить AmneziaVPN');
    await wait(tester, 2);
    expect(phone.calls, contains('otherOff'));
    expect(find.text('AmneziaVPN выключен'), findsOneWidget);
  });

  testWidgets('moving a server that the hub has already makes no copy', (tester) async {
    final phone = computer([other('AmneziaVPN')]);
    phone.answers['own'] = (_) => key('203.0.113.7');
    final model = await open(tester, phone);
    await paste(tester);
    expect(find.text('Этот сервер у вас уже есть'), findsOneWidget);
    await tap(tester, 'Выбрать: Амстердам');
    expect(model.own, isEmpty);
    expect(model.active!.server, 's1');
    expect(find.byType(OthersScreen), findsOneWidget);
  });

  testWidgets('a phone keeps one VPN: said before ours takes the place of another', (tester) async {
    onComputer = false;
    final phone = computer(const [])..status = {'state': 'off'};
    phone.answers['otherVpn'] = (_) => true;
    await open(tester, phone);
    await tap(tester, 'Включить VPN');
    expect(find.textContaining('только один VPN'), findsOneWidget);
    expect(find.textContaining('«Постоянную VPN»'), findsOneWidget);
    await tap(tester, 'Отмена');
    expect(phone.calls, isNot(contains('start')));
    await tap(tester, 'Включить VPN');
    await tap(tester, 'Включить VPN Hub');
    expect(phone.calls, contains('start'));
    phone.answers['otherVpn'] = (_) => false;
    phone.status = {'state': 'off'};
    phone.calls.clear();
    await wait(tester, 2);
    await tap(tester, 'Включить VPN');
    expect(phone.calls, contains('start'));
  });

  testWidgets('an iPhone sees no other VPN and only gives a hint', (tester) async {
    onComputer = false;
    onIPhone = true;
    addTearDown(() => onIPhone = false);
    final phone = computer(const [])..status = {'state': 'off'};
    await open(tester, phone);
    await tester.tap(find.byIcon(Icons.tune_rounded));
    await wait(tester);
    await tap(tester, 'Подключение');
    await tester.scrollUntilVisible(find.text('Другой VPN'), 200, scrollable: find.byType(Scrollable).last);
    expect(phone.calls, isNot(contains('otherVpn')));
  });
}
