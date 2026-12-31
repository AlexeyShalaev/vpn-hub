import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

import 'api.dart';
import 'copies.dart';
import 'help.dart';
import 'home_hub.dart';
import 'guests.dart';
import 'hotkey.dart';
import 'i18n.dart';
import 'native.dart';
import 'others.dart';
import 'needs.dart';
import 'notice.dart';
import 'shared.dart';
import 'own.dart';
import 'pairing.dart';
import 'setup.dart';
import 'update.dart';
import 'ways.dart';

/// One connected hub.
class Hub {
  Hub({
    required this.url,
    required this.name,
    required this.token,
    this.user = '',
    this.heard = '',
    this.hubSites = true,
    this.server = '',
    this.through = '',
    Map<String, String>? protocols,
    List<String>? order,
    List<String>? skipped,
    Map<String, List<String>>? protocolOrder,
    Map<String, List<String>>? protocolSkipped,
    String? id,
  }) : id = id ?? _newId(),
       protocols = protocols ?? {},
       order = order ?? [],
       skipped = {...?skipped},
       protocolOrder = protocolOrder ?? {},
       protocolSkipped = {
         for (final MapEntry(:key, :value) in (protocolSkipped ?? const {}).entries) key: {...value},
       };

  /// The place of a device that has no hub, see core/alone.go. Its cities are the person's own connections.
  Hub.alone([Object? saved])
    : this.fromJson({
        'url': '',
        'name': '',
        'token': '',
        if (saved is Map) ...saved.cast(),
        'id': aloneId,
        'hubSites': false,
      });

  static const aloneId = 'own';
  bool get isAlone => id == aloneId;

  /// It is on this computer, see lib/home_hub.dart.
  bool get atHome => Uri.tryParse(url)?.host == '127.0.0.1';

  Hub.fromJson(Map<String, dynamic> j)
    : this(
        id: j['id'] as String,
        url: j['url'] as String,
        name: j['name'] as String,
        token: j['token'] as String,
        user: j['user'] as String? ?? '',
        heard: j['heard'] as String? ?? '',
        hubSites: j['hubSites'] as bool? ?? true,
        server: j['server'] as String? ?? '',
        through: j['through'] as String? ?? '',
        protocols: (j['protocols'] as Map?)?.cast<String, String>().map(MapEntry.new),
        order: (j['order'] as List?)?.cast<String>().toList(),
        skipped: (j['skipped'] as List?)?.cast<String>(),
        protocolOrder: _lists(j['protocolOrder']),
        protocolSkipped: _lists(j['protocolSkipped']),
      );

  static Map<String, List<String>> _lists(Object? j) => {
    if (j is Map)
      for (final MapEntry(:key, :value) in j.entries)
        if (value is List) '$key': [...value.whereType<String>()],
  };

  final String id, token, user;
  String url; // the main address, or the one that the person has typed
  String name;
  String heard; // the announcement that the person has closed, see lib/notice.dart

  /// Where the hub has answered last, see core/addresses.go.
  String get at => _at ?? url;
  String? _at;

  void moveTo(String next) {
    if (name == hostOf(url)) name = hostOf(next);
    url = next;
    _at = null;
  }

  bool hubSites; // take the list of sites past the VPN that the owner of the hub suggests
  String server; // empty: chosen automatically
  String through; // the server that stands before it: an id, [anyServer], or empty for the straight way
  final Map<String, String> protocols; // server id → protocol id, absent: chosen automatically
  List<String> order; // servers the automatic choice tries first, one after another; the others follow
  final Set<String> skipped; // servers the automatic choice never uses
  final Map<String, List<String>> protocolOrder; // server id → its protocols, like [order]
  final Map<String, Set<String>> protocolSkipped; // server id → its protocols that are turned off

  /// The servers in the order of the automatic choice, with those it skips. The same as inOrder in core/config.go.
  List<Server> inOrder(Iterable<Server> servers) => _ordered(servers, order, (s) => s.id);

  static List<T> _ordered<T>(Iterable<T> all, List<String> order, String Function(T) id) => [
    for (final first in order) ...all.where((one) => id(one) == first),
    ...all.where((one) => !order.contains(id(one))),
  ];

  /// The ways to connect to a server in the order they are tried, with those that are turned off.
  List<Connection> protocolsInOrder(Server server) =>
      _ordered(server.connections.where((c) => c.fits), protocolOrder[server.id] ?? const [], (c) => c.proto);

  /// Whether the VPN may connect to the server this way. The same as ProtocolsOf in core/config.go.
  bool uses(String server, String proto) => switch (protocols[server]) {
    final only? => only == proto,
    null => !(protocolSkipped[server]?.contains(proto) ?? false),
  };

  /// The person has changed what the automatic choice does with the protocols of this server.
  bool ownProtocols(String server) =>
      (protocolOrder[server]?.isNotEmpty ?? false) || (protocolSkipped[server]?.isNotEmpty ?? false);

  /// The servers the automatic choice may use.
  List<Server> automatic(Profile? profile) => [
    ...inOrder(profile?.servers ?? const []).where((s) => !skipped.contains(s.id) && s.fits),
  ];

  static const anyServer = 'auto';

  /// [through] for the city that is chosen now, because one server never stands at both ends. The same as entries in
  /// core/config.go. An iPhone has no memory for two servers.
  String get entry => onIPhone ? '' : (through.isNotEmpty && through == server ? anyServer : through);

  /// The servers that may stand first.
  List<Server> entries(Profile? profile) => [...automatic(profile).where((s) => s.id != server)];

  /// The person has changed something here.
  bool get touched =>
      '$server$through'.isNotEmpty ||
      [protocols, protocolOrder, protocolSkipped].any((m) => m.isNotEmpty) ||
      order.isNotEmpty ||
      skipped.isNotEmpty;

  /// Takes what is saved now, and stays the same object for the screens that show it.
  void _become(Hub saved) {
    protocols.clear();
    skipped.clear();
    protocolOrder.clear();
    protocolSkipped.clear();
    takeSettings(saved, sites: true);
    if (url != saved.url) _at = null;
    url = saved.url;
  }

  void takeSettings(Hub other, {bool sites = false}) {
    if (sites) hubSites = other.hubSites;
    name = other.name;
    heard = other.heard;
    server = other.server;
    through = other.through;
    protocols.addAll(other.protocols);
    order = other.order;
    skipped.addAll(other.skipped);
    protocolOrder.addAll(other.protocolOrder);
    protocolSkipped.addAll(other.protocolSkipped);
  }

  Map<String, dynamic> toJson() => {
    'id': id,
    if (!isAlone) ...{
      'url': url, 'name': name, 'token': token, 'user': user, if (heard.isNotEmpty) 'heard': heard, //
      'hubSites': hubSites,
    },
    'server': server, 'through': through, 'protocols': protocols, //
    'order': order, 'skipped': [...skipped], //
    'protocolOrder': protocolOrder,
    'protocolSkipped': {
      for (final MapEntry(:key, :value) in protocolSkipped.entries) key: [...value],
    },
  };

