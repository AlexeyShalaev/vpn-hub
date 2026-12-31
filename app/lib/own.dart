import 'dart:convert';
import 'dart:math';

import 'model.dart';
import 'native.dart';

/// A WireGuard file or a key of the person, see core/own.go. A file with a few networks works next to the servers of the hub, one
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
    this.from = '',
    this.item = '',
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
        from: j['from'] as String? ?? '',
        item: j['item'] as String? ?? '',
      );

  static const everything = '0.0.0.0/0';

  static String newId() => 'own-${_random()}';

  String id, name;
  bool on;
  final List<String> networks, names, dns; // the names are the sites inside, the person changes them
  final Map<String, dynamic> core;

  /// The subscription that it comes from, and what it is called there. Empty for a file or a key alone.
  final String from, item;

  /// How its connection is called in the core.
  String get proto => core['type'] as String? ?? 'wireguard';

  /// A key like vless:// and not a file.
  bool get isLink => proto != 'wireguard';

  bool get whole => networks.contains(everything);

  /// The networks that go through the file whatever the city is.
  List<String> get inner => [...networks.where((n) => n != everything)];

  Map<String, dynamic> toJson() => {
    'id': id, 'name': name, 'on': on, 'networks': networks, 'names': names, 'dns': dns, 'core': core, //
    if (from.isNotEmpty) 'from': from,
    if (item.isNotEmpty) 'item': item,
  };

  /// In the form in which a hub describes its servers.
  Map<String, dynamic> get asServer => {
    'id': id, 'name': name, 'state': 'ready', //
    'connections': [
      {'proto': proto, 'state': 'ready', 'core': core},
    ],
  };
  Server get city => Server(asServer);
}

String _random() {
  final random = Random.secure();
  return List.generate(10, (_) => random.nextInt(36).toRadixString(36)).join();
}

/// A list of servers behind a link, a subscription, see core/own_list.go. The servers that the person has taken from it are in
/// [AppModel.own]. The link opens the keys, so it is as secret as they are.
class Sub {
  Sub({required this.id, required this.name, required this.url});

  Sub.fromJson(Map<String, dynamic> j)
    : id = j['id'] as String? ?? '',
      name = j['name'] as String? ?? '',
      url = j['url'] as String? ?? '',
      at = _moment(j['at']),
      used = j['used'] as int? ?? 0,
      limit = j['limit'] as int? ?? 0,
      expires = _moment(j['expires']),
      site = j['site'] as String? ?? '',
      support = j['support'] as String? ?? '',
      gone = {...?(j['gone'] as List?)?.cast<String>()};

  static String newId() => 'sub-${_random()}';
  static DateTime? _moment(Object? seconds) =>
      seconds is int && seconds > 0 ? DateTime.fromMillisecondsSinceEpoch(seconds * 1000) : null;

  final String id, url;
  String name;
  DateTime? at; // it was loaded then

  // What the seller tells; 0, null and empty are unknown.
  int used = 0, limit = 0;
  DateTime? expires;
  String site = '', support = '';

  /// The files whose servers the list has no more.
  Set<String> gone = {};

  bool get over => expires?.isBefore(DateTime.now()) ?? false;
  bool get spent => limit > 0 && used >= limit;

  void _take(OwnList list) {
    at = DateTime.now();
    used = list.used;
    limit = list.limit;
    expires = list.expires;
    site = list.site;
    support = list.support;
    gone = {...list.gone};
  }

  Map<String, dynamic> toJson() => {
    'id': id, 'name': name, 'url': url, //
    if (at case final at?) 'at': at.millisecondsSinceEpoch ~/ 1000,
    if (used > 0) 'used': used,
    if (limit > 0) 'limit': limit,
    if (expires case final expires?) 'expires': expires.millisecondsSinceEpoch ~/ 1000,
    if (site.isNotEmpty) 'site': site,
    if (support.isNotEmpty) 'support': support,
    if (gone.isNotEmpty) 'gone': [...gone],
  };
}

/// What is in the way of a file: others that are on and want the same, and the network around the device.
typedef Obstacles = ({List<({Own file, List<String> what})> clash, List<String> home});

extension OwnFiles on AppModel {
  Own? ownFile(String id) => own.where((o) => o.id == id).firstOrNull;

  /// The files that can be chosen like a city of a hub.
  Iterable<Own> get ownCities => own.where((o) => o.on && o.whole);

