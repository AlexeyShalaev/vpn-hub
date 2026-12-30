import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../needs.dart';
import '../ui.dart';
import '../ways.dart';
import 'ways.dart';

typedef _App = ({String id, String name, bool russian});

/// Russian apps are marked by themselves, until the person clears the mark.
bool _itself(AppModel model, bool russian) => russian && model.russianAppsPast;

bool _marked(AppModel model, String app, {required bool russian}) =>
    (model.onlyApps ? model.vpnApps : model.apps).contains(app) ||
    (_itself(model, russian) && !model.appsInside.contains(app));

void _mark(AppModel model, String app, {required bool russian, required bool on}) {
  final chosen = model.onlyApps ? model.vpnApps : model.apps, itself = _itself(model, russian);
  if (!on) chosen.remove(app);
  if (on && !itself && !chosen.contains(app)) chosen.add(app);
  if (itself) on ? model.appsInside.remove(app) : model.appsInside.add(app);
}

/// How many, for a row that leads to the list.
String appsText(AppModel model) => model.onlyApps && model.vpnApps.isNotEmpty
    ? tr('Только ${model.vpnApps.length}', 'Only ${model.vpnApps.length}')
    : model.russianAppsPast
    ? tr('Российские', 'Russian') + (model.apps.isEmpty ? '' : ' + ${model.apps.length}')
    : model.onlyApps || model.apps.isEmpty
    ? tr('Все через VPN', 'All in the VPN')
    : '${model.apps.length}';

/// One program and the question which way it goes.
class AppScreen extends StatefulWidget {
  const AppScreen(this.id, this.name, {super.key});
  final String id, name;

  @override
  State<AppScreen> createState() => _AppScreenState();
}

class _AppScreenState extends State<AppScreen> {
  bool _russian = false;

  @override
  void initState() {
    super.initState();
    if (onAndroid) {
      Native.apps().then((apps) {
        if (mounted) setState(() => _russian = apps.any((a) => a.id == widget.id && a.russian));
      });
    }
  }

  void _lead(AppModel model, {required bool direct}) {
    // without a marked app all of them use the VPN, and then the list of those past it is the one to have
    if (direct) model.vpnApps.remove(widget.id);
    if (model.vpnApps.isEmpty) model.onlyApps = false;
    final mark = direct != model.onlyApps;
    if (_marked(model, widget.id, russian: _russian) != mark) _mark(model, widget.id, russian: _russian, on: mark);
  }

  Future<void> _choose(AppModel model, {required bool direct}) => model.change(() {
    model.ways.removeWhere((w) => w.app == widget.id);
    _lead(model, direct: direct);
  });

  Future<void> _chooseCity(AppModel model) async {
    final way = model.appWay(widget.id) ?? Way(app: widget.id, title: widget.name, server: '');
    await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => WhereScreen(way)));
    // past the VPN there are no cities
    if (model.appWay(widget.id) != null && _direct(model)) await model.change(() => _lead(model, direct: false));
  }

  bool _direct(AppModel model) =>
      _marked(model, widget.id, russian: _russian) != (model.onlyApps && model.vpnApps.isNotEmpty);

  @override
  Widget build(BuildContext context) {
    final model = context.model, way = model.appWay(widget.id), direct = _direct(model);
    return Page2(
      title: widget.name,
      children: [
        Rows(
          title: tr('Куда пускать', 'Which way'),
          note: direct && way == null && model.status.lockdown
              ? trDevice(
                  'Телефону запрещён интернет без VPN, поэтому напрямую приложение останется без интернета.',
                  'The phone forbids the internet without the VPN, so the app has none when it goes direct.',
                )
              : null,
          [
            ChoiceTile(
              needText(Need.vpn),
              subtitle: model.onlySites
                  ? tr('Но только сайты, которые выбраны для VPN', 'But only the sites that are chosen for the VPN')
                  : tr('Кроме сайтов, которые идут напрямую', 'Except for the sites that go direct'),
              selected: way == null && !direct,
              onTap: () => _choose(model, direct: false),
            ),
            ChoiceTile(
              needText(Need.direct),
              subtitle: model.onlyApps && model.vpnApps.isNotEmpty
                  ? tr('Как все остальные приложения', 'Like all other apps')
                  : tr('Всё, что оно открывает, мимо VPN', 'Everything it opens goes past the VPN'),
              selected: way == null && direct,
              onTap: () => _choose(model, direct: true),
            ),
            if (programsHaveWays(model))
              ChoiceTile(
                tr('Через один город', 'Through one city'),
                subtitle: way == null ? tr('Всё, что оно открывает', 'Everything that it opens') : aboutWay(model, way),
                selected: way != null,
                onTap: () => _chooseCity(model),
              ),
          ],
        ),
        if (way != null) WayDetails(way),
      ],
    );
  }
}

/// Which apps go past the VPN, or which are the only ones in it.
class AppsScreen extends StatefulWidget {
  const AppsScreen({super.key});

  @override
  State<AppsScreen> createState() => _AppsScreenState();
}

class _AppsScreenState extends State<AppsScreen> {
  List<_App>? _apps;
  Set<String> _first = {}; // chosen when the screen was opened: rows must not jump under the finger
  String _filter = '';