  static String _newId() {
    final random = Random.secure();
    return List.generate(16, (_) => random.nextInt(16).toRadixString(16)).join();
  }
}

class Connection {
  Connection(Map<String, dynamic> j)
    : proto = j['proto'] as String,
      _state = j['state'] as String,
      _reason = j['reason'] as String?;
  final String proto, _state;
  final String? _reason;

  /// Takes more memory than iOS gives to a VPN, see core/iphone/fit.go.
  bool get _tooBig => onIPhone && proto == 'xray_xhttp' && _state == 'ready';

  /// False for a way that this device can never use.
  bool get fits => !_tooBig;
  String get state => _tooBig ? 'unavailable' : _state;
  String? get reason => _tooBig ? 'iphone' : _reason;
  bool get ready => state == 'ready';
}

class Server {
  Server(Map<String, dynamic> j)
    : id = j['id'] as String,
      name = j['name'] as String,
      location = j['location'] as String? ?? '',
      _state = j['state'] as String,
      _reason = j['reason'] as String?,
      used = (j['usage'] as Map?)?['used'] as num? ?? 0,
      limit = (j['usage'] as Map?)?['limit'] as num?,
      _blockedOn = (j['blockedOn'] as List?) ?? const [],
      connections = [for (final c in j['connections'] as List) Connection(c as Map<String, dynamic>)];
  final String id, name, location, _state;
  final String? _reason;
  final num used;
  final num? limit;
  final List _blockedOn;
  final List<Connection> connections;

  /// The hub takes it for blocked: 'everywhere' or on 'mobile' internet, which a computer does not use. Null when not.
  /// "Automatic" tries it last there, see core/reach.go.
  String? get blocked => _blockedOn.contains('other')
      ? 'everywhere'
      : _blockedOn.contains('mobile') && !onComputer
      ? 'mobile'
      : null;
  bool get _tooBig => _state == 'ready' && connections.any((c) => c._tooBig) && !connections.any((c) => c.ready);

  /// False for a server that this device can never use.
  bool get fits => !_tooBig;
  String get state => _tooBig ? 'unavailable' : _state;
  String? get reason => _tooBig ? 'iphone' : _reason;
  bool get ready => state == 'ready';
}

/// A list of names that a hub gives to the apps: how many, and when the hub has loaded it.
typedef HubList = ({int count, DateTime at});

/// The last answer of a hub, kept on the phone: the VPN works without the hub.
class Profile {
  Profile.fromJson(Map<String, dynamic> j)
    : revoked = j['revoked'] == true,
      address = j['address'] as String? ?? '',
      url = j['url'] as String? ?? '',
      addresses = [...?((j['profile'] as Map?)?['addresses'] as List?)?.whereType<String>()],
      notice = Notice.read((j['profile'] as Map?)?['notice']),
      fetchedAt = DateTime.fromMillisecondsSinceEpoch(j['fetchedAt'] as int? ?? 0),
      device = ((j['profile'] as Map?)?['device'] as Map?)?['name'] as String? ?? '',
      sites = ((j['profile'] as Map?)?['directSites'] as List?)?.cast<String>() ?? const [],
      lists = {
        for (final MapEntry(:key, :value) in (((j['profile'] as Map?)?['lists'] as Map?) ?? const {}).entries)
          if (value case {'count': final int count, 'at': final int at})
            '$key': (count: count, at: DateTime.fromMillisecondsSinceEpoch(at * 1000)),
      },
      takesHelp = (j['profile'] as Map?)?['help'] is Map,
      manage = switch ((j['profile'] as Map?)?['manage']) {
        final Map<String, dynamic> one => (
          moved: switch (one['moved']) {
            {'to': final String to} => to,
            _ => '',
          },
        ),
        _ => null,
      },
      request = HelpRequest.read(((j['profile'] as Map?)?['help'] as Map?)?['request']),
      servers = [for (final s in ((j['profile'] as Map?)?['servers'] as List?) ?? const []) ?_server(s)],
      hosts = {
        for (final s in (((j['profile'] as Map?)?['servers'] as List?) ?? const []).whereType<Map<String, dynamic>>())
          for (final c in ((s['connections'] as List?) ?? const []).whereType<Map<String, dynamic>>())
            if ((c['core'] as Map?)?['server'] case final String host) host.toLowerCase(): '${s['id']}',
      };

  /// What the person has added, see [Hub.aloneId].
  Profile.own(Iterable<Own> cities)
    : this.fromJson({
        'fetchedAt': DateTime.now().millisecondsSinceEpoch,
        'profile': {
          'servers': [for (final o in cities) o.asServer],
        },
      });

  // a newer hub may describe a server in a way that this version does not know
  static Server? _server(Object? j) {
    try {
      return Server(j as Map<String, dynamic>);
    } on TypeError {
      return null;
    }
  }

  final bool revoked;
  final String address; // that has answered
  final String url; // of the hub at that time
  final List<String> addresses; // all of the hub, the main one first; empty when there is only one
  final Notice? notice;
  final DateTime fetchedAt;
  final String device;
  final List<String> sites;
  final Map<String, HubList> lists; // 'ads' and 'fraud'
  final List<Server> servers;
  final Map<String, String> hosts; // the addresses of the servers, and which server it is

  /// The hub is new enough to take a request for help, see lib/help.dart.
  final bool takesHelp;
  HelpRequest? request;

  /// This is a device of the administrator, and the hub is new enough to give a copy of itself. [moved] tells where the hub
  /// works now, when it only rests at this address.
  final ({String moved})? manage;
  bool get preparing => servers.any((s) => s.state == 'preparing');
}

/// What the VPN is doing right now.
class Status {
  Status([Map<String, dynamic> j = const {}])
    : _text = jsonEncode(j),
      state = j['state'] as String? ?? 'off',
      error = j['error'] as String? ?? '',
      hub = j['hub'] as String? ?? '',
      lockdown = j['lockdown'] == true,
      lock = j['lock'] as String? ?? '',
      saved = j['saved'] as String?,
      loading = j['update'] as int?,
      install = j['install'] == true,
      pause = switch (j['pause']) {
        final int end => DateTime.fromMillisecondsSinceEpoch(end),
        _ => null,
      },
      _core = j['core'] as Map<String, dynamic>? ?? const {};
  final String state, error, hub;

  /// The revision of the saved choices, only on a computer. See client.Revision in core/desktop/client.
  final String? saved;

  /// How much of a new version is loaded, in percent. Null when nothing is loading.
  final int? loading;

  /// A computer has loaded a new version, and this is a good moment to install it, see core/desktop/auto.go.
  final bool install;

