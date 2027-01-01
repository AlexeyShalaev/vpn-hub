import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/tv.dart';

import 'app_test.dart' show Phone;

Map<String, String> _both(String ru) => {'ru': ru, 'en': 'en: $ru'};
Map<String, Object> _trouble(String id) => {'id': id, 'title': _both('Беда $id'), 'text': _both('Почему $id')};
Map<String, Object> _step(String id, String state) => {'id': id, 'state': state, 'title': _both(id), 'text': _both('')};

/// The hub on this computer, see core/athome/do.go.
class FakeHome {
  FakeHome(this.phone) {
    phone.answers['home'] = (text) {
      final ask = jsonDecode(text! as String) as Map<String, dynamic>;
      asked.add(ask);
      return jsonEncode(switch (ask['do']) {
        final String what when said.containsKey(what) => said[what]!(ask),
        'state' => states.length > 1 ? states.removeAt(0) : states.single,
        'open' => {'url': 'http://127.0.0.1:20000/api/v1/auth/entry?to=${ask['to']}'},
        'key' => {'key': 'the-key'},
        'added' => added.length > 1 ? added.removeAt(0) : added.single,
        'ask' => _answer(ask['method'] as String, ask['path'] as String, ask['body'] as Map<String, dynamic>?),
        'remove' => () {
          states = [
            {'stage': 'none'},
          ];
          return <String, Object>{};
        }(),
        _ => <String, Object>{},
      });
    };
    phone.answers['setup'] = (text) {
      final ask = jsonDecode(text! as String) as Map<String, dynamic>;
      setup.add(ask);
      return jsonEncode(
        said.containsKey(ask['do'])
            ? said[ask['do']]!(ask)
            : ask['do'] == 'look'
            ? {
                'fingerprint': 'SHA256:own', 'ready': true, 'country': _both('Нидерланды'), //
                'findings': [
                  {'id': 'system', 'level': 'ok', 'title': _both('Ubuntu 24.04'), 'text': _both('Подходит')},
                ],
              }
            : ask['do'] == 'state'
            ? (work.length > 1 ? work.removeAt(0) : work.single)
            : {},
      );
    };
    phone.answers['web'] = (request) {
      web.add(request! as Map);
      return {
        'code': 200,
        'body': jsonEncode({'token': 't-home'}),
      };
    };
    phone.answers['url'] = (url) {
      opened.add('$url');
      return null;
    };
  }

  final Phone phone;
  final asked = <Map<String, dynamic>>[], setup = <Map<String, dynamic>>[], web = <Map<Object?, Object?>>[];
  final opened = <String>[];
  List<Map<String, Object?>> states = [
    {'stage': 'none'},
  ];
  List<Map<String, Object?>> added = [];

  /// What a server says about its work.
  List<Map<String, Object?>> work = [];

  /// Answers to the actions that only some tests need.
  final said = <String, Object? Function(Map<String, dynamic> ask)>{};
  final servers = <Map<String, Object?>>[], devices = <Map<String, Object?>>[];
  Map<String, Object?>? refusal; // of the hub, for a key

  static const ready = {'stage': 'ready', 'url': 'http://127.0.0.1:20000', 'version': '0.36.0', 'kept': true};

  void rent(String id, String name) => servers.add({
    'id': id, 'name': name, 'status': 'online', 'archivedAt': null, //
    'protocols': [
      {'proto': 'awg', 'installed': true},
      {'proto': 'xray', 'installed': true},
      {'proto': 'awg_legacy', 'installed': false},
    ],
  });

  Map<String, Object?> _answer(String method, String path, Map<String, dynamic>? body) {
    Object? said;
    switch ('$method $path') {
      case 'GET /servers':
        said = servers;
      case 'GET /me/devices':
        said = devices;
      case 'GET /me/available':
        said = [
          for (final one in servers)
            {
              'id': one['id'],
              'vpns': ['amnezia'],
            },
        ];
      case 'POST /client/pairings':
        said = {'code': 'pair-1'};
      case 'POST /me/devices':
        said = {'id': 'd-new', ...body!, 'app': null, 'configs': <Object>[]};
        devices.add(said as Map<String, Object?>);
      case 'POST /configs' when body!['peek'] == true:
        said = {
          'protos': ['AmneziaWG', 'Xray'],
          'formats': <Object>[],
        };
      case 'POST /configs' when refusal != null:
        return {'code': 400, 'body': refusal};
      case 'POST /configs':
        final xray = body!['proto'] == 'Xray', name = servers.firstWhere((s) => s['id'] == body['serverId'])['name'];
        final device = devices.firstWhere((d) => d['id'] == body['deviceId']);
        device['configs'] = [
          {
            'serverId': body['serverId'],
            'serverName': name,
            'type': 'amnezia',
            'proto': body['proto'],
            'status': 'active',
          },
        ];
        said = {
          'formats': [
            {'id': 'amnezia', 'label': 'AmneziaVPN', 'text': 'vpn://long', 'filename': 'a.vpn'},
            if (xray)
              {'id': 'xray', 'label': 'Xray', 'text': 'vless://key@$name', 'filename': 'x.txt'}
            else
              {'id': 'native', 'label': 'WireGuard', 'text': '[Interface]${'x' * 2000}', 'filename': 'w.conf'},
          ],
          'clients': [
            {'name': 'DefaultVPN', 'store': 'App Store', 'url': 'https://app.example'},
          ],
        };
      case 'DELETE /me/devices/d-new':
        devices.removeWhere((d) => d['id'] == 'd-new');
        said = {'ok': true};
      default:
        return {
          'code': 404,
          'body': {'message': 'no $method $path'},
        };
    }
    return {'code': 200, 'body': said};
  }

