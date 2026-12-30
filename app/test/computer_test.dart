import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/hotkey.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/servers.dart';
import 'package:vpnhub/transfer.dart';
import 'package:vpnhub/words.dart';

import 'app_test.dart' show Phone, hub, profile, server;

/// The menu next to the clock, the hotkey and the messages of a computer.
void main() {
  final usual = Native.service;
  setUp(() {
    onComputer = true;
    onIPhone = false;
    Native.service = const MethodChannel('vpnhub').invokeMethod;
  });
  tearDown(() {
    onComputer = false;
    Native.service = usual;
  });

  Phone computer(int cities, {String chosen = '', Object? hotkey, bool twoHubs = false}) => Phone(
    {
      'hubs': [
        {...hub('a', 'Дом'), 'server': chosen},
        if (twoHubs) hub('b', 'Дача'),
      ],
      'active': 'a',
      'hotkey': ?hotkey,
    },
    {
      'a': profile([
        for (var i = 1; i <= cities; i++) server('s$i', 'Город $i'),
        server('s99', 'Закрытый', state: 'paused'),
      ]),
    },
  );

  Map<String, dynamic> on(String connection, {Map<String, int> delays = const {}, String health = 'ok'}) => {
    'state': 'on', 'hub': 'a', //
    'core': {
      'health': health,
      'chain': ['VPN', connection],
      'delays': delays,
    },
  };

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

  Future<void> choose(WidgetTester tester, String what) async {
    await tester.binding.defaultBinaryMessenger.handlePlatformMessage(
      'vpnhub',
      const StandardMethodCodec().encodeMethodCall(MethodCall('do', what)),
      (_) {},
    );
    await wait(tester);
  }

  List<Map<Object?, Object?>> menu(Phone phone) => (phone.tray['menu']! as List).cast();
  List<Object?> titles(Phone phone) => [for (final line in menu(phone)) line['title']];
  Map<Object?, Object?> line(Phone phone, String title) => menu(phone).singleWhere((l) => l['title'] == title);

  testWidgets('the menu has the switch and the cities, and a city is the same choice as in the app', (tester) async {
    final phone = computer(3);
    final model = await open(tester, phone);
    expect(titles(phone), [
      'VPN выключен', 'Включить', '', //
      'Авто', 'Город 1', 'Город 2', 'Город 3', '', //
      'Открыть VPN Hub', 'Выйти',
    ]);
    expect(line(phone, 'VPN выключен')['do'], '', reason: 'only for reading');
    expect(line(phone, 'Включить')['hint'], 'Ctrl+Alt+V');
    expect(line(phone, 'Авто')['tick'], true);

    phone.status = on('s2/xray', delays: {'s1/xray': 0, 's2/xray': 61, 's2/outline': 80});
    await wait(tester, 2);
    expect(line(phone, 'Авто')['hint'], 'Город 2');
    expect(line(phone, 'Город 1')['hint'], 'не отвечает');
    expect(line(phone, 'Город 2')['hint'], '61 мс');
    expect(line(phone, 'Город 3')['hint'], '', reason: 'nobody has measured it');

    await choose(tester, line(phone, 'Город 3')['do']! as String);
    expect(model.active!.server, 's3');
    expect((phone.state!['hubs'] as List).first['server'], 's3');
    expect(phone.calls, contains('restart'));
    expect(line(phone, 'Город 3')['tick'], true);
    expect(line(phone, 'Авто')['tick'], false);
    expect(line(phone, 'Авто')['hint'], '');
    expect(phone.messages, isEmpty, reason: 'the person sees the tick');

    // the menu of Linux takes the tick away from the city that has it already
    phone.tray = {};
    await choose(tester, 'city a s3');
    expect(line(phone, 'Город 3')['tick'], true);
    await choose(tester, 'city a ');
    expect(line(phone, 'Авто')['tick'], true);
    await choose(tester, 'city gone s1');
    expect(model.activeId, 'a');
  });

  testWidgets('a pause from the menu', (tester) async {
    final phone = computer(2)..status = on('s1/xray');
    final model = await open(tester, phone);
    expect(titles(phone).take(5), [
      'VPN включён',
      'Выключить',
      'Пауза: 15 минут',
      'Пауза: 1 час',
      'Пауза: своё время…',
    ]);
    await choose(tester, line(phone, 'Пауза: 1 час')['do']! as String);
    final end = model.status.pause!;
    expect(end.difference(DateTime.now()).inMinutes, inInclusiveRange(59, 60));
    expect(titles(phone).take(4), ['Пауза ${untilText(end)}', 'Включить сейчас', 'Не включать', '']);
    expect(phone.tray['tip'], 'VPN Hub: Пауза ${untilText(end)}');
    await choose(tester, line(phone, 'Не включать')['do']! as String);
    expect(titles(phone).take(3), ['VPN выключен', 'Включить', '']);

    // the menu was opened before the pause ended
    phone.status = on('s1/xray');
    phone.calls.clear();
    await choose(tester, 'stay');
    expect(phone.calls, isNot(contains('stop')));
    phone.status = {'state': 'off'};
    await choose(tester, 'pause 15');
    await choose(tester, 'length');
    expect(phone.calls, isNot(contains('pause')));
    expect(find.text('На сколько выключить VPN'), findsNothing);

    // an own length is chosen in the window and stands in the menu from then on
    phone.status = on('s1/xray');
    await choose(tester, 'length');
    await tester.pumpAndSettle();
    expect(phone.calls, contains('show'));
    await tester.enterText(find.byType(TextField).last, '90');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(model.status.pause!.difference(DateTime.now()).inMinutes, inInclusiveRange(89, 90));
    phone.status = on('s1/xray');
    await wait(tester, 2);
    expect(line(phone, 'Пауза: 1 час 30 минут')['do'], 'pause 90');
  });

  testWidgets('a long list ends with a line that opens the cities', (tester) async {
    final phone = computer(14, chosen: 's13');
    await open(tester, phone);
    expect(titles(phone).sublist(3, 16), [
      'Авто', for (var i = 1; i < 10; i++) 'Город $i', 'Город 13', 'Ещё…', '', //
    ]);
    await choose(tester, 'cities');
    expect(phone.calls, contains('show'));
    expect(find.byType(ServersScreen), findsOneWidget);
  });

  testWidgets('the cities of the other hubs are in the window', (tester) async {
    final phone = computer(2, twoHubs: true);
    await open(tester, phone);
    expect(titles(phone), containsAllInOrder(['Город 2', 'Ещё…']));
  });

  testWidgets('without a hub the menu only opens the window', (tester) async {
    final phone = Phone(null, {});
    await open(tester, phone);
    expect(titles(phone), ['VPN выключен', '', 'Открыть VPN Hub', 'Выйти']);
    await choose(tester, 'hotkey');
    expect(phone.calls, contains('show'));
    expect(phone.calls, isNot(contains('start')));
  });

  testWidgets('the hotkey switches the VPN and says what came out', (tester) async {
    final phone = computer(2);
    await open(tester, phone);
    expect(phone.hotkeys, ['ctrl+alt+v']);
    await choose(tester, 'hotkey');
    expect(phone.calls, contains('start'));
    expect(phone.messages, isEmpty, reason: 'it is still connecting');
    phone.status = on('s2/xray');
    await wait(tester, 2);
    expect([for (final m in phone.messages) '${m['title']}: ${m['text']}'], ['VPN включён: Город 2']);
    expect(phone.messages.last['brief'], 'yes');

    await choose(tester, 'hotkey');
    expect(phone.messages.last['title'], 'VPN выключен');
    expect(phone.messages, hasLength(2));

    // the menu was opened before the VPN went off by itself
    phone.calls.clear();
    await choose(tester, 'off');
    expect(phone.calls, isNot(contains('start')));
    await choose(tester, 'on');
    phone.status = on('s2/xray');
    await wait(tester, 2);
    expect(phone.messages, hasLength(2), reason: 'only the hotkey has nothing else to show');
  });

  testWidgets('a search that begins at once is a trouble too', (tester) async {
    final phone = computer(2);
    await open(tester, phone);
    phone.status = {
      ...on('s2/xray', health: 'down'),
      'core': {...on('s2/xray', health: 'down')['core']! as Map, 'picking': true},
    };
    await wait(tester, 2);
    expect(phone.messages.single['title'], 'Подбираем настройки для этой сети');
    expect([for (final b in phone.messages.single['buttons']! as List) (b as Map)['do']], ['cities', 'off']);
    phone.status = on('s2/xray');
    await wait(tester, 2);
    expect(phone.messages, hasLength(1));
  });

  testWidgets('a new announcement comes as a message, one that was already there does not', (tester) async {
    final phone = computer(2);
    void says(String id, String text) {
      final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
      (phone.profiles['a']!['profile'] as Map)['notice'] = {'id': id, 'text': text, 'at': now, 'until': now + 3600};
    }

    says('n1', 'Старое');
    final model = await open(tester, phone);
    await wait(tester);
    expect(phone.messages, isEmpty);
    says('n2', 'Ночью VPN не будет');
    await tester.runAsync(() => model.refresh(model.active!));
    await wait(tester, 2);
    expect([for (final m in phone.messages) '${m['title']}: ${m['text']}'], ['Дом: Ночью VPN не будет']);
  });

  testWidgets('a trouble comes with buttons that help', (tester) async {
    final phone = computer(2);
    final model = await open(tester, phone);
    List<Object?> buttons() => [for (final b in phone.messages.last['buttons']! as List) (b as Map)['do']];
    phone.status = on('s2/xray', health: 'down');
    await wait(tester, 2);
    expect(phone.messages.single['title'], 'Серверы не отвечают');
    expect(phone.messages.single['brief'], '');
    expect(buttons(), ['cities', 'off']);
    phone.status = {
      ...phone.status,
      'core': {...phone.status['core']! as Map, 'picking': true},
    };
    await wait(tester, 2);
    expect(titles(phone).first, 'Подбираем настройки для этой сети');
    phone.status = on('s2/xray', health: 'down');
    await wait(tester, 2);
    expect(phone.messages, hasLength(1), reason: 'the search is no other trouble');
    model.active!.through = 's1';
    phone.status = {'state': 'off', 'error': 'no_server'};
    await wait(tester, 2);
    expect(buttons(), ['cities', 'straight']);
    model.active!.through = '';
    phone.status = on('s2/xray');
    await wait(tester, 2);
    phone.status = {'state': 'off', 'error': 'failed'};
    await wait(tester, 2);
    expect(buttons(), ['on']);
    phone.status = {'state': 'on', 'error': 'no_hub', 'hub': 'a'};
    await wait(tester, 2);
    expect(buttons(), ['off'], reason: 'another city of this hub does not help');
    phone.status = {
      'state': 'on', 'hub': 'a', //
      'core': {'health': 'ok', 'beside': 'theirs'},
    };
    await wait(tester, 2);
    expect(buttons(), ['off'], reason: 'the other VPN has the internet in every city');
    phone.status = {
      'state': 'on', 'hub': 'a', //
      'core': {'health': 'down', 'listed': true},
    };
    await wait(tester, 2);
    expect(phone.messages.last['title'], 'Открыты только разрешённые сайты');
    expect(buttons(), ['off'], reason: 'the operator is in the way in every city');
    phone.status = {'state': 'off', 'error': 'no_service'};
    await wait(tester, 2);
    expect(buttons(), isEmpty);
    expect(phone.messages, hasLength(7));
  });

  testWidgets('a closed internet can be opened from the menu and from the message', (tester) async {
    final phone = computer(2);
    await open(tester, phone);
    expect(titles(phone), isNot(contains('Открыть интернет')));
    phone.status = {'state': 'off', 'error': 'failed', 'lock': 'closed'};
    await wait(tester, 2);
    expect(titles(phone).take(3), ['Интернет закрыт', 'Включить', 'Открыть интернет']);
    expect([for (final b in phone.messages.single['buttons']! as List) (b as Map)['do']], ['on', 'internet']);
    phone.calls.clear();
    await choose(tester, line(phone, 'Открыть интернет')['do']! as String);
    expect(phone.calls, contains('stop'));
    await wait(tester);
    expect(titles(phone).take(3), ['VPN выключен', 'Включить', '']);
  });

  testWidgets('every way to turn the VPN off works while it has no connection and the internet is closed', (
    tester,
  ) async {
    final phone = computer(2);
    await open(tester, phone);
    for (final (way, status) in [
      ('menu', {'state': 'connecting', 'lock': 'closed'}),
      ('hotkey', {'state': 'connecting', 'lock': 'closed'}),
      ('message', {...on('s2/xray', health: 'down'), 'lock': 'closed'}),
    ]) {
      phone.status = status;
      phone.calls.clear();
      await wait(tester, 2);
      final what = switch (way) {
        'menu' => line(phone, 'Выключить')['do']! as String,
        'message' => ((phone.messages.last['buttons']! as List).last as Map)['do'] as String,
        _ => way,
      };
      await choose(tester, what);
      expect(phone.calls, contains('stop'), reason: way);
      expect(phone.calls, isNot(contains('start')), reason: way);
      await wait(tester, 2);
      expect(titles(phone).first, 'VPN выключен', reason: way);
    }
  });

  Future<void> press(WidgetTester tester, List<LogicalKeyboardKey> keys) async {
    for (final key in keys) {
      await tester.sendKeyDownEvent(key);
    }
    for (final key in keys.reversed) {
      await tester.sendKeyUpEvent(key);
    }
    await wait(tester);
  }

  Future<void> tap(WidgetTester tester, Finder what) async {
    if (what.evaluate().isEmpty) await tester.scrollUntilVisible(what, 200, scrollable: find.byType(Scrollable).last);
    await tester.ensureVisible(what);
    await tester.pump();
    await tester.tap(what);
    await wait(tester);
  }

  testWidgets('the hotkey can be changed and switched off', (tester) async {
    final phone = computer(2);
    final model = await open(tester, phone);
    await tap(tester, find.byTooltip('Настройки'));
    await tap(tester, find.text('Приложение'));
    expect(find.text('Ctrl+Alt+V'), findsOneWidget);
    await tap(tester, find.text('Горячая клавиша'));
    expect(phone.hotkeys.last, '', reason: 'the old keys must not switch the VPN now');
    const ctrl = LogicalKeyboardKey.controlLeft, shift = LogicalKeyboardKey.shiftLeft;
    await press(tester, [ctrl, LogicalKeyboardKey.keyB]);
    expect(find.textContaining('Нужны буква или цифра'), findsOneWidget);
    await tester.tap(find.text('Сохранить'));
    await wait(tester);
    expect(model.hotkey, usualHotkey);
    await press(tester, [ctrl, shift, LogicalKeyboardKey.keyB]);
    expect(find.textContaining('Нужны буква или цифра'), findsNothing);
    phone.hotkey = 'taken';
    await tap(tester, find.text('Сохранить'));
    expect(phone.state!['hotkey'], 'ctrl+shift+b');
    expect(phone.hotkeys.last, 'ctrl+shift+b');
    expect(phone.calls, isNot(contains('restart')));
    expect(find.text('Это сочетание занято. Выберите другое'), findsOneWidget);
    expect(line(phone, 'Включить')['hint'], '', reason: 'they would do something else');

    phone.hotkey = 'yes'; // the other program has ended
    await wait(tester, 61);
    expect(find.text('Это сочетание занято. Выберите другое'), findsNothing);
    expect(line(phone, 'Включить')['hint'], 'Ctrl+Shift+B');

    await tap(tester, find.text('Горячая клавиша'));
    await tester.tapAt(const Offset(170, 20)); // away from the sheet
    await wait(tester);
    expect(phone.hotkeys.last, 'ctrl+shift+b');
    await tap(tester, find.text('Горячая клавиша'));
    await tap(tester, find.text('Не использовать'));
    expect(phone.state!['hotkey'], '');
    expect(phone.hotkeys.last, '');
    expect(find.text('Не задана'), findsOneWidget);
    expect(line(phone, 'Включить')['hint'], '');
  });

  testWidgets('a system without hotkeys says so', (tester) async {
    final phone = computer(2)..hotkey = 'no';
    await open(tester, phone);
    await tap(tester, find.byTooltip('Настройки'));
    await tap(tester, find.text('Приложение'));
    expect(find.textContaining('Wayland'), findsOneWidget);
    await tap(tester, find.text('Горячая клавиша'));
    expect(find.text('Сохранить'), findsNothing);
    expect(line(phone, 'Включить')['hint'], '');
  });

  testWidgets('the hotkey moves with the settings to the same system', (tester) async {
    final phone = computer(2, hotkey: 'ctrl+shift+f5');
    final model = await open(tester, phone);
    final file = settingsFile(model, system: 'windows');
    expect(jsonDecode(file), containsPair('hotkey', 'ctrl+shift+f5'));
    await resetSettings(model);
    await wait(tester);
    expect(phone.hotkeys, ['ctrl+shift+f5', usualHotkey]);
    await takeSettings(model, file, system: 'macos');
    expect(model.hotkey, usualHotkey);
    await takeSettings(model, file, system: 'windows');
    await wait(tester);
    expect(phone.hotkeys.last, 'ctrl+shift+f5');
    await takeSettings(model, file.replaceFirst('ctrl+shift+f5', 'v'), system: 'windows');
    expect(model.hotkey, usualHotkey, reason: 'one letter would be taken from every program');
    await wait(tester, 2);
  });

  test('which keys can be a hotkey', () {
    for (final (keys, good) in [
      ('ctrl+alt+v', true), ('shift+meta+0', true), ('ctrl+f12', true), //
      ('ctrl+v', false), ('v', false), ('f5', false), ('ctrl+alt', false), ('', false), ('ctrl+ctrl+v', false),
      ('ctrl+alt+f13', false), ('ctrl+alt+я', false), ('hyper+alt+v', false),
    ]) {
      expect(goodHotkey(keys), good, reason: keys);
    }
    debugDefaultTargetPlatformOverride = TargetPlatform.windows;
    expect(goodHotkey(usualHotkey), true);
    expect(keySigns(usualHotkey), 'Ctrl+Alt+Shift+V', reason: 'Excel and Word have their own Ctrl+Alt+V');
    debugDefaultTargetPlatformOverride = TargetPlatform.macOS;
    expect(keySigns('ctrl+alt+v'), '⌃⌥V');
    expect(keyNames('ctrl+alt+v'), ['Control', 'Option', 'V']);
    debugDefaultTargetPlatformOverride = null;
  });
}
