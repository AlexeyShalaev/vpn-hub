import 'dart:convert';

import 'package:file_selector_platform_interface/file_selector_platform_interface.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';

import 'app_test.dart' show Phone, profile;
import 'home_hub_test.dart' show FakeHome;

Map<String, String> _both(String ru) => {'ru': ru, 'en': 'en: $ru'};
Map<String, Object> _trouble(String id) => {
  'trouble': {'id': id, 'title': _both('Беда $id'), 'text': _both('Почему $id')},
};
Map<String, Object> _step(String id, String state) => {'id': id, 'state': state, 'title': _both(id), 'text': _both('')};

const _there = 'https://hub.example.com', _here = 'http://127.0.0.1:20000';
Map<String, Object> _hub([String url = _there]) => {'id': 'h1', 'name': 'hub.example.com', 'url': url, 'token': 't-1'};

class _Chooser extends FileSelectorPlatform {
  @override
  Future<XFile?> openFile({
    List<XTypeGroup>? acceptedTypeGroups,
    String? initialDirectory,
    String? confirmButtonText,
  }) async => XFile('/downloads/other.vhb');
}

void main() {
  final usual = Native.service;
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

  Future<(FakeHome, AppModel)> open(
    WidgetTester tester, {
    void Function(FakeHome home)? before,
    Map<String, Object>? hub,
    Map<String, Object?>? manage = const {'copies': true},
  }) async {
    tester.view.physicalSize = const Size(420 * 3, 900 * 3);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final saved = profile([]);
    (saved['profile'] as Map)['manage'] = manage;
    final home = FakeHome(
      Phone(
        {
          'hubs': [?hub],
          'active': hub == null ? '' : 'h1',
        },
        {'h1': saved},
      ),
    );
    before?.call(home);
    Native.service = (method, [args]) => home.phone.answer(MethodCall(method, args));
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    await tester.pump(const Duration(milliseconds: 100));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    return (home, model);
  }

  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Future<void> tap(WidgetTester tester, String text) async {
    if (find.text(text).evaluate().isEmpty) {
      await tester.scrollUntilVisible(find.text(text), 200, scrollable: find.byType(Scrollable).last);
    }
    await tester.ensureVisible(find.text(text).last);
    await tester.pump();
    await tester.tap(find.text(text).last);
    await settle(tester);
  }

  Future<void> toCopies(WidgetTester tester) async {
    await tester.tap(find.byTooltip('Настройки').last);
    await settle(tester);
    await tap(tester, 'Перенос и копия');
  }

  Finder field(String label) => find.widgetWithText(TextField, label);

  testWidgets('a copy every day', (tester) async {
    var kept = <String, Object>{};
    final (home, _) = await open(
      tester,
      hub: _hub(),
      before: (home) {
        home.said['copies'] = (_) => {'folder': r'C:\Copies', 'hubs': kept, 'files': <Object>[]};
        home.said['allow'] = (ask) {
          if (ask['password'] != 'right') return _trouble('password');
          kept = {
            'h1': {'name': 'x', 'folder': 'hub.example.com', 'at': DateTime.now().millisecondsSinceEpoch ~/ 1000},
          };
          return {};
        };
        home.said['forbid'] = (_) {
          kept = {};
          return {};
        };
      },
    );
    await toCopies(tester);
    expect(find.text('Вернуть на сервер'), findsNothing);
    await tap(tester, 'Хранить копию хаба здесь');
    await tester.enterText(find.byType(TextField).last, 'wrong');
    await tap(tester, 'Включить');
    expect(find.text('Беда password. Почему password'), findsOneWidget);
    await tester.enterText(find.byType(TextField).last, 'right');
    await tap(tester, 'Включить');
    expect(home.all('allow').last['hub'], {'id': 'h1', 'name': 'hub.example.com', 'url': _there, 'token': 't-1'});
    expect(find.textContaining('Сейчас: сегодня'), findsOneWidget);

    await tap(tester, 'Сохранить копию сейчас');
    expect(find.text('Копия сохранена'), findsOneWidget);
    kept = {
      'h1': {'name': 'x', 'folder': 'hub.example.com', ..._trouble('silent')},
    };
    home.said['take'] = (_) => _trouble('silent');
    await tester.pump(const Duration(seconds: 5));
    await tap(tester, 'Сохранить копию сейчас');
    expect(find.text('Беда silent. Почему silent'), findsNWidgets(2)); // at the switch, and at once below
    await tester.pump(const Duration(seconds: 5));
    await tap(tester, 'Хранить копию хаба здесь');
    expect(find.text('Сохранить копию сейчас'), findsNothing);
  });

  testWidgets('from the server to this computer, and back', (tester) async {
    final (home, model) = await open(tester, hub: _hub());
    await toCopies(tester);
    await tap(tester, 'С сервера на этот компьютер');
    await tap(tester, 'Перенести');
    expect(find.text('Нужны и пароль, и ключ'), findsOneWidget);
    await tester.enterText(field('Ваш пароль от панели'), 'panel');
    await tester.enterText(field('Ключ восстановления'), ' the-key ');
    home.said['here'] = (ask) => ask['sure'] == true ? {} : _trouble('taken');
    await tap(tester, 'Перенести');
    expect(home.all('here').single, allOf(containsPair('password', 'panel'), containsPair('key', 'the-key')));
    final ways = <Map<String, Object>>[
      {
        'running': true,
        'steps': [_step('copy', 'run')],
      },
      {
        'done': true,
        'steps': [_step('copy', 'ok')],
        'url': _here,
      },
    ];
    home.said['moving'] = (_) => ways.length > 1 ? ways.removeAt(0) : ways.single;
    home.rent('s1', 'Нидерланды');
    await tap(tester, 'Заменить');
    expect(find.text('copy'), findsOneWidget);
    expect(home.all('here').last['sure'], isTrue);
    home.states = [
      {
        ...FakeHome.ready,
        'place': {'from': _there},
      },
    ];
    await tester.pump(const Duration(seconds: 1));
    await settle(tester);
    expect(find.text('Хаб теперь на этом компьютере'), findsOneWidget);
    expect(find.text('Нидерланды'), findsOneWidget);
    expect(model.hubs.single.url, _here);
    expect(model.hubs.single.token, 't-1');
    expect(model.hubs.single.name, 'На этом компьютере');

    await tester.pump(const Duration(seconds: 5));
    await tap(tester, 'Перенос и копия');
    expect(find.text('На другой сервер'), findsOneWidget);
    await tap(tester, 'Вернуть на сервер');
    await tap(tester, 'Вернуть');
    await tester.enterText(find.byType(TextField).last, 'panel');
    ways.single['trouble'] = _trouble('silent')['trouble']!;
    await tap(tester, 'Вернуть');
    expect(home.all('back').single['hub'], containsPair('token', 't-1'));
    expect(find.text('Не получилось'), findsOneWidget);
    expect(find.text('Беда silent. Почему silent'), findsOneWidget);
    expect(find.text('Хаб работает там, где был.'), findsOneWidget);
    await tap(tester, 'Назад');

    ways.single.remove('trouble');
    home.states = [
      {
        'stage': 'off',
        'place': {'to': _there},
      },
    ];
    await tap(tester, 'Вернуть на сервер');
    await tap(tester, 'Вернуть');
    await tester.enterText(find.byType(TextField).last, 'panel');
    await tap(tester, 'Вернуть');
    await settle(tester);
    expect(find.text('Хаб вернулся на сервер'), findsOneWidget);
    expect(model.hubs.single.url, _there);
    expect(model.hubs.single.name, 'hub.example.com');
  });

  testWidgets('from this computer to a server', (tester) async {
    final (home, model) = await open(
      tester,
      hub: {..._hub(_here), 'name': 'На этом компьютере'},
      before: (home) => home.states = [FakeHome.ready],
    );
    await toCopies(tester);
    expect(find.text('Хранить копию хаба здесь'), findsNothing); // it would be a copy of itself
    await tap(tester, 'С компьютера на сервер');
    await tap(tester, 'Сервер уже есть');
    await tester.enterText(field('Адрес'), '203.0.113.7');
    await tester.enterText(field('Пароль'), 'first');
    await tap(tester, 'Проверить сервер');
    home.said['away'] = (ask) => (ask['wish'] as Map)['phone'] == '' ? _trouble('login') : {'started': true};
    await tap(tester, 'Перенести сюда');
    expect(find.text('Перенести хаб на 203.0.113.7?'), findsOneWidget);
    await tap(tester, 'Перенести');
    expect(find.text('Вход в панель'), findsOneWidget);
    await tester.enterText(find.byType(TextField).first, '9001112233');
    await tester.enterText(field('Новый пароль'), 'Secret123');
    home.work = [
      {
        'running': true,
        'steps': [_step('docker', 'run')],
      },
      {
        'done': true,
        'steps': [_step('docker', 'ok')],
        'url': 'https://203.0.113.7:8443',
        'key': 'the-key',
      },
    ];
    await tap(tester, 'Перенести');
    expect(home.all('away').last['wish'], containsPair('password', 'Secret123'));
    expect(find.text('Переносим хаб'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.text('docker'), findsOneWidget);
    home.states = [
      {
        'stage': 'off',
        'place': {'to': 'https://203.0.113.7:8443'},
      },
    ];
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(home.all('gone').single['url'], 'https://203.0.113.7:8443');
    expect(find.text('Хаб переехал'), findsOneWidget);
    expect(home.web.where((ask) => '${ask['url']}'.endsWith('/client/login')), isEmpty); // the connection has moved too
    expect(model.hubs.single.url, 'https://203.0.113.7:8443');
    expect(model.hubs.single.name, '203.0.113.7:8443');
    await tap(tester, 'Дальше');
    expect(model.settingUp, isFalse);
  });

  testWidgets('a hub that has moved can start here again', (tester) async {
    final (home, _) = await open(
      tester,
      before: (home) => home.states = [
        {
          'stage': 'off',
          'place': {'to': _there},
        },
      ],
    );
    await tap(tester, 'Мой VPN');
    await tap(tester, 'Хаб переехал');
    expect(home.opened.single, _there);
    await tap(tester, 'Включить хаб здесь');
    home.states = [FakeHome.ready];
    await tap(tester, 'Включить здесь');
    expect(home.all('start').single['sure'], isTrue);
  });

  testWidgets('a move that was cut off', (tester) async {
    final (home, _) = await open(
      tester,
      before: (home) => home.states = [
        {
          'stage': 'off',
          'place': {'host': '203.0.113.7'},
        },
      ],
    );
    await tap(tester, 'Мой VPN');
    expect(find.text('Хаб переезжает на 203.0.113.7'), findsOneWidget);
    await tap(tester, 'Продолжить переезд');
    expect(tester.widget<TextField>(field('Адрес')).controller!.text, '203.0.113.7');
    await tester.pageBack();
    await settle(tester);
    await tap(tester, 'Отменить переезд');
    expect(find.textContaining('не помнит доступ'), findsOneWidget);
    home.states = [FakeHome.ready];
    await tap(tester, 'Отменить переезд');
    expect(home.all('stay').single['sure'], isTrue);
    expect(find.text('Добавить сервер'), findsOneWidget);
  });

  testWidgets('a server that has something else than was sent', (tester) async {
    const url = 'https://203.0.113.7:8443';
    final (home, _) = await open(
      tester,
      before: (home) => home.states = [
        {
          'stage': 'off',
          'place': {'host': '203.0.113.7', 'sent': 'today'},
        },
      ],
    );
    final look = {'ready': true, 'fingerprint': 'SHA256:own', 'findings': <Object>[]};
    home.said['look'] = (_) => {...look, 'begun': true, 'sent': 'last week'};
    home.work = [
      {'done': true, 'steps': <Object>[], 'url': url, 'sent': 'last week'},
    ];
    await tap(tester, 'Мой VPN');
    await tap(tester, 'Продолжить переезд');
    await tester.enterText(field('Пароль'), 'first');
    await tap(tester, 'Проверить сервер');
    expect(home.all('state').where((ask) => ask['access'] != null), isEmpty); // nobody follows that work
    expect(home.all('gone'), isEmpty);
    home.said['away'] = (_) => _trouble('running');
    await tap(tester, 'Перенести сюда');
    expect(find.textContaining('Беда running'), findsOneWidget);
    home.said['away'] = (_) => {...look, 'started': true};
    home.said['gone'] = (ask) => ask['sent'] == 'today' ? {} : _trouble('other');
    await tap(tester, 'Перенести сюда');
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(home.all('gone').single['sent'], 'last week');
    expect(find.textContaining('Беда other'), findsOneWidget);

    home.said['look'] = (_) => {...look, 'hub': url, 'sent': 'today'};
    home.states = [
      {
        'stage': 'off',
        'place': {'to': url},
      },
    ];
    await tap(tester, 'Продолжить');
    expect(home.all('gone').last, allOf(containsPair('sent', 'today'), containsPair('url', url)));
    expect(find.text('Хаб переехал'), findsOneWidget);
  });

  testWidgets('a move that nobody on the server calls off', (tester) async {
    final (home, _) = await open(
      tester,
      hub: _hub(),
      before: (home) => home.states = [
        {
          'stage': 'off',
          'place': {'from': _there, 'comes': true, 'asked': true},
        },
      ],
    );
    await toCopies(tester);
    expect(find.text('Переезд прервался'), findsOneWidget);
    for (final (id, asks) in [('leaving', false), ('silent', true)]) {
      home.said['stay'] = (ask) => ask['sure'] == true ? {} : _trouble(id);
      await tap(tester, 'Отменить переезд'); // the row
      await tap(tester, 'Отменить переезд'); // the question
      expect(home.all('stay').last['hub'], containsPair('token', 't-1'));
      expect(find.textContaining('Беда $id'), findsOneWidget);
      expect(find.text('Отменить всё равно?'), asks ? findsOneWidget : findsNothing);
      if (!asks) await tester.pump(const Duration(seconds: 5));
    }
    home.states = [FakeHome.ready];
    await tap(tester, 'Всё равно отменить');
    expect(home.all('stay').last['sure'], isTrue);
    expect(find.text('Переезд прервался'), findsNothing);
  });

  testWidgets('back from a copy', (tester) async {
    final day = DateTime(2026, 5, 1, 12).millisecondsSinceEpoch ~/ 1000;
    final (home, model) = await open(
      tester,
      before: (home) {
        home.said['copies'] = (_) => {
          'folder': '/copies',
          'hubs': <String, Object>{},
          'files': [
            for (var i = 0; i < 7; i++)
              {'path': '/copies/hub.example.com_8443/$i.vhb', 'hub': 'hub.example.com_8443', 'at': day - i * 86400},
          ],
        };
        home.said['opens'] = (ask) => ask['key'] == 'the-key' ? {'version': '0.36.0'} : _trouble('key');
      },
    );
    FileSelectorPlatform.instance = _Chooser();
    await tap(tester, 'Создать свой VPN');
    await tap(tester, 'Поднять из копии');
    expect(find.text('hub.example.com:8443'), findsNWidgets(5));
    await tap(tester, 'Показать все');
    expect(find.text('hub.example.com:8443'), findsNWidgets(7));
    await tap(tester, 'Выбрать файл');
    await tester.enterText(find.byType(TextField).last, 'no');
    await tap(tester, 'Дальше');
    expect(find.text('Беда key. Почему key'), findsOneWidget);
    await tester.enterText(find.byType(TextField).last, 'the-key');
    await tap(tester, 'Дальше');
    expect(find.text('Копия: other.vhb'), findsOneWidget);

    await tap(tester, 'На новом сервере');
    await tap(tester, 'Сервер уже есть');
    await tester.enterText(field('Адрес'), '203.0.113.7');
    await tester.enterText(field('Пароль'), 'first');
    await tap(tester, 'Проверить сервер');
    home.said['away'] = (_) => _trouble('another');
    await tap(tester, 'Поднять хаб здесь');
    expect(home.all('away').single, containsPair('copy', '/downloads/other.vhb'));
    expect(find.textContaining('Беда another'), findsOneWidget);
    for (var i = 0; i < 4 && find.text('Где поднять хаб?').evaluate().isEmpty; i++) {
      await tester.pageBack();
      await settle(tester);
    }

    home.said['moving'] = (_) => {'done': true, 'steps': <Object>[], 'url': _here};
    home.rent('s1', 'Нидерланды');
    home.states = [FakeHome.ready];
    await tap(tester, 'На этом компьютере');
    expect(home.all('here').single, containsPair('copy', '/downloads/other.vhb'));
    await settle(tester);
    expect(find.text('Хаб теперь на этом компьютере'), findsOneWidget);
    expect(find.text('Подключить этот компьютер'), findsOneWidget);
    expect(model.hubs, isEmpty);
    expect(jsonEncode(home.phone.state), isNot(contains('the-key')));
  });
}
