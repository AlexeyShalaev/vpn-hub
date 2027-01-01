import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../own.dart';
import '../pairing.dart';
import '../ui.dart';
import '../wide.dart';
import '../words.dart';
import 'connect.dart';
import 'own.dart';

/// The cities of all hubs. Choosing one also chooses its hub. How to connect to it is in the fine tuning.
class ServersScreen extends StatelessWidget {
  const ServersScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return Page2(
      title: tr('Город', 'City'),
      intro: model.hubs.isEmpty && model.active == null ? nothingYet(model) : null,
      onRefresh: model.hubs.isEmpty ? null : model.refreshAll,
      bottom: model.hubs.isEmpty
          ? BigButton(addServerText, quiet: model.active != null, onPressed: () => addOwn(context))
          : BigButton(
              tr('Добавить хаб', 'Add a hub'),
              quiet: true,
              onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const AddHubScreen())),
            ),
      children: const [CityCards()],
    );
  }
}

/// Also on the first screen of a wide window.
class CityCards extends StatelessWidget {
  const CityCards({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final hub in model.hubs.isEmpty ? [?model.active] : model.hubs) _HubServers(hub),
        if (model.active case final hub? when model.besideCities.isNotEmpty) _OwnCities(hub),
        if (model.active case final hub? when _offered(model, hub))
          Rows([
            RowTile(
              throughText,
              subtitle: switch (hub.entry) {
                '' => tr('Выключено', 'Off'),
                Hub.anyServer => tr('Авто', 'Automatic'),
                final id => model.server(hub, id)?.name ?? tr('Сервер убран из хаба', 'Removed from the hub'),
              },
              trailing: Icon(Icons.chevron_right_rounded, color: context.c.text2),
              onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const ThroughScreen())),
            ),
          ]),
      ],
    );
  }
}

/// Two servers one after another need two servers, and more memory than an iPhone gives. The second one may be of an own
/// connection.
bool _offered(AppModel model, Hub hub) {
  final others = model.profile(hub)?.servers.where((s) => s.fits && s.id != hub.server).length ?? 0;
  return !onIPhone && (hub.through.isNotEmpty || others > (hub.server.isEmpty ? 1 : 0));
}

/// Which server stands before the chosen city.
class ThroughScreen extends StatelessWidget {
  const ThroughScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model, hub = model.active, profile = model.profile(hub);
    if (hub == null) return const Scaffold();
    final entries = hub.entries(profile);
    void choose(String through) => model.change(() => hub.through = through, reconnect: model.status.hub == hub.id);
    return Page2(
      title: throughText,
      intro: tr(
        'Интернет пойдёт сначала через другой сервер, а от него в выбранный город. Оператор видит только первый сервер, сайты видят только город. Так медленнее, чем напрямую.',
        'Your internet goes to another server first, and from there to your city. The operator sees only the first server, sites see only the city. It is slower than the straight way.',
      ),
      children: [
        Rows(note: _throughNote(model, hub), [
          ChoiceTile(
            tr('Выключено', 'Off'),
            subtitle: tr('Сразу в выбранный город', 'Straight to the chosen city'),
            selected: hub.entry.isEmpty,
            onTap: () => choose(''),
          ),
          ChoiceTile(
            tr('Авто', 'Automatic'),
            subtitle: entries.isEmpty
                ? tr('Других городов сейчас нет', 'There are no other cities now')
                : tr('Первый, кто отвечает: ${namesOf(entries)}', 'The first that answers: ${namesOf(entries)}'),
            selected: hub.entry == Hub.anyServer,
            onTap: () => choose(Hub.anyServer),
          ),
          for (final s in profile?.servers ?? const <Server>[])
            if (s.fits && s.id != hub.server)
              ChoiceTile(
                s.name,
                subtitle: s.ready
                    ? (s.location == s.name || s.location.isEmpty ? null : s.location)
                    : stateText(s.state, s.reason),
                enabled: s.ready,
                selected: hub.entry == s.id,
                onTap: () => choose(s.id),
              ),
        ]),
      ],
    );
  }
}

String _throughNote(AppModel model, Hub hub) => [
  hub.isAlone
      ? tr(
          'Без первого сервера до второго ничего не дойдёт.',
          'Nothing gets to the second server without the first one.',
        )
      : model.ownFile(hub.server) == null
      ? tr('Трафик считается на обоих серверах.', 'Traffic is counted at both servers.')
      : tr(
          'Хаб считает трафик только на первом сервере. Без первого на ваш сервер ничего не пойдёт.',
          'The hub counts the traffic at the first server only. Without it nothing goes to your own one.',
        ),
  if (model.ownNetworks.isNotEmpty)
    tr(
      'Сети из ваших файлов WireGuard открываются сразу, без другого сервера.',
      'The networks of your WireGuard files open straight, without another server.',
    ),
].join(' ');

