import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/home.dart';
import 'package:vpnhub/screens/home_hub.dart';
import 'package:vpnhub/screens/menu.dart';

import 'app_test.dart' show Phone, hub, profile, server;
import 'home_hub_test.dart' show FakeHome;

/// Pictures of the pages for the eyes: SHOTS=folder flutter test test/wide_test.dart
final _shots = Platform.environment['SHOTS'] ?? '';

void main() {
  WidgetController.hitTestWarningShouldBeFatal = true;
  final usual = Native.service;
  setUpAll(() async {
    if (_shots.isEmpty) return;
    Future<ByteData> read(String path) async => ByteData.sublistView(await File(path).readAsBytes());
    await (FontLoader('Golos')..addFont(read('assets/fonts/GolosText.ttf'))).load();
    final icons =
        '${Platform.environment['FLUTTER_ROOT']}/bin/cache/artifacts/material_fonts/MaterialIcons-Regular.otf';
    await (FontLoader('MaterialIcons')..addFont(read(icons))).load();
  });
  setUp(() {
    chosenLanguage = 'ru';
    onComputer = true;
    onIPhone = onTv = false;
    lacks = const {};
  });
  tearDown(() {
    onComputer = false;
    Native.service = usual;
  });

  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  void size(WidgetTester tester, double width, double height) => tester.view.physicalSize = Size(width, height);

  Future<(FakeHome, AppModel)> open(WidgetTester tester, {bool fresh = false, double width = 1500}) async {
    size(tester, width, 940);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final cities = profile([
      for (final (i, name) in ['Амстердам', 'Хельсинки', 'Франкфурт', 'Варшава'].indexed) server('s$i', name),
    ]);
    final phone = fresh
        ? Phone({'hubs': <Object>[], 'active': ''}, {})
        : Phone(
            {
              'hubs': [hub('h1', 'Дом')],
              'active': 'h1',
            },
            {'h1': cities},
          );
    final home = FakeHome(phone);
    phone.answers['terminal'] = (_) => <String, dynamic>{'programs': <Object>[]};
    if (!fresh) {
      home
        ..rent('a', 'Амстердам')
        ..rent('b', 'Хельсинки')
        ..states = [FakeHome.ready];
      home.devices.addAll([
        for (final (i, name) in ['Мамин телефон', 'Ноутбук', 'Планшет'].indexed)
          {'id': 'd$i', 'name': name, 'platform': 'android', 'app': null, 'configs': <Object>[]},
      ]);
    }
    Native.service = (method, [args]) => phone.answer(MethodCall(method, args));
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    await settle(tester);
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    return (home, model);
  }

  Finder menu(String title) => find.descendant(of: find.byType(SideMenu), matching: find.text(title));

  Future<void> go(WidgetTester tester, String title) async {
    await tester.ensureVisible(menu(title));
    await tester.tap(menu(title));
    await settle(tester);
  }

  Future<void> tap(WidgetTester tester, String text) async {
    await tester.ensureVisible(find.text(text).last);
    await tester.pump();
    await tester.tap(find.text(text).last);
    await settle(tester);
  }

  Future<void> shot(WidgetTester tester, String name) async {
    if (_shots.isEmpty) return;
    final view = tester.binding.renderViews.single;
    await tester.runAsync(() async {
      final picture = await (view.debugLayer! as OffsetLayer).toImage(Offset.zero & view.size);
      final bytes = await picture.toByteData(format: ui.ImageByteFormat.png);
      await File('$_shots/$name.png').writeAsBytes(bytes!.buffer.asUint8List());
    });
  }

  testWidgets('a wide window has the menu, and its pages need no way back', (tester) async {
    final (home, model) = await open(tester);
    expect(menu('Главная'), findsOneWidget);
    expect(home.phone.tray['home'], ''); // a click elsewhere does not put a large window away
    expect(find.text('Включить VPN'), findsOneWidget);
    expect(find.byType(Switch), findsNothing); // one switch is enough
    await shot(tester, 'home');
    await tap(tester, 'Франкфурт'); // the cities are on the first screen
    expect(model.hubs.single.server, 's2');

    await model.change(() => model.theme = 'dark', reconnect: false);
    for (final (title, name) in [
      ('Город', 'city'), ('Что куда идёт', 'routes'), ('Открыто сейчас', 'traffic'), ('Хабы', 'hubs'), //
      ('Свои подключения', 'own'), ('Найти настройку', 'settings'), ('Защита', 'guard'), ('Подключение', 'connection'),
      ('Приложение', 'app'), ('Помощник с ИИ', 'ai'), ('Помощь', 'help'), ('Мой VPN', 'my'),
    ]) {
      await go(tester, title);
      expect(find.byType(BackButton), findsNothing, reason: title);
      expect(find.byType(HomeScreen), findsNothing, reason: title);
      expect(tester.takeException(), isNull, reason: title);
      await shot(tester, name);
    }

    await tap(tester, 'Выдать ключ'); // deeper there is a way back, and the menu keeps its place
    expect(find.byType(BackButton), findsOneWidget);
    await shot(tester, 'give');
    await tester.tap(find.byType(BackButton));
    await settle(tester);
    expect(find.byType(BackButton), findsNothing);

    final pages = navigator.currentState!; // one page of the menu leads to another, and the menu follows
    await go(tester, 'Город');
    unawaited(pages.push(pageOf<void>(const MyVpnScreen())));
    await settle(tester);
    bool chosen(String title) => tester
        .widgetList<Semantics>(find.ancestor(of: menu(title), matching: find.byType(Semantics)))
        .any((one) => one.properties.selected ?? false);
    expect([chosen('Город'), chosen('Мой VPN')], [false, true]);
    pages.pop();
    await settle(tester);
    expect([chosen('Город'), chosen('Мой VPN')], [true, false]);

    await tester.tap(find.byType(Switch)); // the VPN is at hand on every page
    await settle(tester);
    expect(model.status.off, isFalse);
    await go(tester, 'Главная');
    expect(find.byType(HomeScreen), findsOneWidget);
    size(tester, 400, 700);
    await settle(tester);
    expect(home.phone.tray['home'], isNot(''));
  });

  testWidgets('nothing gets lost when the window becomes narrow and wide again', (tester) async {
    await open(tester);
    await go(tester, 'Найти настройку');
    await tester.enterText(find.byType(TextField), 'реклама');
    await settle(tester);
    size(tester, 400, 700);
    await settle(tester);
    expect(find.byType(SideMenu), findsNothing);
    expect(find.text('Настройки'), findsOneWidget);
    expect(find.text('реклама'), findsOneWidget);
    expect(find.byType(BackButton), findsOneWidget);
    size(tester, 1500, 940);
    await settle(tester);
    expect(find.text('реклама'), findsOneWidget);
    expect(find.byType(BackButton), findsNothing);
  });

  testWidgets('a question stands in the middle, and the menu waits for the answer', (tester) async {
    final (_, model) = await open(tester);
    await go(tester, 'Что куда идёт');
    await tap(tester, 'Всё остальное');
    expect(find.byType(Dialog), findsOneWidget);
    expect(find.byType(BottomSheet), findsNothing);
    await shot(tester, 'question');
    await tester.tapAt(tester.getCenter(menu('Хабы')));
    await settle(tester);
    expect(find.byType(Dialog), findsOneWidget);
    await tap(tester, 'Напрямую');
    expect(find.byType(Dialog), findsNothing);
    expect(model.onlySites, isTrue);
    await go(tester, 'Хабы');
  });

  for (final (width, height) in [(860.0, 480.0), (1000.0, 600.0), (1300.0, 700.0), (2560.0, 1300.0)]) {
    testWidgets('everything fits in a window of $width × $height', (tester) async {
      await open(tester, width: width);
      size(tester, width, height);
      await settle(tester);
      await shot(tester, 'home-${width.round()}');
      for (final title in ['Город', 'Что куда идёт', 'Найти настройку', 'Мой VPN', 'Свои подключения']) {
        await go(tester, title);
        expect(tester.takeException(), isNull, reason: title);
      }
      await shot(tester, 'own-${width.round()}');
    });
  }

  testWidgets('the first start, and a server with a key that is pasted', (tester) async {
    final (home, _) = await open(tester, fresh: true);
    expect(find.byType(SideMenu), findsNothing); // there is nothing to go to yet
    await shot(tester, 'start');
    await tap(tester, 'Создать свой VPN');
    await shot(tester, 'where');
    await tap(tester, 'На сервере');
    await shot(tester, 'server');
    await tap(tester, 'Сервер уже есть');
    await tester.enterText(find.widgetWithText(TextField, 'Адрес'), '203.0.113.7');
    await tap(tester, 'SSH-ключ');
    await tap(tester, 'Проверить сервер');
    expect(home.setup.where((ask) => ask['do'] == 'look'), isEmpty);
    await tester.enterText(
      find.widgetWithText(TextField, 'Закрытый ключ'),
      '-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n',
    );
    await settle(tester);
    await shot(tester, 'key');
    await tap(tester, 'Проверить сервер');
    final access = home.setup.firstWhere((ask) => ask['do'] == 'look')['access'] as Map;
    expect(access['key'], '-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----');
    expect(access.containsKey('password'), isFalse);
  });
}
