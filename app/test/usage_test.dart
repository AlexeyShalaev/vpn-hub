import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';

import 'app_test.dart' show Phone, hub, profile, server;

/// What takes the traffic and what needs the VPN: core/usage.go, core/past.go and core/needs.go.
void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUp(() => onComputer = onIPhone = false);

  Phone phone([Map<String, Object> more = const {}]) => Phone(
    {
      'hubs': [hub('a', 'Дом')],
      'active': 'a',
      ...more,
    },
    {
      'a': profile([server('s1', 'Амстердам')]),
    },
  );

  test('nothing is counted until the person wants it', () async {
    final it = phone(), model = AppModel();
    await model.load();
    expect(model.usage, isFalse);
    await model.guard(() {
      model.usage = true;
      model.needs['youtube'] = Need.direct;
      model.needs['work.example'] = Need.vpn;
    });
    expect(it.state!['usage'], isTrue);
    expect(it.state!['services'], {'youtube': 'direct', 'work.example': 'vpn'});
    expect(it.calls, contains('guard'));
    expect(it.calls, isNot(contains('restart')));
  });

  test('a choice that only a newer app knows is the usual way', () async {
    phone({
      'usage': true,
      'services': {'steam': 'tomorrow', 'youtube': 'direct', 'x.example': 5},
    });
    final model = AppModel();
    await model.load();
    expect(model.usage, isTrue);
    expect(model.needs, {'youtube': Need.direct});
  });

  test('what was counted and what opens here', () async {
    final it = phone();
    it.answers['used'] = (days) => jsonEncode({
      'from': days == 30 ? '2026-12-01' : '',
      'items': [
        if (days == 30) {'id': 'youtube', 'kind': 'video', 'name': 'YouTube', 'vpn': 41, 'direct': 2},
      ],
    });
    it.answers['opensPast'] = (what) =>
        jsonEncode({'id': what, 'result': 'closed', 'why': 'frozen', 'bytes': 16000, 'at': '2026-12-28T20:00:00Z'});
    it.answers['openedPast'] = (_) => jsonEncode({
      'steam': {'result': 'opens', 'bytes': 48211, 'at': '2026-12-28T20:00:00+03:00'},
    });
    final month = await Native.used(30), empty = await Native.used(1);
    expect(month.from, DateTime(2026, 12));
    expect(month.items.single, (id: 'youtube', kind: 'video', name: 'YouTube', vpn: 41, direct: 2));
    expect(empty.from, isNull);
    expect(empty.items, isEmpty);
    final at = DateTime.utc(2026, 12, 28, 20);
    expect(await Native.opensPast('youtube'), (result: 'closed', why: 'frozen', at: at));
    expect((await Native.openedPast())['steam']!.result, 'opens');
  });
}
