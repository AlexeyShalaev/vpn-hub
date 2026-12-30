import 'dart:convert';

import 'i18n.dart';
import 'model.dart';
import 'native.dart';
import 'own.dart';
import 'transfer.dart';

/// Connections and settings go from one device of a person to another through the home network, see core/move. One of the two
/// shows a code. Keys travel only this way: the hub and the internet never see them.
const movePage = 'https://alexeyshalaev.github.io/vpn-hub/move/';

/// A code of another device: its name, and whether it gives or waits for something.
typedef MoveCall = ({String code, String name, bool gives});

/// Understands such a code and the link of the page. Null for anything else. The core looks at it closer.
MoveCall? parseMove(String text) {
  text = text.trim();
  final page = text.startsWith('$movePage#');
  if (!page && !text.startsWith('vpnhub://move?')) return null;
  try {
    final parts = Uri.splitQueryString(text.substring(text.indexOf(page ? '#' : '?') + 1));
    if ((parts['k'] ?? '').isEmpty || (parts['a'] ?? '').isEmpty) return null;
    final name = (parts['n'] ?? '').replaceAll(RegExp(r'\s+'), ' ').trim();
    return (
      code: text,
      name: name.isEmpty ? tr('Другое устройство', 'Another device') : name.substring(0, name.length.clamp(0, 40)),
      gives: parts['g'] == '1',
    );
  } on ArgumentError {
    return null;
  }
}

/// What goes over: the connections with their keys, the settings, or both.
class Parcel {
  Parcel(this.json);

  /// What this device can give. The addresses of the hubs are only a hint for a device without one: it signs in itself.
  Parcel.of(AppModel model, {required bool connections, required bool settings})
    : json = {
        'vpnHubParcel': 1,
        if (connections) ...{
          'own': [for (final o in model.own) o.toJson()],
          'subs': [for (final s in model.subs) s.toJson()],
        },
        if (settings) 'settings': jsonDecode(settingsFile(model)),
        'hubs': [
          for (final hub in model.hubs) {'name': hub.name, 'url': hub.url},
        ],
      };

  final Map<String, dynamic> json;

  List<Map<String, dynamic>> _list(String key) => [
    ...?(json[key] is List ? json[key] as List : null)?.whereType<Map<String, dynamic>>(),
  ];

  List<Own> get own => [for (final o in _list('own')) Own.fromJson(o)];
  int get subs => _list('subs').length;
  bool get hasConnections => own.isNotEmpty || subs > 0;
  Map<String, dynamic>? get settings =>
      json['settings'] is Map<String, dynamic> ? json['settings'] as Map<String, dynamic> : null;
  String? get hub => _list('hubs').map((h) => h['url']).whereType<String>().firstOrNull;
}

/// What has come of it, with the names of the connections.
typedef Taken = ({List<String> added, List<String> renewed, List<String> off, bool wireguard, bool settings});

/// Puts it to what is on this device. Nothing here goes away, but the settings take the place of the old ones.
Future<Taken> takeParcel(AppModel model, Parcel parcel, {required bool connections, required bool settings}) async {
  var added = <String>[], renewed = <String>[], off = <String>[], wireguard = false;
  if (connections && parcel.hasConnections) {
    final had = {for (final o in model.own) o.id};
    final all = await Native.ownMerge({
      'own': [for (final o in model.own) o.toJson()],
      'subs': [for (final s in model.subs) s.toJson()],
      'from': {'own': parcel.json['own'], 'subs': parcel.json['subs']},
    });
    List<Map<String, dynamic>> list(String key) => (all[key] as List).cast<Map<String, dynamic>>();
    final own = [for (final o in list('own')) Own.fromJson(o)], subs = [for (final s in list('subs')) Sub.fromJson(s)];
    final fresh = own.where((o) => !had.contains(o.id));
    added = (all['added'] as List).cast();
    renewed = (all['renewed'] as List).cast();
    off = (all['off'] as List).cast();
    wireguard = fresh.any((o) => !o.isLink);
    await model.change(reconnect: renewed.isNotEmpty || fresh.any((o) => o.on && !o.whole), () {
      model.own
        ..clear()
        ..addAll(own);
      model.subs
        ..clear()
        ..addAll(subs);
    });
  }
  final chosen = settings ? parcel.settings : null; // after the connections: an own way may lead to one of them
  final done = chosen != null && await takeSettings(model, jsonEncode(chosen));
  return (added: added, renewed: renewed, off: off, wireguard: wireguard, settings: done);
}