  Iterable<Map<String, dynamic>> all(String what) => asked.where((a) => a['do'] == what);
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
    List<Object> hubs = const [],
  }) async {
    tester.view.physicalSize = const Size(420 * 3, 900 * 3);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final home = FakeHome(Phone({'hubs': hubs, 'active': hubs.isEmpty ? '' : 'h1'}, {}));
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
    await tester.ensureVisible(find.text(text).last);
    await tester.pump();
    await tester.tap(find.text(text).last);
    await settle(tester);
  }

  Future<void> until(WidgetTester tester, String text) async {
    for (var left = 60; left > 0 && find.text(text).evaluate().isEmpty; left--) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.text(text), findsOneWidget);
  }

  Finder field(String label) => find.widgetWithText(TextField, label);
  String? code(WidgetTester tester) => tester.widget<CodePicture>(find.byType(CodePicture)).code;

  testWidgets('from nothing to a VPN that is managed on this computer', (tester) async {
    final (home, model) = await open(tester);
    expect(find.text('Мой VPN'), findsNothing);
    await tap(tester, 'Создать свой VPN');
    home.states = [
      {'stage': 'none'},
      {'stage': 'none'},
      {'stage': 'loading', 'step': 'file', 'percent': 40, 'kept': true},
      {'stage': 'starting', 'step': 'make', 'version': '0.36.0', 'kept': true},
      FakeHome.ready,
    ];
    await tap(tester, 'На этом компьютере');
    expect(home.all('start'), hasLength(1));
    expect(find.text('Запускаем'), findsOneWidget); // nobody has begun yet
    await until(tester, 'Скачиваем');
    expect(find.text('40%'), findsOneWidget);
    await until(tester, 'Готовим хранилище');
    await until(tester, 'Добавить сервер');
    expect(find.text('Выдать ключ'), findsNothing); // there is no server yet

    await tap(tester, 'Добавить сервер');
    await tap(tester, 'Сервер уже есть');
    await tester.enterText(field('Адрес'), '203.0.113.7');
    await tester.enterText(field('Пароль'), 'first');
    await tap(tester, 'Проверить сервер');
    expect(home.setup.firstWhere((a) => a['do'] == 'look')['home'], isTrue);
    home.added = [
      {
        'running': true,
        'steps': [_step('server', 'run')],
      },
      {'running': true, 'steps': null},
      {
        'done': true,
        'steps': [_step('server', 'ok'), _step('xray', 'ok')],
      },
    ];
    await tap(tester, 'Установить VPN');
    final add = home.all('add').single;
    expect(add['access'], allOf(containsPair('password', 'first'), containsPair('fingerprint', 'SHA256:own')));
    expect(add['wish'], {'language': 'ru', 'agreed': <Object>[]});
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.text('server'), findsOneWidget);
    expect(find.textContaining('не выключайте компьютер'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.textContaining('Сервер сейчас не отвечает'), findsNothing); // it was only a moment without steps
    home.rent('s1', 'Нидерланды');
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);

    expect(find.text('VPN на сервере готов'), findsOneWidget);
    expect(home.web.first['url'], 'http://127.0.0.1:20000/api/v1/client/pair');
    expect(model.hubs.single.url, 'http://127.0.0.1:20000');
    expect(model.hubs.single.name, 'На этом компьютере');
    expect(jsonEncode(home.phone.state), isNot(contains('first')));
    await tap(tester, 'Добавить близких');
    expect(find.text('Нидерланды'), findsOneWidget);
    expect(find.text('Работает · AmneziaWG, Xray'), findsOneWidget);
    expect(model.settingUp, isFalse);
  });

  Future<(FakeHome, AppModel)> running(WidgetTester tester) async {
    final opened = await open(
      tester,
      before: (home) {
        home.states = [FakeHome.ready];
        home.rent('s1', 'Нидерланды');
        home.rent('s2', 'Германия');
      },
    );
    await tap(tester, 'Мой VPN');
    return opened;
  }

  testWidgets('a key for somebody else', (tester) async {
    final (home, _) = await running(tester);
    await tap(tester, 'Выдать ключ');
    await tap(tester, 'Создать ключ');
    expect(find.text('Назовите устройство'), findsOneWidget);
    await tester.enterText(field('Чьё это устройство'), 'Мамин телефон');
    await tap(tester, 'Создать ключ');
    expect(find.text('Мамин телефон'), findsOneWidget);
    expect(code(tester), 'vless://key@Нидерланды');
    String? copied;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') copied = (call.arguments as Map)['text'] as String;
      return null;
    });
    await tap(tester, 'Скопировать ключ');
    expect(copied, 'vless://key@Нидерланды');

    await tap(tester, 'Сервер');
    await tap(tester, 'Германия');
    expect(code(tester), 'vless://key@Германия');
    await tap(tester, 'Способ подключения');
    await tap(tester, 'AmneziaWG');
    expect(code(tester), isNull); // a camera would not read so much
    expect(find.textContaining('слишком длинный'), findsOneWidget);
    await tap(tester, 'Вид ключа');
    await tap(tester, 'AmneziaVPN');
    expect(code(tester), 'vpn://long');

    await tester.pump(const Duration(seconds: 5)); // the words about the copy are gone
    await tester.pageBack();
    await settle(tester);
    expect(find.text('Мамин телефон'), findsOneWidget);
    await tap(tester, 'Мамин телефон');
    expect(find.text('AmneziaWG'), findsOneWidget);
    await tap(tester, 'Удалить устройство');
    await tap(tester, 'Удалить');
    expect(home.devices, isEmpty);
    expect(find.text('Мамин телефон'), findsNothing);
    expect(find.text('Выдать ключ'), findsOneWidget);
  });

  testWidgets('what the hub says no to is told, and trying again helps', (tester) async {
    final (home, _) = await running(tester);
    home.refusal = {'message': 'Сервер не отвечает по SSH'};
    await tap(tester, 'Выдать ключ');
    await tester.enterText(field('Чьё это устройство'), 'Ноутбук');
    await tap(tester, 'Создать ключ');
    expect(find.text('Сервер не отвечает по SSH'), findsOneWidget);
    home.refusal = null;
    await tap(tester, 'Попробовать ещё раз');
    expect(code(tester), 'vless://key@Нидерланды');
  });

  testWidgets('this computer joins its hub, and finds it on another port', (tester) async {
    final (home, model) = await running(tester);
    await tap(tester, 'Подключить этот компьютер');
    expect(model.hubs.single.atHome, isTrue);
    home.states = [
      {...FakeHome.ready, 'url': 'http://127.0.0.1:20777'},
    ];
    await model.home.look();
    await settle(tester);
    expect(model.hubs.single.url, 'http://127.0.0.1:20777');
    expect(model.hubs.single.name, 'На этом компьютере');
  });

  testWidgets('a hub that did not start, one that is off, and the end of it', (tester) async {
    final (home, model) = await open(
      tester,
      before: (home) => home.states = [
        {'stage': 'trouble', 'version': '0.36.0', 'kept': true, 'trouble': _trouble('base')},
      ],
    );
    await tap(tester, 'Мой VPN');
    expect(find.textContaining('Беда base'), findsOneWidget);
    home.states = [
      {'stage': 'off', 'version': '0.36.0'},
      {'stage': 'starting', 'version': '0.36.0', 'kept': true},
      {...FakeHome.ready, 'newer': '0.37.0'},
    ];
    await tap(tester, 'Попробовать ещё раз');
    expect(home.all('start'), hasLength(1));
    await until(tester, 'Панель целиком');
    final works = home.phone.answers['url'];
    home.phone.answers['url'] = (_) => throw PlatformException(code: 'failed');
    await tap(tester, 'Панель целиком');
    expect(find.text('Браузер не открылся. Попробуйте ещё раз.'), findsOneWidget);
    home.phone.answers['url'] = works!; // and the page still answers
    await tap(tester, 'Панель целиком');
    expect(home.opened.single, endsWith('to=/'));

    home.states = [FakeHome.ready];
    await tap(tester, 'Обновить хаб до 0.37.0');
    expect(home.all('update'), hasLength(1));
    expect(find.text('Запускаем'), findsOneWidget);
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(seconds: 1)); // there was nothing newer after all
    }
    await settle(tester);

    home.states = [
      {'stage': 'off', 'version': '0.37.0'},
    ];
    await tap(tester, 'Выключить хаб');
    expect(find.text('Хаб выключен'), findsOneWidget);
    expect(find.text('Включить'), findsOneWidget);
    await tap(tester, 'Удалить хаб');
    await tap(tester, 'Удалить');
    expect(home.all('remove'), hasLength(1));
    expect(find.text('С чего начнём?'), findsOneWidget);
    expect(find.text('Мой VPN'), findsNothing);
  });

  testWidgets('a phone cannot keep a hub', (tester) async {
    onComputer = false;
    final (home, _) = await open(tester);
    await tap(tester, 'Создать свой VPN');
    expect(find.text('Откуда управлять?'), findsNothing);
    expect(home.asked, isEmpty);
  });
}