  /// The person has turned the VPN off until this moment, then it comes back by itself. Null without a pause.
  final DateTime? pause;

  /// The phone forbids the internet without the VPN, also to the apps that go past it.
  final bool lockdown;

  /// A computer has closed the internet past the VPN: "closed", or "failed" when the system did not let it. Empty when
  /// it is open, see core/desktop/lock.go.
  final String lock;

  /// The VPN is off, and still there is no internet.
  bool get shut => off && lock == 'closed';
  final Map<String, dynamic> _core;
  final String _text;

  bool same(Status other) => _text == other._text;
  bool get off => state == 'off';
  String get health => _core['health'] as String? ?? 'checking';
  num get up => _core['up'] as num? ?? 0;
  num get down => _core['down'] as num? ?? 0;
  num get total => (_core['upTotal'] as num? ?? 0) + (_core['downTotal'] as num? ?? 0);

  /// Last measured delay of "server id/protocol id": null when unknown, 0 when it does not answer.
  int? delay(String name) => (_core['delays'] as Map?)?[name] as int?;

  /// No server answers because the network lets through only the sites of a list, see core/listed.go.
  bool get listed => _core['listed'] == true;

  /// The app tries other settings because the usual ones do not get through here, see core/pick.go.
  bool get picking => state == 'on' && _core['picking'] == true;

  /// What it has found for this network, see [pickedText]. Empty for the usual settings.
  String get picked => state == 'on' ? _core['picked'] as String? ?? '' : '';

  /// Whether the server of a WireGuard file answers: "ok", "down", or empty when nobody has asked it lately.
  String own(String id) => (_core['own'] as Map?)?[id] as String? ?? '';

  /// A server of the own ways: "ok", "away" when its sites go the usual way, or empty, see core/ways.go.
  String way(String server, String proto) =>
      (_core['ways'] as Map?)?[proto.isEmpty ? server : '$server/$proto'] as String? ?? '';

  /// The last site of fraud that was closed, see core/guard.go.
  ({String site, DateTime at})? get fraud => switch (_core['guard']) {
    {'news': {'site': final String site, 'at': final int at}} => (
      site: site,
      at: DateTime.fromMillisecondsSinceEpoch(at),
    ),
    _ => null,
  };

  /// How often something was closed: 'ads' or 'fraud'.
  int closed(String list) => ((_core['guard'] as Map?)?['closed'] as Map?)?[list] as int? ?? 0;

  /// Another program holds the port of the proxy, see lib/screens/tuning.dart.
  bool get proxyBusy => _core['proxy'] == 'busy';

  /// The door for devices at home. Null while nobody is wanted, or the VPN is off.
  late final guests = switch (_core['guests']) {
    final Map<String, dynamic> now when state == 'on' => GuestsNow(now),
    _ => null,
  };

  /// Another VPN on this computer: "split" has its own networks only, "both" wants everything but the internet goes
  /// through us, "theirs" has it, "names" no site opens. Empty without one, see core/beside.go.
  String get beside => _core['beside'] as String? ?? '';

  /// Those VPNs themselves.
  late final others = [
    for (final o in (_core['others'] as List?) ?? const []) OtherVpn.fromJson(o as Map<String, dynamic>),
  ];

  /// "server id/protocol id" of the connection in use.
  String get connection => ((_core['chain'] as List?)?.lastOrNull as String?) ?? '';

  /// The same for the server that stands first, see [Hub.through]. Empty without one.
  String get entry => _core['entry'] as String? ?? '';

  /// It does not answer, so nothing else can.
  bool get entryDown => _core['entryDown'] == true;
}

/// Changes to the connections for difficult networks; zero and empty mean "as the hub gave it", see
/// core/tuning.go.
class Tuning {
  Tuning({this.mtu = 0, this.browser = '', this.up = 0, this.down = 0, this.pick = true});

  /// Values that make no sense are left out, because a file with settings may have any.
  factory Tuning.fromJson(Map<String, dynamic> j) {
    int within(String key, int low, int high) => switch (j[key]) {
      final int n when n >= low && n <= high => n,
      _ => 0,
    };
    return Tuning(
      mtu: within('mtu', 1000, 1500),
      browser: browsers.contains(j['browser']) ? j['browser'] as String : '',
      up: within('up', 1, 10000),
      down: within('down', 1, 10000),
      pick: j['pick'] != false,
    );
  }

  /// Edge was here too: the core plays an old one, and newer servers refuse it. A saved one becomes the usual look.
  static const browsers = ['chrome', 'firefox', 'safari', 'random'];

  int mtu, up, down;
  String browser;

  /// The app may try other values by itself where the usual ones do not get through.
  bool pick;

  void _become(Tuning saved) {
    mtu = saved.mtu;
    browser = saved.browser;
    up = saved.up;
    down = saved.down;
    pick = saved.pick;
  }

  Map<String, dynamic> toJson() => {'mtu': mtu, 'browser': browser, 'up': up, 'down': down, 'pick': pick};
}

/// A proxy on this computer that leads into the VPN, see core/door.go.
class LocalProxy {
  LocalProxy({this.on = false, this.port = 11080, this.password = ''});

  factory LocalProxy.fromJson(Object? json) => json is Map
      ? LocalProxy(
          on: json['on'] == true,
          port: json['port'] is int ? json['port'] as int : 11080,
          password: '${json['password'] ?? ''}',
        )
      : LocalProxy();

  static const user = 'vpnhub';

  bool on;
  int port;
  String password;

  String get link => 'http://$user:$password@127.0.0.1:$port';

  void _become(LocalProxy saved) {
    on = saved.on;
    port = saved.port;
    password = saved.password;
  }

  void newPassword() {
    const signs = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789';
    final random = Random.secure();
    password = [for (var i = 0; i < 20; i++) signs[random.nextInt(signs.length)]].join();
  }

  Map<String, dynamic> toJson() => {'on': on, 'port': port, 'password': password};
}

/// The lengths that every person can choose for a pause, in minutes. See also [AppModel.pauses].
const usualPauses = [15, 60];
const longestPause = 24 * 60; // the same as in core/desktop/pause.go

class AppModel extends ChangeNotifier {
  final hubs = <Hub>[];
  final alone = Hub.alone(); // the choice of the city while there is no hub
  final own = <Own>[]; // WireGuard files of the person
  final subs = <Sub>[]; // links to lists of servers
  final subTried = <String, DateTime>{}; // when each was asked last, also in vain
  final ways = <Way>[]; // what goes to a server of its own
  final profiles = <String, Profile>{};
  final offline = <String>{}; // hubs that did not answer the last time
  Status status = Status();
  Map<String, String> device = const {};

