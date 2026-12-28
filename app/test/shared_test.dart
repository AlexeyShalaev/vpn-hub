import 'dart:async';
import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/needs.dart';
import 'package:vpnhub/transfer.dart';

import 'app_test.dart' show hub;
import 'needs_test.dart' show Net, open, settle, tap;

/// Keeps the common choice as services/route_choices.py does.
class Keeper {
  bool on = true, old = false, silent = false;
  int revision = 0;
  final lines = <String, (String?, int)>{}; // the way and the moment
  final asked = <String>[];
  final heard = <Map<String, dynamic>>[];

  static int get now => DateTime.now().millisecondsSinceEpoch ~/ 1000;

  void chooses(String id, String? way, {int ago = 0}) {
    lines[id] = (way, now - ago);
    revision++;
  }

  Map<String, String> get ways => {
    for (final MapEntry(:key, :value) in lines.entries)
      if (value.$1 != null) key: value.$1!,
  };

  /// The answer to a request of [Native.web].
  Map<String, Object> answer(Object? args) {
    final request = args! as Map<Object?, Object?>, url = request['url']! as String;
    if (!url.endsWith('/api/v1/client/rules')) return {'code': 200, 'body': '{"app": "vpn-hub"}'};
    asked.add('${request['method']} ${Uri.parse(url).host}');
    if (silent) return {'code': 502, 'body': ''};
    if (old) return {'code': 404, 'body': '{"detail": "Not Found"}'};
    if (request['method'] == 'PUT') {
      final body = jsonDecode(request['body']! as String) as Map<String, dynamic>, before = '$ways$on';
      if (body['on'] is bool) on = body['on'] as bool;
      if (!on) lines.clear();
      for (final i in on ? (body['items'] as List).cast<Map<String, dynamic>>() : const <Map<String, dynamic>>[]) {
        heard.add(i);
        final at = now - (i['ago'] as num).round(), id = i['id'] as String;
        if (!lines.containsKey(id) || at >= lines[id]!.$2) lines[id] = (i['way'] as String?, at);
      }
      if (revision == 0 || '$ways$on' != before) revision++;
    }
    return {
      'code': 200,
      'body': jsonEncode({
        'on': on,
        'revision': revision,
        'items': [
          for (final MapEntry(:key, :value) in lines.entries)
            if (value.$1 != null) {'id': key, 'way': value.$1, 'ago': now - value.$2},
        ],
      }),
    };
  }
}

