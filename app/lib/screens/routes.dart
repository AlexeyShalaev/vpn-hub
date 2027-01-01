import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../needs.dart';
import '../ui.dart';
import '../ways.dart';
import '../words.dart';
import 'apps.dart';
import 'needs.dart';
import 'sites.dart';
import 'traffic.dart';
import 'ways.dart';

String get routesTitle => tr('Что куда идёт', 'What goes where');

/// Sites, services and programs in one list, by the way that they go. Each of them has a page with one question: which way.
class RoutesScreen extends StatefulWidget {
  const RoutesScreen({super.key});

  @override
  State<RoutesScreen> createState() => _RoutesScreenState();
}

class _RoutesScreenState extends State<RoutesScreen> {
  static const _short = 6, _long = 60; // rows of a group, before and after "more"
  final _text = TextEditingController();
  late final Timer _timer;
  List<Used> _used = const [];
  final _services = <String, Service>{}; // what the ids of the choices mean
  Map<String, String> _led = const {}; // of the older lists and the choices, to a city
  Map<String, String> _apps = const {}; // names of the programs
  final _open = <String>{}; // groups that show more
  bool _asking = false;

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(const Duration(seconds: 10), (_) => _load());
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _load();
      _loadApps();
    });
  }

  @override
  void dispose() {
    _timer.cancel();
    _text.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    if (!mounted || _asking || WidgetsBinding.instance.lifecycleState == AppLifecycleState.paused) return;
    _asking = true;
    final model = ModelScope.read(context);
    try {
      final used = model.usage ? (await Native.used(30)).items : const <Used>[];
      for (final id in [...model.needs.keys]) {
        if (_services.containsKey(id)) continue;
        if (await Native.aboutService(id) case final service?) _services[id] = service;
      }
      final led = await model.led([
        ...(model.onlySites ? model.vpnSites : model.sites).take(5000),
        ...model.inside,
        for (final id in model.needs.keys) _ownSite(id),
      ]);
      await model.lookPast();
      if (mounted) {
        setState(() {
          _used = used;
          _led = led;
        });
      }
    } on PlatformException {
      // the service is starting again
    } finally {
      _asking = false;
    }
  }

  /// One name stands for the whole service: they all go one way.
  String _ownSite(String id) => id.contains('.') ? id : _services[id]?.sites.firstOrNull ?? id;

  Future<void> _loadApps() async {
    if (onIPhone) return;
    final model = ModelScope.read(context);
    if ([model.apps, model.vpnApps, model.appsInside].every((list) => list.isEmpty)) return;
    final apps = await Native.apps();
    if (mounted) setState(() => _apps = {for (final a in apps) a.id: a.name});
  }

  Future<void> _go(Widget screen) async {
    if (!onTv) FocusManager.instance.primaryFocus?.unfocus(); // or the keyboard is back together with this page
    await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => screen));
    if (!mounted) return;
    setState(_text.clear); // what was looked for is found
    await _load();
    await _loadApps();
  }

  Future<void> _openService(String id, String name) => _go(ServiceScreen(id, name));

  /// One thing has the same page wherever it goes. Only a mixture of sites has a page of its own.
  Future<void> _openWay(Way way) async {
    if (way.app.isNotEmpty) return _go(AppScreen(way.app, way.what));
    if (way.set.isNotEmpty) return _go(way.set == 'ai' ? WayScreen(way.id) : ServiceScreen(way.set, way.what));
    final service = await Native.aboutService(way.sites.first);
    if (!mounted) return;
    if (service != null && service.kind != 'site' && way.sites.every(service.sites.contains)) {
      return _go(ServiceScreen(service.id, service.name));
    }
    final only = way.sites.length == 1 && _plain(way.sites.single);
    await _go(only ? ServiceScreen(way.sites.single, way.sites.single) : WayScreen(way.id));
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, searches = _text.text.trim().isNotEmpty;
    return Page2(
      title: routesTitle,
      columns: true,
      children: [
        Rows(
          note: model.onlyApps && model.vpnApps.isNotEmpty
              ? tr(
                  'Через VPN идут только отмеченные приложения, остальные напрямую.',
                  'Only the marked apps use the VPN, all others go direct.',
                )
              : null,
          [
            RowTile(
              tr('Всё остальное', 'Everything else'),
              subtitle: tr('Чего нет в списке', 'What is not in the list'),
              leading: wayIcon(context, past: usesOnlyChosen(model)),
              value: needText(usesOnlyChosen(model) ? Need.direct : Need.vpn),
              onTap: () => _chooseRest(context, model),
            ),
          ],
        ),
        TextField(
          controller: _text,
          onChanged: (_) => setState(() {}),
          autocorrect: false,
          style: Styles.row,
          decoration: InputDecoration(
            isDense: true,
            contentPadding: EdgeInsets.symmetric(vertical: onComputer ? 13 : 16),
            hintText: onIPhone
                ? tr('Сайт или сервис', 'A site or a service')
                : tr('Сайт, сервис, программа', 'A site, a service, a program'),
            prefixIcon: Icon(Icons.add_rounded, color: context.c.text2, size: 22),
            suffixIcon: !searches
                ? null
                : IconButton(
                    tooltip: tr('Стереть', 'Clear'),
                    onPressed: () => setState(_text.clear),
                    icon: Icon(Icons.close_rounded, color: context.c.text2, size: 20),
                  ),
          ),
        ),
        const SizedBox(height: 14),
        if (searches)
          _Found(
            _text.text.trim(),
            go: _go,
            done: () {
              setState(_text.clear);
              _load();
            },
          )
        else
          ..._groups(context, model),
      ],
    );
  }

  static void _chooseRest(BuildContext context, AppModel model) => chooseOne(
    context,
    tr('Всё остальное', 'Everything else'),
    {false: needText(Need.vpn), true: needText(Need.direct)},
    usesOnlyChosen(model),
    (direct) {
      if (direct == usesOnlyChosen(model)) return;
      model.change(() => direct ? model.onlySites = true : model.onlySites = model.onlyApps = false);
    },
  );

  List<Widget> _groups(BuildContext context, AppModel model) {
    final used = {for (final u in _used) u.id: u.vpn + u.direct};
    String? took(String id) => (used[id] ?? 0) == 0 ? null : bytes(used[id]!);

    Widget app(String id) => RowTile(
      _apps[id] ?? id.split('/').lastWhere((part) => part.isNotEmpty, orElse: () => id),
      leading: SizedBox.square(dimension: 24, child: appIcon(id)),
      subtitle: tr('Приложение', 'An app'),
      onTap: () => _go(AppScreen(id, _apps[id] ?? id)),
    );
    // a network or a whole zone has no page: there is nothing to check
    Widget site(String site, {required bool past, required List<String> list}) => !_plain(site)
        ? RemoveTile(shownSite(site), onRemove: () => model.change(() => list.remove(site)))
        : RowTile(
            site,
            leading: wayIcon(context, past: past),
            value: took(site),
            onTap: () => _openService(site, site),
          );
    Widget service(String id, {String? about}) {
      final name = _services[id]?.name ?? id;
      return RowTile(
        name,
        leading: wayIcon(context, past: model.needNow(id) == Need.direct),
        subtitle: about,
        value: took(id),
        onTap: () => _openService(id, name),
      );
    }

    // what has a city stands there only
    final needs = [...model.needs.entries.where((e) => !_led.containsKey(_ownSite(e.key)))]
      ..sort((a, b) => (used[b.key] ?? 0).compareTo(used[a.key] ?? 0));
    final sites = model.onlySites ? model.vpnSites : model.sites;
    List<Widget> chosen(Need way) => [
      for (final e in needs)
        if (e.value == way)
          service(
            e.key,
            about: way != Need.auto
                ? null
                : model.needNow(e.key) == Need.direct
                ? tr('Сейчас напрямую', 'Now direct')
                : tr('Сейчас через VPN', 'Now in the VPN'),
          ),
    ];
    final own = [
      for (final s in sites)
        if (!_led.containsKey(s)) site(s, past: !model.onlySites, list: sites),
    ];
    final rest = [
      for (final u in _used)
        if (canChoose(u.kind) && !model.needs.containsKey(u.id) && model.listed(u.id) == null) u,
    ].take(5);

    return [
      ..._group('direct', needText(Need.direct), [
        ..._readyLists(context, model),
        ...chosen(Need.direct),
        if (!model.onlySites) ...own,
        if (!model.onlyApps && !onIPhone)
          for (final id in model.apps)
            if (model.appWay(id) == null) app(id),
      ]),
      if (!onIPhone)
        ..._group('ways', tr('Своим городом', 'Through a city of their own'), [
          for (final w in model.ways)
            RowTile(
              w.what,
              leading: w.app.isEmpty ? Icon(iconOfWay(w)) : SizedBox.square(dimension: 24, child: appIcon(w.app)),
              subtitle: aboutWay(model, w),
              subtitleColor: model.wayState(w) == WayState.fine ? null : context.c.warn,
              onTap: () => _openWay(w),
            ),
        ], note: waysNote(model)),
      ..._group('vpn', needText(Need.vpn), [
        ...chosen(Need.vpn),
        if (model.onlySites) ...own,
        if (!model.onlySites)
          for (final s in model.inside)
            if (!_led.containsKey(s)) site(s, past: false, list: model.inside),
        if (!onIPhone)
          for (final id
              in model.onlyApps
                  ? model.vpnApps
                  : model.russianAppsPast
                  ? model.appsInside
                  : const <String>[])
            if (model.appWay(id) == null) app(id),
      ]),
      ..._group('auto', tr('Выбирается само', 'Chosen by itself'), chosen(Need.auto)),
      if (rest.isNotEmpty)
        Rows(
          title: tr('Вы ещё не выбирали', 'Not chosen yet'),
          note: tr('Числа: сколько занято за 30 дней.', 'The numbers: how much it took in 30 days.'),
          [
            for (final u in rest)
              RowTile(
                u.name,
                leading: wayIcon(context, past: u.direct > u.vpn),
                subtitle: needText(u.direct > u.vpn ? Need.direct : Need.vpn),
                value: bytes(u.vpn + u.direct),
                onTap: () => _openService(u.id, u.name),
              ),
          ],
        ),
      Rows([
        RowTile(
          tr('Открыто сейчас', 'Open now'),
          subtitle: tr('Сайты, которые открыты в эту минуту', 'The sites that are open this minute'),
          onTap: () => _go(const TrafficScreen()),
        ),
        RowTile(
          needsTitle,
          subtitle: tr('Что сколько занимает', 'What takes how much'),
          onTap: () => _go(const NeedsScreen()),
        ),
        if (!onIPhone) RowTile(tr('Приложения', 'Apps'), value: appsText(model), onTap: () => _go(const AppsScreen())),
        RowTile(
          sitesTitle,
          subtitle: tr('Сразу несколько, из файла и в файл', 'Several at once, from a file and to a file'),
          value: sites.isEmpty ? null : '${sites.length}',
          onTap: () => _go(const SitesScreen()),
        ),
        if (model.usage || model.hubs.isNotEmpty) RowTile(settingsTitle, onTap: () => _go(const CountingScreen())),
      ]),
    ];
  }

  static bool _plain(String site) => site.contains('.') && !site.contains('/');

  List<Widget> _group(String id, String title, List<Widget> rows, {String? note}) {
    if (rows.isEmpty) return const [];
    final open = _open.contains(id), most = open ? _long : _short, more = rows.length - most;
    return [
      Rows(title: title, note: note, [
        ...more > 1 ? rows.take(most) : rows,
        if (more > 1)
          RowTile(
            tr('Ещё $more', '$more more'),
            trailing: Icon(open ? Icons.chevron_right_rounded : Icons.expand_more_rounded, color: context.c.text2),
            onTap: () => open ? _go(const SitesScreen()) : setState(() => _open.add(id)),
          ),
      ]),
    ];
  }

  static List<Widget> _readyLists(BuildContext context, AppModel model) {
    if (model.onlySites) return const [];
    final hub = model.active, hubSites = model.profile(hub)?.sites ?? const [];
    SwitchTile ready(String id, String title, String about) => SwitchTile(
      title,
      about: about,
      on: model.lists.contains(id),
      onChanged: (on) => model.change(() => on ? model.lists.add(id) : model.lists.remove(id)),
    );
    return [
      ready(
        'ru',
        tr('Российские сайты', 'Russian sites'),
        tr('Яндекс, VK, магазины, банки, Госуслуги', 'Yandex, VK, shops, banks, state services'),
      ),
      if (onAndroid && !model.onlyApps)
        SwitchTile(
          tr('Российские приложения', 'Russian apps'),
          subtitle: model.status.lockdown
              ? trDevice(
                  'Сейчас через VPN: телефону запрещён интернет без него',
                  'In the VPN now: the phone forbids the internet without it',
                )
              : null,
          about: tr('И те, что вы установите потом', 'Also those you install later'),
          on: model.russianApps,
          onChanged: (on) => model.change(() => model.russianApps = on),
        ),
      if (!model.lists.contains('ru')) ...[
        ready(
          'banks',
          tr('Российские банки', 'Russian banks'),
          tr('Сбер, Т-Банк, ВТБ и другие', 'Sber, T-Bank, VTB and others'),
        ),
        ready('gov', tr('Госуслуги и госсайты', 'Government sites'), 'gosuslugi.ru, nalog.gov.ru, mos.ru'),
      ],
      if (hub != null && hubSites.isNotEmpty)
        SwitchTile(
          tr('Список хаба «${hub.name}»', 'List of ${hub.name}'),
          about: count(hubSites.length, ('адрес', 'адреса', 'адресов'), ('address', 'addresses')),
          on: hub.hubSites,
          onChanged: (on) => model.change(() => hub.hubSites = on),
        ),
    ];
  }
}