  @override
  void initState() {
    super.initState();
    Native.apps().then((apps) {
      if (!mounted) return;
      final model = context.model, known = {for (final a in apps) a.id};
      // marked, but removed from here since then: it must stay possible to clear the mark
      for (final id in {...model.apps, ...model.vpnApps}.difference(known)) {
        apps.add((id: id, name: id.split('/').lastWhere((part) => part.isNotEmpty, orElse: () => id), russian: false));
      }
      setState(() {
        _apps = apps..sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase()));
        _pin();
      });
    });
  }

  void _pin() => _first = {
    for (final a in _apps ?? const <_App>[])
      if (_itself(context.model, a.russian) || _marked(context.model, a.id, russian: a.russian)) a.id,
  };

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final shown = [
      for (final a in _apps ?? const <_App>[])
        if (a.name.toLowerCase().contains(_filter) || a.id.contains(_filter)) a,
    ];
    final rows = [...shown.where((a) => _first.contains(a.id)), ...shown.where((a) => !_first.contains(a.id))];
    void mode(bool only) => setState(() {
      model.change(() => model.onlyApps = only);
      _pin();
    });

    final side = onTv ? 120.0 : 20.0;
    return Scaffold(
      appBar: onTv
          ? null
          : AppBar(
              backgroundColor: context.c.bg,
              surfaceTintColor: Colors.transparent,
              scrolledUnderElevation: 0,
              toolbarHeight: 52,
            ),
      body: SafeArea(
        top: false,
        child: CustomScrollView(
          slivers: [
            SliverPadding(
              padding: EdgeInsets.fromLTRB(side, onTv ? 36 : 4, side, 0),
              sliver: SliverList.list(
                children: [
                  Semantics(header: true, child: Text(tr('Приложения', 'Apps'), style: Styles.title)),
                  const SizedBox(height: 20),
                  Rows(
                    note: model.onlyApps && model.vpnApps.isEmpty
                        ? tr(
                            'Пока ничего не отмечено, через VPN идут все приложения.',
                            'Nothing is marked yet, so all apps use the VPN.',
                          )
                        : model.onlyApps
                        ? tr(
                            'Остальные приложения ходят в интернет напрямую.',
                            'All other apps use the internet directly.',
                          )
                        : model.russianAppsPast
                        ? tr(
                            'Отмеченные приложения ходят в интернет напрямую. Российские отмечены сразу: с VPN они часто не работают. Снимите отметку, чтобы вернуть приложение в VPN.',
                            'Marked apps use the internet directly. Russian ones are marked already: they often refuse to work with a VPN. Clear the mark to take an app back into the VPN.',
                          )
                        : tr(
                            'Отмеченное приложение ходит в интернет напрямую. Это помогает, если банк не работает через VPN.',
                            'A marked app uses the internet directly. This helps when a bank refuses to work in a VPN.',
                          ),
                    [
                      ChoiceTile(
                        tr('Все через VPN, кроме отмеченных', 'All in the VPN except the marked'),
                        selected: !model.onlyApps,
                        onTap: () => mode(false),
                      ),
                      ChoiceTile(
                        tr('Через VPN только отмеченные', 'Only the marked in the VPN'),
                        selected: model.onlyApps,
                        onTap: () => mode(true),
                      ),
                    ],
                  ),
                  if (model.status.lockdown && (model.onlyApps || model.apps.isNotEmpty))
                    Padding(
                      padding: const EdgeInsets.only(bottom: 16),
                      child: Text(
                        trDevice(
                          'В настройках телефона запрещён интернет без VPN. Поэтому приложения, которые идут мимо VPN, останутся без интернета. Выключить запрет: «Настройки → Держать VPN включённым».',
                          'The phone settings forbid the internet without the VPN, so apps that go past the VPN have no internet. To allow it: Settings → Keep the VPN on.',
                        ),
                        style: Styles.small(context).copyWith(color: context.c.danger),
                      ),
                    ),
                  TextField(
                    onChanged: (text) => setState(() => _filter = text.trim().toLowerCase()),
                    decoration: InputDecoration(
                      prefixIcon: const Icon(Icons.search_rounded),
                      hintText: tr('Найти приложение', 'Find an app'),
                    ),
                  ),
                  const SizedBox(height: 12),
                  if (_apps == null)
                    const Padding(
                      padding: EdgeInsets.all(40),
                      child: Center(child: CircularProgressIndicator()),
                    ),
                  if (_apps != null && rows.isEmpty)
                    Padding(
                      padding: const EdgeInsets.all(32),
                      child: Text(
                        tr('Ничего не нашлось', 'Nothing found'),
                        textAlign: TextAlign.center,
                        style: Styles.body(context),
                      ),
                    ),
                ],
              ),
            ),
            SliverPadding(
              padding: EdgeInsets.fromLTRB(side, 0, side, 24),
              sliver: DecoratedSliver(
                decoration: BoxDecoration(color: context.c.surface, borderRadius: BorderRadius.circular(16)),
                sliver: SliverList.builder(
                  itemCount: rows.length,
                  itemBuilder: (context, i) => SwitchTile(
                    rows[i].name,
                    key: ValueKey(rows[i].id),
                    leading: appIcon(rows[i].id),
                    subtitle: switch (model.appWay(rows[i].id)) {
                      final way? => tr('Свой путь: ${model.placeOf(way)}', 'Its own way: ${model.placeOf(way)}'),
                      null => null,
                    },
                    on: _marked(model, rows[i].id, russian: rows[i].russian),
                    onChanged: (on) => model.change(() => _mark(model, rows[i].id, russian: rows[i].russian, on: on)),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

final _icons = <String, Future<Uint8List?>>{};

Widget appIcon(String id) => SizedBox.square(
  dimension: 36,
  child: FutureBuilder(
    future: _icons[id] ??= Native.icon(id),
    builder: (_, icon) => icon.data == null
        ? const SizedBox.shrink()
        : Image.memory(icon.data!, gaplessPlayback: true, excludeFromSemantics: true),
  ),
);
