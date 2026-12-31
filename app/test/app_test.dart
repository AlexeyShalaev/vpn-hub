import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/api.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/connect.dart';
import 'package:vpnhub/screens/servers.dart';
import 'package:vpnhub/screens/routes.dart';
import 'package:vpnhub/screens/settings.dart';
import 'package:vpnhub/screens/sites.dart';
import 'package:vpnhub/screens/tuning.dart';
import 'package:vpnhub/transfer.dart';
import 'package:vpnhub/update.dart';
import 'package:vpnhub/ui.dart';
import 'package:vpnhub/words.dart';

Map<String, dynamic> server(String id, String name, {String state = 'ready', String? reason}) => {
  'id': id, 'name': name, 'location': '', 'state': state, 'reason': reason, //
  'usage': {'used': 5 * 1024 * 1024, 'limit': null},
  'connections': [
    {'proto': 'xray', 'state': state, 'reason': reason},
    {'proto': 'outline', 'state': state, 'reason': reason},
  ],
};

Map<String, dynamic> hub(String id, String name) => {
  'id': id,
  'url': 'https://$id.example',
  'name': name,
  'token': 't-$id',
};

/// The list of the page. A field for text scrolls too, but sideways.
Finder get _page => find.byWidgetPredicate((w) => w is Scrollable && w.axisDirection == AxisDirection.down).last;

/// Android as the app sees it.
class Phone {
  Phone(this.state, this.profiles) {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
      const MethodChannel('vpnhub'),
      answer,
    );
  }

  Future<Object?> answer(MethodCall call) async {
    calls.add(call.method);
    switch (call.method) {
      case 'device':
        return {'name': 'Телефон', 'os': 'Android 16', 'version': '0.1.0'};
      case 'read':
        final name = call.arguments as String;
        final value = name == 'state' ? state : profiles[name.substring(8)];
        return value == null ? null : jsonEncode(value);
      case 'save':
        if (full) throw PlatformException(code: 'no space');
        if (call.arguments case final Map<Object?, Object?> onComputer) {
          if (onComputer['after'] != revision) return false;
          state = jsonDecode(onComputer['state']! as String) as Map<String, dynamic>;
          return true;
        }
        state = jsonDecode(call.arguments as String) as Map<String, dynamic>;
      case 'refresh':
        return refresh;
      case 'start':
        status = {'state': 'connecting'};
        return true;
      case 'stop' || 'status' || 'open' when dead:
        throw PlatformException(code: 'no service');
      case 'stop':
        status = {'state': 'off'};
      case 'pause':
        final end = DateTime.now().add(Duration(seconds: call.arguments as int));
        status = {'state': 'off', 'pause': end.millisecondsSinceEpoch};
      case 'status':
        return jsonEncode({...status, if (onComputer) 'saved': revision});
      case 'signIn':
        passed = call.arguments as String;
        return terminal;
      case 'journal':
        return '23.12 01:00:00 s1/xray: down';
      case 'connections':
        return jsonEncode(connections);
      case 'openedPast' when !answers.containsKey('openedPast'):
        return '{}';
      case 'apps':
        return apps;
      case 'exportFile':
        saved = (call.arguments as Map)['text'] as String;
        return true;
      case 'importFile':
        return file;
      case 'probe':
        return jsonEncode(probe((call.arguments as Map)['name'] as String));
      case 'open':
        return screen;
      case 'addWidget':
        widget = call.arguments as String;
        return canAddWidget;
      case 'install' when !onComputer:
        return false;
      case 'update':
        if (damaged) throw PlatformException(code: 'the file is not the one that was signed');
      case 'tray':
        tray = call.arguments as Map;
      case 'notify':
        messages.add(call.arguments as Map);
      case 'hotkey':
        hotkeys.add(call.arguments as String);
        return hotkey;
      case 'look': // Windows is asked itself, see Native.look
        return TestWidgetsFlutterBinding.instance.lifecycleState?.name;
      case 'site':
        final text = call.arguments as String;
        return text.contains('.') ? text.toLowerCase() : null;
    }
    return answers[call.method]?.call(call.arguments);
  }

  Map<String, dynamic>? state;

  /// As core/desktop/client counts it.
  String get revision =>
      state == null ? '' : sha256.convert(utf8.encode(jsonEncode(state))).toString().substring(0, 16);
  bool terminal = false;
  String? passed;
  final Map<String, Map<String, dynamic>> profiles;
  Map<String, dynamic> status = {'state': 'off'};
  String refresh = 'same';
  List<Map<String, Object>> connections = [], apps = [];
  String? saved, file, screen, widget;

  Map<String, Object> Function(String connection) probe = (_) => {'error': 'connect'};

  /// To the methods that only some tests need.
  final answers = <String, Object? Function(Object? args)>{};
  bool full = false, damaged = false, dead = false, canAddWidget = true;
  final calls = <String>[];

  /// Next to the clock of a computer.
  Map<Object?, Object?> tray = {};
  final messages = <Map<Object?, Object?>>[];
  final hotkeys = <String>[];
  String hotkey = 'yes';
}

Map<String, dynamic> profile(List<Map<String, dynamic>> servers, {List<String> sites = const []}) => {
  'fetchedAt': DateTime.now().millisecondsSinceEpoch,
  'profile': {
    'revision': 'r',
    'device': {'name': 'Телефон мамы'},
    'directSites': sites,
    'servers': servers,
  },
};