/// What the person may mean by the text. A tap leads to the page with the question.
class _Found extends StatefulWidget {
  const _Found(this.text, {required this.go, required this.done});
  final String text;
  final Future<void> Function(Widget screen) go;
  final VoidCallback done;

  @override
  State<_Found> createState() => _FoundState();
}

class _FoundState extends State<_Found> {
  static final _between = RegExp(r'[\s,;]+');
  Future<List<({String id, String name, bool russian})>>? _apps;
  List<Widget>? _rows;
  int _turn = 0;

  @override
  void initState() {
    super.initState();
    _look();
  }

  @override
  void didUpdateWidget(_Found old) {
    super.didUpdateWidget(old);
    if (old.text != widget.text) _look();
  }

  Future<void> _look() async {
    final turn = ++_turn, text = widget.text, low = text.toLowerCase();
    try {
      final rows = await _several(text) ?? [...await _services(low), ...await _site(text), ...await _programs(low)];
      if (mounted && turn == _turn) setState(() => _rows = rows); // an older answer comes too late
    } on PlatformException {
      // the service is starting again
    }
  }

  /// A pasted list goes into the list at once.
  Future<List<Widget>?> _several(String text) async {
    final parts = text.split(_between);
    if (parts.length < 2) return null;
    final (good, _) = await cleanSites(parts);
    if (good.length < 2 || !mounted) return null;
    return [_add(tr('Добавить сайты: ${good.length}', 'Add ${good.length} sites'), good)];
  }

