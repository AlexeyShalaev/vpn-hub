import 'native.dart';

/// The common choice of what goes past the VPN: one hub keeps it for all devices of the person, see
/// backend/src/vpnhub/services/route_choices.py. Here is what this device knows about it. Without a hub, or while it does
/// not answer, the choice on the device works as it is.

/// What the hub has answered.
typedef Common = ({bool on, int revision, Map<String, ({Need? way, int ago})> items});

Common commonOf(Map<String, dynamic> j) => (
  on: j['on'] != false,
  revision: j['revision'] as int,
  items: {
    for (final i in (j['items'] as List).cast<Map<String, dynamic>>())
      i['id'] as String: (way: Need.of(i['way']), ago: (i['ago'] as num).round()),
  },
);

class Shared {
  String home = ''; // the hub that the person has picked for it
  String hub = ''; // the hub that the numbers below are about
  int revision = 0;
  bool on = true;
  final at = <String, int>{}; // when a line was chosen, in seconds by the clock of this device
  final unsent = <String>{}; // lines that the hub has not heard of, the removed ones too
  final alone = <String>{}; // lines that stay on this device

  static int get now => DateTime.now().millisecondsSinceEpoch ~/ 1000;

  /// The person has chosen another way for [id], or none.
  void touch(String id) {
    final last = at[id] ?? 0;
    at[id] = now > last ? now : last + 1; // two changes in one second must differ, see [merge]
    unsent.add(id);
  }

  void take(Object? saved) {
    final j = saved is Map ? saved : const <String, dynamic>{};
    home = j['home'] as String? ?? '';
    hub = j['hub'] as String? ?? '';
    revision = j['revision'] as int? ?? 0;
    on = j['on'] != false;
    at
      ..clear()
      ..addAll({...?(j['at'] as Map?)?.cast<String, int>()});
    for (final (set, key) in [(unsent, 'unsent'), (alone, 'alone')]) {
      set
        ..clear()
        ..addAll({...?(j[key] as List?)?.cast<String>()});
    }
  }

  bool get isUsual => home.isEmpty && hub.isEmpty && on && at.isEmpty && unsent.isEmpty && alone.isEmpty;

  Map<String, dynamic> toJson() => {
    if (home.isNotEmpty) 'home': home,
    'hub': hub, 'revision': revision, 'on': on, //
    'at': at, 'unsent': [...unsent], 'alone': [...alone],
  };

  /// What the hub should hear now. Everything, when it knows nothing of this device yet, has lost what it knew, or the
  /// common choice has just been switched on, here with [start] or by another device.
  List<Map<String, Object?>> news(Map<String, Need> needs, String to, Common common, {bool start = false}) {
    final all = start || to != hub || common.revision < revision || common.on && !on;
    return [
      for (final id in {...unsent, if (all) ...needs.keys})
        if (!alone.contains(id)) {'id': id, 'way': needs[id]?.id, 'ago': (now - (at[id] ?? 0)).clamp(0, now)},
    ];
  }

  /// Takes the answer of the hub [from]. [sent] says when the lines it has heard of were chosen: a line that the person has
  /// changed since then stays, and goes next time.
  void merge(Map<String, Need> needs, String from, Common common, Map<String, int?> sent) {
    hub = from;
    revision = common.revision;
    on = common.on;
    if (!on) return;
    unsent.removeWhere((id) => sent.containsKey(id) && sent[id] == at[id]);
    bool mine(String id) => alone.contains(id) || unsent.contains(id);
    needs.removeWhere((id, _) => !mine(id) && !common.items.containsKey(id));
    for (final MapEntry(key: id, value: line) in common.items.entries) {
      if (mine(id)) continue;
      if (line.way case final way?) needs[id] = way; // a newer app may know other ways
      final then = now - line.ago;
      if (((at[id] ?? 0) - then).abs() > 5) at[id] = then; // the same moment is rounded in another way every time
    }
    at.removeWhere((id, _) => !needs.containsKey(id) && !unsent.contains(id));
  }
}
