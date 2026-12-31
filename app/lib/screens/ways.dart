import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../own.dart';
import '../ui.dart';
import '../ways.dart';
import '../words.dart';
import 'own.dart';
import 'sites.dart';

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

IconData iconOfWay(Way w) => switch (w.set) {
  'youtube' => Icons.play_circle_outline_rounded,
  'telegram' => Icons.send_rounded,
  'ai' => Icons.auto_awesome_outlined,
  _ => w.app.isEmpty ? Icons.public_rounded : Icons.apps_rounded,
};

/// What happens to the ways when their servers are silent. Null without ways.
String? waysNote(AppModel model) => model.ways.isEmpty
    ? null
    : [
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
      ].join(' ');

String aboutWay(AppModel model, Way w) {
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

/// From the page of a service or an app to what else can be chosen about its city.
class WayDetails extends StatelessWidget {
  const WayDetails(this.way, {super.key, this.after});
  final Way way;
  final VoidCallback? after;

  @override
  Widget build(BuildContext context) => Rows([
    RowTile(
      tr('Настроить этот путь', 'Set this way up'),
      subtitle: way.app.isEmpty
          ? tr('Способ подключения и сайты', 'The protocol and the sites')
          : tr('Способ подключения', 'The protocol'),
      onTap: () async {
        await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => WayScreen(way.id)));
        after?.call();
      },
    ),
  ]);
}

/// Where the sites go. The choice adds a new way or changes the one that is there.
class WhereScreen extends StatelessWidget {
  const WhereScreen(this.way, {super.key});
  final Way way;

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final servers = [
      if (model.hubs.isNotEmpty) ...?model.active?.inOrder(model.profile(model.active)?.servers ?? const []),
    ];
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
            note: model.hubs.isEmpty
                ? tr(
                    'Если этот сервер не отвечает, такие сайты закрыты: другим путём они не пойдут.',
                    'If this server does not answer, these sites are closed: they do not go another way.',
                  )
                : tr(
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
        Rows(note: model.wayState(way) == WayState.fine ? null : aboutWay(model, way), [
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
              RemoveTile(
                shownSite(site),
                onRemove: () {
                  if (way.sites.length == 1) Navigator.pop(context);
                  model.siteInWay(id, [site], remove: true);
                },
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
