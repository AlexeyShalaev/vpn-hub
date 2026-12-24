import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../own.dart';
import '../ui.dart';
import '../ways.dart';
import '../words.dart';
import 'apps.dart';
import 'own.dart';
import 'sites.dart';

String get _title => tr('Свой путь', 'Own ways');

String waysSettingsText(AppModel model) => model.ways.isEmpty
    ? tr('Например, YouTube через другой город', 'For example, YouTube through another city')
    : model.ways.map((w) => w.what).join(', ');

/// Android 10 is the first one that tells which app opens a connection.
bool programsHaveWays(AppModel model) =>
    onComputer ||
    (onAndroid && (int.tryParse(RegExp(r'\d+').firstMatch(model.device['os'] ?? '')?.group(0) ?? '') ?? 0) >= 10);

/// One quiet line on the main screen: what has a way of its own.
class WaysLine extends StatelessWidget {
  const WaysLine({super.key, required this.onTap});
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => QuietLine(
    Icons.alt_route_rounded,
    waysText(context.model),
    warn: context.model.ways.any((w) => context.model.wayState(w) != WayState.fine),
    onTap: onTap,
  );
}

IconData _iconOf(Way w) => switch (w.set) {
  'youtube' => Icons.play_circle_outline_rounded,
  'telegram' => Icons.send_rounded,
  'ai' => Icons.auto_awesome_outlined,
  _ => w.app.isEmpty ? Icons.public_rounded : Icons.apps_rounded,
};

/// What goes where, while everything else goes the usual way.
class WaysScreen extends StatelessWidget {
  const WaysScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return Page2(
      title: _title,
      intro: tr(
        'Отдельным сайтам и программам можно дать свой город. Всё остальное в это же время идёт как обычно.',
        'Some sites and programs can have a city of their own. Everything else goes as usual at the same time.',
      ),
      bottom: BigButton(tr('Добавить', 'Add'), onPressed: () => _add(context)),
      children: [
        if (model.ways.isNotEmpty)
          Rows(
            note: [
              if (model.ways.any((w) => !w.isOwn))
                tr(
                  'Если город не отвечает, его сайты пока идут обычным путём.',
                  'If a city does not answer, its sites go the usual way for now.',
                ),
              if (model.ways.any((w) => w.isOwn))
                tr(
                  'Если не отвечает ваш файл, его сайты закрыты: другим путём они не пойдут.',
                  'If your own file does not answer, its sites are closed: they go no other way.',
                ),
              if ((model.active?.entry ?? '').isNotEmpty)
                tr(
                  'Второй сервер стоит только на обычном пути, свой путь ведёт прямо к городу.',
                  'The other server stands only on the usual way, an own way goes straight to its city.',
                ),
            ].join(' '),
            [
              for (final w in model.ways)
                RowTile(
                  w.what,
                  leading: w.app.isEmpty ? Icon(_iconOf(w)) : SizedBox.square(dimension: 24, child: appIcon(w.app)),
                  subtitle: _about(model, w),
                  subtitleColor: model.wayState(w) == WayState.fine ? null : context.c.warn,
                  onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => WayScreen(w.id))),
                ),
            ],
          ),
      ],
    );
  }

  static String _about(AppModel model, Way w) {
    final place = model.placeOf(w);
    return switch (model.wayState(w)) {
      WayState.fine => tr('Через: $place', 'Through $place') + (w.proto.isEmpty ? '' : ', ${protocolName(w.proto)}'),
      WayState.usual => tr('$place не отвечает, идёт обычным путём', '$place does not answer, goes the usual way'),
      WayState.closed =>
        model.ownFile(w.server) == null
            ? tr('$place: файла нет на этом устройстве, закрыто', '$place: the file is not on this device, closed')
            : model.ownFile(w.server)!.on
            ? tr('$place не отвечает, закрыто', '$place does not answer, closed')
            : tr('$place: файл выключен, закрыто', '$place: the file is off, closed'),
    };
  }

  static Future<void> _add(BuildContext context) async {
    final model = context.model;
    final sets = readySets.where((id) => !model.ways.any((w) => w.set == id));
    final what = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      builder: (context) => SingleChildScrollView(
        padding: EdgeInsets.fromLTRB(20, 24, 20, MediaQuery.viewPaddingOf(context).bottom),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(tr('Чему дать свой путь', 'What gets a way of its own'), style: Styles.sheet),
            const SizedBox(height: 14),
            Rows([
              for (final id in sets)
                RowTile(
                  setName(id),
                  leading: Icon(_iconOf(Way(set: id, server: ''))),
                  subtitle: id == 'ai' ? 'ChatGPT, Claude, Gemini' : null,
                  onTap: () => Navigator.pop(context, id),
                ),
              RowTile(
                tr('Сайты', 'Sites'),
                leading: const Icon(Icons.public_rounded),
                onTap: () => Navigator.pop(context, 'sites'),
              ),
              if (programsHaveWays(model))
                RowTile(
                  tr('Приложение', 'An app'),
                  leading: const Icon(Icons.apps_rounded),
                  onTap: () => Navigator.pop(context, 'app'),
                ),
            ]),
          ],
        ),
      ),
    );
    if (what == null || !context.mounted) return;
    final next = Way(set: readySets.contains(what) ? what : '', server: '');
    Way? way = next;
    if (what == 'sites') {
      final sites = await askSites(context);
      way = sites.isEmpty ? null : (next..sites = sites);
    } else if (what == 'app') {
      final app = await Navigator.push<({String id, String name})>(
        context,
        MaterialPageRoute(builder: (_) => const ChooseAppScreen()),
      );
      way = app == null ? null : Way(app: app.id, title: app.name, server: '');
    }
    if (way == null || !context.mounted) return;
    await Navigator.push(context, MaterialPageRoute(builder: (_) => WhereScreen(way!)));
  }
}