/// WireGuard files of the person for the whole internet. "Automatic" never takes them.
class _OwnCities extends StatelessWidget {
  const _OwnCities(this.hub);
  final Hub hub;

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return Rows(
      title: tr('Свои подключения', 'Your own connections'),
      note: tr('«Авто» их не выбирает, только вы сами.', '"Automatic" does not choose them, only you do.'),
      [
        for (final s in model.besideCities.map((o) => o.city))
          ChoiceTile(
            s.name,
            selected: hub.server == s.id,
            onTap: () => model.choose(hub, s.id),
            trailing: delayText(context, model, hub, s),
          ),
      ],
    );
  }
}

class _HubServers extends StatelessWidget {
  const _HubServers(this.hub);
  final Hub hub;

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final profile = model.profile(hub);
    final active = model.active == hub;
    void choose(String server) => model.choose(hub, server);
    void order() => Navigator.push(context, MaterialPageRoute(builder: (_) => AutomaticScreen(hub.id)));
    final several = [...?profile?.servers.where((s) => s.connections.length > 1)];

    return Rows(
      title: hub.isAlone
          ? tr('Ваши серверы', 'Your servers')
          : hub.name == hostOf(hub.url)
          ? hub.name
          : '${hub.name}, ${hostOf(hub.url)}',
      note: model.offline.contains(hub.id) && profile != null && !profile.revoked
          ? tr(
              'Хаб не отвечает. Данные обновлены ${ago(profile.fetchedAt)}',
              'The hub does not answer. Updated ${ago(profile.fetchedAt)}',
            )
          : null,
      [
        if (profile == null)
          RowTile(
            tr('Список ещё не загружен', 'The list is not loaded yet'),
            subtitle: onTv
                ? tr('Появится, когда хаб ответит', 'It appears when the hub answers')
                : tr('Потяните вниз, чтобы обновить', 'Pull down to refresh'),
          )
        else if (profile.revoked)
          RowTile(
            trDevice('Телефон отключён от этого хаба', 'This phone was disconnected from the hub'),
            color: context.c.danger,
          )
        else ...[
          ChoiceTile(
            tr('Авто', 'Automatic'),
            subtitle: _autoText(hub.automatic(profile), profile.servers.length),
            selected: active && hub.server.isEmpty,
            onTap: () => choose(''),
            trailing: profile.servers.length < 2 || onTv
                ? null
                : TextButton(onPressed: order, child: Text(tr('Порядок', 'Order'))),
          ),
          if (onTv && profile.servers.length > 1) // a remote does not reach a button inside a row
            RowTile(tr('Порядок для «Авто»', 'Order for "Automatic"'), onTap: order),
          for (final s in profile.servers)
            ChoiceTile(
              s.name,
              subtitle: _about(model, s),
              enabled: s.ready,
              selected: active && hub.server == s.id,
              onTap: () => choose(s.id),
              trailing: onTv || s.connections.length < 2
                  ? delayText(context, model, hub, s)
                  : Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        ?delayText(context, model, hub, s),
                        IconButton(
                          tooltip: tr('Способ подключения: ${s.name}', 'Way of connecting: ${s.name}'),
                          onPressed: () => chooseProtocol(context, hub, s.id),
                          icon: Icon(Icons.tune_rounded, size: 20, color: context.c.text2),
                        ),
                      ],
                    ),
            ),
          if (onTv && several.isNotEmpty)
            RowTile(
              tr('Способ подключения', 'Way of connecting'),
              onTap: () => several.length == 1
                  ? chooseProtocol(context, hub, several.single.id)
                  : chooseOne(
                      context,
                      tr('Способ подключения', 'Way of connecting'),
                      {for (final s in several) s.id: s.name},
                      '',
                      (id) => chooseProtocol(context, hub, id),
                    ),
            ),
        ],
      ],
    );
  }

  String _autoText(List<Server> used, int all) => all < 2 && !hub.isAlone
      ? tr('Сам выбирает способ подключения', 'Finds a way to connect by itself')
      : used.length == 1
      ? tr('Только ${used.single.name}', 'Only ${used.single.name}')
      : tr('Первый, кто отвечает: ${namesOf(used)}', 'The first that answers: ${namesOf(used)}');

  /// The way in use, when the VPN runs through this server and could take another one.
  String? _now(AppModel model, Server s) {
    final status = model.status;
    if (status.state != 'on' || status.hub != hub.id || s.connections.length < 2) return null;
    final [id, ...way] = status.connection.split('/');
    return id == s.id ? way.firstOrNull : null;
  }

  String? _about(AppModel model, Server s) {
    if (!s.ready) return stateText(s.state, s.reason);
    final parts = [
      if (s.location.isNotEmpty && s.location != s.name) s.location,
      if ((model.delay(hub, s) ?? 0) == 0) ?blockedText(s),
      if (hub.protocols[s.id] case final p?)
        tr('только ${protocolName(p)}', 'only ${protocolName(p)}')
      else if (_now(model, s) case final p?)
        tr('сейчас ${protocolName(p)}', 'now ${protocolName(p)}')
      else if (hub.ownProtocols(s.id))
        tr('свой порядок способов', 'own order of ways'),
      if (s.limit != null) usageText(s),
    ];
    return parts.isEmpty ? null : parts.join(' · ');
  }
}

