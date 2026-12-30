import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/guests.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/guests.dart';
import 'package:vpnhub/transfer.dart';

import 'app_test.dart' show Phone, hub, profile, server;

/// The VPN of a computer for devices at home that have no app, see core/guests.go.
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

  Map<String, dynamic> door(String state, {String at = '192.168.1.5', List<Map<String, dynamic>> came = const []}) => {
    'state': 'on',
    'hub': 'a',
    'core': {
      'health': 'ok',
      'guests': {'state': state, 'at': at, 'came': came},
    },
  };

  Future<(AppModel, Phone)> open(WidgetTester tester, {Map<String, dynamic>? guests}) async {
    tester.view.physicalSize = const Size(400, 1500);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
        'guests': ?guests,
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    )..status = {'state': 'on', 'hub': 'a', 'core': <String, dynamic>{}};
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => const GuestsScreen()));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));
    return (model, phone);
  }

  Future<void> tap(WidgetTester tester, Finder what) async {
    await tester.tap(what);
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  testWidgets('a console without a place for a password is let in', (tester) async {
    final (model, phone) = await open(tester);
    expect(find.text('Пароль'), findsNothing);
    phone.status = door(
      'open',
      came: [
        {'card': '02:00:00:00:00:07', 'at': '192.168.1.35', 'in': false},
        {'card': '02:00:00:00:00:08', 'at': '192.168.1.36', 'in': true},
        {'card': '', 'at': '192.168.1.37', 'in': false},
      ],
    );
    await tap(tester, find.text('Раздавать по домашней сети'));
    final password = model.guests.password;
    expect(password, matches(RegExp(r'^[a-z2-9]{10}$')));
    for (final text in ['192.168.1.5', '11090', 'vpnhub', password, '192.168.1.35', '192.168.1.36']) {
      expect(find.text(text), findsOneWidget, reason: text);
    }
    expect(phone.calls, contains('guard'));

    await tap(tester, find.text('192.168.1.37'));
    expect(find.textContaining('Нужен пароль'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5));
    await tester.pump(const Duration(seconds: 1));
    await tap(tester, find.text('192.168.1.35'));
    await tester.enterText(find.byType(TextField), 'PlayStation');
    await tap(tester, find.text('Пустить').last);
    expect(model.guests.toJson()['devices'], [
      {'card': '02:00:00:00:00:07', 'name': 'PlayStation'},
    ]);
    expect(find.text('PlayStation'), findsOneWidget);
    expect(find.text('Сейчас пользуется'), findsOneWidget);
    expect(find.text('192.168.1.35'), findsNothing);
    expect((phone.state!['guests'] as Map)['devices'], isNotEmpty);
    await tap(tester, find.byTooltip('Убрать PlayStation'));
    expect(model.guests.devices, isEmpty);
    expect(phone.calls, isNot(contains('restart')), reason: 'a guest must not break what is open');
  });

  testWidgets('another network, a busy port and a VPN that is off', (tester) async {
    final (model, phone) = await open(tester, guests: {'on': true, 'port': 11090, 'password': 'kf7mx2pq9d'});
    expect(find.textContaining('когда включится VPN'), findsOneWidget);
    phone.status = door('elsewhere');
    await model.poll();
    await tester.pump();
    await tap(tester, find.text('Разрешить и в этой сети'));
    expect(phone.calls, contains('guestsHere'));
    phone.status = door('busy', at: '');
    await model.poll();
    await tester.pump();
    expect(find.text('Разрешить и в этой сети'), findsNothing);
    expect(find.textContaining('Занят другой программой'), findsOneWidget);
    await tap(tester, find.text('Порт'));
    await tester.enterText(find.byType(TextField), '80');
    await tap(tester, find.text('Сохранить'));
    expect(find.textContaining('от 1024'), findsOneWidget);
    await tester.enterText(find.byType(TextField), '12090');
    await tap(tester, find.text('Сохранить'));
    expect(model.guests.port, 12090);
    phone.status = door('alone', at: '');
    await model.poll();
    await tester.pump();
    expect(find.textContaining('не подключён к домашней сети'), findsOneWidget);
    await tap(tester, find.text('Сменить пароль'));
    expect(model.guests.password, isNot('kf7mx2pq9d'));
  });

  test('strange choices, and a file without the password', () async {
    final guests = Guests()
      ..become({
        'on': 'yes',
        'port': 5,
        'password': 7,
        'devices': [
          {'card': 1, 'name': 'x'},
          {'card': '02:00:00:00:00:07', 'name': 'Приставка'},
          'x',
        ],
      });
    expect([guests.on, guests.port, guests.password, guests.devices.length], [false, 11090, '', 1]);
    expect((Guests()..become(jsonDecode(jsonEncode(guests.toJson())))).devices, guests.devices);
    expect((Guests()..become(null)).isUsual, isTrue);
    final model = AppModel();
    model.guests
      ..on = true
      ..newPassword();
    expect(settingsFile(model), isNot(contains(model.guests.password)));
  });
}