  String activeId = '';
  bool onlySites = false, onlyApps = false, lan = true, noAds = false;
  bool fraud = true; // close sites of fraud, when the hub has the list
  final allowed = <String>[]; // names that stay open whatever is in the lists of ads and fraud
  bool autoStart = true; // only on a computer, a phone has its own setting
  bool lock = false; // no internet without the VPN, only on a computer
  bool autoUpdate = true; // see core/desktop/auto.go and AutoUpdate.kt
  bool reports = true; // the hub hears which of its servers do not answer, see core/reach.go
  String hotkey = usualHotkey; // only on a computer
  int ownPause = 0; // the length of a pause that the person has set last, in minutes; 0 before that
  final leftVpns = <String>[]; // other VPNs that the person wants to stay as they are, by [OtherVpn.id]
  final sites = <String>[], vpnSites = <String>[]; // past the VPN; the only ones in the VPN
  Set<String> _led = const {}; // of [sites], because an own way comes first
  final inside = <String>[]; // in the VPN although a list says otherwise
  final needs = <String, Need>{}; // whole services, or sites that are in none, see core/needs.go
  final shared = Shared(); // the same choice on all devices of the person
  bool usage = false; // this device counts what takes the traffic, see core/usage.go
  Advice? advice; // the last one, also when it is answered
  final quiet = <String>[]; // services that the person wants to hear nothing about
  Map<String, Past> past = const {}; // what is known about this network
  final lists = [..._usualLists];
  final apps = <String>[], vpnApps = <String>[];
  bool russianApps = true; // Android leads them past the VPN by itself, see core/lists/apps.txt
  final appsInside = <String>[]; // of these the person has taken back
  bool news = false; // the usual choice is another one since the last version, and nobody has read about it yet
  String dns = '', theme = 'system';
  final tuning = Tuning();
  final proxy = LocalProxy();
  final guests = Guests();
  Setup? _setup;

  /// The hub that this device puts on a server.
  Setup get setup => _setup ??= Setup(this);
  bool get settingUp => _setup?.ongoing ?? false;
  void setupChanged() => notifyListeners();
  late final home = HomeHub(this);
  late final moves = Moves(this);
  void forgetSetup() {
    _setup = null;
    notifyListeners();
  }

  static const _usualLists = ['banks', 'gov', 'ru'];

  int get sitesPast => sites.where((s) => !_led.contains(s)).length;

  bool get russianSitesPast => !onlySites && lists.contains('ru');

  /// Not while the phone gives no internet past the VPN: they would have none at all.
  bool get russianAppsPast => onAndroid && russianApps && !onlySites && !onlyApps && !status.lockdown;

  /// What the VPN uses: the chosen hub, or the person's own connections when there is no hub. The same as Place in
  /// core/hub/state.go.
  Hub? get active => hubs.isEmpty ? hub(Hub.aloneId) : hub(activeId);
  Hub? hub(String id) => id != Hub.aloneId
      ? hubs.where((h) => h.id == id).firstOrNull
      : ownCities.isEmpty
      ? null
      : alone;

  /// Where the hub of the VPN has answered last. Null without a hub.
  String? get _hubAt => switch (active) {
    final hub? when !hub.isAlone => hub.at,
    _ => null,
  };

  /// The person has something to connect to, or at least a part of it.
  bool get started => hubs.isNotEmpty || own.isNotEmpty || subs.isNotEmpty;

  Profile? profile(Hub? hub) => hub?.isAlone == true ? _ownProfile : profiles[hub?.id];

  /// The own cities in the form of a hub's answer, so that "Automatic" and its order work with them too. The same as
  /// OwnProfile in core/alone.go.
  Profile? get _ownProfile {
    final now = [for (final o in ownCities) (o.id, o.name, o.core)];
    if (!listEquals(now, _ownThen)) {
      _ownThen = now;
      _ownNow = now.isEmpty ? null : Profile.own(ownCities);
    }
    return _ownNow;
  }

  List<(String, String, Map<String, dynamic>)> _ownThen = const [];
  Profile? _ownNow;

  Server? server(Hub? hub, String id) =>
      profile(hub)?.servers.where((s) => s.id == id).firstOrNull ??
      ownCities.where((o) => o.id == id).firstOrNull?.city;

  /// Whether the running VPN may come to this server, so that a change of its protocols concerns it.
  bool mayUse(Hub hub, String server) =>
      ways.any((w) => w.server == server) ||
      status.hub == hub.id &&
          (hub.entry == server ||
              hub.entry == Hub.anyServer ||
              (hub.server.isEmpty ? !hub.skipped.contains(server) : hub.server == server));

  /// The hub has cut this device off. What the service said about a hub that is no longer here means nothing.
  bool get cutOff => hubs.isNotEmpty && (profile(active)?.revoked == true || status.error == 'no_hub');

  /// The server that the internet goes through now. The running VPN may still use the hub that was chosen before.
  Server? get serverInUse => server(hub(status.hub), status.connection.split('/').first);

  /// What the running VPN has measured last, in ms. Null when it knows nothing, 0 when the server does not answer.
  int? delay(Hub hub, Server server) {
    if (!server.ready || status.hub != hub.id) return null;
    final known = [for (final c in server.connections) ?status.delay('${server.id}/${c.proto}')];
    return known.isEmpty ? null : known.where((d) => d > 0).fold<int>(0, (a, b) => a == 0 ? b : min(a, b));
  }

  /// Whether the system gave the hotkey to this app: 'yes', 'taken' by another program, or 'no' where nobody gets one.
  String hotkeyState = 'yes';

  Future<void> takeHotkey() async {
    final state = await Native.hotkey(hotkey);
    if (state == hotkeyState) return;
    hotkeyState = state;
    notifyListeners();
  }

  /// A newer version of the app, null when there is none.
  Offer? update;
  DateTime _askForUpdate = DateTime(0); // not before this moment
  int _updateMisses = 0;

  /// Tells whether somebody has answered.
  Future<bool> checkUpdate({
    Future<Offer?> Function(String? hub) ask = latestVersion,
    bool again = false,
    DateTime? at,
  }) async {
    final now = at ?? DateTime.now();
    if (!again && now.isBefore(_askForUpdate)) return false;
    _askForUpdate = now.add(const Duration(hours: 3));
    final offered = await ask(_hubAt);
    _updateMisses = offered == null ? _updateMisses + 1 : 0;
    if (offered == null) {
      // the network often stumbles while the VPN is being turned on, and nobody should wait an hour for that
      _askForUpdate = now.add(_updateMisses > 3 ? const Duration(hours: 1) : const Duration(seconds: 15));
    } else if (isNewer(offered.version, device['version'] ?? '')) {
      update = offered;
      notifyListeners();
    }
    return offered != null;
  }

  /// The new version is being installed. True from the click until this program ends.
  bool updating = false;
  Future<void> Function({bool hidden}) openAgain = openAfterUpdate;