Widget? delayText(BuildContext context, AppModel model, Hub hub, Server s) {
  final delay = model.delay(hub, s);
  if (delay == null) return null;
  return Text(
    delay == 0 ? tr('не отвечает', 'no answer') : '$delay ${tr('мс', 'ms')}',
    style: Styles.small(context).copyWith(color: delay == 0 ? context.c.warn : null),
  );
}

/// Which cities the automatic choice uses, and which it tries first.
class AutomaticScreen extends StatelessWidget {
  const AutomaticScreen(this.hubId, {super.key});
  final String hubId;

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final hub = model.hub(hubId);
    final servers = [...?hub?.inOrder(model.profile(hub)?.servers ?? const []).where((s) => s.fits)];
    if (hub == null) return const Scaffold();
    // a VPN that does not use this choice has nothing to reconnect for
    void change(void Function() edit) =>
        model.change(edit, reconnect: hub.server.isEmpty && model.status.hub == hub.id);

    return Page2(
      title: tr('Авто: города и порядок', 'Automatic: cities'),
      intro: onTv
          ? tr(
              'VPN берёт первый сверху город, который отвечает. Нажмите на город, чтобы передвинуть его или убрать.',
              'The VPN takes the first city from the top that answers. Press a city to move it or to leave it out.',
            )
          : tr(
              'VPN берёт первый сверху город, который отвечает. Перетащите города как удобно, а лишние выключите.',
              'The VPN takes the first city from the top that answers. Drag them into your order and turn off those you do not want.',
            ),
      children: [
        Rows(
          note: hub.isAlone
              ? tr('Новые серверы встают в конец списка.', 'New servers go to the end of the list.')
              : tr(
                  'Когда владелец хаба добавит новый город, он встанет в конец списка.',
                  'A city that the owner of the hub adds later goes to the end of the list.',
                ),
          [
            OrderedRows(
              [for (final s in servers) (id: s.id, title: s.name, subtitle: _aboutCity(s))],
              skipped: hub.skipped,
              least: tr('Нужен хотя бы один город', 'At least one city is needed'),
              onOrder: (ids) => change(() => hub.order = ids),
              onUse: (id, on) => change(() => on ? hub.skipped.remove(id) : hub.skipped.add(id)),
            ),
          ],
        ),
        if (hub.order.isNotEmpty || hub.skipped.isNotEmpty)
          BigButton(
            hub.isAlone
                ? tr('Вернуть обычный порядок', 'Back to the usual order')
                : tr('Вернуть порядок хаба', 'Back to the order of the hub'),
            quiet: true,
            onPressed: () => change(() {
              hub.order = [];
              hub.skipped.clear();
            }),
          ),
      ],
    );
  }
}

String? _aboutCity(Server server) {
  final about = switch (server) {
    Server(ready: false) => stateText(server.state, server.reason),
    Server(blocked: _?) => takenLastText(server),
    _ => server.location == server.name ? '' : server.location,
  };
  return about.isEmpty ? null : about;
}

/// What the automatic choice takes from the top: rows to drag, each with a switch.
class OrderedRows extends StatelessWidget {
  const OrderedRows(
    this.rows, {
    super.key,
    required this.skipped,
    required this.least,
    required this.onOrder,
    required this.onUse,
  });
  final List<({String id, String title, String? subtitle})> rows;
  final Set<String> skipped;
  final String least; // why the last one stays on
  final ValueChanged<List<String>> onOrder;
  final void Function(String id, bool on) onUse;

