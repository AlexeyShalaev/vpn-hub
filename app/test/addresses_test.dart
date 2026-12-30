import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/api.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/hubs.dart';

import 'app_test.dart' show Phone, hub, profile, server;

/// The hub at its other addresses, and what its owner says to everybody.
void main() {
  setUp(() {
    chosenLanguage = 'ru';
    onComputer = onIPhone = onTv = false;
  });

  tearDown(() => onComputer = false);

  const old = 'https://a.example', main = 'https://new.example';

  /// [at] has answered the last time, [addresses] are those that the hub has named.
  Phone person({
    String at = old,
    String asked = old,
    List<String> addresses = const [],
    Map<String, dynamic>? notice,
    String name = 'Дом',
    bool two = false,
  }) {
    Map<String, dynamic> known(Map<String, dynamic>? notice) {
      final usual = profile([server('s1', 'Амстердам')]);
      return {
        ...usual, 'address': at, 'url': asked, //
        'profile': <String, dynamic>{...usual['profile'] as Map, 'addresses': addresses, 'notice': notice},
      };
    }

    final phone = Phone(
      {
        'hubs': [hub('a', name), if (two) hub('b', 'Дача')],
        'active': 'a',
      },
      {'a': known(notice), if (two) 'b': known(null)..remove('address')},
    );
    Native.service = (method, args) async =>
        method == 'web' ? phone.answers['web']!(args) : await const MethodChannel('vpnhub').invokeMethod(method, args);
    return phone;
  }

  Future<AppModel> loaded(Phone phone) async {
    final model = AppModel();
    await model.load();
    await pumpEventQueue();
    chosenLanguage = 'ru';
    return model;
  }

  Map<String, dynamic> savedHub(Phone phone) => ((phone.state!['hubs'] as List).first as Map).cast();

  test('the hub has moved: the app follows it, and nobody signs in again', () async {
    final phone = person(at: main, addresses: [main, old], name: 'a.example');
    final model = await loaded(phone);
    expect((model.hubs.single.url, model.hubs.single.name), (main, 'new.example'));
    expect((savedHub(phone)['url'], savedHub(phone)['token']), (main, 't-a'));
  });

  test('a name that the person has given stays', () async {
    final model = await loaded(person(at: main, addresses: [main, old]));
    expect((model.hubs.single.url, model.hubs.single.name), (main, 'Дом'));
  });

  test('a spare address answers: the app talks to it, but the hub keeps its main one', () async {
    onComputer = true; // where the service asks the hub, and not this program
    const spare = 'https://spare.example';
    final phone = person(at: spare, addresses: [old, spare]);
    final urls = <String>[];
    phone.answers['web'] = (request) {
      urls.add((request! as Map)['url'] as String);
      return <String, dynamic>{'code': 200, 'body': '{}'};
    };
    final model = await loaded(phone);
    expect((model.hubs.single.url, model.hubs.single.at), (old, spare));
    await Api.closeHelp(model.hubs.single);
    expect(urls, ['$spare/api/v1/client/help']);
    expect(savedHub(phone)['url'], old);
  });

  test('an answer from before the person has typed another address moves nothing', () async {
    final model = await loaded(person(at: main, asked: 'https://older.example', addresses: [main]));
    expect((model.hubs.single.url, model.hubs.single.at), (old, old));
  });

  test('a hub that is already here is known by all its addresses', () async {
    final model = await loaded(person(addresses: [old, main]));
    await model.add(Hub(url: main, name: 'new.example', token: 'fresh'));
    expect([for (final h in model.hubs) (h.url, h.token, h.name)], [(main, 'fresh', 'Дом')]);
  });

  Future<void> show(WidgetTester tester, Widget child, AppModel model) async {
    tester.view.physicalSize = const Size(390 * 3, 844 * 3);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(child);
    await tester.pump(const Duration(milliseconds: 100));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
  }

  Future<void> wait(WidgetTester tester) async {
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  testWidgets('a new address by hand is taken only when this very hub is there', (tester) async {
    onComputer = true;
    final phone = person();
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    phone.answers['web'] = (request) {
      final asked = (request! as Map).cast<String, Object?>(), url = Uri.parse(asked['url']! as String);
      final token = (asked['headers']! as Map)['Authorization'];
      return switch ((url.host, url.path)) {
        (_, '/api/v1/client/info') => <String, dynamic>{'code': 200, 'body': '{"app": "vpn-hub"}'},
        ('new.example', '/api/v1/client/profile') when token == 'Bearer t-a' => <String, dynamic>{
          'code': 200,
          'body': '{"revision": "r", "servers": []}',
        },
        _ => <String, dynamic>{'code': 401, 'body': '{"code": "UNAUTHORIZED", "message": "Войдите заново"}'},
      };
    };
    await show(tester, VpnHubApp(model), model);
    tester
        .state<NavigatorState>(find.byType(Navigator).first)
        .push(MaterialPageRoute<void>(builder: (_) => const HubsScreen()));
    await wait(tester);
    await tester.tap(find.text('a.example'));
    await wait(tester);

    await tester.enterText(find.byType(TextField), 'other.example');
    await tester.tap(find.text('Сохранить'));
    await wait(tester);
    expect(find.textContaining('другой хаб'), findsOneWidget);
    expect(model.hubs.single.url, old);

    await tester.enterText(find.byType(TextField), 'new.example');
    await tester.tap(find.text('Сохранить'));
    await wait(tester);
    expect((model.hubs.single.url, savedHub(phone)['url'], model.hubs.single.token), (main, main, 't-a'));
    expect(phone.calls, contains('refresh'));
    expect(find.text('new.example'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5)); // the message at the bottom goes away
  });

  Map<String, dynamic> notice(String id, {int hours = 1}) {
    final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
    return {'id': id, 'text': 'Ночью серверы обновятся', 'at': now - 60, 'until': now + hours * 3600};
  }

  testWidgets('an announcement stays until the person closes it', (tester) async {
    final phone = person(notice: notice('n1'));
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await show(tester, VpnHubApp(model), model);
    expect(find.textContaining('Ночью серверы обновятся'), findsOneWidget);
    expect(find.textContaining('Владелец VPN'), findsOneWidget);

    await tester.tap(find.byTooltip('Понятно'));
    await wait(tester);
    expect(find.textContaining('Ночью серверы обновятся'), findsNothing);
    expect(savedHub(phone)['heard'], 'n1');

    (phone.profiles['a']!['profile'] as Map)['notice'] = notice('n2');
    await tester.runAsync(() => model.refresh(model.hubs.single));
    await wait(tester);
    expect(find.textContaining('Ночью серверы обновятся'), findsOneWidget, reason: 'the owner says something new');
  });

  testWidgets('with two hubs the announcement has the name of its hub', (tester) async {
    final model = AppModel();
    person(notice: notice('n1'), two: true);
    await model.load();
    chosenLanguage = 'ru';
    await show(tester, VpnHubApp(model), model);
    expect(find.textContaining('Дом\nНочью'), findsOneWidget);
  });

  test('one that is over, or that this version does not understand, is not shown', () async {
    final over = await loaded(person(notice: notice('n1', hours: -1)));
    final odd = await loaded(person(notice: {'id': 1}));
    for (final model in [over, odd]) {
      expect(model.profile(model.active)!.servers, hasLength(1));
    }
    expect(jsonEncode(over.toJson()), isNot(contains('heard')));
  });
}