/// Where the sites go. The choice adds a new way or changes the one that is there.
class WhereScreen extends StatelessWidget {
  const WhereScreen(this.way, {super.key});
  final Way way;

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final servers = [...?model.active?.inOrder(model.profile(model.active)?.servers ?? const [])];
    Future<void> choose(String server, String name) async {
      Navigator.pop(context);
      if (model.way(way.id) != null) return model.leadWay(way.id, server: server, name: name);
      await model.addWay(
        way
          ..server = server
          ..name = name,
      );
    }

    return Page2(
      title: tr('Куда', 'Where'),
      intro: tr('Через какой город пойдёт ${way.what}.', 'The city that ${way.what} goes through.'),
      children: [
        Rows([
          for (final s in servers.where((s) => s.fits))
            ChoiceTile(
              s.name,
              subtitle: s.ready
                  ? (s.location.isEmpty || s.location == s.name ? null : s.location)
                  : stateText(s.state, s.reason),
              enabled: s.ready,
              selected: s.id == way.server,
              onTap: () => choose(s.id, s.name),
            ),
        ]),
        if (model.wholeFiles.isNotEmpty)
          Rows(
            title: tr('Свои подключения', 'Your own connections'),
            note: tr(
              'Если ваш файл не отвечает, эти сайты закрыты: через хаб или мимо VPN они не пойдут.',
              'If your own file does not answer, these sites are closed: they go neither through the hub nor past the VPN.',
            ),
            [
              for (final o in model.wholeFiles)
                ChoiceTile(
                  o.name,
                  subtitle: o.on ? null : tr('Выключено, включится', 'Off, it turns on'),
                  selected: o.id == way.server,
                  onTap: () => choose(o.id, o.name),
                ),
            ],
          ),
      ],
    );
  }
}

/// One way: where it leads, how, and which sites.
class WayScreen extends StatelessWidget {
  const WayScreen(this.id, {super.key});
  final String id;