  Future<void> install(Offer offer) async {
    if (updating) return;
    updating = true;
    notifyListeners();
    try {
      await Native.update(updateFiles(_hubAt));
      if (onComputer) await openAgain();
      if (!await Native.install()) {
        updating = false;
        notifyListeners();
        return;
      }
      await Future<void>.delayed(const Duration(minutes: 2)); // the installer ends this program much earlier
    } catch (e) {
      debugPrint('update: $e');
    }
    updating = false;
    notifyListeners();
    onProblem?.call(
      lacks.contains('browser')
          ? tr(
              'Не получилось обновить. Попробуйте позже или поставьте приложение заново, как в первый раз',
              'The update failed. Try later, or install the app again as you did the first time',
            )
          : tr(
              'Не получилось обновить. Скачайте файл и откройте его',
              'The update failed. Download the file and open it',
            ),
    );
    if (!lacks.contains('browser')) await Native.openUrl(offer.page);
  }

  /// The service has a new version ready and nothing uses the VPN now. A window that somebody looks at stays: it
  /// would close under the eyes of the person.
  Future<void> installQuietly() async {
    if (updating) return;
    final look = await Native.look();
    if (updating || look == AppLifecycleState.resumed) return;
    updating = true;
    try {
      await openAgain(hidden: look != AppLifecycleState.inactive); // an open window behind another one comes back
      await Native.install();
      await Future<void>.delayed(const Duration(minutes: 2));
    } catch (e) {
      debugPrint('update: $e'); // nobody has asked for it, and the button stays
    }
    updating = false;
    notifyListeners();
  }

  // --- saved state ---

  Future<void> load() async {
    device = await Native.device();
    onTv = device['tv'] == 'yes';
    lacks = {...?device['lacks']?.split(' ')};
    final text = await _readState() ?? '';
    if (text.isNotEmpty) _take(text);
    for (final hub in hubs) {
      await _readProfile(hub);
    }
    await poll();
    await _findLed();
    if (needs.containsValue(Need.auto)) await lookPast();
    if (onComputer) await home.look();
    notifyListeners();
  }

  Future<void> _findLed() async {
    try {
      final next = {...(await led(sites.take(5000))).keys};
      if (setEquals(next, _led)) return;
      _led = next;
      notifyListeners();
    } on PlatformException catch (e) {
      debugPrint('ways: $e'); // the number on the main screen is all that depends on it
    }
  }

  // The encrypted storage of the phone can fail for a moment. Starting empty then would lose all hubs.
  Future<String?> _readState() async {
    for (var left = 5; ; left--) {
      try {
        return await Native.read('state');
      } on PlatformException {
        if (left == 0) return null; // the key is gone for good, only connecting again helps
        await Future<void>.delayed(const Duration(milliseconds: 400));
      }
    }
  }

  /// At first only banks and government sites went past the VPN. Whoever has never chosen anything else gets the new
  /// usual choice. True when that has changed something.
  static bool takeUsualChoice(Map<String, dynamic> saved) {
    if (saved.containsKey('ruApps')) return false;
    bool empty(String key) => (saved[key] as List?)?.isEmpty ?? true;
    final hubs = (saved['hubs'] as List).cast<Map<String, dynamic>>();
    final lists = {...?(saved['lists'] as List?)?.cast<String>()};
    final untouched =
        lists.length == 2 &&
        lists.containsAll(const ['banks', 'gov']) &&
        ['sites', 'vpnSites', 'apps', 'vpnApps'].every(empty) &&
        saved['onlySites'] != true &&
        saved['onlyApps'] != true &&
        hubs.every((h) => h['hubSites'] != false);
    saved['ruApps'] = untouched;
    if (!untouched) return false;
    saved['lists'] = _usualLists;
    saved['news'] = hubs.isNotEmpty;
    return true;
  }

  /// Shows the choices as they are saved. Those that nobody has ever changed become the new usual ones.
  void _take(String text) {
    _known = _revision(text);
    final saved = jsonDecode(text) as Map<String, dynamic>, moved = takeUsualChoice(saved);
    restore(saved);
    if (moved && _unsaved.isEmpty) unawaited(change(() {}));
  }

  /// The lists and the hubs stay the same objects, because open screens hold them.
  void restore(Map<String, dynamic> j) {
    void fill(List<String> list, String key, [List<String> otherwise = const []]) {
      final next = [...(j[key] as List?)?.cast<String>() ?? otherwise];
      list
        ..clear()
        ..addAll(next);
    }

    final next = <Hub>[];
    for (final h in j['hubs'] as List) {
      final saved = Hub.fromJson(h as Map<String, dynamic>), here = hubs.where((h) => h.id == saved.id).firstOrNull;
      next.add((here?.._become(saved)) ?? saved);
    }
    hubs
      ..clear()
      ..addAll(next);
    alone._become(Hub.alone(j['alone']));
    activeId = j['active'] as String? ?? '';
    final files = [for (final o in (j['own'] as List?) ?? const []) Own.fromJson(o as Map<String, dynamic>)];
    own
      ..clear()
      ..addAll(files);
    final links = [for (final s in (j['subs'] as List?) ?? const []) Sub.fromJson(s as Map<String, dynamic>)];
    subs
      ..clear()
      ..addAll(links);
    final led = [for (final w in (j['ways'] as List?) ?? const []) Way.fromJson(w as Map<String, dynamic>)];
    ways
      ..clear()
      ..addAll(led);
    onlySites = j['onlySites'] == true;
    onlyApps = j['onlyApps'] == true;
    lan = j['lan'] != false;
    noAds = j['noAds'] == true;
    fraud = j['fraud'] != false;
    usage = j['usage'] == true;
    advice = Advice.fromJson(j['advice']);
    fill(quiet, 'quiet');
    needs
      ..clear()
      ..addAll({
        for (final MapEntry(:key, :value) in ((j['services'] as Map?) ?? const {}).entries)
          key as String: ?Need.of(value),
      });
    shared.take(j['shared']);
    fill(allowed, 'allowed');
    fill(leftVpns, 'leftVpns');
    autoStart = j['autoStart'] != false;
    lock = j['lock'] == true;
    autoUpdate = j['autoUpdate'] != false;
    reports = j['reports'] != false;
    hotkey = switch (j['hotkey']) {
      final String keys when keys.isEmpty || goodHotkey(keys) => keys,
      _ => usualHotkey,
    };
    ownPause = switch (j['pause']) {
      final int minutes when minutes > 0 && minutes <= longestPause => minutes,
      _ => 0,
    };
    fill(sites, 'sites');
    fill(vpnSites, 'vpnSites');
    fill(inside, 'inside');
    fill(lists, 'lists', _usualLists);
    fill(apps, 'apps');
    fill(vpnApps, 'vpnApps');
    russianApps = j['ruApps'] != false;
    fill(appsInside, 'appsInside');
    news = j['news'] == true;
    dns = j['dns'] as String? ?? '';
    theme = j['theme'] as String? ?? 'system';
    tuning._become(Tuning.fromJson(j));
    proxy._become(LocalProxy.fromJson(j['proxy']));
    guests.become(j['guests']);
    chosenLanguage = j['language'] as String? ?? 'system';
  }

