import 'i18n.dart';
import 'model.dart';
import 'native.dart';
import 'own.dart';

/// One line of "Own ways": some sites, a ready set or a program, and the server that they use while everything else goes
/// the usual way, see core/ways.go.
class Way {
  Way({
    String? id,
    this.sites = const [],
    this.app = '',
    this.title = '',
    this.set = '',
    required this.server,
    this.proto = '',
    this.name = '',
  }) : id = id ?? Own.newId();

  Way.fromJson(Map<String, dynamic> j)
    : this(
        id: j['id'] as String?,
        sites: [...?(j['sites'] as List?)?.cast<String>()],
        app: j['app'] as String? ?? '',
        title: j['title'] as String? ?? '',
        set: j['set'] as String? ?? '',
        server: j['server'] as String? ?? '',
        proto: j['proto'] as String? ?? '',
        name: j['name'] as String? ?? '',
      );

  final String id;
  List<String> sites;
  final String app;
  String title; // of the program, or of the service that the sites belong to
  final String set; // one of [readySets]
  String server; // of the hub, or a WireGuard file of the person
  String proto; // empty: chosen automatically
  String name; // of the server, for a device that does not know it

  Map<String, dynamic> toJson() => {
    'id': id, 'sites': sites, 'app': app, 'title': title, 'set': set, 'server': server, 'proto': proto, 'name': name, //
  };

  bool get isOwn => server.startsWith('own-');

  /// Only this service or site, not a wider one.
  bool leads(String id, List<String> of) => set == id || sites.any(of.contains);

  /// Short enough for one line.
  String get what => switch (this) {
    _ when set.isNotEmpty => setName(set),
    _ when title.isNotEmpty => title,
    _ when app.isNotEmpty => app,
    _ when sites.length > 1 => tr(
      '${shownSite(sites.first)} и ещё\u00a0${sites.length - 1}',
      '${shownSite(sites.first)} and ${sites.length - 1} more',
    ),
    _ => sites.isEmpty ? '' : shownSite(sites.single),
  };
}

const readySets = ['youtube', 'telegram', 'ai'];

String setName(String id) => switch (id) {
  'youtube' => 'YouTube',
  'telegram' => 'Telegram',
  _ => tr('ИИ-сервисы', 'AI services'),
};

String shownSite(String site) => site.endsWith('/32') ? site.substring(0, site.length - 3) : site;

/// Fine, or what happens to the sites of a way whose server is silent.
enum WayState { fine, usual, closed }

extension OwnWays on AppModel {
  Way? way(String id) => ways.where((w) => w.id == id).firstOrNull;

  /// The way that a program has got.
  Way? appWay(String app) => ways.where((w) => w.app == app).firstOrNull;

  /// The files that can take somebody else's sites.
  Iterable<Own> get wholeFiles => own.where((o) => o.whole);

  String placeOf(Way w) =>
      profile(active)?.servers.where((s) => s.id == w.server).firstOrNull?.name ??
      ownFile(w.server)?.name ??
      (w.name.isEmpty ? tr('город, которого больше нет', 'a city that is gone') : w.name);

  WayState wayState(Way w) {
    if (w.isOwn) {
      final file = ownFile(w.server);
      final works = file != null && file.on && file.whole && !ownSilent(file);
      return works ? WayState.fine : WayState.closed;
    }
    final server = profile(active)?.servers.where((s) => s.id == w.server).firstOrNull;
    final ready = server?.connections.any((c) => c.ready && (w.proto.isEmpty || c.proto == w.proto)) ?? false;
    return !ready || status.way(w.server, w.proto) == 'away' ? WayState.usual : WayState.fine;
  }

  /// Where the ways lead these sites. The others are missing.
  Future<Map<String, String>> led(Iterable<String> sites) async {
    if (ways.isEmpty || sites.isEmpty || onIPhone) return const {};
    final servers = await Native.led({
      'sites': [...sites],
      'ways': [for (final w in ways) w.toJson()],
    });
    return {
      for (final MapEntry(:key, :value) in servers.entries)
        if (ways.where((w) => w.server == value.split('/').first).firstOrNull case final way?) key: placeOf(way),
    };
  }

  /// The way of a whole service, or of a site that is in none. Null when it goes the usual way.
  Future<Way?> leading(String id, String kind, List<String> sites) async {
    if (ways.isEmpty || onIPhone) return null;
    if (ways.where((w) => w.leads(id, sites)).firstOrNull case final way?) return way;
    // a wider one: a zone around the site, or a set of several services
    final servers = await Native.led({
      'sites': [...sites.take(100)],
      'ways': [for (final w in ways) w.toJson()],
    });
    final there = ways.where((w) => servers.values.any((to) => to.split('/').first == w.server));
    return there.where((w) => w.set == kind).firstOrNull ?? there.firstOrNull;
  }

  /// A service goes the usual way again.
  Future<void> release(String id, Iterable<String> sites) => change(() {
    ways.removeWhere((w) => w.set == id);
    _take(sites);
  });

  /// Adds a way. What it leads does not stay in another one.
  Future<void> addWay(Way next) => change(() {
    _take(next.sites, except: next.id);
    ways.removeWhere(
      (w) =>
          w.id == next.id || (next.set.isNotEmpty && w.set == next.set) || (next.app.isNotEmpty && w.app == next.app),
    );
    ways.add(next);
    ownFile(next.server)?.on = true;
  });

  Future<void> leadWay(String id, {String? server, String? name, String? proto}) => change(() {
    final w = way(id);
    if (w == null) return;
    if (server != null && server != w.server) {
      w
        ..server = server
        ..proto = '';
    }
    w
      ..name = name ?? w.name
      ..proto = proto ?? w.proto;
    if (server != null) ownFile(server)?.on = true;
  });

  Future<void> siteInWay(String id, Iterable<String> sites, {bool remove = false}) => change(() {
    final w = way(id);
    if (w == null) return;
    if (remove) {
      _take(sites);
    } else {
      _take(sites, except: id);
      w
        ..sites = [...w.sites, ...sites.where((s) => !w.sites.contains(s))]
        ..title = ''; // no longer one service
    }
  });

  Future<void> removeWay(String id) => change(() => ways.removeWhere((w) => w.id == id));

  void _take(Iterable<String> sites, {String except = ''}) {
    for (final w in [...ways.where((w) => w.id != except && w.sites.isNotEmpty)]) {
      w.sites = [...w.sites.where((s) => !sites.contains(s))];
      if (w.sites.isEmpty) ways.remove(w);
    }
  }
}