void main() {
  WidgetController.hitTestWarningShouldBeFatal = true;
  setUp(() {
    chosenLanguage = 'ru';
    onComputer = onIPhone = false; // also when the tests run on a Mac
  });

  Future<AppModel> open(WidgetTester tester, Phone phone) async {
    tester.view.physicalSize = const Size(390 * 3, 844 * 3);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    await tester.pump(const Duration(milliseconds: 100));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    return model;
  }

  // the app asks the VPN every second, so the screen never "settles"
  Future<void> tap(WidgetTester tester, Finder what) async {
    if (what.evaluate().isEmpty) await tester.scrollUntilVisible(what, 200, scrollable: _page);
    await tester.ensureVisible(what);
    await tester.pump();
    await tester.tap(what);
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  testWidgets('a new phone asks where to start, and a hub needs only its address', (tester) async {
    await open(tester, Phone(null, {}));
    expect(find.text('С чего начнём?'), findsOneWidget);
    await tap(tester, find.text('Подключиться к хабу'));
    await tester.enterText(find.byType(TextField), 'hub');
    await tap(tester, find.text('Продолжить'));
    expect(find.text('Это не похоже на адрес хаба'), findsOneWidget);
  });

  testWidgets('the switch follows the real state of the VPN', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    await open(tester, phone);
    expect(find.text('VPN выключен'), findsOneWidget);
    await tap(tester, find.text('Включить VPN'));
    expect(find.text('Подключаемся'), findsOneWidget);

    phone.status = {
      'state': 'on', 'hub': 'a', //
      'core': {
        'health': 'ok',
        'chain': ['VPN', 'auto', 's1', 's1/xray'],
        'delays': {'s1/xray': 80},
      },
    };
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.text('Амстердам'), findsOneWidget);
    expect(find.text('Авто · 80 мс'), findsOneWidget);
    expect(find.text('Выключить'), findsOneWidget);

    phone.status = {
      'state': 'on', 'hub': 'a', //
      'core': {
        'health': 'down',
        'chain': ['VPN', 'auto', 's1', 's1/xray'],
        'delays': {'s1/xray': 0},
      },
    };
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.text('Серверы не отвечают'), findsOneWidget);
    expect(find.text('Помогите мне'), findsOneWidget);

    phone.status = {
      ...phone.status,
      'core': {...phone.status['core'] as Map, 'listed': true},
    };
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.text('Открыты только разрешённые сайты'), findsOneWidget);
    expect(find.textContaining('Поможет Wi-Fi'), findsOneWidget);
    await tap(tester, find.text('Помогите мне'));
    await tester.pump(const Duration(seconds: 1));
    expect(find.textContaining('Подключитесь к Wi-Fi'), findsOneWidget);
  });

  testWidgets('settings for a difficult network: the search, what it has found, and the switch', (tester) async {
    Map<String, dynamic> status(Map<String, dynamic> core) => {
      'state': 'on', 'hub': 'a', //
      'core': {
        'health': 'down',
        'chain': ['VPN', 'auto', 's1', 's1/xray'],
        ...core,
      },
    };
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    )..status = status({'picking': true});
    final model = await open(tester, phone);
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('Подбираем настройки для этой сети'), findsOneWidget);
    expect(find.textContaining('Обычные здесь не проходят'), findsOneWidget);
    phone.status = status({'picking': true, 'health': 'ok'}); // it connects, and the data stops
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.textContaining('данные по нему останавливаются'), findsOneWidget);

    phone.status = status({'health': 'ok', 'picked': 'safari'});
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.text('Подбираем настройки для этой сети'), findsNothing);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Помощь'));
    await tap(tester, find.text('Проверить соединение'));
    expect(find.text('Подобраны настройки для этой сети'), findsOneWidget);
    expect(find.text('Амстердам, Xray Reality: похож на Safari'), findsOneWidget);
    await tap(tester, find.text('Сохранить отчёт'));
    await tap(tester, find.text('Сохранить'));
    expect(phone.saved, contains('settings found for this network: safari'));
    expect(phone.saved, contains('finds others by itself: true'));

    navigator.currentState!.popUntil((r) => r.isFirst);
    await tester.pump(const Duration(seconds: 1));
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Подключение'));
    await tap(tester, find.text('Подбирать настройки'));
    await tester.pump(const Duration(seconds: 1));
    expect(phone.state!['pick'], false);
    expect(Tuning.fromJson(phone.state!).pick, isFalse);
    expect(Tuning.fromJson({}).pick, isTrue);
    expect(model.tuning.pick, isFalse);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('a pause of an own length', (tester) async {
    const on = {
      'state': 'on', 'hub': 'a', //
      'core': {
        'health': 'ok',
        'chain': ['VPN', 'auto', 's1', 's1/xray'],
      },
    };
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    )..status = {...on};
    final model = await open(tester, phone);
    Future<void> sheet() async {
      phone.status = {...on};
      await model.poll();
      await tester.pumpAndSettle();
      await tap(tester, find.byTooltip('Пауза'));
    }

    final hours = find.byType(TextField).first, minutes = find.byType(TextField).last;
    String now() => [hours, minutes].map((f) => tester.widget<TextField>(f).controller!.text).join(':');
    bool ready() => tester.widget<BigButton>(find.widgetWithText(BigButton, 'Поставить на паузу')).onPressed != null;

    await sheet();
    await tap(tester, find.text('Своё время…'));
    expect(now(), '0:30');
    await tap(tester, find.byTooltip('Минуты: больше'));
    await tap(tester, find.byTooltip('Часы: больше'));
    await tap(tester, find.byTooltip('Часы: больше'));
    expect(now(), '2:35');
    await tester.enterText(minutes, '58');
    await tester.pump();
    await tap(tester, find.byTooltip('Минуты: больше'));
    expect(now(), '3:0');
    await tap(tester, find.byTooltip('Минуты: меньше'));
    expect(now(), '2:55');

    for (final (h, m) in [('0', '0'), ('', ''), ('24', '1'), ('30', '0')]) {
      await tester.enterText(hours, h);
      await tester.enterText(minutes, m);
      await tester.pump();
      expect(find.text('Пауза бывает от минуты до суток'), findsOneWidget, reason: '$h:$m');
      expect(ready(), isFalse);
    }
    await tester.enterText(hours, '2');
    await tester.enterText(minutes, '20');
    await tester.pump();
    expect(find.textContaining('VPN включится сам в\u00a0'), findsOneWidget);
    await tap(tester, find.text('Поставить на паузу'));
    expect(model.status.pause!.difference(DateTime.now()).inSeconds, inInclusiveRange(8380, 8400));
    expect(phone.state!['pause'], 140);
    expect(phone.calls, isNot(contains('restart')));

    await sheet(); // it is offered next time, and one tap is enough
    await tap(tester, find.text('2 часа 20 минут'));
    expect(model.status.pause!.difference(DateTime.now()).inSeconds, inInclusiveRange(8380, 8400));

    await sheet(); // a usual one does not take its place
    await tap(tester, find.text('Своё время…'));
    expect(now(), '2:20');
    await tester.enterText(hours, '1');
    await tester.enterText(minutes, '0');
    await tester.pump();
    await tap(tester, find.text('Поставить на паузу'));
    expect(phone.state!['pause'], 140);

    final tomorrow = DateTime.now().add(const Duration(days: 1));
    expect(untilText(tomorrow), 'до ${clock(tomorrow)} завтра');
  });

  testWidgets('a pause: two lengths, its end, and both ways out of it', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    const on = {
      'state': 'on', 'hub': 'a', //
      'core': {
        'health': 'ok',
        'chain': ['VPN', 'auto', 's1', 's1/xray'],
      },
    };
    final model = await open(tester, phone);
    Future<void> next([Map<String, dynamic>? status]) async {
      if (status != null) phone.status = {...status};
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();
    }

    expect(find.byTooltip('Пауза'), findsNothing, reason: 'the VPN is off');
    await next(on);
    final button = tester.getRect(find.widgetWithText(BigButton, 'Выключить'));
    await tap(tester, find.byTooltip('Пауза'));
    expect(find.textContaining('интернет откроется'), findsNothing);
    await tap(tester, find.text('15 минут'));
    final end = model.status.pause!;
    expect(end.difference(DateTime.now()).inSeconds, inInclusiveRange(890, 900));
    expect(find.text('Пауза ${untilText(end)}'), findsOneWidget);
    expect(find.text('Потом VPN включится сам'), findsOneWidget);
    expect(tester.getRect(find.widgetWithText(BigButton, 'Включить сейчас')), button);

    await tap(tester, find.text('Включить сейчас'));
    expect(phone.calls, contains('start'));
    await next({...on, 'lock': 'closed'});
    model.lock = true;
    await tap(tester, find.byTooltip('Пауза'));
    expect(find.textContaining('интернет откроется без VPN, потом снова закроется'), findsOneWidget);
    await tap(tester, find.text('1 час'));
    await tap(tester, find.text('Не включать'));
    expect(phone.calls.where((c) => c == 'stop' || c == 'pause').last, 'stop');
    expect(find.text('VPN выключен'), findsOneWidget);

    await next({...on, 'lockdown': true});
    expect(find.byTooltip('Пауза'), findsNothing, reason: 'the phone would allow no internet at all');
    onIPhone = true;
    await next(on);
    expect(find.byTooltip('Пауза'), findsNothing);
    onIPhone = false;

    // a hub that goes away takes its pause along
    phone.status = {'state': 'off', 'pause': DateTime.now().millisecondsSinceEpoch + 60000};
    await model.poll();
    phone.calls.clear();
    await model.remove(model.active!);
    expect(phone.calls, contains('stop'));
  });

  testWidgets('on a narrow phone the label of the line past the VPN leaves the last stop free', (tester) async {
    final golos = FontLoader('Golos');
    for (final file in Directory('assets/fonts').listSync().whereType<File>().where((f) => f.path.endsWith('.ttf'))) {
      golos.addFont(Future.value(ByteData.sublistView(file.readAsBytesSync())));
    }
    await tester.runAsync(golos.load);
    final phone =
        Phone(
            {
              'hubs': [hub('a', 'Дом')],
              'active': 'a',
              'sites': ['one.example', 'two.example'],
            },
            {
              'a': profile([server('s1', 'Amsterdam')..['location'] = 'The Netherlands'], sites: ['x.ru']),
            },
          )
          ..status = {
            'state': 'on', 'hub': 'a', //
            'core': {
              'health': 'ok',
              'chain': ['VPN', 'auto', 's1', 's1/xray'],
            },
          };
    final model = await open(tester, phone);
    tester.view.physicalSize = const Size(320 * 3, 568 * 3);
    await model.change(() => chosenLanguage = 'en');
    await tester.pump(const Duration(seconds: 1));
    final label = tester.getRect(
      find.ancestor(of: find.textContaining('Direct:'), matching: find.byType(Material)).first,
    );
    expect(label.overlaps(tester.getRect(find.text('Internet'))), false);
    expect(tester.getRect(find.widgetWithText(BigButton, 'Turn off')).bottom, lessThan(568));
  });

  testWidgets('another VPN on the computer is told in words', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    await open(tester, phone);
    for (final (health, beside, words) in [
      ('ok', 'split', 'сети другого VPN — через него'),
      ('ok', 'both', 'его сети могут не открываться'),
      ('down', 'both', 'Мешает другой VPN'),
      ('ok', 'theirs', 'Интернет идёт через другой VPN'),
      ('ok', 'names', 'Сайты не открываются'),
    ]) {
      phone.status = {
        'state': 'on', 'hub': 'a', //
        'core': {
          'health': health,
          'chain': ['VPN', 'auto', 's1', 's1/xray'],
          'beside': beside,
        },
      };
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();
      expect(find.textContaining(words), findsOneWidget);
    }
  });

  testWidgets('servers of two hubs with the same names stay apart', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом'), hub('b', 'Дача')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам'), server('s2', 'Варшава', state: 'suspended', reason: 'traffic_limit')]),
        'b': profile([server('s3', 'Амстердам')]),
      },
    );
    final model = await open(tester, phone);
    expect(find.text('Дом'), findsOneWidget);
    await tap(tester, find.text('Авто'));
    expect(find.text('Трафик на этот месяц закончился'), findsOneWidget);
    await tap(tester, find.text('Варшава')); // cannot be chosen
    expect(model.active!.server, '');
    await tap(tester, find.text('Амстердам').last);
    expect((model.activeId, model.active!.server), ('b', 's3'));
    expect(phone.state!['active'], 'b');
    expect((phone.state!['hubs'] as List).first['server'], '');
  });

  testWidgets('the automatic choice: own order, unwanted cities, and never none', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам'), server('s2', 'Варшава'), server('s3', 'Осло')]),
      },
    )..status = {'state': 'on', 'hub': 'a', 'core': <String, dynamic>{}};
    final model = await open(tester, phone);
    List<Object?> saved() => [
      for (final key in const ['order', 'skipped']) (phone.state!['hubs'] as List).first[key],
    ];
    await tap(tester, find.text('Авто'));
    expect(find.text('Первый, кто отвечает: Амстердам, Варшава, Осло'), findsOneWidget);
    await tap(tester, find.text('Порядок'));

    // the last city goes to the top
    final hand = await tester.startGesture(tester.getCenter(find.byIcon(Icons.drag_indicator_rounded).last));
    await tester.pump(const Duration(milliseconds: 100));
    for (var i = 0; i < 10; i++) {
      await hand.moveBy(const Offset(0, -20));
      await tester.pump(const Duration(milliseconds: 50));
    }
    await hand.up();
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100)); // it slides into its place
    }
    expect(saved().first, ['s3', 's1', 's2']);

    await tap(tester, find.text('Амстердам'));
    await tap(tester, find.text('Варшава'));
    expect(saved().last, ['s1', 's2']);
    await tap(tester, find.text('Осло'));
    expect(find.text('Нужен хотя бы один город'), findsOneWidget);
    expect(saved().last, ['s1', 's2']);
    await tester.pump(const Duration(seconds: 2));
    expect(phone.calls.where((c) => c == 'restart').length, isPositive);

    // a city that the owner adds later is used, and stands at the end
    phone.profiles['a'] = profile([
      for (final id in ['s4', 's1', 's2', 's3']) server(id, id),
    ]);
    await model.refresh(model.active!);
    expect([for (final s in model.active!.automatic(model.profile(model.active))) s.id], ['s3', 's4']);

    await tester.pump(const Duration(seconds: 5));
    await tap(tester, find.text('Вернуть порядок хаба'));
    expect(saved(), [isEmpty, isEmpty]);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('the protocol of the city in use is shown and chosen in the list of cities', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам'), server('s2', 'Варшава')]),
      },
    );
    final model = await open(tester, phone);
    phone.status = {
      'state': 'on',
      'hub': 'a',
      'core': {
        'health': 'ok',
        'chain': ['VPN', 'auto', 's1', 's1/xray'],
        'delays': {'s1/xray': 45, 's1/outline': 0},
      },
    };
    await tester.pump(const Duration(seconds: 2));
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.textContaining('Xray'), findsNothing); // the main screen stays calm
    await tap(tester, find.text('Амстердам'));
    expect(find.textContaining('сейчас Xray Reality'), findsOneWidget); // only at the city in use
    await tap(tester, find.byTooltip('Способ подключения: Амстердам'));
    expect(find.descendant(of: find.byType(ProtocolSheet), matching: find.text('45 мс')), findsOneWidget);
    expect(find.text('Не отвечает'), findsOneWidget);
    await tap(tester, find.text('Outline'));
    expect((phone.state!['hubs'] as List).first['protocols'], {'s1': 'outline'});
    expect(model.active!.server, ''); // the city stays automatic
    await tester.pump(const Duration(seconds: 2));
    expect(phone.calls, contains('restart'));

    expect(find.textContaining('только Outline'), findsOneWidget);
  });

  testWidgets('the protocols of a city: own order, unwanted ones, and never none', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам'), server('s2', 'Варшава')]),
      },
    )..status = {'state': 'on', 'hub': 'a', 'core': <String, dynamic>{}};
    final model = await open(tester, phone);
    List<Object?> saved() => [
      for (final key in const ['protocolOrder', 'protocolSkipped']) (phone.state!['hubs'] as List).first[key],
    ];
    await tap(tester, find.text('Авто'));
    await tap(tester, find.byIcon(Icons.tune_rounded).first);
    await tap(tester, find.text('Порядок для «Авто»'));

    final hand = await tester.startGesture(tester.getCenter(find.byIcon(Icons.drag_indicator_rounded).last));
    await tester.pump(const Duration(milliseconds: 100));
    for (var i = 0; i < 6; i++) {
      await hand.moveBy(const Offset(0, -20));
      await tester.pump(const Duration(milliseconds: 50));
    }
    await hand.up();
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100)); // it slides into its place
    }
    expect(saved(), [
      {
        's1': ['outline', 'xray'],
      },
      isEmpty,
    ]);
    await tap(tester, find.text('Outline'));
    expect(saved().last, {
      's1': ['outline'],
    });
    await tap(tester, find.text('Xray Reality'));
    expect(find.text('Нужен хотя бы один способ'), findsOneWidget);
    await tester.pump(const Duration(seconds: 2));
    expect(phone.calls, contains('restart'));
    expect([model.active!.uses('s1', 'outline'), model.active!.uses('s1', 'xray')], [false, true]);
    expect(model.active!.uses('s2', 'outline'), isTrue); // another city keeps everything

    // the same after a new start, and nonsense in the file does not stop the app
    final again = Hub.fromJson(jsonDecode(jsonEncode(model.active!)) as Map<String, dynamic>);
    expect(again.toJson(), model.active!.toJson());
    expect(
      Hub.fromJson({
        ...model.active!.toJson(),
        'protocolOrder': 1,
        'protocolSkipped': {'s1': 'x'},
      }).ownProtocols('s1'),
      isFalse,
    );

    // one that was chosen by hand comes first, and the screen says so
    await tester.pump(const Duration(seconds: 5));
    model.change(() => model.active!.protocols['s1'] = 'outline');
    await tester.pump(const Duration(milliseconds: 100));
    expect(model.active!.uses('s1', 'outline'), isTrue);
    await tap(tester, find.text('Сейчас только Outline'));
    expect(model.active!.protocols, isEmpty);

    await tap(tester, find.text('Вернуть порядок хаба'));
    expect(saved(), [isEmpty, isEmpty]);
    await tester.pump(const Duration(seconds: 5));
  });

  test('a question about a new version that got no answer is asked again soon', () async {
    final model = AppModel()..device = {'version': '0.18.0'}, start = DateTime(2026, 12, 26);
    var asked = 0;
    Offer? answer;
    Future<int> at(Duration after) async {
      await model.checkUpdate(
        ask: (_) async {
          asked++;
          return answer;
        },
        at: start.add(after),
      );
      return asked;
    }

    expect(await at(Duration.zero), 1);
    expect(await at(const Duration(seconds: 10)), 1);
    expect(await at(const Duration(seconds: 15)), 2);
    expect(await at(const Duration(seconds: 30)), 3);
    expect(await at(const Duration(seconds: 45)), 4);
    expect(await at(const Duration(minutes: 30)), 4, reason: 'there is no internet, once an hour is enough');
    answer = (version: '99.0.0', page: 'https://a.example/f');
    expect(await at(const Duration(minutes: 61)), 5);
    expect(model.update, answer);
    expect(await at(const Duration(hours: 4)), 5);
    expect(await at(const Duration(hours: 5)), 6);
  });

  testWidgets('the person asks for a new version', (tester) async {
    final usual = Native.service;
    addTearDown(() => Native.service = usual);
    Native.service = const MethodChannel('vpnhub').invokeMethod;
    onComputer = true;
    addTearDown(() => onComputer = false);
    final computer = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    String? newest;
    computer.answers['offer'] = (_) => newest ?? (throw PlatformException(code: 'nobody answers'));
    final model = await open(tester, computer);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Приложение'));
    await tap(tester, find.text('О приложении'));
    await tap(tester, find.text('Проверить обновление'));
    expect(find.textContaining('Проверьте интернет'), findsOneWidget);
    newest = '';
    await tap(tester, find.text('Проверить обновление'));
    expect(find.text('У вас последняя версия'), findsOneWidget);
    newest = '99.0.0';
    await tap(tester, find.text('Проверить обновление'));
    expect(find.text('Версия 99.0.0'), findsOneWidget, reason: 'it offers to install the version at once');
    await tap(tester, find.text('Отмена'));
    expect(find.text('Обновить до 99.0.0'), findsOneWidget);
    expect(model.updating, isFalse);
  });

  testWidgets('a new version, the pause and the settings fit next to a long name', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом'), hub('b', 'Очень длинное название второго хаба')],
        'active': 'b',
      },
      {
        for (final id in ['a', 'b']) id: profile([server('s1', 'Амстердам')]),
      },
    );
    Map<String, dynamic> running({int? update}) => {
      'state': 'on',
      'hub': 'b',
      'update': ?update,
      'core': {
        'health': 'ok',
        'chain': ['VPN', 's1', 's1/xray'],
      },
    };
    phone.status = running();
    final model = await open(tester, phone);
    tester.view.physicalSize = const Size(320, 568) * 2;
    tester.view.devicePixelRatio = 2;
    tester.platformDispatcher.textScaleFactorTestValue = 1.5;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    await model.checkUpdate(ask: (_) async => (version: '99.0.0', page: 'https://a.example/f'));
    await tester.pump(const Duration(seconds: 2));

    void inOneRow(List<Finder> parts) {
      final places = [for (final part in parts) tester.getRect(part)];
      for (var i = 1; i < places.length; i++) {
        expect(places[i].left, greaterThanOrEqualTo(places[i - 1].right), reason: '$parts');
      }
      expect(places.last.right, lessThanOrEqualTo(320));
    }

    final pause = find.byTooltip('Пауза'), settings = find.byTooltip('Настройки');
    inOneRow([find.textContaining('Очень длинное'), find.byTooltip('Обновить'), pause, settings]);
    final place = tester.getRect(pause);

    model.updating = true;
    phone.status = running(update: 43);
    await tester.pump(const Duration(seconds: 2));
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.byTooltip('Обновить'), findsNothing);
    inOneRow([find.text('Скачиваем… 43%'), find.byType(CircularProgressIndicator), pause, settings]);
    expect(tester.getRect(pause), place, reason: 'nothing jumps under the finger');
  });

  testWidgets('the texts of the route cover nothing on a small phone with large text', (tester) async {
    for (final (size, letters) in [
      (const Size(320, 568), 1.0),
      (const Size(320, 568), 1.5),
      (const Size(390, 844), 1.0),
    ]) {
      for (final through in ['', 's2']) {
        final phone =
            Phone(
                {
                  'hubs': [
                    {...hub('a', 'Дом'), 'server': 's1', 'through': through},
                  ],
                  'active': 'a',
                },
                {
                  'a': profile([server('s1', 'Франкфурт-на-Майне, запасной'), server('s2', 'Варшава')]),
                },
              )
              ..status = {
                'state': 'on',
                'hub': 'a',
                'core': {
                  'health': 'ok',
                  'entry': through.isEmpty ? '' : 's2/xray',
                  'chain': ['VPN', 's1', 's1/xray'],
                },
              };
        await open(tester, phone);
        tester.view.physicalSize = size * 2;
        tester.view.devicePixelRatio = 2;
        tester.platformDispatcher.textScaleFactorTestValue = letters;
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        await tester.pump(const Duration(seconds: 2));
        final city = find.ancestor(of: find.textContaining('Франкфурт').first, matching: find.byType(InkWell)).first;
        final past = find.ancestor(of: find.textContaining('апрямую'), matching: find.byType(InkWell)).first;
        final internet = find.text('Интернет');
        final reason = '$size $letters "$through"';
        expect(tester.getRect(city).overlaps(tester.getRect(past)), isFalse, reason: reason);
        expect(tester.getRect(city).overlaps(tester.getRect(internet)), isFalse, reason: reason);
        expect(tester.getRect(past).overlaps(tester.getRect(internet)), isFalse, reason: reason);
        await tester.pumpWidget(const SizedBox());
      }
    }
  });

  testWidgets('protocols of a city that the VPN does not use: the connection stays', (tester) async {
    Future<int> restarts(Map<String, dynamic> choices, {String city = 's2', List<Object>? ways}) async {
      final phone = Phone(
        {
          'hubs': [
            {...hub('a', 'Дом'), ...choices},
          ],
          'active': 'a',
          'ways': ?ways,
        },
        {
          'a': profile([server('s1', 'Амстердам'), server('s2', 'Варшава')]),
        },
      )..status = {'state': 'on', 'hub': 'a', 'core': <String, dynamic>{}};
      final model = await open(tester, phone);
      navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => ProtocolsScreen(model.hubs.first.id, city)));
      await tester.pump(const Duration(seconds: 1));
      await tester.pump(const Duration(seconds: 1));
      final before = phone.calls.where((c) => c == 'restart').length;
      await tap(tester, find.text('Outline'));
      await tester.pump(const Duration(seconds: 2));
      expect((phone.state!['hubs'] as List).first['protocolSkipped'], {
        city: ['outline'],
      });
      final after = phone.calls.where((c) => c == 'restart').length;
      await tester.pumpWidget(const SizedBox());
      return after - before;
    }

    expect(await restarts({'server': 's1'}), 0);
    expect(await restarts({'server': ''}), 1, reason: '"Automatic" may go there next');
    expect(
      await restarts({
        'server': '',
        'skipped': ['s2'],
      }),
      0,
    );
    expect(await restarts({'server': 's2'}), 1);
    expect(await restarts({'server': 's1', 'through': 's2'}), 1);
    expect(await restarts({'server': 's1', 'through': 'auto'}), 1);
    final way = {'id': 'w', 'set': 'youtube', 'server': 's2'};
    expect(await restarts({'server': 's1'}, ways: [way]), 1);
  });

  testWidgets('through another server: the choice, the route and the way out', (tester) async {
    final phone = Phone(
      {
        'hubs': [
          {...hub('a', 'Дом'), 'server': 's1'},
        ],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам'), server('s2', 'Варшава'), server('s3', 'Осло')]),
      },
    );
    final model = await open(tester, phone);
    Object? saved() => (phone.state!['hubs'] as List).first['through'];
    Map<String, dynamic> through(String health, {bool entryDown = false}) => {
      'state': 'on', 'hub': 'a', //
      'core': {
        'health': health, 'entry': 's3/xray', 'entryDown': entryDown, //
        'chain': ['VPN', 's1', 's1/xray'],
      },
    };
    await tap(tester, find.text('Амстердам'));
    await tap(tester, find.text('Через другой сервер'));
    expect(find.text('Амстердам'), findsNothing, reason: 'one server is never both ends');
    expect(find.text('Трафик считается на обоих серверах.'), findsOneWidget);
    await tap(tester, find.text('Варшава'));
    expect(saved(), 's2');
    await tap(tester, find.text('Авто'));
    expect(saved(), 'auto');
    navigator.currentState!.popUntil((r) => r.isFirst);
    phone.status = through('ok');
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 2));
    expect(find.text('Осло'), findsOneWidget);
    expect(find.text('Сайты видят адрес: Амстердам'), findsOneWidget);
    expect(find.text('Без второго сервера'), findsNothing);

    // the city that stood first is chosen as the city itself
    await model.change(() => model.active!.through = 's2');
    await model.choose(model.active!, 's2');
    expect(model.active!.entry, Hub.anyServer);
    await model.choose(model.active!, 's1');
    expect(model.active!.entry, 's2');

    phone.status = through('down', entryDown: true);
    await tester.pump(const Duration(seconds: 2));
    expect(find.text('Другой сервер не отвечает'), findsOneWidget);
    expect(find.text('Варшава'), findsOneWidget);
    final before = phone.calls.where((c) => c == 'restart').length;
    await tap(tester, find.text('Без второго сервера'));
    expect(saved(), '');
    await tester.pump(const Duration(seconds: 2));
    expect(phone.calls.where((c) => c == 'restart').length, before + 1);
    expect(find.text('Варшава'), findsNothing);
    expect(find.text('Серверы не отвечают'), findsOneWidget);
  });

  testWidgets('sites: each way keeps its own list, and mistakes are not added', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
        'sites': ['bank.ru'],
        'vpnSites': ['news.com'],
      },
      {
        'a': profile([server('s1', 'Амстердам')], sites: ['x.ru', 'y.ru']),
      },
    );
    final model = await open(tester, phone);
    await tap(tester, find.textContaining(' напрямую'));
    expect(find.text('Список хаба «Дом»'), findsOneWidget);
    expect(find.text('bank.ru'), findsOneWidget);
    await tap(tester, find.text('Сайты списком'));
    expect(tester.getSemantics(find.text('Добавить')).label, 'Добавить'); // and not the whole group with its texts
    await tap(tester, find.text('Добавить'));
    await tester.enterText(find.byType(TextField), 'nonsense');
    await tap(tester, find.text('Добавить').last);
    expect(find.text('Здесь нет адреса сайта'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'Shop.ru nonsense');
    await tap(tester, find.text('Добавить').last);
    expect(model.sites, ['shop.ru', 'bank.ru']);
    navigator.currentState!.pop();
    await tester.pump(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(
      find.bySemanticsLabel(RegExp('^Всё остальное')),
      findsOneWidget,
      reason: 'the name comes first, not the icon',
    );
    expect(tester.getSemantics(find.text('bank.ru')).label, startsWith('bank.ru'));
    await tap(tester, find.text('Всё остальное'));
    await tap(tester, find.text('Напрямую').last);
    expect(find.text('news.com'), findsOneWidget);
    expect(find.text('bank.ru'), findsNothing);
    expect(phone.state!['sites'], ['shop.ru', 'bank.ru']);
  });

  test('only an untouched choice becomes the new usual one, and once', () {
    Map<String, dynamic> old([Map<String, dynamic> other = const {}]) => {
      'hubs': [hub('a', 'Дом')],
      'lists': ['gov', 'banks'],
      ...other,
    };
    final saved = old();
    expect(AppModel.takeUsualChoice(saved), isTrue);
    final model = AppModel()..restore(saved);
    expect(
      [model.lists, model.russianApps, model.news],
      [
        ['banks', 'gov', 'ru'],
        true,
        true,
      ],
    );
    expect(AppModel.takeUsualChoice(model.toJson()..['lists'] = <String>[]), isFalse);
    expect(AppModel.takeUsualChoice(AppModel().toJson()), isFalse, reason: 'a new installation');

    for (final other in <Map<String, dynamic>>[
      {
        'lists': ['banks'],
      },
      {
        'sites': ['a.ru'],
      },
      {
        'apps': ['a.b'],
      },
      {'onlySites': true},
      {'onlyApps': true},
      {
        'hubs': [
          {...hub('a', 'Дом'), 'hubSites': false},
        ],
      },
    ]) {
      final saved = old(other), lists = saved['lists'];
      expect(AppModel.takeUsualChoice(saved), isFalse, reason: '$other');
      final model = AppModel()..restore(saved);
      expect([model.lists, model.russianApps, model.news], [lists, false, false], reason: '$other');
    }
  });

  testWidgets('the news of the new usual choice is read once and leads to it', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
        'lists': ['banks', 'gov'],
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    await open(tester, phone);
    expect(phone.state!['news'], isTrue, reason: 'it stays until somebody has read it');
    await tap(tester, find.textContaining('теперь открываются без VPN'));
    expect(find.text('Российские приложения'), findsOneWidget);
    expect(phone.state!['news'], isNull);
    expect(phone.calls, isNot(contains('restart')));
    navigator.currentState!.popUntil((r) => r.isFirst);
    await tester.pump(const Duration(seconds: 1));
    expect(find.textContaining('теперь открываются без VPN'), findsNothing);
  });

  testWidgets('Russian apps are marked by themselves, and the person can take one back', (tester) async {
    final phone =
        Phone(
            {
              'hubs': [hub('a', 'Дом')],
              'active': 'a',
              'lists': ['banks', 'gov'],
            },
            {
              'a': profile([server('s1', 'Амстердам')]),
            },
          )
          ..apps = [
            {'id': 'com.vk', 'name': 'ВКонтакте', 'russian': true},
            {'id': 'org.other', 'name': 'Другое', 'russian': false},
          ];
    final model = await open(tester, phone);
    bool on(String name) =>
        tester.widget<SwitchTile>(find.ancestor(of: find.text(name), matching: find.byType(SwitchTile))).on;
    await tap(tester, find.textContaining(' напрямую'));
    await tap(tester, find.text('Приложения'));
    expect([on('ВКонтакте'), on('Другое')], [true, false]);
    await tap(tester, find.text('ВКонтакте'));
    await tap(tester, find.text('Другое'));
    expect([on('ВКонтакте'), on('Другое')], [false, true]);
    expect(
      [model.appsInside, model.apps],
      [
        ['com.vk'],
        ['org.other'],
      ],
    );
    await tap(tester, find.text('ВКонтакте'));
    expect([model.appsInside, on('ВКонтакте')], [isEmpty, true]);
    await tester.pump(const Duration(seconds: 2));
  });

  testWidgets('an iPhone tells of a keyboard lower than the screen while it goes away', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    final model = await open(tester, phone);
    await tap(tester, find.textContaining(' напрямую'));
    await tap(tester, find.text('Сайты списком'));
    await tap(tester, find.text('Добавить'));
    tester.view.viewInsets = const FakeViewPadding(bottom: 336 * 3);
    await tester.pump();
    await tester.enterText(find.byType(TextField), 'shop.ru');
    await tester.tap(find.text('Добавить').last);
    for (final height in [200.0, 0.0, -60.0, 0.0]) {
      tester.view.viewInsets = FakeViewPadding(bottom: height * 3);
      await tester.pump(const Duration(milliseconds: 16));
    }
    await tester.pump(const Duration(seconds: 1));
    expect(model.sites, ['shop.ru']);
    expect(find.text('shop.ru'), findsOneWidget);
  });

  testWidgets('the open sites show their way, and a tap changes it', (tester) async {
    final phone =
        Phone(
            {
              'hubs': [hub('a', 'Дом')],
              'active': 'a',
            },
            {
              'a': profile([server('s1', 'Амстердам')]),
            },
          )
          ..status = {'state': 'on', 'hub': 'a', 'core': <String, dynamic>{}}
          ..connections = [
            {'id': '1', 'site': 'video.com', 'way': 's1/xray', 'bytes': 1024},
            {'id': '2', 'site': 'video.com', 'way': 's1/xray', 'bytes': 1024},
            {'id': '3', 'site': 'bank.ru', 'way': 'DIRECT', 'bytes': 10},
            {'id': '4', 'site': '192.168.1.1', 'way': 'DIRECT', 'bytes': 10},
          ];
    final model = await open(tester, phone);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Что куда идёт'));
    await tap(tester, find.text('Открыто сейчас'));
    expect(find.text('Через VPN: Амстердам, Xray Reality'), findsOneWidget);
    expect(find.text('2,0 КБ'), findsOneWidget);

    phone.connections = [
      {'id': '2', 'site': 'video.com', 'way': 's1/xray', 'bytes': 3072},
    ];
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.text('4,0 КБ'), findsOneWidget, reason: 'the closed connection still counts');

    await tap(tester, find.text('192.168.1.1')); // the home network never uses the VPN
    expect(find.byType(AlertDialog), findsNothing);
    await tap(tester, find.text('bank.ru')); // by the ready-made list
    await tap(tester, find.widgetWithText(TextButton, 'Через VPN'));
    expect(
      [model.inside, model.sites],
      [
        ['bank.ru'],
        isEmpty,
      ],
    );
    await tester.pump(const Duration(seconds: 2));
    await tap(tester, find.text('bank.ru'));
    await tap(tester, find.widgetWithText(TextButton, 'Напрямую'));
    expect([model.inside, model.sites], [isEmpty, isEmpty]);
    await tester.pump(const Duration(seconds: 2));
    phone.calls.clear();
    await tap(tester, find.text('video.com'));
    await tap(tester, find.widgetWithText(TextButton, 'Напрямую'));
    expect(model.sites, ['video.com']);
    await tester.pump(const Duration(seconds: 2));
    expect(phone.calls, contains('restart'));
    await tap(tester, find.text('video.com')); // and back
    await tap(tester, find.widgetWithText(TextButton, 'Через VPN'));
    expect(model.sites, isEmpty);
    await tester.pump(const Duration(seconds: 2));
    navigator.currentState!.popUntil((r) => r.isFirst);
    await tester.pump(const Duration(seconds: 1));
  });

  testWidgets('the reason of a way is found in the own list', (tester) async {
    final phone =
        Phone(
            {
              'hubs': [hub('a', 'Дом')],
              'active': 'a',
              'sites': ['mail.shop.com'],
            },
            {
              'a': profile([server('s1', 'Амстердам')]),
            },
          )
          ..status = {'state': 'on', 'hub': 'a', 'lockdown': true, 'core': <String, dynamic>{}}
          ..connections = [
            {'id': '1', 'site': 'shop.com', 'way': 'DIRECT', 'bytes': 1},
          ];
    final model = await open(tester, phone);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Что куда идёт'));
    await tap(tester, find.text('Открыто сейчас'));
    await tap(tester, find.text('shop.com'));
    expect(find.text('Так решает «mail.shop.com» в ваших сайтах'), findsOneWidget);
    navigator.currentState!.popUntil((r) => r.isFirst);
    await tester.pump(const Duration(seconds: 5));
    await tester.pump(const Duration(seconds: 1)); // the closed screens slide away only now
    await tester.pump();

    model.change(() => model.apps.add('ru.bank'), reconnect: false);
    await tap(tester, find.textContaining(' напрямую'));
    await tap(tester, find.text('Приложения'));
    expect(find.textContaining('запрещён интернет без VPN'), findsOneWidget);
    navigator.currentState!.popUntil((r) => r.isFirst);
    await tester.pump(const Duration(seconds: 1));
  });

  testWidgets('changes reach a running VPN once', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    )..status = {'state': 'on', 'hub': 'a', 'core': <String, dynamic>{}};
    final model = await open(tester, phone);
    model.change(() => model.lan = false);
    model.change(() => model.lists.remove('gov'));
    model.change(() => model.theme = 'dark', reconnect: false);
    await tester.pump(const Duration(seconds: 2));
    expect(phone.calls.where((c) => c == 'restart'), hasLength(1));
    expect(phone.state!['theme'], 'dark');
  });

  testWidgets('the settings move to another device without the hubs', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
        'sites': ['bank.ru'],
        'vpnSites': ['news.com'],
        'lists': ['ru'],
        'apps': ['ru.bank'],
        'ruApps': true,
        'appsInside': ['ru.shop'],
        'inside': ['forum.ru'],
        'lan': false,
        'theme': 'dark',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    final model = await open(tester, phone);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Приложение'));
    await tap(tester, find.text('Перенос и сброс'));
    await tap(tester, find.text('Сохранить настройки в файл'));
    final file = phone.saved!;
    expect(file, isNot(contains('t-a')));
    expect(file, isNot(contains('a.example')));

    await tap(tester, find.text('Вернуть исходные'));
    await tap(tester, find.text('Вернуть'));
    expect([model.sites, model.lan, model.theme, model.lists.length], [isEmpty, true, 'system', 3]);
    expect(model.active?.name, 'Дом');
    expect(model.profile(model.active)?.servers, hasLength(1));

    await model.change(() => chosenLanguage = 'ru'); // the language is back to the one of the test machine
    await tester.pump();
    phone.file = '[1]';
    await tap(tester, find.text('Взять настройки из файла'));
    expect(find.text('Это не файл настроек VPN Hub'), findsOneWidget);
    phone.file = file;
    await tap(tester, find.text('Взять настройки из файла'));
    expect(
      [model.sites, model.vpnSites, model.lists, model.apps, model.appsInside, model.inside],
      [
        ['bank.ru'],
        ['news.com'],
        ['ru'],
        ['ru.bank'],
        ['ru.shop'],
        ['forum.ru'],
      ],
    );
    expect([model.lan, model.theme, model.active?.name], [false, 'dark', 'Дом']);

    // a file from another system, with things that this version does not know
    final strange = jsonEncode({
      ...jsonDecode(file) as Map<String, dynamic>,
      'system': 'other', 'apps': ['chrome.exe'], 'sites': ['nonsense', 5, 'Shop.ru'], //
      'theme': 'pink', 'lists': 'all', 'dns': 7,
    });
    expect(await takeSettings(model, strange), isTrue);
    expect(
      [model.sites, model.apps, model.lists, model.theme, model.dns],
      [
        ['shop.ru'],
        ['ru.bank'],
        isEmpty,
        'system',
        '',
      ],
    );
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('fine tuning is saved, moves with the settings and drops nonsense', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    )..status = {'state': 'on', 'hub': 'a', 'core': <String, dynamic>{}};
    final model = await open(tester, phone);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Подключение'));
    expect(find.text('Прокси для программ'), findsNothing); // only on a computer
    await tap(tester, find.text('Размер пакета'));
    await tap(tester, find.text('1100'));
    await tap(tester, find.text('Похож на браузер'));
    await tap(tester, find.text('Firefox'));
    await tap(tester, find.text('Скорость скачивания'));
    await tester.enterText(find.byType(TextField), '10,5');
    await tap(tester, find.text('Сохранить'));
    expect(find.textContaining('Нужно целое число'), findsOneWidget);
    await tester.enterText(find.byType(TextField), '80');
    await tap(tester, find.text('Сохранить'));
    expect(find.text('80 Мбит/с'), findsOneWidget);
    await tester.pump(const Duration(seconds: 1));
    expect(phone.calls, contains('restart'));
    final saved = phone.state!;
    expect([saved['mtu'], saved['browser'], saved['down'], saved['up']], [1100, 'firefox', 80, 0]);

    model.proxy
      ..on = true
      ..newPassword();
    final file = settingsFile(model);
    expect(file, isNot(contains(model.proxy.password)));
    final strange = {...jsonDecode(file) as Map<String, dynamic>, 'mtu': 5, 'browser': 'lynx', 'up': 'x'};
    strange['proxy'] = {'on': true, 'port': 1, 'password': 'known'};
    expect(await takeSettings(model, jsonEncode(strange)), isTrue);
    expect([model.tuning.mtu, model.tuning.browser, model.tuning.down, model.tuning.up], [0, '', 80, 0]);
    expect([model.proxy.on, model.proxy.port, model.proxy.password.length], [true, 11080, 20]);
    expect(Tuning.fromJson({'browser': 'edge'}).browser, '', reason: 'newer servers refuse it');
    await resetSettings(model);
    expect([model.tuning.down, model.proxy.on, model.proxy.password], [0, false, '']);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('the proxy of a computer names its address and a busy port', (tester) async {
    final phone =
        Phone(
            {
              'hubs': [hub('a', 'Дом')],
              'active': 'a',
              'proxy': {'on': true, 'port': 11080, 'password': 'a password of 20 signs'},
            },
            {
              'a': profile([server('s1', 'Амстердам')]),
            },
          )
          ..status = {
            'state': 'on',
            'hub': 'a',
            'core': {'proxy': 'busy'},
          };
    await open(tester, phone);
    addTearDown(() => onComputer = false);
    onComputer = true;
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => const ProxyScreen()));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));
    await tester.scrollUntilVisible(find.text('Сменить пароль'), 200, scrollable: _page);
    expect(find.text('127.0.0.1:11080'), findsOneWidget);
    expect(find.textContaining('Порт занят'), findsOneWidget);
    expect(find.textContaining('a password'), findsNothing);
  });

  testWidgets('a phone deleted in the panel says so', (tester) async {
    await open(
      tester,
      Phone(
        {
          'hubs': [hub('a', 'Дом')],
          'active': 'a',
        },
        {
          'a': {'revoked': true},
        },
      ),
    );
    expect(find.textContaining('отключён от хаба'), findsOneWidget);
  });

  testWidgets('a change that could not be saved is not silent', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    )..full = true;
    final model = await open(tester, phone);
    await model.change(() => model.lan = false);
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.textContaining('не смог сохранить'), findsOneWidget);
    await expectLater(model.add(Hub(url: 'https://127.0.0.1:1', name: 'Дача', token: 't')), throwsA(isA<ApiError>()));
    expect(model.hubs, hasLength(1));
    phone.full = false; // and later ones are saved again
    await model.change(() => model.lan = true);
    expect(phone.state!['lan'], isTrue);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('another hub without ready servers: the VPN tells who it really uses', (tester) async {
    await open(
      tester,
      Phone(
          {
            'hubs': [hub('a', 'Дом'), hub('b', 'Дача')],
            'active': 'b',
          },
          {
            'a': profile([server('s1', 'Амстердам')]),
            'b': profile([server('s2', 'Варшава', state: 'preparing')]),
          },
        )
        ..status = {
          'state': 'on',
          'hub': 'a',
          'error': 'no_server',
          'core': {
            'health': 'ok',
            'chain': ['VPN', 's1', 's1/xray'],
          },
        },
    );
    expect(find.text('У «Дача» пока нет готовых серверов, интернет идёт через «Дом»'), findsOneWidget);
  });

  testWidgets('waiting for servers always has a way out', (tester) async {
    final phone = Phone({
      'hubs': [hub('a', 'Дом')],
      'active': 'a',
    }, {})..refresh = 'offline';
    final model = await open(tester, phone);
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => PreparingScreen(model.hubs.first)));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.textContaining('сейчас не отвечает'), findsOneWidget);
    phone
      ..refresh = 'updated'
      ..profiles['a'] = profile([server('s1', 'Амстердам', state: 'suspended')]);
    for (var i = 0; i < 6; i++) {
      await tester.pump(const Duration(seconds: 1)); // asks again soon, not in five minutes
    }
    expect(find.text('Готовых серверов нет'), findsOneWidget);
    await tap(tester, find.text('Продолжить'));
    expect(find.text('VPN выключен'), findsOneWidget);
  });

  testWidgets('connections taken away by the hub are not shown as a working VPN', (tester) async {
    final phone =
        Phone(
            {
              'hubs': [hub('a', 'Дом')],
              'active': 'a',
            },
            {
              'a': profile([server('s1', 'Амстердам')]),
            },
          )
          ..status = {
            'state': 'on', 'hub': 'a', 'error': 'no_hub', //
            'core': {
              'health': 'ok',
              'chain': ['VPN', 'auto', 's1', 's1/xray'],
            },
          };
    await open(tester, phone);
    expect(find.text('Телефон отключён от хаба'), findsOneWidget);
    phone.status = {'state': 'on', 'hub': 'a', 'error': 'no_server', 'core': <String, dynamic>{}};
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.textContaining('нет готовых серверов'), findsOneWidget);
  });

  testWidgets('a hub with a broken answer does not stop the app from opening', (tester) async {
    final model = await open(
      tester,
      Phone(
        {
          'hubs': [hub('a', 'Дом'), hub('b', 'Дача')],
          'active': 'a',
        },
        {
          'a': profile([
            server('s1', 'Амстердам'),
            {'id': 's2', 'name': null},
          ]),
          'b': {'fetchedAt': 'yesterday'},
        },
      ),
    );
    expect(model.profile(model.hubs.first)!.servers.single.name, 'Амстердам');
    expect(model.profile(model.hubs.last), isNull);
  });

  testWidgets('switching off right after a change does not turn the VPN on again', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    )..status = {'state': 'on', 'hub': 'a', 'core': <String, dynamic>{}};
    final model = await open(tester, phone);
    model.change(() => model.lan = false);
    await model.toggle();
    await tester.pump(const Duration(seconds: 2));
    expect(phone.calls, contains('stop'));
    expect(phone.calls, isNot(contains('restart')));
  });

  testWidgets('a computer: own texts, and a missing service is named', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': {'revoked': true},
      },
    );
    await open(tester, phone);
    expect(find.textContaining('Этот телефон отключён'), findsOneWidget);
    addTearDown(() => onComputer = false);
    onComputer = true;
    phone.profiles['a'] = profile([server('s1', 'Амстердам')]);
    await tester.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 1200)));
    await tester.pump(const Duration(seconds: 1));
    await tester.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 300)));
    await tester.pump();
    await tap(tester, find.byTooltip('Настройки'));
    await tap(tester, find.text('Подключение'));
    expect(find.text('Включать вместе с компьютером'), findsOneWidget);
    await tester.pageBack();
    await tester.pump(const Duration(seconds: 1));
    await tap(tester, find.text('Хабы'));
    await tap(tester, find.text('Добавить хаб'));
    expect(find.text('Сканировать код'), findsNothing);
    expect(find.textContaining('на этом компьютере'), findsOneWidget);
  });

  testWidgets('no internet without the VPN: a switch, the reason and the way out', (tester) async {
    addTearDown(() => onComputer = false);
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    final model = await open(tester, phone);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Защита'));
    expect(find.text('Без VPN интернета нет'), findsNothing, reason: 'a phone has its own setting');
    navigator.currentState!.popUntil((r) => r.isFirst);
    final usual = Native.service;
    addTearDown(() => Native.service = usual);
    Native.service = const MethodChannel('vpnhub').invokeMethod;
    onComputer = true;
    await tester.pump(const Duration(seconds: 1));
    await tap(tester, find.byIcon(Icons.tune_rounded));
    expect(model.lock, isFalse);
    await tap(tester, find.text('Защита'));
    await tap(tester, find.text('Без VPN интернета нет'));
    expect(phone.state!['lock'], isTrue);
    navigator.currentState!.popUntil((r) => r.isFirst);

    // the VPN looks for a server: nobody gets out, and the button tells what it does
    phone.status = {'state': 'on', 'hub': 'a', 'lock': 'closed', 'core': <String, dynamic>{}};
    await tester.pump(const Duration(seconds: 2));
    expect(find.text('Выключить и открыть интернет'), findsOneWidget);
    phone.status['core'] = {
      'health': 'ok',
      'chain': ['s1/xray'],
    };
    await tester.pump(const Duration(seconds: 2));
    expect(find.text('Выключить'), findsOneWidget);

    // it could not turn on
    phone.status = {'state': 'off', 'error': 'failed', 'lock': 'closed'};
    await tester.pump(const Duration(seconds: 2));
    expect(find.text('Интернет закрыт'), findsOneWidget);
    expect(find.textContaining('так вы выбрали в настройках'), findsOneWidget);
    expect(find.text('Закрыт, пока VPN выключен'), findsOneWidget);
    expect(find.text('Включить VPN'), findsOneWidget);
    await tap(tester, find.text('Открыть интернет'));
    expect(phone.calls, contains('stop'));
    await tester.pump(const Duration(seconds: 2));
    expect(find.text('Интернет закрыт'), findsNothing);
    expect(find.text('Открыть интернет'), findsNothing);

    // the service is gone, and what it has closed stays closed: an administrator opens it
    phone.status = {'state': 'on', 'hub': 'a', 'lock': 'closed', 'core': <String, dynamic>{}};
    await tester.pump(const Duration(seconds: 2));
    phone.dead = true;
    await tester.pump(const Duration(seconds: 2));
    expect(find.text('Интернет закрыт'), findsOneWidget);
    expect(find.textContaining('Служба VPN Hub не отвечает'), findsOneWidget);
    await tap(tester, find.text('Открыть интернет'));
    await tester.pump(const Duration(seconds: 4));
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.textContaining('Интернет ещё закрыт'), findsOneWidget);
    phone.dead = false;
    phone.status = {
      'state': 'on',
      'hub': 'a',
      'lock': 'failed',
      'core': {
        'health': 'ok',
        'chain': ['s1/xray'],
      },
    };
    await tester.pump(const Duration(seconds: 2));
    expect(find.textContaining('не принял запрет'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('no internet without the VPN does not move to another device by itself', (tester) async {
    final phone = Phone({
      'hubs': [hub('a', 'Дом')],
      'active': 'a',
      'lock': true,
    }, {});
    final model = await open(tester, phone);
    final file = settingsFile(model);
    expect(file, isNot(contains('"lock"')));
    await model.change(() => model.lock = false);
    final other = jsonEncode({...jsonDecode(file) as Map<String, dynamic>, 'lock': true});
    expect(await takeSettings(model, other), isTrue);
    expect(model.lock, isFalse);
    await model.change(() => model.lock = true);
    expect(await takeSettings(model, file), isTrue);
    expect(model.lock, isTrue, reason: 'a file does not open it either');
  });

  testWidgets('connecting again replaces the old connection, a running VPN stays with its hub', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом'), hub('b', 'Дача')..['url'] = 'https://dacha.example.com'],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
        'b': {'revoked': true},
      },
    )..status = {'state': 'on', 'hub': 'a', 'core': <String, dynamic>{}};
    final model = await open(tester, phone);
    await model.add(Hub(url: 'https://dacha.example.com', name: 'dacha.example.com', token: 'new'));
    expect(model.hubs.map((h) => (h.name, h.token)), [('Дом', model.hubs.first.token), ('Дача', 'new')]);
    expect(model.activeId, 'a');
    expect(phone.calls, isNot(contains('stop')));
    expect(phone.calls, isNot(contains('restart')));
  });

  testWidgets('nothing overflows on a small phone with large text, in both languages and themes', (tester) async {
    final phone =
        Phone(
            {
              'hubs': [
                {...hub('a', 'Очень длинное название домашнего хаба'), 'through': 's1'},
                hub('b', 'Дача'),
              ],
              'active': 'a',
              'sites': ['bank.ru'],
            },
            {
              'a': profile([server('s1', 'Франкфурт-на-Майне, запасной'), server('s2', 'Варшава', state: 'preparing')]),
            },
          )
          ..connections = [
            {'id': '1', 'site': 'a-very-long-name-of-a-site.example.com', 'way': 's1/xray', 'bytes': 123456789},
          ]
          ..status = {
            'state': 'on',
            'hub': 'a',
            'core': {'health': 'down'},
          };
    final model = await open(tester, phone);
    tester.view.physicalSize = const Size(320 * 2, 568 * 2);
    tester.view.devicePixelRatio = 2;
    tester.platformDispatcher.textScaleFactorTestValue = 1.5;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    for (final (lang, theme) in [('ru', 'light'), ('en', 'dark')]) {
      model.change(() {
        chosenLanguage = lang;
        model.theme = theme;
      });
      phone.status = {
        ...phone.status,
        'core': {'health': 'down', 'picking': lang == 'en'},
      };
      await tester.pump(const Duration(seconds: 1));
      await tester.pump(const Duration(seconds: 1));
      for (final screen in [find.byIcon(Icons.tune_rounded), find.textContaining(tr('напрямую', 'irect')).last]) {
        await tap(tester, screen);
        await tester.drag(_page, const Offset(0, -900));
        await tester.pump(const Duration(seconds: 1));
        navigator.currentState!.popUntil((r) => r.isFirst);
        for (var i = 0; i < 3; i++) {
          await tester.pump(const Duration(seconds: 1)); // the settings leave, and their texts with them
        }
      }
      await tap(tester, find.byIcon(Icons.tune_rounded));
      await tap(tester, find.text(tr('Подключение', 'Connection')));
      await tap(tester, find.text(tr('Похож на браузер', 'Looks like the browser')));
      await tap(tester, find.text('Safari').last);
      navigator.currentState!.popUntil((r) => r.isFirst);
      await tester.pump(const Duration(seconds: 1));
      await tap(tester, find.byIcon(Icons.tune_rounded));
      await tap(tester, find.text(tr('Что куда идёт', 'What goes where')));
      await tap(tester, find.text(tr('Открыто сейчас', 'Open now')));
      navigator.currentState!.popUntil((r) => r.isFirst);
      await tester.pump(const Duration(seconds: 1));
    }
  });

  test('only a higher version is an update', () {
    for (final (offered, newer) in [
      ('0.1.1', true), ('0.10.0', true), ('1.0.0', true), //
      ('0.1.0', false), ('0.0.9', false), (null, false), ('', false), ('0.2', false), ('0.2.0-beta', false),
    ]) {
      expect(isNewer(offered, '0.1.0'), newer, reason: '$offered');
    }
  });

  test('the service and the window mean the same file for Linux', () {
    final service = File('core/desktop/update.go').readAsStringSync();
    for (final (arm, kind, system, file) in [
      (false, 'deb\n', 'linux', 'vpn-hub.deb'), (true, 'deb\n', 'linux-arm64', 'vpn-hub-arm64.deb'), //
      (false, 'rpm\n', 'linux-rpm', 'vpn-hub.rpm'), (true, 'rpm\n', 'linux-arm64-rpm', 'vpn-hub-arm64.rpm'),
    ]) {
      expect(linuxFile(arm: arm, kind: kind), file);
      expect(service, contains('"$system": "$file"'));
    }
  });

  testWidgets('a new version is offered on the main screen and in the settings', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    final model = await open(tester, phone);
    expect(find.byTooltip('Обновить'), findsNothing);
    await model.checkUpdate(ask: (_) async => (version: '0.2.0', page: 'https://a.example/f'));
    await tester.pump();
    await tap(tester, find.byTooltip('Обновить'));
    expect(find.text('Версия 0.2.0'), findsOneWidget);
    await tap(tester, find.widgetWithText(TextButton, 'Обновить').last);
    expect(phone.calls, containsAllInOrder(['update', 'install']));
    expect(phone.calls, isNot(contains('url')), reason: 'the person has said no to Android');
    expect(model.updating, isFalse);
  });

  testWidgets('a computer installs the new version itself, and only a good one', (tester) async {
    addTearDown(() => onComputer = false);
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    final model = await open(tester, phone);
    final usual = Native.service;
    addTearDown(() => Native.service = usual);
    Native.service = const MethodChannel('vpnhub').invokeMethod;
    onComputer = true;
    var waits = false;
    model.openAgain = ({hidden = false}) async =>
        waits = phone.calls.contains('update') && !phone.calls.contains('install');
    await model.checkUpdate(ask: (_) async => (version: '0.2.0', page: 'https://a.example/f'));
    await tester.pump();

    phone.damaged = true;
    await tap(tester, find.byTooltip('Обновить'));
    await tap(tester, find.widgetWithText(TextButton, 'Обновить').last);
    expect(phone.calls, isNot(contains('install')));
    expect(phone.calls, contains('url'), reason: 'the usual way stays');
    expect(find.textContaining('Не получилось обновить'), findsOneWidget);
    await tester.pump(const Duration(seconds: 10));

    phone.damaged = false;
    phone.calls.clear();
    await tap(tester, find.byTooltip('Обновить'));
    await tap(tester, find.widgetWithText(TextButton, 'Обновить').last);
    expect(phone.calls, contains('install'));
    expect(waits, isTrue, reason: 'something must open the window again, and only for a good file');
    expect(find.text('Устанавливаем…'), findsOneWidget);
    await tester.pump(const Duration(minutes: 3)); // here nobody ends the program
  });

  group('the terminal of a computer', () {
    late Phone computer;
    late AppModel model;
    Future<void> start(WidgetTester tester) async {
      final usual = Native.service;
      addTearDown(() => Native.service = usual);
      Native.service = const MethodChannel('vpnhub').invokeMethod;
      onComputer = true;
      addTearDown(() => onComputer = false);
      computer = Phone(
        {
          'hubs': [hub('a', 'Дом')],
          'active': 'a',
          'sites': ['old.example'],
        },
        {
          'a': profile([server('s1', 'Амстердам'), server('s2', 'Варшава')]),
          'b': profile([server('s3', 'Прага')]),
        },
      );
      model = await open(tester, computer);
    }

    void terminal(void Function(Map<String, dynamic> state) edit) {
      final next = jsonDecode(jsonEncode(computer.state)) as Map<String, dynamic>;
      edit(next);
      computer.state = next;
    }

    Map<String, dynamic> ofHub(int i) => (computer.state!['hubs'] as List)[i] as Map<String, dynamic>;

    testWidgets('changes something, and the open window shows it', (tester) async {
      await start(tester);
      expect(find.text('Авто'), findsWidgets);
      navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => const SitesScreen()));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      (computer.profiles['a']!['profile'] as Map)['servers'].add(server('s4', 'Осло'));
      terminal((state) {
        ((state['hubs'] as List)[0] as Map)['server'] = 's4';
        (state['hubs'] as List).add(hub('b', 'Дача'));
        state['sites'] = ['new.example', 'old.example'];
      });
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();
      expect(model.hubs.map((h) => h.server), ['s4', '']);
      expect(model.server(model.hubs.first, 's4')?.name, 'Осло');
      expect(model.profile(model.hubs.last)?.servers.single.name, 'Прага');
      await tester.scrollUntilVisible(find.text('new.example'), 200, scrollable: _page);

      // and the next change in the window keeps all that
      await tap(
        tester,
        find.descendant(of: find.widgetWithText(RowTile, 'old.example'), matching: find.byType(IconButton)),
      );
      expect(computer.state!['sites'], ['new.example']);
      expect(ofHub(0)['server'], 's4');
      expect(computer.state!['hubs'], hasLength(2));
    });

    testWidgets('is a moment faster than the window', (tester) async {
      await start(tester);
      final home = model.hubs.single;
      terminal((state) => ((state['hubs'] as List)[0] as Map)['server'] = 's2');
      // the window does not know yet
      await model.change(() => model.sites.insert(0, 'window.example'));
      expect(computer.state!['sites'], ['window.example', 'old.example']);
      expect(ofHub(0)['server'], 's2');

      terminal((state) => state['noAds'] = true);
      final both = [model.choose(home, 's1'), model.change(() => home.name = 'Семья')];
      await Future.wait(both);
      expect((ofHub(0)['server'], ofHub(0)['name'], computer.state!['noAds']), ('s1', 'Семья', true));
      expect(model.hubs.single, same(home), reason: 'open screens hold it');
    });

    testWidgets('waits for a sign-in in the browser', (tester) async {
      await start(tester);
      Future<void> link() async {
        const codec = StandardMethodCodec();
        await TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.handlePlatformMessage(
          'vpnhub',
          codec.encodeMethodCall(const MethodCall('link', 'vpnhub://signin?url=https%3A%2F%2Fa.example&code=C')),
          (_) {},
        );
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 400));
      }

      computer.terminal = true;
      await link();
      expect(computer.passed, contains('code=C'));
      expect(find.textContaining('Вернитесь в терминал'), findsOneWidget);
      await tester.pump(const Duration(seconds: 10));
      computer.terminal = false;
      await link();
      expect(find.textContaining('уже не действует'), findsOneWidget);
    });
  });

  testWidgets('a computer updates itself, but not under the eyes of the person', (tester) async {
    addTearDown(() => onComputer = false);
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    final model = await open(tester, phone);
    final usual = Native.service;
    addTearDown(() => Native.service = usual);
    Native.service = const MethodChannel('vpnhub').invokeMethod;
    onComputer = true;
    final opened = <bool>[];
    model.openAgain = ({hidden = false}) async => opened.add(hidden);
    addTearDown(() => tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed));

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    phone.status = {'state': 'off', 'install': true};
    await tester.pump(const Duration(seconds: 3));
    expect(phone.calls, isNot(contains('install')), reason: 'the window is in front');

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump(const Duration(seconds: 3));
    expect(phone.calls.where((c) => c == 'install'), hasLength(1));
    expect(opened, [false], reason: 'the window was open behind another one');

    phone.status = {'state': 'off'}; // it has not worked, and the person hears nothing
    await tester.pump(const Duration(minutes: 3));
    expect(model.updating, isFalse);
    expect(phone.calls, isNot(contains('url')));

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    phone.status = {'state': 'off', 'install': true};
    await tester.pump(const Duration(seconds: 3));
    expect(opened, [false, true]);
    phone.status = {'state': 'off'};
    await tester.pump(const Duration(minutes: 3));
  });

  testWidgets('automatic updates can be switched off', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    final model = await open(tester, phone);
    expect(model.autoUpdate, isTrue);
    await tap(tester, find.byTooltip('Настройки'));
    await tap(tester, find.text('Приложение'));
    await tap(tester, find.text('Обновлять автоматически'));
    expect(phone.state!['autoUpdate'], isFalse);
  });

  testWidgets('the hub hears about silent servers until the person forbids it', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    final model = await open(tester, phone);
    expect(model.reports, isTrue);
    await tap(tester, find.byTooltip('Настройки'));
    await tap(tester, find.text('Хабы'));
    await tap(tester, find.text('Сообщать хабу, какие серверы не отвечают'));
    expect(phone.state!['reports'], isFalse);
    expect(phone.calls, isNot(contains('restart')));
    await resetSettings(model);
    phone.file = jsonEncode({'vpnHubSettings': 1}); // of an app that knows nothing about it
    expect(await takeSettings(model, phone.file!), isTrue);
    expect(model.reports, isFalse, reason: 'nobody has allowed it again');
  });

  testWidgets('a blocked city is marked where it is blocked', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([
          server('s1', 'Амстердам')..['blockedOn'] = ['mobile'],
          server('s2', 'Хельсинки')..['blockedOn'] = ['mobile', 'other'],
          server('s3', 'Варшава')..['blockedOn'] = <String>[],
        ]),
      },
    );
    final model = await open(tester, phone);
    await tap(tester, find.text('Авто'));
    expect(find.text('похоже, заблокирован на мобильном интернете'), findsOneWidget);
    expect(find.text('похоже, заблокирован'), findsOneWidget);
    phone.status = {
      'state': 'on', 'hub': 'a', //
      'core': {
        'health': 'ok',
        'chain': ['VPN', 'auto', 's2', 's2/xray'],
        'delays': {'s2/xray': 80, 's1/xray': 0},
      },
    };
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.text('похоже, заблокирован'), findsNothing, reason: 'it answers this very phone');
    expect(find.text('похоже, заблокирован на мобильном интернете'), findsOneWidget);
    await tap(tester, find.text('Порядок'));
    expect(find.text('Похоже, заблокирован, поэтому берётся последним'), findsOneWidget);
    onComputer = true;
    expect(model.profile(model.active)!.servers.map((s) => s.blocked), [null, 'everywhere', null]);
  });

  testWidgets('an iPhone does not offer what it cannot do', (tester) async {
    onIPhone = true;
    addTearDown(() => onIPhone = false);
    final both = server('s1', 'Амстердам')
      ..['connections'] = [
        {'proto': 'xray', 'state': 'ready'},
        {'proto': 'xray_xhttp', 'state': 'ready'},
      ];
    final big = server('s2', 'Осло')
      ..['connections'] = [
        {'proto': 'xray_xhttp', 'state': 'ready'},
      ];
    final phone = Phone(
      {
        'hubs': [
          {...hub('a', 'Дом'), 'through': 'auto'},
        ],
        'active': 'a',
        'onlyApps': true,
        'vpnApps': ['org.example'],
      },
      {
        'a': profile([both, big]),
      },
    );
    final model = await open(tester, phone);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Защита'));
    expect(find.text('Держать VPN включённым'), findsNothing);
    expect(find.text('VPN остаётся включённым'), findsOneWidget);
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tap(tester, find.text('Приложение'));
    expect(find.text('Обновлять автоматически', skipOffstage: false), findsNothing);
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tap(tester, find.text('Что куда идёт'));
    expect(find.text('Приложения'), findsNothing);
    expect(
      // the settings under it can have "Удалить приложение" when the tests run on a Mac
      find.descendant(of: find.byType(RoutesScreen), matching: find.textContaining('приложение', skipOffstage: false)),
      findsNothing,
    );
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tap(tester, find.text('Подключение'));
    await tap(tester, find.text('Способ подключения'));
    await tap(tester, find.text('Амстердам'));
    expect(find.text('На iPhone пока не работает'), findsOneWidget); // one way of two
    navigator.currentState!.popUntil((r) => r.isFirst);
    await tester.pumpAndSettle();
    await tap(tester, find.byIcon(Icons.location_on_rounded));
    expect(find.text('Через другой сервер'), findsNothing);
    expect(find.text('На iPhone пока не работает'), findsOneWidget); // the server that has nothing else
    expect(find.text('Только Амстердам'), findsOneWidget); // and the automatic choice does not promise it
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => PreparingScreen(model.hubs.first)));
    await tester.pumpAndSettle();
    expect(find.text('Серверы готовы'), findsOneWidget);
    expect(find.text('Готово 1 из 2'), findsOneWidget);
  });

  testWidgets('the report explains the trouble and keeps secrets', (tester) async {
    final phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
        'sites': ['secret-site.example'],
        'apps': ['secret.app'],
        'dns': 'https://secret-dns.example/dns-query',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    await open(tester, phone);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Помощь'));
    await tap(tester, find.text('Проверить соединение'));
    await tap(tester, find.text('Сохранить отчёт'));
    await tap(tester, find.text('Сохранить'));
    final text = phone.saved!;
    expect(text, contains('Амстердам, Xray Reality: down')); // the name instead of the id
    expect(text, contains('does not work: connect'));
    expect(text, contains('1 past the VPN'));
    for (final secret in ['secret', 't-a', 'a.example']) {
      expect(text, isNot(contains(secret)));
    }
  });

  testWidgets('a link reaches an app that is already open', (tester) async {
    await open(tester, Phone(null, {}));
    await tester.pump(const Duration(seconds: 1));
    expect(tester.binding.hasScheduledFrame, isFalse);
    await tester.binding.defaultBinaryMessenger.handlePlatformMessage(
      'vpnhub',
      const StandardMethodCodec().encodeMethodCall(
        const MethodCall('link', 'vpnhub://pair?url=https%3A%2F%2Fhub.example&code=ABCD2345'),
      ),
      (_) {},
    );
    expect(tester.binding.hasScheduledFrame, isTrue);
    for (var i = 0; i < 4; i++) {
      await tester.pump(const Duration(milliseconds: 300));
    }
    expect(find.byType(ConfirmScreen), findsOneWidget);
  });

  Future<void> link(WidgetTester tester, String text) async {
    await tester.binding.defaultBinaryMessenger.handlePlatformMessage(
      'vpnhub',
      const StandardMethodCodec().encodeMethodCall(MethodCall('link', text)),
      (_) {},
    );
    for (var i = 0; i < 4; i++) {
      await tester.pump(const Duration(milliseconds: 300));
    }
  }

  Future<Object?> fromAndroid(WidgetTester tester, String method, Object arguments) async {
    const codec = StandardMethodCodec();
    Object? answer;
    await tester.binding.defaultBinaryMessenger.handlePlatformMessage(
      'vpnhub',
      codec.encodeMethodCall(MethodCall(method, arguments)),
      (data) => answer = codec.decodeEnvelope(data!),
    );
    for (var i = 0; i < 12; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    return answer;
  }

  Phone twoHubs() => Phone(
    {
      'hubs': [hub('a', 'Дом'), hub('b', 'Дача')],
      'active': 'a',
    },
    {
      'a': profile([server('s1', 'Амстердам'), server('s2', 'Хельсинки')]),
      'b': profile([server('s3', 'Осло')]),
    },
  );

  testWidgets('a city from the widget is the same choice as in the app', (tester) async {
    final phone = twoHubs();
    final model = await open(tester, phone);
    // the VPN was turned on by the widget while the app was behind other apps
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    phone.status = {'state': 'on', 'health': 'ok'};
    expect(await fromAndroid(tester, 'city', {'hub': 'a', 'city': 's2'}), true);
    expect((phone.state!['hubs'] as List).first['server'], 's2');
    expect(phone.calls, contains('restart'));

    phone.calls.clear();
    phone.status = {'state': 'off'};
    expect(await fromAndroid(tester, 'city', {'hub': 'b', 'city': ''}), true);
    expect(model.activeId, 'b');
    expect(phone.state!['active'], 'b');
    expect(phone.calls, isNot(contains('restart')));

    // Android stores the choice itself then
    expect(await fromAndroid(tester, 'city', {'hub': 'gone', 'city': ''}), false);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
  });

  testWidgets('a long press on the icon opens a screen and changes nothing', (tester) async {
    final phone = twoHubs()..screen = 'cities';
    await open(tester, phone);
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(find.byType(ServersScreen), findsOneWidget);
    await fromAndroid(tester, 'open', 'direct');
    expect(find.byType(RoutesScreen), findsOneWidget);
    expect(find.byType(ServersScreen, skipOffstage: false), findsNothing);
    await fromAndroid(tester, 'open', 'something else');
    expect(find.byType(RoutesScreen), findsOneWidget);
    for (final change in ['save', 'start', 'stop', 'restart']) {
      expect(phone.calls, isNot(contains(change)));
    }
  });

  testWidgets('before the start a long press leads to it', (tester) async {
    await open(tester, Phone(null, {})..screen = 'cities');
    await tester.pump(const Duration(milliseconds: 500));
    expect(find.text('С чего начнём?'), findsOneWidget);
  });

  testWidgets('a new iPhone starts with connecting a hub', (tester) async {
    onIPhone = true;
    await open(tester, Phone(null, {}));
    expect(find.text('Подключите хаб'), findsOneWidget);
    expect(find.text('Сканировать код'), findsOneWidget);
    expect(find.text('Ввести адрес хаба'), findsOneWidget);
    expect(find.textContaining('ключ или подписку'), findsNothing);
  });

  testWidgets('a widget is offered in the settings', (tester) async {
    final phone = twoHubs();
    await open(tester, phone);
    await tap(tester, find.byIcon(Icons.tune_rounded));
    await tap(tester, find.text('Приложение'));
    await tap(tester, find.text('Виджет на экран телефона'));
    await tap(tester, find.text('Большой: кнопка и список городов'));
    expect(phone.widget, 'large');
    expect(find.textContaining('Добавьте его сами'), findsNothing);
    phone.canAddWidget = false;
    await tap(tester, find.text('Виджет на экран телефона'));
    await tap(tester, find.text('Маленький: кнопка и город'));
    expect(find.textContaining('Добавьте его сами'), findsOneWidget);
  });

  testWidgets('the search finds a setting by its name and by other words, and it works right there', (tester) async {
    final phone = twoHubs();
    final model = await open(tester, phone);
    await tap(tester, find.byTooltip('Настройки'));
    Future<List<String>> search(String text) async {
      await tester.enterText(find.byType(TextField), text);
      await tester.pump();
      return [for (final row in tester.widgetList<RowTile>(find.byType(RowTile))) row.title];
    }

    expect(await search('банки'), containsAll(['Что куда идёт', 'Приложения']));
    expect(await search('тонкая настройка'), contains('Размер пакета'), reason: 'the name it had before');
    expect((await search('dark')).first, 'Тема');
    expect(await search('РЕКЛАМУ'), contains('Блокировать рекламу'));
    await tap(tester, find.text('Блокировать рекламу'));
    expect(phone.state!['noAds'], isTrue);
    expect(model.noAds, isTrue);
    expect(await search('zzz'), isEmpty);
    expect(find.textContaining('Ничего не нашлось'), findsOneWidget);
    await tap(tester, find.byTooltip('Стереть'));
    expect(find.text('Что куда идёт'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('what a setting does is told on demand', (tester) async {
    await open(tester, twoHubs());
    navigator.currentState!.push(MaterialPageRoute<void>(builder: (_) => const PartScreen(Part.connection)));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    final about = find.textContaining('Принтер, телевизор');
    expect(about, findsNothing);
    final button = find.descendant(
      of: find.widgetWithText(RowTile, 'Доступ к домашней сети'),
      matching: find.byTooltip('Что это'),
    );
    expect(
      tester.getSemantics(find.text('Доступ к домашней сети')).hint,
      contains('Принтер'),
      reason: 'a screen reader needs no button',
    );
    await tap(tester, button);
    expect(about, findsOneWidget);
    await tap(tester, button);
    expect(about, findsNothing);
  });

  testWidgets('a link from the browser that nobody waits for connects nothing', (tester) async {
    await open(tester, Phone(null, {}));
    await link(tester, 'vpnhub://signin?url=https%3A%2F%2Fevil.example&code=abc');
    expect(find.byType(ConfirmScreen), findsNothing);
    expect(find.textContaining('Этот вход уже не действует'), findsOneWidget);
  });
}