  @override
  Widget build(BuildContext context) {
    bool off(int i) => skipped.contains(rows[i].id);
    void use(int i, bool on) {
      if (!on && rows.where((r) => !skipped.contains(r.id)).length == 1) return say(context, least);
      onUse(rows[i].id, on);
    }

    void move(int from, int to) {
      final ids = [for (final r in rows) r.id];
      ids.insert(to, ids.removeAt(from));
      onOrder(ids);
    }

    // a remote does not drag
    void ask(int i) => chooseOne(
      context,
      rows[i].title,
      {
        if (i > 0) 'up': tr('Поднять выше', 'Move up'),
        if (i < rows.length - 1) 'down': tr('Опустить ниже', 'Move down'),
        'use': off(i) ? tr('Использовать', 'Use it') : tr('Не использовать', 'Do not use it'),
      },
      '',
      (what) => switch (what) {
        'up' => move(i, i - 1),
        'down' => move(i, i + 1),
        _ => use(i, off(i)),
      },
    );

    var place = 0;
    if (onTv) {
      return Column(
        children: [
          for (final (i, r) in rows.indexed) ...[
            if (i > 0) Divider(height: 1, thickness: 1, indent: 16, color: context.c.border),
            Semantics(
              container: true,
              child: RowTile(
                r.title,
                subtitle: r.subtitle,
                color: off(i) ? context.c.text2 : null,
                value: off(i) ? tr('Не используется', 'Not used') : '${++place}',
                onTap: () => ask(i),
              ),
            ),
          ],
        ],
      );
    }
    return ReorderableListView(
      shrinkWrap: true,
      physics: const NeverScrollableScrollPhysics(),
      buildDefaultDragHandles: false,
      proxyDecorator: (child, _, _) =>
          Material(color: context.c.surface2, borderRadius: BorderRadius.circular(16), child: child),
      onReorderItem: move,
      children: [
        for (final (i, r) in rows.indexed)
          _OrderedTile(
            key: ValueKey(r.id),
            index: i,
            title: r.title,
            subtitle: r.subtitle,
            place: off(i) ? null : ++place,
            onChanged: (on) => use(i, on),
          ),
      ],
    );
  }
}

class _OrderedTile extends StatelessWidget {
  const _OrderedTile({
    super.key,
    required this.index,
    required this.title,
    required this.subtitle,
    required this.place,
    required this.onChanged,
  });
  final int index;
  final String title;
  final String? subtitle;
  final int? place;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    return SwitchTile(
      title,
      subtitle: subtitle,
      color: place == null ? context.c.text2 : null,
      on: place != null,
      onChanged: onChanged,
      leading: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          ReorderableDragStartListener(
            index: index,
            child: MouseRegion(
              cursor: SystemMouseCursors.grab,
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 10),
                child: Icon(Icons.drag_indicator_rounded, color: context.c.text2, size: 24),
              ),
            ),
          ),
          const SizedBox(width: 8),
          SizedBox(
            width: 18,
            child: Text(
              place == null ? '' : '$place',
              textAlign: TextAlign.center,
              style: Styles.row.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ],
      ),
    );
  }
}

/// Asks how to connect to one server.
void chooseProtocol(BuildContext context, Hub hub, String server) =>
    showSheet<void>(context, (_) => ProtocolSheet(hub, server));

/// The protocols that the automatic choice uses for a server, the first one first.
String protocolsOf(Hub hub, Server server) {
  final off = hub.protocolSkipped[server.id] ?? const {};
  return hub.protocolsInOrder(server).where((c) => !off.contains(c.proto)).map((c) => protocolName(c.proto)).join(', ');
}

/// The last known delay of a protocol, or why it cannot be used.
String? _aboutProtocol(AppModel model, Hub hub, String server, Connection c) =>
    switch (model.status.hub == hub.id ? model.status.delay('$server/${c.proto}') : null) {
      0 => tr('Не отвечает', 'No answer'),
      final int ms => '$ms ${tr('мс', 'ms')}',
      null => c.ready ? null : stateText(c.state, c.reason),
    };

/// Way of connecting to one server: automatic, or always the same.
class ProtocolSheet extends StatelessWidget {
  const ProtocolSheet(this.hub, this.serverId, {super.key});
  final Hub hub;
  final String serverId;

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final server = model.server(hub, serverId);
    if (server == null) return const SizedBox.shrink();
    final chosen = hub.protocols[serverId];
    void choose(String? proto) {
      Navigator.pop(context);
      model.change(
        () => proto == null ? hub.protocols.remove(serverId) : hub.protocols[serverId] = proto,
        reconnect: model.mayUse(hub, serverId),
      );
    }