  Map<String, dynamic> toJson() => {
    'hubs': [for (final h in hubs) h.toJson()], 'active': activeId, //
    if (alone.touched) 'alone': alone.toJson(),
    'onlySites': onlySites, 'sites': sites, 'vpnSites': vpnSites, 'inside': inside, 'lists': lists, //
    'onlyApps': onlyApps, 'apps': apps, 'vpnApps': vpnApps, 'ruApps': russianApps, 'appsInside': appsInside, //
    if (news) 'news': true,
    if (own.isNotEmpty) 'own': [for (final o in own) o.toJson()],
    if (subs.isNotEmpty) 'subs': [for (final s in subs) s.toJson()],
    if (ways.isNotEmpty) 'ways': [for (final w in ways) w.toJson()],
    if (leftVpns.isNotEmpty) 'leftVpns': leftVpns,
    'lan': lan,
    'noAds': noAds,
    'fraud': fraud,
    'usage': usage,
    if (advice != null) 'advice': advice!.toJson(),
    if (quiet.isNotEmpty) 'quiet': quiet,
    if (needs.isNotEmpty) 'services': {for (final MapEntry(:key, :value) in needs.entries) key: value.id},
    if (!shared.isUsual) 'shared': shared.toJson(),
    'allowed': allowed,
    'autoStart': autoStart,
    'lock': lock,
    'autoUpdate': autoUpdate,
    'reports': reports,
    'hotkey': hotkey,
    if (ownPause > 0) 'pause': ownPause,
    'dns': dns, 'theme': theme, 'language': chosenLanguage,
    ...tuning.toJson(), if (proxy.password.isNotEmpty) 'proxy': proxy.toJson(),
    if (!guests.isUsual) 'guests': guests.toJson(),
  };

  Future<void> _saving = Future.value();
  final _unsaved = <void Function()>[];
  String _known = ''; // the revision of the saved choices that this window has seen last

  static String _revision(String text) =>
      text.isEmpty ? '' : sha256.convert(utf8.encode(text)).toString().substring(0, 16);

  Timer? _restart;

  /// Saves the choices. With [reconnect] a running VPN picks them up, a moment later so that several quick
  /// changes cause one reconnect.
  Future<void> change(void Function() edit, {bool reconnect = true}) async {
    edit();
    notifyListeners();
    final saving = _save(edit);
    unawaited(_findLed());
    if (reconnect && !status.off) {
      _restart?.cancel();
      _restart = Timer(const Duration(milliseconds: 900), () => _saving.then((_) => Native.restart()));
    }
    try {
      await saving;
    } on PlatformException catch (e) {
      debugPrint('save: $e');
      onProblem?.call(notSaved);
    }
  }

  /// A choice about ads, fraud or allowed names. The running VPN takes it without a new connection.
  Future<void> guard(void Function() edit) async {
    await change(edit, reconnect: false);
    try {
      await Native.guard();
    } on PlatformException catch (e) {
      debugPrint('guard: $e'); // the next start takes it
    }
  }

  // --- what needs the VPN ---

  /// Which way a service or a site goes now by the choice of the person. Null without one.
  Need? needNow(String id) => switch (needs[id]) {
    Need.auto => past[id]?.result == 'opens' ? Need.direct : Need.vpn,
    final need => need,
  };

  /// Where one of the older lists sends a site. Null when it is in none.
  Need? listed(String site) => switch (site) {
    _ when (onlySites ? vpnSites : inside).contains(site) => Need.vpn,
    _ when !onlySites && sites.contains(site) => Need.direct,
    _ => null,
  };

  /// Null goes back to what the other settings say. A site leaves the older lists: it has one way, not two.
  Future<void> need(String id, Need? way) async {
    final older = [sites, vpnSites, inside];
    void edit() {
      way == null ? needs.remove(id) : needs[id] = way;
      shared.touch(id);
      for (final list in older) {
        list.remove(id);
      }
    }

    await (older.any((list) => list.contains(id)) ? change(edit) : guard(edit));
    unawaited(shareChoice());
    await lookPast();
  }

  // --- the same choice on all devices ---

  /// The hub that keeps it. With several hubs it is the first one, until the person picks another.
  Hub? get sharedHub => hubs.where((h) => h.id == shared.home).firstOrNull ?? hubs.firstOrNull;

  /// Why the hub does not have the last changes: it is 'old' or did not 'answer'. Empty when all is well.
  String sharedTrouble = '';
  Future<void> _sharing = Future.value();
  bool _shareSoon = false;

  /// Tells the hub what this device has changed and takes what the others have. Nothing of it needs a new connection.
  Future<void> shareChoice() {
    if (_shareSoon) return _sharing; // it has not begun yet and takes everything along
    _shareSoon = true;
    return _oneByOne(() async {
      _shareSoon = false;
      final hub = sharedHub;
      if (hub == null || profile(hub)?.revoked == true) return;
      if (!shared.on && shared.hub != hub.id) return; // switched off, and that holds for a new hub too
      await _shareWith(hub);
    });
  }

  Future<void> _oneByOne(Future<void> Function() job) => _sharing = _sharing
      .then((_) => job())
      .catchError((Object e) => debugPrint('shared: $e')); // the next one must still come

  Future<void> _shareWith(Hub hub, {bool? on}) async {
    var trouble = '';
    try {
      var common = await Api.choice(hub);
      final lines = common == null ? null : shared.news(needs, hub.id, common, start: on == true);
      final sent = {for (final line in lines ?? const []) line['id'] as String: shared.at[line['id']]};
      if (common != null && (on != null || common.on && lines!.isNotEmpty)) {
        common = await Api.choice(hub, lines: on == false ? const [] : lines, on: on);
      }
      if (common == null) {
        trouble = 'old';
      } else {
        await _takeCommon(hub, common, sent);
      }
    } on ApiError {
      trouble = 'answer';
    }
    if (trouble == sharedTrouble) return;
    sharedTrouble = trouble;
    notifyListeners();
  }

  Future<void> _takeCommon(Hub hub, Common common, Map<String, int?> sent) async {
    final before = jsonEncode(shared.toJson()), ways = {...needs};
    void edit() => shared.merge(needs, hub.id, common, sent);
    edit();
    if (!mapEquals(ways, needs)) {
      await guard(edit);
      await lookPast();
    } else if (jsonEncode(shared.toJson()) != before) {
      await change(edit, reconnect: false);
    }
  }