  Widget _add(String title, List<String> sites) {
    final only = ModelScope.read(context).onlySites;
    return RowTile(
      title,
      leading: const Icon(Icons.playlist_add_rounded),
      subtitle: only ? tr('Пойдут через VPN', 'They will use the VPN') : tr('Пойдут напрямую', 'They will go direct'),
      onTap: () async {
        await addSites(context, ModelScope.read(context), sites);
        widget.done();
      },
    );
  }

  Future<List<Widget>> _services(String text) async => [
    if (!onIPhone && RegExp(r'^(ии|ai|нейро|chatgpt|claude|gemini)').hasMatch(text))
      RowTile(
        setName('ai'),
        leading: const Icon(Icons.auto_awesome_outlined),
        subtitle: tr('ChatGPT, Claude, Gemini: выбрать город', 'ChatGPT, Claude, Gemini: choose a city'),
        onTap: () {
          final model = ModelScope.read(context);
          final way = model.ways.where((w) => w.set == 'ai').firstOrNull;
          widget.go(way == null ? WhereScreen(Way(set: 'ai', server: '')) : WayScreen(way.id));
        },
      ),
    for (final s in (await Native.findServices(text)).take(5))
      RowTile(
        s.name,
        leading: const Icon(Icons.widgets_outlined),
        subtitle: tr('Сервис со всеми его сайтами', 'The service with all its sites'),
        onTap: () => widget.go(ServiceScreen(s.id, s.name)),
      ),
  ];

