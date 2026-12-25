import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../ui.dart';
import '../ways.dart';

typedef _App = ({String id, String name, bool russian});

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
      if (_itself(context.model, a) || _marked(context.model, a)) a.id,
  };

  /// Russian apps are marked by themselves, until the person clears the mark.
  static bool _itself(AppModel model, _App app) => app.russian && model.russianAppsPast;

  static bool _marked(AppModel model, _App app) =>
      (model.onlyApps ? model.vpnApps : model.apps).contains(app.id) ||
      (_itself(model, app) && !model.appsInside.contains(app.id));

  static void _mark(AppModel model, _App app, bool on) {
    final chosen = model.onlyApps ? model.vpnApps : model.apps, itself = _itself(model, app);
    if (!on) chosen.remove(app.id);
    if (on && !itself) chosen.add(app.id);
    if (itself) on ? model.appsInside.remove(app.id) : model.appsInside.add(app.id);
  }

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
                    on: _marked(model, rows[i]),
                    onChanged: (on) => model.change(() => _mark(model, rows[i], on)),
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