  /// Those that stand next to the cities of a hub. Without a hub they are all there is, see [Hub.aloneId].
  Iterable<Own> get besideCities => hubs.isEmpty ? const [] : ownCities;

  /// The files that work now, whatever the city is.
  Iterable<Own> get ownNetworks => own.where((o) => o.on && !o.whole);

  bool ownSilent(Own o) =>
      o.on &&
      status.state == 'on' &&
      (status.own(o.id) == 'down' || (hubs.isEmpty && o.whole && delay(alone, o.city) == 0));

  /// Whether the running VPN has something to do with the file. Without a hub "Automatic" takes any of them.
  bool _used(Own o) => o.on && _wanted(o);
  bool _wanted(Own o) =>
      !o.whole ||
      leadsWays(o) ||
      (hubs.isEmpty ? mayUse(alone, o.id) : active?.server == o.id) ||
      (!status.off && serverInUse?.id == o.id); // a new hub may have nothing yet, and the VPN goes on as before

  /// Without a hub the VPN ends with the last connection that it could use.
  Future<void> _changeOwn(void Function() edit, {required bool reconnect}) async {
    await change(reconnect: reconnect, () {
      edit();
      // the person may have left out all that work now, and the automatic choice would have nothing to take
      if (ownCities.isNotEmpty && ownCities.every((o) => alone.skipped.contains(o.id))) alone.skipped.clear();
    });
    if (hubs.isEmpty && ownCities.isEmpty && (!status.off || status.pause != null)) await keepOff();
  }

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
    return _changeOwn(reconnect: _used(o), () {
      if (ownFile(o.id) == null) own.add(o);
      _turnOff(off);
    });
  }

  Future<void> turnOwn(String id, bool on, {Iterable<Own> instead = const []}) {
    final off = {for (final e in instead) e.id}, o = ownFile(id);
    return _changeOwn(reconnect: o != null && _wanted(o), () {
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
    return _changeOwn(reconnect: o != null && _used(o), () {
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
    for (final hub in [...hubs, alone]) {
      if (ids.contains(hub.server)) hub.server = ''; // this city is gone
      if (ids.contains(hub.through)) hub.through = ownCities.length > 1 ? Hub.anyServer : '';
    }
  }

  // --- subscriptions ---

  Sub? sub(String id) => subs.where((s) => s.id == id).firstOrNull;
  List<Own> filesOf(Sub s) => [...own.where((o) => o.from == s.id)];

  /// The servers that the person has chosen in a list. Those of [sub] that are not among them go away. Without a [sub] the
  /// list has no link, and each server is a key alone.
  Future<void> takeServers(OwnList list, Iterable<Own> chosen, {Sub? sub}) {
    final had = {
      if (sub != null)
        for (final o in filesOf(sub)) o.item: o,
    };
    final leave = {
      for (final o in list.servers)
        if (had[o.item]?.id case final id? when chosen.every((c) => c.item != o.item)) id,
    };
    final names = {for (final o in own) o.name.toLowerCase()};
    final come = [
      for (final o in chosen)
        if (!had.containsKey(o.item))
          Own.fromJson({
            ...o.toJson(), 'id': Own.newId(), 'name': freeName(o.name, names), 'on': true, //
            'from': sub?.id, 'item': sub == null ? null : o.item,
          }),
    ];
    return _changeOwn(reconnect: [...own.where((o) => leave.contains(o.id)), ...come].any(_used), () {
      if (sub != null) {
        if (this.sub(sub.id) == null) subs.add(sub);
        this.sub(sub.id)!._take(list);
      }
      own
        ..removeWhere((o) => come.any((c) => c.id == o.id))
        ..addAll(come);
      _turnOff(leave);
      own.removeWhere((o) => leave.contains(o.id));
    });
  }

  /// Loads the list again: the keys in it change now and then.
  Future<OwnList> refreshSub(Sub s) async {
    subTried[s.id] = DateTime.now();
    final files = filesOf(s), list = await Native.ownLoad(s.url, files);
    if (list.failed || sub(s.id) == null) return list; // or it was removed meanwhile
    final fresh = {for (final o in list.files) o.id: o};
    await change(reconnect: files.any((o) => list.changed.contains(o.id) && _used(ownFile(o.id) ?? o)), () {
      sub(s.id)?._take(list);
      for (final (i, o) in own.indexed) {
        // only the keys, the person may have changed the rest a moment ago
        if (fresh[o.id]?.toJson() case final now?) {
          own[i] = Own.fromJson({...now, 'name': o.name, 'on': o.on, 'names': o.names});
        }
      }
    });
    return list;
  }

  /// Loads again what is old, and sooner a list whose server has just fallen silent: it may have new keys.
  Future<void> refreshSubs() async {
    for (final s in [...subs]) {
      final silent = filesOf(s).any((o) => _used(o) && ownSilent(o));
      final tried = DateTime.now().difference(subTried[s.id] ?? DateTime(2000));
      final old = DateTime.now().difference(s.at ?? DateTime(2000));
      if (tried > const Duration(minutes: 15) &&
          old > (silent ? const Duration(minutes: 15) : const Duration(hours: 12))) {
        await refreshSub(s);
      }
    }
  }

  Future<void> renameSub(String id, String name) => change(() => sub(id)?.name = name, reconnect: false);

  Future<void> removeSub(Sub s) {
    final ids = {for (final o in filesOf(s)) o.id};
    return _changeOwn(reconnect: filesOf(s).any(_used), () {
      _turnOff(ids);
      own.removeWhere((o) => ids.contains(o.id));
      subs.removeWhere((e) => e.id == s.id);
    });
  }

  /// A name that no other file has.
  String freeName(String name, [Set<String>? others]) {
    final taken = others ?? {for (final o in own) o.name.toLowerCase()};
    var free = name;
    for (var n = 2; taken.contains(free.toLowerCase()); n++) {
      free = '$name $n';
    }
    others?.add(free.toLowerCase()); // it is no longer free for the next one
    return free;
  }
}

/// The servers of a list as the core has read them, or what is wrong with it.
class OwnList {
  OwnList(Map<String, dynamic> j)
    : _error = (j['error'] as Map?)?.cast<String, String>(),
      title = j['title'] as String? ?? '',
      servers = _own(j['list']),
      skipped = [
        for (final one in (j['skipped'] as List?) ?? const [])
          (name: one['name'] as String? ?? '', why: (one['why'] as Map).cast<String, String>()),
      ],
      used = j['used'] as int? ?? 0,
      limit = j['limit'] as int? ?? 0,
      expires = Sub._moment(j['expires']),
      site = j['site'] as String? ?? '',
      support = j['support'] as String? ?? '',
      files = _own(j['own']),
      gone = [...?(j['gone'] as List?)?.cast<String>()],
      changed = [...?(j['changed'] as List?)?.cast<String>()];

  static List<Own> _own(Object? list) => [
    for (final one in (list as List?) ?? const []) Own.fromJson(one as Map<String, dynamic>),
  ];

  final Map<String, String>? _error;
  final String title, site, support;
  final List<Own> servers;

  /// The servers that this app cannot use, and why.
  final List<({String name, Map<String, String> why})> skipped;
  final int used, limit;
  final DateTime? expires;

  /// What the person had from this list, with the settings of now, and the ids of those that it has no more, or others.
  final List<Own> files;
  final List<String> gone, changed;

  bool get failed => _error != null;
  String? error(String language) => _error?[language];
}

/// The answer of the core about the text of a file: what it is, or what is wrong with it.
class OwnAnswer {
  OwnAnswer(String text) : this._(jsonDecode(text) as Map<String, dynamic>);
  OwnAnswer._(Map<String, dynamic> j)
    : _error = (j['error'] as Map?)?.cast<String, String>(),
      _own = j['own'] as Map<String, dynamic>? ?? const {},
      link = j['link'] as String? ?? '',
      list = j['list'] == null ? null : OwnList(j),
      ignored = [...?(j['ignored'] as List?)?.cast<String>()];

  final Map<String, String>? _error;
  final Map<String, dynamic> _own;

  /// The address of a list, when the text is only that.
  final String link;

  /// Several servers at once.
  final OwnList? list;

  /// The lines that mean nothing here, such as PostUp.
  final List<String> ignored;

  static const _commands = ['PreUp', 'PostUp', 'PreDown', 'PostDown'];
  List<String> get commands => [...ignored.where(_commands.contains)];
  List<String> get rest => [...ignored.where((i) => !_commands.contains(i) && i != _unchecked)];

  /// The key asks not to check the certificate, and the app does all the same.
  bool get unchecked => ignored.contains(_unchecked);
  static const _unchecked = 'allowInsecure';

  /// What the key calls it, or empty.
  String get name => _own['name'] as String? ?? '';

  String? error(String language) => _error?[language];
  Own own(String name) => Own.fromJson({..._own, 'id': Own.newId(), 'name': name, 'on': true});
}