  Future<List<Widget>> _site(String text) async {
    final site = await Native.site(text);
    if (site == null || !mounted || !site.contains(RegExp('[./]'))) {
      return const [];
    }
    if (site.contains('/')) {
      return [
        _add(shownSite(site), [site]),
      ];
    }
    final service = await Native.aboutService(site);
    return [
      if (service != null && service.kind != 'site' && canChoose(service.kind))
        RowTile(
          service.name,
          leading: const Icon(Icons.widgets_outlined),
          subtitle: tr('$site и другие сайты сервиса', '$site and the other sites of the service'),
          onTap: () => widget.go(ServiceScreen(service.id, service.name)),
        )
      else
        RowTile(
          site,
          leading: const Icon(Icons.public_rounded),
          subtitle: tr('Сайт с поддоменами', 'The site with its subdomains'),
          onTap: () => widget.go(ServiceScreen(site, site)),
        ),
    ];
  }

  Future<List<Widget>> _programs(String text) async {
    if (onIPhone) return const [];
    final apps = await (_apps ??= Native.apps());
    return [
      for (final a in apps.where((a) => ' ${a.name.toLowerCase()}'.contains(' $text')).take(6))
        RowTile(
          a.name,
          leading: SizedBox.square(dimension: 24, child: appIcon(a.id)),
          subtitle: tr('Приложение', 'An app'),
          onTap: () => widget.go(AppScreen(a.id, a.name)),
        ),
    ];
  }

  @override
  Widget build(BuildContext context) => switch (_rows) {
    null => const SizedBox.shrink(),
    [] => Text(
      tr(
        'Ничего не нашлось. Впишите адрес сайта, например example.com.',
        'Nothing found. Enter the address of a site, for example example.com.',
      ),
      style: Styles.body(context),
    ),
    final rows => Rows(rows),
  };
}
