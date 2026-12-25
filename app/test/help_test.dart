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
import 'package:vpnhub/ui.dart';

import 'app_test.dart' show Phone, hub, profile, server;

/// "Help me": what the app concludes, exactly what it sends, and what it does with an answer. The hub is a table of
/// answers here: a computer sends its requests through the service, and that is easy to replace.
void main() {
  final usual = Native.service;
  WidgetController.hitTestWarningShouldBeFatal = true;
  setUp(() {
    chosenLanguage = 'ru';
    onComputer = true;
    onIPhone = false;
  });
  tearDown(() {
    onComputer = false;
    Native.service = usual;
  });

  Map<String, dynamic> on({String health = 'ok', Map<String, Object> more = const {}}) => {
    'state': 'on', 'hub': 'a', //
    'core': {
      'health': health,
      'chain': ['VPN', 's1/xray'],
      'delays': <String, int>{},
      ...more,
    },
  };

  /// A person with two cities. [answers] are the connections that work, [help] is what the hub says about a request.
  Phone person({
    Set<String> answers = const {'s1/xray', 's1/outline', 's2/xray', 's2/outline'},
    Set<String> frozen = const {},
    bool hubAnswers = true,
    Map<String, Object> chosen = const {},
    List<Map<String, dynamic>>? servers,
    Map<String, dynamic>? help = const {'request': null},
  }) {
    final known = profile(servers ?? [server('s1', 'Амстердам'), server('s2', 'Франкфурт')]);
    if (help != null) (known['profile'] as Map)['help'] = help;
    final phone = Phone(
      {
        'hubs': [
          {...hub('a', 'Дом'), ...chosen},
        ],
        'active': 'a',
        'sites': ['secret-site.example'],
        'dns': 'https://secret-dns.example/dns-query',
      },
      {'a': known},
    )..status = on();
    phone.answers['web'] = (request) => switch ((request! as Map)['method']) {
      _ when !hubAnswers => throw PlatformException(code: 'failed', message: 'no answer'),
      'POST' => <String, dynamic>{
        'code': 200,
        'body': jsonEncode({
          'request': {'at': 1766000000.5, 'kind': 'nothing', 'text': 'помогите', 'answer': null, 'closed': false},
        }),
      },
      _ => <String, dynamic>{'code': 200, 'body': '{"app": "vpn-hub"}'},
    };
    // a real service answers with JSON, which has other types than a channel
    Native.service = (method, args) async =>
        method == 'web' ? phone.answers['web']!(args) : await const MethodChannel('vpnhub').invokeMethod(method, args);
    phone.probe = (name) =>
        answers.contains(name) ? {'ms': 40} : {'error': frozen.contains(name) ? 'frozen' : 'connect'};
    return phone;
  }

  Future<(AppModel, ConnectionCheck)> look(Phone phone) async {
    final model = AppModel(), check = ConnectionCheck();
    await model.load();
    chosenLanguage = 'ru';
    await check.run(model);
    return (model, check);
  }

  const nobody = <String>{};

  test('every conclusion, and the button that goes with it', () async {
    Future<void> expects(Phone phone, Trouble trouble, Repair repair, String word) async {
      final (model, check) = await look(phone);
      final found = findTrouble(model, check);
      expect((found.trouble, found.repair), (trouble, repair), reason: found.title);
      expect('${found.title} ${found.text} ${found.button}', contains(word));
      expect(found.button.isEmpty, repair == Repair.none);
    }

    await expects(person(), Trouble.fine, Repair.cities, 'VPN работает');
    await expects(person()..status = {'state': 'off'}, Trouble.off, Repair.turnOn, 'Включить VPN');
    await expects(person()..status = {'state': 'off', 'lock': 'closed'}, Trouble.closed, Repair.turnOn, 'закрыт');
    await expects(person()..status = {'state': 'off', 'error': 'no_service'}, Trouble.service, Repair.none, 'Служба');
    await expects(person()..status = {'state': 'off', 'error': 'no_hub'}, Trouble.revoked, Repair.hubs, 'отключён');
    await expects(
      person()..status = on(health: 'down', more: {'beside': 'theirs'}),
      Trouble.otherVpn,
      Repair.again,
      'другой VPN',
    );
    await expects(person()..status = on(health: 'down', more: {'listed': true}), Trouble.listed, Repair.again, 'Wi-Fi');
    await expects(person()..status = on(health: 'down'), Trouble.stuck, Repair.reconnect, 'заново');
    await expects(person(answers: nobody), Trouble.silent, Repair.again, 'другую сеть');
    await expects(person(answers: nobody, hubAnswers: false), Trouble.offline, Repair.again, 'нет интернета');
    await expects(
      person(answers: nobody, frozen: {'s1/xray'}, hubAnswers: false),
      Trouble.frozen,
      Repair.again,
      'останавливает',
    );
    await expects(
      person(answers: {'s2/xray'}, chosen: {'server': 's1'}),
      Trouble.city,
      Repair.city,
      'Перейти: Франкфурт',
    );
    await expects(
      person(
        answers: {'s1/outline'},
        chosen: {
          'server': 's1',
          'protocols': {'s1': 'xray'},
        },
      ),
      Trouble.way,
      Repair.way,
      'иначе',
    );
    await expects(
      person(chosen: {'server': 's2', 'through': 's1'})..status = on(health: 'down', more: {'entryDown': true}),
      Trouble.entry,
      Repair.straight,
      'прямо',
    );

    final paused = server('s1', 'Амстердам', state: 'paused'), over = server('s1', 'Амстердам', state: 'suspended');
    await expects(person(servers: [paused]), Trouble.paused, Repair.none, 'на паузе');
    await expects(person(servers: [over]), Trouble.limit, Repair.none, 'Трафик');
    await expects(
      person(servers: [over, server('s2', 'Осло')], chosen: {'server': 's1'}),
      Trouble.limit,
      Repair.auto,
      'автоматически',
    );
    await expects(person(servers: []), Trouble.access, Repair.none, 'ни одного города');
    await expects(
      person(
        servers: [server('s1', 'Осло', state: 'unavailable', reason: 'config_limit')],
      ),
      Trouble.access,
      Repair.none,
      'мест',
    );
  });

  test('a new version is offered when nothing else is wrong or nothing helps', () async {
    for (final (answers, trouble) in [
      (const {'s1/xray'}, Trouble.update),
      (nobody, Trouble.silent),
    ]) {
      final (model, check) = await look(person(answers: answers));
      model.update = (version: '9.0.0', page: '');
      final found = findTrouble(model, check);
      expect((found.trouble, found.repair), (trouble, Repair.update));
    }
  });

  test('the repair changes only what is wrong', () async {
    final (model, check) = await look(
      person(
        answers: {'s2/outline'},
        chosen: {
          'server': 's1',
          'protocols': {'s1': 'xray', 's2': 'xray'},
        },
      ),
    );
    await repair(model, findTrouble(model, check), check);
    expect(model.active!.server, 's2');
    expect(model.active!.protocols, {'s1': 'xray'});
    expect(check.usable(model), isTrue);
  });

  test('a protocol that was turned off comes back when nothing else answers', () async {
    final (model, check) = await look(
      person(
        answers: {'s1/outline'},
        chosen: {
          'server': 's1',
          'protocolSkipped': {
            's1': ['outline'],
            's2': ['outline'],
          },
        },
      ),
    );
    expect(check.usable(model), isFalse);
    final found = findTrouble(model, check);
    expect((found.trouble, found.repair), (Trouble.way, Repair.way));
    await repair(model, found, check);
    expect(model.active!.protocolSkipped, {
      's1': isEmpty,
      's2': {'outline'},
    });
    expect(check.usable(model), isTrue);
  });

  test('a city that the owner has taken away after the check does not count', () async {
    final phone = person(answers: {'s2/xray'}, chosen: {'server': 's1'});
    final (model, check) = await look(phone);
    expect(findTrouble(model, check).trouble, Trouble.city);
    phone.profiles['a']!['profile'] = {
      ...phone.profiles['a']!['profile'] as Map<String, dynamic>,
      'servers': [server('s1', 'Амстердам')],
    };
    await model.refresh(model.active!);
    expect(findTrouble(model, check).trouble, Trouble.silent);
    expect((helpFacts(model, check)['servers']! as Map).keys, ['s1']);
  });

  test('exactly what is sent, and the same in words', () async {
    final (model, check) = await look(person(answers: {'s2/xray'}, frozen: {'s1/outline'}, chosen: {'server': 's1'}));
    final facts = helpFacts(model, check);
    expect(facts, {
      'found': 'city',
      'vpn': 'on',
      'city': 's1',
      'servers': {
        's1': {'xray': 'silent', 'outline': 'frozen'},
        's2': {'xray': 'ok', 'outline': 'silent'},
      },
    });
    expect(helpLetter(model, facts, 'nothing', 'второй день'), '''
Помогите мне с VPN Hub
Ничего не открывается. второй день

Телефон мамы, Android 16, приложение 0.1.0
VPN включён, выбран город Амстердам
Приложение думает: выбранный город не отвечает
Амстердам: Xray Reality не отвечает, Outline замирает
Франкфурт: Xray Reality отвечает, Outline не отвечает''');

    model
      ..update = (version: '9.0.0', page: 'https://secret.example')
      ..status = Status({'state': 'off', 'error': 'permission'});
    final other = helpFacts(model, check);
    expect(other, {...facts, 'found': 'other_vpn', 'vpn': 'off', 'update': '9.0.0'});
    for (final language in ['ru', 'en']) {
      chosenLanguage = language;
      final all = '${jsonEncode(other)} ${helpLetter(model, other, '', '')}';
      for (final secret in ['secret', 't-a', 'a.example', 'https']) {
        expect(all, isNot(contains(secret)));
      }
    }
  });

  test('a city from an own file is not named', () async {
    final phone = person(chosen: {'server': 'my-file'});
    final (model, check) = await look(phone);
    final facts = helpFacts(model, check);
    expect(facts['city'], 'own');
    expect(jsonEncode(facts), isNot(contains('my-file')));
  });

  test('the names of the conclusions are those of the hub', () {
    expect({for (final t in Trouble.values) t.code}, hasLength(Trouble.values.length));
    chosenLanguage = 'en';
    for (final t in Trouble.values) {
      expect(t.code, matches(RegExp(r'^[a-z_]+$')));
    }
  });

  test('an answer of a newer hub does not break the profile', () {
    for (final Object? odd in [
      'text',
      {'at': 'yesterday'},
      {
        'at': 1,
        'answer': {'at': 2, 'text': 'x', 'do': 'dance'},
      },
    ]) {
      final p = Profile.fromJson({
        'profile': {
          'help': {'request': odd},
          'servers': <Object>[],
        },
      });
      expect((p.takesHelp, p.request), (true, null));
    }
    expect(
      Profile.fromJson(const {
        'profile': {'servers': <Object>[]},
      }).takesHelp,
      isFalse,
    );
  });

  // --- the screens ---

  Future<AppModel> open(WidgetTester tester, Phone phone) async {
    tester.view.physicalSize = const Size(390 * 3, 844 * 3);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(const SizedBox()); // what an earlier part of the test has left
    await tester.pumpWidget(VpnHubApp(model));
    await tester.pump(const Duration(milliseconds: 100));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    return model;
  }

  Future<void> tap(WidgetTester tester, Finder what) async {
    await tester.ensureVisible(what);
    await tester.pump();
    await tester.tap(what);
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Map<String, dynamic> answered(Map<String, Object?> offer, {bool closed = false}) => {
    'request': {
      'at': 1766000000.0, 'kind': 'nothing', 'text': '', 'closed': closed, //
      'answer': {'text': 'Возьми другой город', 'at': 1766000600.0, 'do': offer},
    },
  };

  testWidgets('from the trouble on the main screen to the request that is sent', (tester) async {
    final phone = person(answers: nobody)..status = on(health: 'down');
    final sent = <Map<String, Object?>>[];
    final hubOf = phone.answers['web']!;
    phone.answers['web'] = (request) {
      final asked = (request! as Map).cast<String, Object?>();
      if (asked['method'] != 'GET') sent.add(asked);
      return hubOf(request);
    };
    await open(tester, phone);
    await tap(tester, find.text('Помогите мне'));
    expect(find.text('Ни один город не отвечает'), findsOneWidget);
    await tap(tester, find.text('Написать владельцу'));
    await tap(tester, find.text('Ничего не открывается'));
    await tester.enterText(find.byType(TextField), 'помогите');
    await tester.pump();
    expect(find.text('Ничего не открывается. помогите'), findsOneWidget);
    expect(find.text('Амстердам: Xray Reality не отвечает, Outline не отвечает'), findsOneWidget);
    expect(sent, isEmpty); // nothing leaves the device before the button

    await tap(tester, find.text('Отправить'));
    expect(sent.single['url'], 'https://a.example/api/v1/client/help');
    expect(jsonDecode(sent.single['body']! as String), {
      'kind': 'nothing',
      'text': 'помогите',
      'seen': {
        'found': 'silent',
        'vpn': 'on',
        'city': '',
        'servers': {
          's1': {'xray': 'silent', 'outline': 'silent'},
          's2': {'xray': 'silent', 'outline': 'silent'},
        },
      },
    });
    expect(find.textContaining('Отправлено '), findsOneWidget);
    expect(find.text('Вы писали: Ничего не открывается. помогите'), findsOneWidget);
  });

  testWidgets('an answer with a button changes nothing until it is pressed', (tester) async {
    final phone = person(help: answered({'do': 'way', 'server': 's2', 'proto': 'outline'}));
    final model = await open(tester, phone);
    await tap(tester, find.text('Владелец ответил на вашу просьбу'));
    expect(find.text('Возьми другой город'), findsOneWidget);
    expect(model.active!.server, '');
    expect(model.active!.protocols, isEmpty);
    await tap(tester, find.text('Франкфурт через Outline'));
    expect(model.active!.server, 's2');
    expect(model.active!.protocols, {'s2': 'outline'});
    await tester.pump(const Duration(seconds: 4));
    await tester.pump(const Duration(seconds: 1));
    (phone.profiles['a']!['profile'] as Map)['help'] = {'request': null};
    await tap(tester, find.text('Всё работает, спасибо'));
    expect(model.asked, isNull);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('an offer that does not fit this device any more is only a text', (tester) async {
    for (final offer in [
      {'do': 'city', 'server': 'gone'},
      {'do': 'way', 'server': 's1', 'proto': 'awg'},
      {'do': 'dance'},
    ]) {
      final model = await open(tester, person(help: answered(offer)));
      expect(offerText(model, model.active!, model.profile(model.active)!.request!), isNull);
    }
  });

  testWidgets('an older hub, or none: the text goes by hand', (tester) async {
    String? copied;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.setData') copied = (call.arguments as Map)['text'] as String;
        return null;
      },
    );
    addTearDown(
      () => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform,
        null,
      ),
    );
    await open(tester, person(help: null)..status = on(health: 'down'));
    await tap(tester, find.text('Помогите мне'));
    await tap(tester, find.text('Написать владельцу'));
    expect(find.text('Отправить'), findsNothing);
    await tap(tester, find.text('Скопировать текст'));
    expect(copied, startsWith('Помогите мне с VPN Hub'));

    copied = null;
    await open(tester, person(hubAnswers: false)..status = on(health: 'down'));
    await tester.pump(const Duration(seconds: 1));
    await tap(tester, find.text('Помогите мне'));
    await tap(tester, find.text('Написать владельцу'));
    await tap(tester, find.text('Отправить'));
    expect(find.textContaining('Хаб сейчас не отвечает'), findsOneWidget);
    await tap(tester, find.text('Скопировать текст'));
    expect(copied, contains('VPN включён'));
  });

  testWidgets('a message tells about the answer once, and opens it', (tester) async {
    final phone = person(
      help: {
        'request': {'at': 1766000000.0, 'kind': '', 'text': '', 'closed': false, 'answer': null},
      },
    );
    await open(tester, phone);
    expect(phone.messages, isEmpty);
    (phone.profiles['a']!['profile'] as Map)['help'] = answered({'do': 'auto'});
    for (var i = 0; i < 62; i++) {
      await tester.pump(const Duration(seconds: 1)); // it asks once a minute while a request waits
    }
    expect(phone.messages.single['title'], 'Владелец ответил на вашу просьбу');
    expect(phone.messages.single['text'], 'Возьми другой город');
    for (var i = 0; i < 5; i++) {
      await tester.pump(const Duration(seconds: 1));
    }
    expect(phone.messages, hasLength(1));
  });

  testWidgets('nothing overflows on a small phone with large text', (tester) async {
    tester.platformDispatcher.textScaleFactorTestValue = 1.6;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    onComputer = false;
    for (final language in ['ru', 'en']) {
      for (final help in [
        null,
        {'request': null},
        answered({'do': 'city', 'server': 's2'}),
      ]) {
        await open(
          tester,
          person(answers: {'s2/xray'}, chosen: {'server': 's1'}, help: help)..status = on(health: 'down'),
        );
        navigator.currentState!.popUntil((route) => route.isFirst);
        tester.view.physicalSize = const Size(320 * 3, 568 * 3);
        chosenLanguage = language;
        await tester.pump(const Duration(seconds: 1));
        await tap(tester, find.widgetWithText(TextButton, helpText));
        expect(find.byType(BigButton), findsWidgets);
        await tester.pump(const Duration(seconds: 1));
      }
    }
  });
}