  /// For all devices of the person at once. Switched off, the hub forgets it, and every device goes on with its own copy.
  /// False when the hub could not be told: then nothing has changed.
  Future<bool> switchCommon({required bool on}) async {
    final hub = sharedHub;
    if (hub == null) return false;
    await _oneByOne(() => _shareWith(hub, on: on));
    return sharedTrouble.isEmpty && shared.on == on;
  }

  /// Another hub keeps it from now on, and the one before forgets it.
  Future<void> moveCommon(Hub to) async {
    final from = sharedHub;
    if (from == null || from.id == to.id) return;
    await change(() => shared.home = to.id, reconnect: false);
    unawaited(Api.choice(from, on: false).then((_) {}, onError: (_) {}));
    await shareChoice();
  }

  /// This device keeps its own way for [id], whatever the others choose. Or it no longer does, and they take its way.
  Future<void> keepAlone(String id, {required bool alone}) async {
    await change(() => alone ? shared.alone.add(id) : (shared..touch(id)).alone.remove(id), reconnect: false);
    if (!alone) unawaited(shareChoice());
  }

  /// Single sites of the older lists that can join the common choice. An address or a whole zone cannot.
  List<String> get movable => [
    for (final site in {...sites, ...inside})
      if (site.contains('.') && !site.contains('/') && !needs.containsKey(site)) site,
  ];

  Future<void> moveLists() async {
    final moving = movable;
    await change(() {
      for (final site in moving) {
        needs[site] = inside.contains(site) ? Need.vpn : Need.direct;
        shared.touch(site);
      }
      sites.removeWhere(moving.contains);
      inside.removeWhere(moving.contains);
    });
    unawaited(shareChoice());
  }

  Future<void> lookPast() async {
    try {
      final next = await Native.openedPast();
      if (mapEquals(next, past)) return;
      past = next;
      notifyListeners();
    } on PlatformException catch (e) {
      debugPrint('past: $e');
    }
  }

  /// The advice that waits for an answer.
  Advice? get adviceNow => switch (advice) {
    final a? when usage && !a.answered && !needs.containsKey(a.id) && a.age < Advice.stays => a,
    _ => null,
  };

  Future<void> answerAdvice({bool never = false}) => change(() {
    advice?.answered = true;
    if (never && advice != null && !quiet.contains(advice!.id)) quiet.add(advice!.id);
  }, reconnect: false);

  DateTime _sought = DateTime(0);

  /// Finds a service that takes much of the VPN and may do without it. Not more often than once a week, and nothing
  /// changes until the person agrees.
  Future<void> seekAdvice() async {
    final now = DateTime.now();
    if (!usage || status.state != 'on' || onlySites || onlyApps || now.difference(_sought) < Advice.looks) return;
    if (advice case final last? when last.age < Advice.apart) return;
    _sought = now;
    try {
      await lookPast();
      final items = (await Native.used(30)).items, all = items.fold(0, (sum, i) => sum + i.vpn);
      for (final item in [...items]..sort((a, b) => b.vpn.compareTo(a.vpn))) {
        if (item.vpn < Advice.least || item.vpn < all * Advice.share) return;
        if (!canChoose(item.kind) || item.kind == 'site' || needs.containsKey(item.id) || quiet.contains(item.id)) {
          continue;
        }
        if (!const [null, 'opens', 'unsure'].contains(past[item.id]?.result)) continue;
        final service = await Native.aboutService(item.id);
        if (service == null || (await led(service.sites.take(100))).isNotEmpty) continue;
        final next = Advice(id: item.id, name: item.name, vpn: item.vpn, all: all, at: now);
        return await change(() => advice = next, reconnect: false);
      }
    } on PlatformException catch (e) {
      debugPrint('advice: $e');
    }
  }

  /// Without the counting nothing of it stays, the advice included.
  Future<void> count({required bool on}) => guard(() {
    usage = on;
    if (!on) advice = null;
  });

  Future<void> forgetUsed() async {
    await Native.forgetUsed();
    past = const {};
    await change(() => advice = null, reconnect: false);
  }

  /// The list of the hub that the VPN uses. An iPhone has no memory for it, see core/iphone/fit.go.
  HubList? get fraudList => onIPhone ? null : profile(active)?.lists['fraud'];
  bool get closesFraud => fraud && fraudList != null;

  /// A site of fraud that was closed a moment ago, until the person has looked. Null otherwise.
  String? get closedNews => switch (status.fraud) {
    final news? when news.at.isAfter(_looked) && DateTime.now().difference(news.at).inMinutes < 10 => news.site,
    _ => null,
  };
  DateTime _looked = DateTime(0);
  void looked() {
    _looked = DateTime.now();
    notifyListeners();
  }

  /// Another city, and so its hub. An empty [server] is "Auto".
  Future<void> choose(Hub hub, String server) => change(() {
    activate(hub);
    hub.server = server;
  });

  /// Without a hub there is nothing to pick.
  void activate(Hub hub) => hub.isAlone ? null : activeId = hub.id;

  /// Leaves out the server that stands before the city.
  Future<void> goStraight() => change(() => active?.through = '');

  static String get notSaved => trDevice(
    'Телефон не смог сохранить изменения. Освободите место и попробуйте ещё раз',
    'The phone could not save the changes. Free some space and try again',
  );

  /// Shows a text to the person.
  void Function(String text)? onProblem;

  Future<void> _save(void Function() edit) {
    _unsaved.add(edit);
    final saving = _saving.then((_) => _saveAll()); // one after another, or an older one could win
    _saving = saving.catchError((_) {});
    return saving;
  }

  /// When the terminal was faster, its changes come first and the new ones are made once more on top of them.
  Future<void> _saveAll() async {
    for (var left = 5; _unsaved.isNotEmpty; left--) {
      final count = _unsaved.length, text = jsonEncode(toJson());
      if (await Native.save(text, _known)) {
        _known = _revision(text);
        _unsaved.removeRange(0, count);
      } else if (left == 0) {
        throw PlatformException(code: 'busy');
      } else {
        await _reload();
      }
    }
  }

  /// Takes the choices that another program has saved.
  Future<void> _reload() async {
    final text = await Native.read('state') ?? '';
    if (text.isEmpty || _revision(text) == _known) return;
    _take(text);
    for (final edit in _unsaved) {
      edit();
    }
    for (final hub in [...hubs]) {
      await _readProfile(hub); // the choice may be a city that is new
    }
    await _findLed();
    notifyListeners();
  }

  // --- hubs ---

