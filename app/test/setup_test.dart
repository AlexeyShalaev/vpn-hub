import 'dart:async';
import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/connect.dart';
import 'package:vpnhub/setup.dart';

import 'app_test.dart' show Phone;

Map<String, String> _both(String ru) => {'ru': ru, 'en': 'en: $ru'};
Map<String, Object> _finding(String id, String level, String title) => {
  'id': id, 'level': level, 'title': _both(title), 'text': _both('Про $title'), //
  if (level == 'ask') 'agree': '$id: $title',
};
Map<String, Object> _step(String id, String state) => {'id': id, 'state': state, 'title': _both(id), 'text': _both('')};
Map<String, Object> _trouble(String id, {List<String> steps = const [], String said = ''}) => {
  'id': id, 'title': _both('Беда $id'), 'text': _both('Почему $id'), //
  'steps': [for (final one in steps) _both(one)], 'said': said,
};

const _place = 'https://203.0.113.7:8443';

/// The core of this device and the server behind it, see core/setup/do.go.
class _Server {
  _Server(this.phone) {
    phone.answers['setup'] = (text) {
      final ask = jsonDecode(text! as String) as Map<String, dynamic>;
      asked.add(ask);
      return jsonEncode(switch (ask['do']) {
        'hosters' => {
          'hosters': [
            for (var i = 0; i < 10; i++)
              {
                'name': 'Хостер $i', 'url': 'https://h$i.example', //
                'countries': [if (i < 9) 'NL', 'DE'],
                'payments': [i.isEven ? 'sbp' : 'crypto'],
              },
          ],
          'countries': {'NL': _both('Нидерланды'), 'DE': _both('Германия')},
          'payments': [
            {'id': 'sbp', 'title': _both('СБП')},
            {'id': 'crypto', 'title': _both('криптовалюта')},
          ],
        },
        'letter' => {'host': '203.0.113.7', 'user': 'root', 'password': 'from-letter', 'port': 2222},
        'look' => look(ask),
        'state' => states.length > 1 ? states.removeAt(0) : states.single,
        'start' => start(ask),
        'again' => again(ask),
        'renew' => renew(ask),
        _ => <String, Object>{},
      });
    };
    phone.answers['web'] = (request) {
      final url = (request! as Map)['url'] as String;
      web.add(request as Map);
      return url.endsWith('/client/login')
          ? {
              'code': 200,
              'body': jsonEncode({'token': 't-new'}),
            }
          : {'code': 404, 'body': '{}'};
    };
    phone.answers['url'] = (url) {
      opened.add('$url');
      return null;
    };
  }

  final Phone phone;
  final asked = <Map<String, dynamic>>[], web = <Map<Object?, Object?>>[];
  final opened = <String>[];

  Map<String, Object?> Function(Map<String, dynamic> ask) look = (_) => suits;
  Map<String, Object?> Function(Map<String, dynamic> ask) start = (_) => {...suits, 'started': true};
  Map<String, Object?> Function(Map<String, dynamic> ask) again = (_) => {}, renew = (_) => {};
  List<Map<String, Object?>> states = [
    {'trouble': _trouble('nothing'), 'steps': null, 'log': ''},
  ];

  static final suits = <String, Object?>{
    'fingerprint': 'SHA256:own', 'ready': true, 'country': _both('Нидерланды'), 'started': false, //
    'findings': [_finding('system', 'ok', 'Ubuntu 24.04'), _finding('docker', 'fix', 'Docker')],
  };

  Map<String, dynamic> last(String what) => asked.lastWhere((a) => a['do'] == what);
  Iterable<String> get order => asked.map((a) => a['do'] as String);
}