  @override
  Widget build(BuildContext context) {
    final model = context.model, way = model.way(id);
    if (way == null) return const Scaffold();
    final server = model.server(model.active, way.server), file = model.ownFile(way.server);
    final ways = way.isOwn
        ? const <Connection>[]
        : [...?server?.connections.where((c) => c.ready || c.proto == way.proto)];
    return Page2(
      title: way.what,
      children: [
        Rows(note: model.wayState(way) == WayState.fine ? null : WaysScreen._about(model, way), [
          RowTile(
            tr('Куда', 'Where'),
            value: model.placeOf(way),
            onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => WhereScreen(way))),
          ),
          if (ways.length > 1)
            RowTile(
              tr('Способ', 'Protocol'),
              value: way.proto.isEmpty ? tr('Авто', 'Automatic') : protocolName(way.proto),
              onTap: () => chooseOne(
                context,
                tr('Способ', 'Protocol'),
                {'': tr('Авто', 'Automatic'), for (final c in ways) c.proto: protocolName(c.proto)},
                way.proto,
                (proto) => model.leadWay(id, proto: proto),
              ),
            ),
          if (file != null)
            RowTile(
              tr('Подключение «${file.name}»', 'The connection ${file.name}'),
              onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => OwnFileScreen(file.id))),
            ),
        ]),
        if (way.sites.isNotEmpty)
          Rows(title: tr('Сайты', 'Sites'), [
            RowTile(
              tr('Добавить', 'Add'),
              leading: const Icon(Icons.add_rounded),
              trailing: const SizedBox.shrink(),
              onTap: () async {
                final sites = await askSites(context);
                if (sites.isNotEmpty) await model.siteInWay(id, sites);
              },
            ),
            for (final site in way.sites)
              RowTile(
                shownSite(site),
                trailing: IconButton(
                  tooltip: tr('Убрать $site', 'Remove $site'),
                  onPressed: () {
                    if (way.sites.length == 1) Navigator.pop(context);
                    model.siteInWay(id, [site], remove: true);
                  },
                  icon: Icon(Icons.close_rounded, color: context.c.text2, size: 22),
                ),
              ),
          ]),
        BigButton(
          tr('Убрать свой путь', 'Remove this way'),
          quiet: true,
          color: context.c.danger,
          onPressed: () {
            Navigator.pop(context);
            model.removeWay(id);
          },
        ),
      ],
    );
  }
}

/// Picks one app out of those on this device.
class ChooseAppScreen extends StatefulWidget {
  const ChooseAppScreen({super.key});

  @override
  State<ChooseAppScreen> createState() => _ChooseAppScreenState();
}

class _ChooseAppScreenState extends State<ChooseAppScreen> {
  late final _apps = Native.apps().then(
    (apps) => apps..sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase())),
  );
  String _filter = '';

  @override
  Widget build(BuildContext context) => FutureBuilder(
    future: _apps,
    builder: (context, apps) {
      final shown = [
        ...?apps.data?.where((a) => a.name.toLowerCase().contains(_filter) || a.id.toLowerCase().contains(_filter)),
      ];
      return Page2(
        title: tr('Приложение', 'An app'),
        intro: tr('Всё, что оно открывает, пойдёт своим путём.', 'Everything that it opens goes its own way.'),
        children: [
          TextField(
            onChanged: (text) => setState(() => _filter = text.trim().toLowerCase()),
            decoration: InputDecoration(
              prefixIcon: const Icon(Icons.search_rounded),
              hintText: tr('Найти приложение', 'Find an app'),
            ),
          ),
          const SizedBox(height: 12),
          if (!apps.hasData)
            const Padding(
              padding: EdgeInsets.all(40),
              child: Center(child: CircularProgressIndicator()),
            )
          else if (shown.isEmpty)
            Padding(
              padding: const EdgeInsets.all(32),
              child: Text(
                tr('Ничего не нашлось', 'Nothing found'),
                textAlign: TextAlign.center,
                style: Styles.body(context),
              ),
            )
          else
            Rows([
              for (final app in shown)
                RowTile(
                  app.name,
                  key: ValueKey(app.id),
                  leading: appIcon(app.id),
                  onTap: () => Navigator.pop(context, (id: app.id, name: app.name)),
                ),
            ]),
        ],
      );
    },
  );
}