  /// A phone is one device of a hub, so connecting to the same hub again replaces the older connection.
  /// A VPN that is on stays with its hub: the new one has no keys yet. The first hub takes the city that was chosen
  /// without it.
  Future<void> add(Hub hub, {bool keepSites = false}) async {
    final older = hubs.where((h) => addressesOf(h).contains(hub.url)).toList();
    if (older.firstOrNull case final same?) hub.takeSettings(same, sites: keepSites);
    final busy = !status.off && !older.any((h) => h.id == status.hub), before = activeId, first = hubs.isEmpty;
    void join() {
      if (!hubs.contains(hub)) hubs.add(hub);
      if (first && ownFile(alone.server) != null) hub.server = alone.server;
      if (first || !busy) activeId = hub.id;
    }

    join();
    try {
      await _save(join);
    } on PlatformException {
      _unsaved.remove(join);
      hubs.remove(hub);
      activeId = before;
      unawaited(Api.disconnect(hub).catchError((_) {})); // or the hub would keep a device that nobody uses
      throw ApiError(notSaved);
    }
    notifyListeners();
    await refresh(hub);
    for (final h in older) {
      await remove(h);
    }
  }

  Set<String> addressesOf(Hub hub) => {hub.url, ...?profile(hub)?.addresses};

  /// The person knows another address of the same hub. Throws an [ApiError] when the hub is not there.
  Future<void> move(Hub hub, String typed) async {
    final url = await Api.sameHub(hub, typed);
    await change(() => hub.moveTo(url), reconnect: false);
    await refresh(hub);
  }

  /// Forgets the hub on this phone and tells the hub. False when the hub could not be told.
  Future<bool> remove(Hub hub) async {
    var told = true;
    if (profile(hub)?.revoked != true) {
      try {
        await Api.disconnect(hub);
      } catch (_) {
        told = false; // whatever happened there, here the hub goes away
      }
    }
    final paused = status.pause != null && hub.id == activeId;
    if (status.off ? status.shut || paused : status.hub == hub.id) {
      _restart?.cancel();
      await Native.stop();
    }
    await change(() {
      hubs.remove(hub);
      profiles.remove(hub.id);
      offline.remove(hub.id);
      if (activeId != hub.id) return;
      activeId = hubs.firstOrNull?.id ?? '';
      if (hubs.isEmpty && ownFile(hub.server) != null) alone.server = hub.server; // the person has chosen this city
    }, reconnect: false);
    await Native.forget(hub.id);
    return told;
  }

  Future<void> _readProfile(Hub hub) async {
    try {
      final text = await Native.read('profile-${hub.id}');
      if (text == null || !hubs.contains(hub)) return;
      final known = profiles[hub.id] = Profile.fromJson(jsonDecode(text) as Map<String, dynamic>);
      if (known.url != hub.url) return; // the person has just typed another address
      if (known.address.isNotEmpty) hub._at = known.address;
      final main = known.addresses.firstOrNull;
      if (main != null && main != hub.url && main == known.address) {
        unawaited(
          change(() => hub.moveTo(main), reconnect: false),
        ); // the hub has moved, and nobody has to sign in again
      }
    } catch (e) {
      debugPrint('profile of ${hub.id}: $e'); // one bad hub must not stop the app from opening
    }
  }

  Future<void> refresh(Hub hub) async {
    final result = await Native.refresh(hub.id);
    if (!hubs.contains(hub)) return;
    result == 'offline' ? offline.add(hub.id) : offline.remove(hub.id);
    await _readProfile(hub);
    notifyListeners();
  }

  Future<void> refreshAll() => Future.wait([
    for (final hub in [...hubs]) refresh(hub),
  ]);

  // --- help ---

  /// The hub with a request for help that the person has not closed yet, the active one first.
  Hub? get asked => [?active, ...hubs].where((h) => profile(h)?.request != null).firstOrNull;

  /// Sends the request. Throws an [ApiError] when the hub did not take it.
  Future<void> askForHelp(Hub hub, String kind, String text, Map<String, Object> facts) async {
    final request = await Api.askForHelp(hub, kind, text, facts);
    await refresh(hub); // so that the saved profile knows it too
    profile(hub)?.request ??= request;
    notifyListeners();
  }

  Future<void> closeHelp(Hub hub) async {
    await Api.closeHelp(hub);
    await refresh(hub);
    profile(hub)?.request = null;
    notifyListeners();
  }

  // --- the switch ---

  Future<void> poll() async {
    Status next;
    try {
      next = Status(await Native.status());
    } on PlatformException {
      // what the service has closed stays closed without it
      next = Status({'state': 'off', 'error': 'no_service', if (status.lock.isNotEmpty) 'lock': status.lock});
    }
    if (next.install && onComputer) unawaited(installQuietly());
    if (next.saved != null && next.saved != _known && _unsaved.isEmpty) {
      _saving = _saving.then((_) => _reload()).catchError((Object e) => debugPrint('choices: $e'));
    }
    if (next.same(status)) return;
    status = next;
    notifyListeners();
  }

  /// Turns the VPN off, which opens the internet. Without the service an administrator has to allow it. False when it
  /// is still closed.
  Future<bool> openInternet() async {
    _restart?.cancel();
    for (var left = 3; left > 0; left--) {
      try {
        await Native.stop();
        await poll();
        return true;
      } on PlatformException {
        await Future<void>.delayed(const Duration(seconds: 1)); // it may be starting again
      }
    }
    try {
      await Native.openInternet();
    } on PlatformException catch (e) {
      debugPrint('open: $e');
      return false;
    }
    status = Status(const {'state': 'off'}); // nobody else will tell
    await poll();
    return true;
  }

  /// An iPhone does not let an app count the time for its VPN, and a phone that forbids the internet without the VPN
  /// would only cut the person off.
  bool get canPause => !status.off && !onIPhone && !status.lockdown;

  Future<void> pause(Duration length) => _order(() async {
    await _saving;
    await Native.pause(length);
  });

  /// The lengths to choose from, the shortest first.
  List<Duration> get pauses => [
    for (final minutes in {...usualPauses, if (ownPause > 0) ownPause}.toList()..sort()) Duration(minutes: minutes),
  ];

  /// A pause of a length that the person has set. It is offered from now on, a usual one is there anyway.
  Future<void> pauseOwn(int minutes) async {
    if (minutes != ownPause && !usualPauses.contains(minutes)) {
      unawaited(change(() => ownPause = minutes, reconnect: false));
    }
    await pause(Duration(minutes: minutes));
  }

  /// Ends a pause without the VPN.
  Future<void> keepOff() => _order(Native.stop);

  Future<void> _order(Future<void> Function() order) async {
    _restart?.cancel(); // a change made a moment ago must not turn the VPN on again
    try {
      await order();
    } on PlatformException catch (e) {
      debugPrint('switch: $e'); // the status below tells what is wrong
    }
    await poll();
  }

  /// False when the person did not allow the VPN.
  Future<bool> toggle() async {
    var allowed = true;
    await _order(() async {
      if (!status.off) return Native.stop();
      await _saving;
      allowed = await Native.start();
    });
    return allowed;
  }
}