void main() {
  final usual = Native.service;
  setUp(() {
    chosenLanguage = 'ru';
    onComputer = onIPhone = onTv = false;
    lacks = const {};
  });
  tearDown(() {
    onComputer = false;
    Native.service = usual;
  });

  Future<(_Server, AppModel)> open(WidgetTester tester, {bool computer = false}) async {
    tester.view.physicalSize = const Size(390 * 3, 844 * 3);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final server = _Server(Phone({'hubs': <Object>[], 'active': ''}, {}));
    if (computer) {
      onComputer = true;
      Native.service = (method, [args]) => server.phone.answer(MethodCall(method, args));
    }
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    await tester.pump(const Duration(milliseconds: 100));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    return (server, model);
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

  Finder field(String label) => find.widgetWithText(TextField, label);

  Future<void> access(WidgetTester tester) async {
    await tap(tester, 'Создать свой VPN');
    if (onComputer) await tap(tester, 'На сервере');
    await tap(tester, 'Сервер уже есть');
    await tester.enterText(field('Адрес'), '203.0.113.7');
    await tester.enterText(field('Пароль'), 'first');
    await tap(tester, 'Проверить сервер');
  }

  Future<void> login(WidgetTester tester) async {
    await tap(tester, 'Дальше');
    await tester.enterText(field('Ваш телефон'), '+79001234567');
    await tester.enterText(field('Новый пароль'), 'panel-1');
    await tap(tester, 'Установить');
  }

  test('an address with everything in it', () {
    expect(parseServer(' 203.0.113.7 '), (user: '', host: '203.0.113.7', port: 0));
    expect(parseServer('ssh root@203.0.113.7:2222'), (user: 'root', host: '203.0.113.7', port: 2222));
    expect(parseServer('ssh://admin@server.example'), (user: 'admin', host: 'server.example', port: 0));
    expect(parseServer('[2001:db8::7]:22'), (user: '', host: '2001:db8::7', port: 22));
    expect(parseServer('2001:db8::7'), (user: '', host: '2001:db8::7', port: 0));
  });

  test('a password that nobody has to think of', () {
    final made = {for (var i = 0; i < 50; i++) strongPassword()};
    expect(made, hasLength(50));
    for (final one in made) {
      expect(one, matches(RegExp(r'^(?=.*[a-z])(?=.*[A-Z])(?=.*[0-9])[!-~]{18}$')));
    }
  });

  testWidgets('from a letter to a hub that works', (tester) async {
    final (server, model) = await open(tester, computer: true);
    await tap(tester, 'Создать свой VPN');
    if (onComputer) await tap(tester, 'На сервере');
    await tap(tester, 'Сервер уже есть');
    await tester.enterText(field('Адрес'), 'Ваш сервер готов\nIP: 203.0.113.7\nПароль: from-letter');
    await settle(tester);
    expect(find.text('Взято из письма, проверьте'), findsOneWidget);
    expect(find.text('203.0.113.7:2222'), findsOneWidget);
    await tap(tester, 'Проверить сервер');

    expect(server.last('look')['access'], containsPair('password', 'from-letter'));
    expect(server.last('look')['access'], containsPair('port', 2222));
    expect(find.text('Сервер подходит'), findsOneWidget);
    expect(find.text('203.0.113.7, Нидерланды'), findsOneWidget);
    expect(find.text('Про Docker'), findsOneWidget);
    expect(server.order, isNot(contains('start')));

    server.states = [
      {
        'running': true,
        'log': '',
        'steps': [_step('docker', 'run'), _step('hub', 'wait')],
      },
      {'trouble': _trouble('no_answer')}, // the way there, and not the work
      {
        'running': true,
        'log': 'a line',
        'steps': [_step('docker', 'ok'), _step('https', 'fail')],
      },
      {
        'done': true,
        'url': _place,
        'key': 'the-key',
        'log': 'a line',
        'steps': [_step('docker', 'ok')],
      },
    ];
    await login(tester);
    expect(server.last('start')['access'], containsPair('fingerprint', 'SHA256:own'));
    expect(server.last('start')['wish'], {
      'phone': '+79001234567', 'password': 'panel-1', 'domain': '', 'language': 'ru', 'agreed': <Object>[], //
    });
    expect(find.text('Устанавливаем'), findsOneWidget);

    // the person may leave, and comes back from the first screen
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.text('docker'), findsOneWidget);
    for (var i = 0; i < 3; i++) {
      await tester.pageBack();
      await settle(tester);
    }
    expect(find.text('Идёт сейчас'), findsOneWidget);
    await tester.pump(const Duration(milliseconds: 1400));
    await tap(tester, 'Установка на 203.0.113.7');
    expect(find.textContaining('Сервер сейчас не отвечает'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.textContaining('Сервер сейчас не отвечает'), findsNothing);
    expect(find.text('Пока не вышло, вернёмся к этому в конце'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);

    expect(find.text('Хаб готов'), findsOneWidget);
    expect(find.text('Это устройство уже подключено к нему.'), findsOneWidget);
    expect(jsonDecode(server.web.first['body']! as String), containsPair('password', 'panel-1'));
    expect(model.hubs.single.url, _place);
    expect(server.last('close'), isNotEmpty);
    expect(
      jsonEncode(server.phone.state),
      isNot(anyOf(contains('panel-1'), contains('from-letter'), contains('the-key'))),
    );

    await tap(tester, 'Дальше');
    expect(find.text('Готовим серверы'), findsOneWidget);
    expect(model.settingUp, isFalse);
  });

  testWidgets('what the person has to do is told, and the work goes on', (tester) async {
    final (server, model) = await open(tester, computer: true);
    server.look = (_) => {
      ..._Server.suits,
      'findings': [_finding('neighbours', 'ask', 'Работает nginx')],
    };
    await access(tester);
    await tap(tester, 'Дальше'); // nobody has agreed yet
    expect(find.text('Нужно ваше согласие'), findsOneWidget);
    await tap(tester, 'Работает nginx');

    // a wrong phone number stays on its screen
    server.start = (_) => {'trouble': _trouble('phone')};
    await login(tester);
    expect(find.textContaining('Почему phone'), findsOneWidget);
    expect((server.last('start')['wish'] as Map)['agreed'], ['neighbours: Работает nginx']);

    server.start = (_) => {..._Server.suits, 'started': true};
    server.states = [
      {
        'steps': [_step('docker', 'ok'), _step('https', 'fail')], 'log': 'to 203.0.113.7 nothing comes', //
        'url': 'https://vpn.example.com', //
        'trouble': _trouble(
          'port80',
          steps: ['Откройте кабинет', 'Разрешите порт'],
          said: 'vpn.example.com, 198.51.100.4',
        ),
      },
    ];
    await tap(tester, 'Установить');
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.text('Нужна ваша помощь'), findsOneWidget);
    expect(find.text('Беда port80'), findsOneWidget);
    expect(find.text('2. Разрешите порт'), findsOneWidget);

    // an assistant does not need the address
    String? copied;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') copied = (call.arguments as Map)['text'] as String;
      return null;
    });
    await tap(tester, 'Скопировать для ИИ-помощника');
    expect(copied, allOf(contains('Беда port80'), contains('to <server> nothing'), contains('<server>, <server>')));
    expect(copied, isNot(anyOf(contains('203.0.113.7'), contains('example.com'), contains('198.51'))));

    server.states = [
      {
        'done': true,
        'url': _place,
        'key': 'the-key',
        'log': '',
        'steps': [_step('https', 'ok')],
      },
    ];
    server.phone.answers['web'] = (_) => {'code': 502, 'body': ''};
    await tester.pump(const Duration(seconds: 5)); // the words about the copy are gone
    await tap(tester, 'Готово, проверить ещё раз');
    expect(server.order.where((what) => what == 'start'), hasLength(2)); // only the certificate is missing
    expect(server.last('again')['access'], containsPair('fingerprint', 'SHA256:own'));
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    // the hub did not let this device in, so the person connects it
    expect(find.text('Осталось подключить к нему это устройство.'), findsOneWidget);
    expect(model.hubs, isEmpty);
    await tap(tester, connectHubText);
    expect(find.text('Адрес хаба'), findsOneWidget);
  });

  testWidgets('a server that wants another password at once', (tester) async {
    final (server, _) = await open(tester);
    server.look = (ask) => (ask['access'] as Map)['password'] == 'first'
        ? {
            'trouble': {..._trouble('password_expired'), 'fingerprint': 'SHA256:own'},
          }
        : _Server.suits;
    await access(tester);
    expect(find.text('Сервер просит новый пароль'), findsOneWidget);
    final fresh = tester.widget<TextField>(field('Новый пароль от сервера')).controller!.text;
    await tap(tester, 'Поменять и продолжить');
    expect(server.last('renew'), containsPair('fresh', fresh));
    expect(server.last('renew')['access'], containsPair('fingerprint', 'SHA256:own')); // no other server gets it
    expect((server.last('look')['access'] as Map)['password'], fresh);
    expect(find.text('Сервер подходит'), findsOneWidget);
    // the field has the new one too
    await tester.pageBack();
    await settle(tester);
    expect(tester.widget<TextField>(field('Пароль')).controller!.text, fresh);
  });

  testWidgets('a new password that nobody could try', (tester) async {
    final (server, _) = await open(tester);
    server.look = (_) => {'trouble': _trouble('password_expired')};
    server.renew = (_) => {'trouble': _trouble('password_unsure')};
    await access(tester);
    final fresh = tester.widget<TextField>(field('Новый пароль от сервера')).controller!.text;
    await tap(tester, 'Поменять и продолжить');
    expect(find.textContaining('Почему password_unsure'), findsOneWidget);
    expect(tester.widget<TextField>(field('Пароль')).controller!.text, fresh);
  });

  testWidgets('a yes is for one program on one server', (tester) async {
    final (server, model) = await open(tester);
    var program = 'nginx';
    server.look = (_) => {
      ..._Server.suits,
      'findings': [_finding('port80', 'ask', program)],
    };
    await access(tester);
    await tap(tester, 'nginx');
    expect(model.setup.agreed, {'port80: nginx'});
    await tester.pageBack();
    await settle(tester);
    program = 'apache2';
    await tap(tester, 'Проверить сервер');
    expect(model.setup.agreed, isEmpty);
    await tap(tester, 'Дальше');
    expect(find.text('Нужно ваше согласие'), findsOneWidget);
  });

  testWidgets('"Enter" during a check changes nothing under it', (tester) async {
    final (server, model) = await open(tester);
    final answer = Completer<String>();
    server.phone.answers['setup'] = (_) => answer.future;
    await access(tester);
    await tester.enterText(field('Адрес'), '198.51.100.9');
    await tester.enterText(field('Пароль'), 'other');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await settle(tester);
    expect(model.setup.host, '203.0.113.7');
    answer.complete(jsonEncode(_Server.suits));
    await settle(tester);
    expect(find.text('203.0.113.7, Нидерланды'), findsOneWidget);
  });

  testWidgets('another server answers in the middle of the work', (tester) async {
    final (server, model) = await open(tester);
    await access(tester);
    server.states = [
      {'trouble': _trouble('stranger')},
    ];
    await login(tester);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.text('Беда stranger'), findsOneWidget);
    await tap(tester, 'Продолжить');
    expect(find.text('Доступ к серверу'), findsOneWidget);
    expect(model.settingUp, isFalse);
    await tap(tester, 'Проверить сервер');
    expect(server.last('look')['access'], containsPair('fingerprint', ''));
  });

  testWidgets('the way out when the server is silent, and another domain', (tester) async {
    final (server, model) = await open(tester);
    await access(tester);
    server.states = [
      {'trouble': _trouble('no_answer')},
    ];
    await login(tester);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    await tap(tester, 'Ввести доступ к серверу заново');
    expect(find.text('Доступ к серверу'), findsOneWidget);
    final asked = server.asked.length;
    await tester.pump(const Duration(seconds: 10));
    expect(server.asked, hasLength(asked)); // nobody asks any more

    server.look = (_) => {..._Server.suits, 'begun': true};
    server.states = [
      {
        'steps': [_step('https', 'fail')],
        'trouble': _trouble('https'),
      },
    ];
    await tap(tester, 'Проверить сервер');
    expect(find.text('Беда https'), findsOneWidget);
    await tap(tester, 'Изменить домен');
    expect(find.text('Вход в панель'), findsOneWidget);
    expect(model.settingUp, isFalse);
  });

  testWidgets('the panel does not open from here', (tester) async {
    final (server, _) = await open(tester);
    await access(tester);
    server.states = [
      {
        'steps': [_step('https', 'ok')],
        'trouble': _trouble('port_panel', steps: ['Разрешите порт']),
      },
      {
        'done': true,
        'url': _place,
        'key': 'the-key',
        'log': '',
        'steps': [_step('https', 'ok')],
      },
    ];
    await login(tester);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    await tap(tester, 'Готово, проверить ещё раз');
    expect(server.order, isNot(contains('again'))); // the server has nothing to do
    expect(find.text('Хаб готов'), findsOneWidget);
    expect(find.text('Ключ восстановления'), findsOneWidget);
  });

  testWidgets('a server that does not suit, and one that has a hub', (tester) async {
    final (server, _) = await open(tester);
    server.look = (_) => {'trouble': _trouble('wrong_password', said: 'denied')};
    await access(tester);
    expect(find.textContaining('Почему wrong_password'), findsOneWidget);
    expect(find.text('Доступ к серверу'), findsOneWidget);

    server.look = (_) => {
      'fingerprint': 'a', 'ready': false, //
      'findings': [_finding('disk', 'stop', 'Мало места')],
    };
    await tap(tester, 'Проверить сервер');
    expect(find.text('Сюда хаб не поставить'), findsOneWidget);
    expect(find.text('Дальше'), findsNothing);

    server.look = (_) => {'fingerprint': 'a', 'ready': false, 'findings': <Object>[], 'hub': _place};
    await tap(tester, 'Проверить ещё раз');
    expect(find.text('Хаб здесь уже есть'), findsOneWidget);
    await tester.pageBack();
    await settle(tester);
    expect(find.text('Доступ к серверу'), findsOneWidget);
  });

  testWidgets('the app was closed while the server was at work', (tester) async {
    final (server, model) = await open(tester);
    server.look = (_) => {..._Server.suits, 'begun': true};
    server.states = [
      {
        'running': true,
        'log': '',
        'steps': [_step('docker', 'run')],
      },
      {
        'log': '',
        'steps': [_step('docker', 'fail')],
        'trouble': _trouble('docker'),
      },
      {
        'done': true,
        'url': _place,
        'key': 'the-key',
        'log': '',
        'steps': [_step('docker', 'ok')],
      },
    ];
    await access(tester);
    expect(find.text('Устанавливаем'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.text('Беда docker'), findsOneWidget);
    // nobody here knows the login of the panel any more, but the server does
    await tap(tester, 'Продолжить');
    expect(server.order.last, 'again');
    expect(find.text('Устанавливаем'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.text('Осталось подключить к нему это устройство.'), findsOneWidget);
    expect(find.text('Ключ восстановления'), findsOneWidget);
    expect(model.settingUp, isTrue);
  });

  testWidgets('it was started from another device', (tester) async {
    final (server, model) = await open(tester);
    await access(tester);
    server.look = (_) => {..._Server.suits, 'begun': true};
    server.start = (_) => {'trouble': _trouble('running')};
    server.states = [
      {
        'running': true,
        'log': '',
        'steps': [_step('docker', 'run')],
      },
    ];
    await login(tester);
    expect(find.text('Устанавливаем'), findsOneWidget);
    expect(model.setup.phone, isEmpty); // this login is not the one that will work
    model.setup.leave();
  });

  testWidgets('a key instead of a password', (tester) async {
    final (server, _) = await open(tester);
    server.phone.answers['importFile'] = (_) => null;
    server.phone.file = '-----BEGIN OPENSSH PRIVATE KEY-----';
    await tap(tester, 'Создать свой VPN');
    if (onComputer) await tap(tester, 'На сервере');
    await tap(tester, 'Сервер уже есть');
    await tester.enterText(field('Адрес'), 'ubuntu@203.0.113.7');
    await tap(tester, 'SSH-ключ');
    await tap(tester, 'Взять из файла');
    await tap(tester, 'Проверить сервер');
    expect(server.last('look')['access'], {
      'host': '203.0.113.7', 'port': 0, 'user': 'ubuntu', 'fingerprint': '', //
      'key': '-----BEGIN OPENSSH PRIVATE KEY-----', 'passphrase': '',
    });
  });

  testWidgets('a key that is pasted into the first field goes to its place', (tester) async {
    final (server, _) = await open(tester);
    await tap(tester, 'Создать свой VPN');
    if (onComputer) await tap(tester, 'На сервере');
    await tap(tester, 'Сервер уже есть');
    await tester.enterText(
      field('Адрес'),
      '-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----',
    );
    await settle(tester);
    await tester.enterText(field('Адрес'), '203.0.113.7');
    await tester.enterText(field('Пароль от ключа, если он есть'), 'secret');
    await tap(tester, 'Проверить сервер');
    final access = server.last('look')['access'] as Map;
    expect(access['key'], startsWith('-----BEGIN'));
    expect(access['passphrase'], 'secret');
    await tap(tester, 'Дальше');
    await tester.binding.handlePopRoute(); // back to what was typed
    await settle(tester);
    await tester.binding.handlePopRoute();
    await settle(tester);
    expect(find.textContaining('AAAA'), findsOneWidget);
    await tap(tester, 'Пароль');
    await tester.enterText(field('Пароль'), 'first');
    await tap(tester, 'Проверить сервер');
    expect(server.last('look')['access'], containsPair('password', 'first'));
    expect(server.last('look')['access'], isNot(contains('key')));
  });

  testWidgets('where to rent a server', (tester) async {
    final (server, _) = await open(tester);
    await tap(tester, 'Создать свой VPN');
    expect(find.text('Хостер 0'), findsOneWidget);
    expect(find.text('СБП'), findsWidgets);
    expect(find.text('Хостер 1'), findsNothing); // it takes no Russian money
    await tap(tester, 'Оплата');
    await tap(tester, 'Любая');
    expect(find.text('Хостер 7'), findsOneWidget);
    expect(find.text('Хостер 8'), findsNothing);
    await tap(tester, 'Показать все');
    expect(find.text('Хостер 8'), findsOneWidget);
    await tap(tester, 'Страна');
    await tap(tester, 'Германия');
    await tap(tester, 'Показать все');
    await tap(tester, 'Хостер 9');
    expect(server.opened, ['https://h9.example']);
  });

  testWidgets('in English, and not on an iPhone', (tester) async {
    final (_, model) = await open(tester);
    chosenLanguage = 'en';
    model.setupChanged();
    await settle(tester);
    expect(find.text('Make a VPN of your own'), findsOneWidget);
    expect(canSetup, isTrue);
    onIPhone = true;
    expect(canSetup, isFalse);
  });
}