void main() {
  late Keeper keeper, second; // of the hub "b"
  final usual = Native.service;
  setUp(() {
    onIPhone = false;
    onComputer = true; // its requests go through the channel, and a test can answer them
    Native.service =
        (method, args) async => // not the service of the computer that runs the test
        method == 'web'
        ? ('${(args! as Map)['url']}'.contains('//b.') ? second : keeper).answer(args)
        : await const MethodChannel('vpnhub').invokeMethod(method, args);
    keeper = Keeper();
    second = Keeper();
  });
  tearDown(() {
    onComputer = false;
    Native.service = usual;
  });

  Net device(Map<String, Object> more) => Net(more: more);
  Map<String, dynamic> saved(Net net) => net.phone.state!['shared'] as Map<String, dynamic>;

  testWidgets('a choice goes to the hub, and what the others have chosen comes', (tester) async {
    keeper.chooses('youtube', 'vpn');
    final net = device({});
    final model = await open(tester);
    expect(model.needs, {'youtube': Need.vpn});

    await model.need('steam', Need.auto);
    await settle(tester);
    expect(keeper.ways, {'youtube': 'vpn', 'steam': 'auto'});
    expect(model.shared.unsent, isEmpty);

    keeper
      ..chooses('steam', 'direct')
      ..chooses('youtube', null);
    net.phone.calls.clear();
    await model.shareChoice();
    expect(model.needs, {'steam': Need.direct});
    expect(net.phone.state!['services'], {'steam': 'direct'});
    expect(net.phone.calls, contains('guard'), reason: 'a running VPN takes it at once');
    expect(net.phone.calls, isNot(contains('restart')));

    net.phone.calls.clear();
    await model.shareChoice();
    expect(net.phone.calls, isNot(contains('save')), reason: 'no news, nothing to write');

    await model.need('steam', null);
    await settle(tester);
    expect(keeper.ways, isEmpty);
  });

  testWidgets('a second thought in the same second is not lost', (tester) async {
    device({});
    final model = await open(tester);
    final usual = Native.service;
    var second = true;
    Native.service = (method, args) async {
      final answer = await usual(method, args);
      if (method == 'web' && (args! as Map)['method'] == 'PUT' && second) {
        second = false;
        unawaited(model.need('steam', Need.auto)); // while the hub is still answering about the first one
      }
      return answer;
    };
    await model.need('steam', Need.direct);
    await settle(tester);
    expect((model.needs['steam'], keeper.ways['steam']), (Need.auto, 'auto'));
  });

  testWidgets('without the hub the choice works here and is sent later', (tester) async {
    keeper.silent = true;
    final net = device({});
    final model = await open(tester);
    await model.need('steam', Need.direct);
    await settle(tester);
    expect(model.needs, {'steam': Need.direct});
    expect(model.sharedTrouble, 'answer');
    expect(saved(net)['unsent'], ['steam']);

    keeper
      ..silent = false
      ..chooses('youtube', 'direct');
    await model.shareChoice();
    expect(keeper.ways, {'steam': 'direct', 'youtube': 'direct'});
    expect(model.needs, {'steam': Need.direct, 'youtube': Need.direct});
    expect(model.sharedTrouble, isEmpty);
  });

  testWidgets('what was chosen last wins, also when a device was away', (tester) async {
    device({
      'services': {'steam': 'vpn', 'zoom.example': 'direct'},
      'shared': {
        'hub': 'a',
        'revision': 3,
        'at': {'steam': Keeper.now - 9000, 'zoom.example': Keeper.now - 10},
        'unsent': ['steam', 'zoom.example'],
      },
    });
    keeper
      ..revision = 7
      ..chooses('steam', 'direct', ago: 60)
      ..chooses('zoom.example', 'vpn', ago: 60);
    final model = await open(tester);
    expect(model.needs, {'steam': Need.direct, 'zoom.example': Need.direct});
    expect(keeper.ways, {'steam': 'direct', 'zoom.example': 'direct'});
  });

  testWidgets('a hub that has lost everything gets it back', (tester) async {
    device({
      'services': {'steam': 'vpn'},
      'shared': {
        'hub': 'a',
        'revision': 9,
        'at': {'steam': 1000},
      },
    });
    final model = await open(tester);
    expect(model.needs, {'steam': Need.vpn});
    expect(keeper.ways, {'steam': 'vpn'});
  });

  testWidgets('a way that only this device has', (tester) async {
    keeper.chooses('steam', 'vpn');
    device({'usage': true});
    final model = await open(tester, const ServiceScreen('steam', 'Steam'));
    await tap(tester, find.text('Только на этом устройстве'));
    await tap(tester, find.text('Напрямую'));
    expect((model.needs['steam'], keeper.ways['steam']), (Need.direct, 'vpn'));
    keeper.chooses('steam', 'auto');
    await model.shareChoice();
    expect(model.needs['steam'], Need.direct);

    await tap(tester, find.text('Только на этом устройстве'));
    expect(keeper.ways['steam'], 'direct', reason: 'the others take the way of this device');
  });

  testWidgets('switched off, the hub forgets it and hears nothing more', (tester) async {
    final net = device({
      'usage': true,
      'services': {'steam': 'direct'},
    });
    final model = await open(tester, const CountingScreen());
    expect(keeper.ways, {'steam': 'direct'});
    expect(find.text('Что хранит хаб «Дом»'), findsOneWidget);
    await tap(tester, find.text('Один выбор на всех устройствах'));
    await tap(tester, find.text('Выключить'));
    expect(keeper.on, isFalse);
    expect(keeper.lines, isEmpty);
    expect(model.needs, {'steam': Need.direct});
    expect(find.text('Что хранит хаб «Дом»'), findsNothing);

    await model.need('youtube', Need.vpn);
    await settle(tester);
    expect(keeper.lines, isEmpty);
    expect(saved(net)['on'], isFalse);

    await tap(tester, find.text('Один выбор на всех устройствах'));
    expect(keeper.ways, {'steam': 'direct', 'youtube': 'vpn'}, reason: 'everything goes there again');
  });

  testWidgets('another device has switched it off, and then on', (tester) async {
    device({
      'services': {'steam': 'direct'},
    });
    final model = await open(tester);
    keeper
      ..on = false
      ..revision += 1
      ..lines.clear();
    await model.shareChoice();
    expect((model.shared.on, model.needs.length), (false, 1), reason: 'the copy of this device stays');

    keeper
      ..on = true
      ..chooses('youtube', 'vpn');
    await model.shareChoice();
    expect(model.needs, {'steam': Need.direct, 'youtube': Need.vpn});
    expect(keeper.ways, {'steam': 'direct', 'youtube': 'vpn'});
  });

  testWidgets('switched off, it does not start by itself at another hub', (tester) async {
    device({
      'hubs': [hub('b', 'Дача')],
      'active': 'b',
      'services': {'steam': 'direct'},
      'shared': {'hub': 'a', 'revision': 4, 'on': false},
    });
    final model = await open(tester);
    await model.shareChoice();
    expect(second.asked, isEmpty);
    expect(await model.switchCommon(on: true), isTrue);
    expect(second.ways, {'steam': 'direct'});
  });

  testWidgets('a hub that is too old, and one that does not answer, are named', (tester) async {
    keeper.old = true;
    device({'usage': true});
    final model = await open(tester, const CountingScreen());
    expect(find.textContaining('нужна версия поновее'), findsOneWidget);
    expect(find.textContaining('Что хранит хаб'), findsNothing);

    keeper
      ..old = false
      ..silent = true;
    await tap(tester, find.text('Один выбор на всех устройствах'));
    await tap(tester, find.text('Выключить'));
    expect(find.textContaining('ничего не изменилось'), findsOneWidget);
    expect(model.shared.on, isTrue);
    expect(find.textContaining('Хаб сейчас не отвечает'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('another hub keeps it from now on', (tester) async {
    device({
      'hubs': [hub('a', 'Дом'), hub('b', 'Дача')],
      'services': {'steam': 'direct'},
    });
    final model = await open(tester, const CountingScreen());
    expect(model.sharedHub!.id, 'a');
    expect(keeper.ways, {'steam': 'direct'});
    await tap(tester, find.text('Где хранить'));
    await tap(tester, find.text('Дача'));
    await tap(tester, find.text('Перенести'));
    expect((model.sharedHub!.id, model.shared.hub, model.shared.on), ('b', 'b', true));
    expect(second.ways, {'steam': 'direct'});
    expect((keeper.on, keeper.lines.length), (false, 0), reason: 'the first one forgets it');
  });

  testWidgets('the older lists join the common choice', (tester) async {
    final net = device({
      'sites': ['shop.example', '192.0.2.0/24', 'both.example'],
      'inside': ['bank.example'],
      'services': {'both.example': 'auto'},
    });
    final model = await open(tester, const CountingScreen());
    await tap(tester, find.text('Перенести прежние списки'));
    await tap(tester, find.text('Перенести'));
    expect(model.sites, ['192.0.2.0/24', 'both.example']);
    expect(model.inside, isEmpty);
    expect(keeper.ways, {'both.example': 'auto', 'shop.example': 'direct', 'bank.example': 'vpn'});
    expect(net.phone.state!['services'], keeper.ways);
    expect(find.text('Перенести прежние списки'), findsNothing);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('the file with the settings does not have it, and a file changes it for all', (tester) async {
    keeper.chooses('steam', 'vpn', ago: 100);
    device({});
    final model = await open(tester);
    final file = jsonDecode(settingsFile(model)) as Map<String, dynamic>;
    expect(file.keys, isNot(contains('shared')));
    expect(file['services'], {'steam': 'vpn'});

    file['services'] = {'youtube': 'direct'};
    expect(await takeSettings(model, jsonEncode(file)), isTrue);
    await model.shareChoice();
    expect(keeper.ways, {'youtube': 'direct'});

    await resetSettings(model);
    expect(model.needs, isEmpty);
    await model.shareChoice();
    expect(model.needs, {'youtube': Need.direct}, reason: 'it belongs to all devices');
    await tester.pump(const Duration(seconds: 2));
  });
}
