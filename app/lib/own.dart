import 'dart:convert';
import 'dart:math';

import 'model.dart';
import 'native.dart';

/// A WireGuard file or a key of Xray of the person, see core/own.go. A file with a few networks works next to the servers of the hub, one
/// for the whole internet is a city. The keys are in [core] and stay on this device.
class Own {
  Own({
    required this.id,
    required this.name,
    required this.on,
    required this.networks,
    required this.names,
    required this.dns,
    required this.core,
  });

  Own.fromJson(Map<String, dynamic> j)
    : this(
        id: j['id'] as String? ?? '',
        name: j['name'] as String? ?? '',
        on: j['on'] == true,
        networks: [...?(j['networks'] as List?)?.cast<String>()],
        names: [...?(j['names'] as List?)?.cast<String>()],
        dns: [...?(j['dns'] as List?)?.cast<String>()],
        core: j['core'] as Map<String, dynamic>? ?? const {},
      );

  static const everything = '0.0.0.0/0';

  static String newId() {
    final random = Random.secure();
    return 'own-${List.generate(10, (_) => random.nextInt(36).toRadixString(36)).join()}';
  }

  String id, name;
  bool on;
  final List<String> networks, names, dns; // the names are the sites inside, the person changes them
  final Map<String, dynamic> core;

  /// How its connection is called in the core.
  String get proto => isLink ? 'vless' : 'wireguard';

  /// A key of Xray, vless://.
  bool get isLink => core['type'] == 'vless';

  bool get whole => networks.contains(everything);

  /// The networks that go through the file whatever the city is.
  List<String> get inner => [...networks.where((n) => n != everything)];

  Map<String, dynamic> toJson() => {
    'id': id, 'name': name, 'on': on, 'networks': networks, 'names': names, 'dns': dns, 'core': core, //
  };

  Server get city => Server({
    'id': id, 'name': name, 'state': 'ready', //
    'connections': [
      {'proto': proto, 'state': 'ready'},
    ],
  });
}

/// What is in the way of a file: others that are on and want the same, and the network around the device.
typedef Obstacles = ({List<({Own file, List<String> what})> clash, List<String> home});

extension OwnFiles on AppModel {
  Own? ownFile(String id) => own.where((o) => o.id == id).firstOrNull;

  /// The files that can be chosen like a city of a hub.
  Iterable<Own> get ownCities => own.where((o) => o.on && o.whole);

  /// The files that work now, whatever the city is.
  Iterable<Own> get ownNetworks => own.where((o) => o.on && !o.whole);

  bool ownSilent(Own o) => o.on && status.state == 'on' && status.own(o.id) == 'down';

  /// Whether the running VPN has something to do with the file.
  bool _used(Own o) => o.on && (!o.whole || active?.server == o.id || leadsWays(o));

  /// Whether some sites or programs have it as their own way.
  bool leadsWays(Own o) => ways.any((w) => w.server == o.id);

  Future<Obstacles> obstacles(Own o) async {
    final others = own.where((e) => e.id != o.id);
    final found = await Native.ownLook({
      'id': o.id,
      'own': [
        for (final e in [o, ...others]) e.toJson(),
      ],
    });
    return (
      clash: [
        for (final one in (found['clash'] as List).cast<Map<String, dynamic>>())
          if (ownFile(one['id'] as String) case final file?) (file: file, what: (one['what'] as List).cast<String>()),
      ],
      home: (found['home'] as List).cast<String>(),
    );
  }

  Future<void> addOwn(Own o, {Iterable<Own> instead = const []}) {
    final off = {for (final e in instead) e.id};
    return change(reconnect: _used(o), () {
      if (ownFile(o.id) == null) own.add(o);
      _turnOff(off);
    });
  }

  Future<void> turnOwn(String id, bool on, {Iterable<Own> instead = const []}) {
    final off = {for (final e in instead) e.id}, o = ownFile(id);
    return change(reconnect: o != null && (!o.whole || leadsWays(o) || _used(o)), () {
      if (on) {
        _turnOff(off);
        ownFile(id)?.on = true;
      } else {
        _turnOff({id});
      }
    });
  }

  Future<void> removeOwn(String id) {
    final o = ownFile(id);
    return change(reconnect: o != null && _used(o), () {
      _turnOff({id});
      own.removeWhere((o) => o.id == id);
    });
  }

  Future<void> renameOwn(String id, String name) => change(() => ownFile(id)?.name = name, reconnect: false);

  Future<void> nameInOwn(String id, Iterable<String> names, {bool remove = false}) {
    final o = ownFile(id);
    return change(reconnect: o != null && _used(o), () {
      final list = ownFile(id)?.names;
      list?.removeWhere(names.contains);
      if (!remove) list?.addAll(names);
    });
  }

  void _turnOff(Set<String> ids) {
    for (final o in own.where((o) => ids.contains(o.id))) {
      o.on = false;
    }
    for (final hub in hubs.where((h) => ids.contains(h.server))) {
      hub.server = ''; // this city is gone
    }
  }

  /// A name that no other file has.
  String freeName(String name) {
    bool taken(String name) => own.any((o) => o.name.toLowerCase() == name.toLowerCase());
    if (!taken(name)) return name;
    var n = 2;
    while (taken('$name $n')) {
      n++;
    }
    return '$name $n';
  }
}

/// The answer of the core about the text of a file: what it is, or what is wrong with it.
class OwnAnswer {
  OwnAnswer(String text) : this._(jsonDecode(text) as Map<String, dynamic>);
  OwnAnswer._(Map<String, dynamic> j)
    : _error = (j['error'] as Map?)?.cast<String, String>(),
      _own = j['own'] as Map<String, dynamic>? ?? const {},
      ignored = [...?(j['ignored'] as List?)?.cast<String>()];

  final Map<String, String>? _error;
  final Map<String, dynamic> _own;

  /// The lines that mean nothing here, such as PostUp.
  final List<String> ignored;

  static const _commands = ['PreUp', 'PostUp', 'PreDown', 'PostDown'];
  List<String> get commands => [...ignored.where(_commands.contains)];
  List<String> get rest => [...ignored.where((i) => !_commands.contains(i))];

  /// What the key calls it, or empty.
  String get name => _own['name'] as String? ?? '';

  String? error(String language) => _error?[language];
  Own own(String name) => Own.fromJson({..._own, 'id': Own.newId(), 'name': name, 'on': true});
}