    return SingleChildScrollView(
      padding: EdgeInsets.fromLTRB(20, 24, 20, 8 + MediaQuery.viewPaddingOf(context).bottom),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(server.name, style: Styles.sheet),
          const SizedBox(height: 4),
          Text(usageText(server), style: Styles.body(context)),
          const SizedBox(height: 14),
          Rows(
            note: tr(
              'Если выбран один способ и его заблокируют, приложение не перейдёт на другой.',
              'If you choose one way and it gets blocked, the app will not switch to another.',
            ),
            [
              ChoiceTile(
                tr('Авто', 'Automatic'),
                subtitle: hub.ownProtocols(serverId)
                    ? tr(
                        'Первый, который отвечает: ${protocolsOf(hub, server)}',
                        'The first that answers: ${protocolsOf(hub, server)}',
                      )
                    : tr('Перебирает способы, пока не найдёт рабочий', 'Tries them until one works'),
                selected: chosen == null,
                onTap: () => choose(null),
              ),
              for (final c in server.connections)
                ChoiceTile(
                  protocolName(c.proto),
                  subtitle: _aboutProtocol(model, hub, serverId, c),
                  enabled: c.ready || chosen == c.proto,
                  selected: chosen == c.proto,
                  onTap: () => choose(c.proto),
                ),
            ],
          ),
          if (hub.protocolsInOrder(server).length > 1)
            Rows([
              RowTile(
                tr('Порядок для «Авто»', 'Order for "Automatic"'),
                subtitle: tr('Что пробовать первым, а что не использовать', 'What to try first and what not to use'),
                onTap: () => Navigator.pushReplacement(
                  context,
                  MaterialPageRoute<void>(builder: (_) => ProtocolsScreen(hub.id, serverId)),
                ),
              ),
            ]),
        ],
      ),
    );
  }
}

/// Which protocols of one server the automatic choice uses, and which it tries first.
class ProtocolsScreen extends StatelessWidget {
  const ProtocolsScreen(this.hubId, this.serverId, {super.key});
  final String hubId, serverId;

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final hub = model.hub(hubId);
    final server = model.server(hub, serverId);
    if (hub == null || server == null) return const Scaffold();
    final only = hub.protocols[serverId];
    void change(void Function() edit) => model.change(edit, reconnect: model.mayUse(hub, serverId));

    return Page2(
      title: server.name,
      intro: onTv
          ? tr(
              'VPN берёт первый сверху способ, который отвечает. Нажмите на способ, чтобы передвинуть его или убрать.',
              'The VPN takes the first way from the top that answers. Press one to move it or to leave it out.',
            )
          : tr(
              'VPN берёт первый сверху способ, который отвечает. Перетащите их как удобно, а лишние выключите.',
              'The VPN takes the first way from the top that answers. Drag them into your order and turn off those you do not want.',
            ),
      children: [
        if (only != null)
          Rows(
            note: tr(
              'Порядок ниже начнёт действовать, когда вы вернёте «Авто».',
              'The order below works again when you go back to "Automatic".',
            ),
            [
              RowTile(
                tr('Сейчас только ${protocolName(only)}', 'Now only ${protocolName(only)}'),
                value: tr('Вернуть «Авто»', 'Back to "Automatic"'),
                onTap: () => change(() => hub.protocols.remove(serverId)),
              ),
            ],
          ),
        Rows(
          note: tr(
            'Когда владелец хаба добавит новый способ, он встанет в конец списка. Выключенные VPN не использует, даже если остальные не отвечают.',
            'A way that the owner of the hub adds later goes to the end of the list. The VPN never uses those that are off, even when the others do not answer.',
          ),
          [
            OrderedRows(
              [
                for (final c in hub.protocolsInOrder(server))
                  (id: c.proto, title: protocolName(c.proto), subtitle: _aboutProtocol(model, hub, serverId, c)),
              ],
              skipped: hub.protocolSkipped[serverId] ?? const {},
              least: tr('Нужен хотя бы один способ', 'At least one way is needed'),
              onOrder: (ids) => change(() => hub.protocolOrder[serverId] = ids),
              onUse: (proto, on) => change(() {
                final off = hub.protocolSkipped[serverId] ??= {};
                on ? off.remove(proto) : off.add(proto);
              }),
            ),
          ],
        ),
        if (hub.ownProtocols(serverId))
          BigButton(
            tr('Вернуть порядок хаба', 'Back to the order of the hub'),
            quiet: true,
            onPressed: () => change(() {
              hub.protocolOrder.remove(serverId);
              hub.protocolSkipped.remove(serverId);
            }),
          ),
      ],
    );
  }
}
