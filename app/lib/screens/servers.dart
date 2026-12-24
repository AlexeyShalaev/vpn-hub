import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../own.dart';
import '../pairing.dart';
import '../ui.dart';
import '../words.dart';
import 'connect.dart';

/// The cities of all hubs. Choosing one also chooses its hub. How to connect to it is in the fine tuning.
class ServersScreen extends StatelessWidget {
  const ServersScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return Page2(
      title: tr('Город', 'City'),
      onRefresh: model.refreshAll,
      bottom: BigButton(
        tr('Добавить хаб', 'Add a hub'),
        quiet: true,
        onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const ConnectScreen())),
      ),
      children: [
        for (final hub in model.hubs) _HubServers(hub),
        if (model.active case final hub? when model.ownCities.isNotEmpty) _OwnCities(hub),
      ],
    );
  }
}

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
        for (final s in model.ownCities.map((o) => o.city))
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
    final active = model.activeId == hub.id;
    void choose(String server) => model.choose(hub, server);

    return Rows(
      title: hub.name == hostOf(hub.url) ? hub.name : '${hub.name}, ${hostOf(hub.url)}',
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
            subtitle: tr('Потяните вниз, чтобы обновить', 'Pull down to refresh'),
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
            trailing: profile.servers.length < 2
                ? null
                : TextButton(
                    onPressed: () =>
                        Navigator.push(context, MaterialPageRoute(builder: (_) => AutomaticScreen(hub.id))),
                    child: Text(tr('Порядок', 'Order')),
                  ),
          ),
          for (final s in profile.servers)
            ChoiceTile(
              s.name,
              subtitle: _about(model, s),
              enabled: s.ready,
              selected: active && hub.server == s.id,
              onTap: () => choose(s.id),
              trailing: delayText(context, model, hub, s),
            ),
        ],
      ],
    );
  }

  static String _autoText(List<Server> used, int all) => all < 2
      ? tr('Сам выбирает способ подключения', 'Finds a way to connect by itself')
      : used.length == 1
      ? tr('Только ${used.single.name}', 'Only ${used.single.name}')
      : tr('Первый, кто отвечает: ${namesOf(used)}', 'The first that answers: ${namesOf(used)}');

  String? _about(AppModel model, Server s) {
    if (!s.ready) return stateText(s.state, s.reason);
    final parts = [
      if (s.location.isNotEmpty && s.location != s.name) s.location,
      if (hub.protocols[s.id] case final p?) tr('только ${protocolName(p)}', 'only ${protocolName(p)}'),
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
    final hub = model.hubs.where((h) => h.id == hubId).firstOrNull;
    final servers = [...?hub?.inOrder(model.profile(hub)?.servers ?? const []).where((s) => s.fits)];
    if (hub == null) return const Scaffold();
    final used = servers.where((s) => !hub.skipped.contains(s.id)).length;
    // a VPN that does not use this choice has nothing to reconnect for
    void change(void Function() edit) =>
        model.change(edit, reconnect: hub.server.isEmpty && model.status.hub == hub.id);

    var place = 0;
    return Page2(
      title: tr('Авто: города и порядок', 'Automatic: cities'),
      intro: tr(
        'VPN берёт первый сверху город, который отвечает. Перетащите города как удобно, а лишние выключите.',
        'The VPN takes the first city from the top that answers. Drag them into your order and turn off those you do not want.',
      ),
      children: [
        Rows(
          note: tr(
            'Когда владелец хаба добавит новый город, он встанет в конец списка.',
            'A city that the owner of the hub adds later goes to the end of the list.',
          ),
          [
            ReorderableListView(
              shrinkWrap: true,
              physics: const NeverScrollableScrollPhysics(),
              buildDefaultDragHandles: false,
              proxyDecorator: (child, _, _) =>
                  Material(color: context.c.surface2, borderRadius: BorderRadius.circular(16), child: child),
              onReorderItem: (from, to) => change(() {
                final ids = [for (final s in servers) s.id];
                ids.insert(to, ids.removeAt(from));
                hub.order = ids;
              }),
              children: [
                for (final (i, s) in servers.indexed)
                  _AutomaticTile(
                    key: ValueKey(s.id),
                    index: i,
                    server: s,
                    place: hub.skipped.contains(s.id) ? null : ++place,
                    onChanged: (on) {
                      if (!on && used == 1) {
                        return say(context, tr('Нужен хотя бы один город', 'At least one city is needed'));
                      }
                      change(() => on ? hub.skipped.remove(s.id) : hub.skipped.add(s.id));
                    },
                  ),
              ],
            ),
          ],
        ),
        if (hub.order.isNotEmpty || hub.skipped.isNotEmpty)
          BigButton(
            tr('Вернуть порядок хаба', 'Back to the order of the hub'),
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

class _AutomaticTile extends StatelessWidget {
  const _AutomaticTile({
    super.key,
    required this.index,
    required this.server,
    required this.place,
    required this.onChanged,
  });
  final int index;
  final Server server;
  final int? place;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final about = server.ready ? server.location : stateText(server.state, server.reason);
    return SwitchTile(
      server.name,
      subtitle: about.isEmpty || about == server.name ? null : about,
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
      model.change(() => proto == null ? hub.protocols.remove(serverId) : hub.protocols[serverId] = proto);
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
                subtitle: tr('Перебирает способы, пока не найдёт рабочий', 'Tries them until one works'),
                selected: chosen == null,
                onTap: () => choose(null),
              ),
              for (final c in server.connections)
                ChoiceTile(
                  protocolName(c.proto),
                  subtitle: switch (model.status.hub == hub.id ? model.status.delay('$serverId/${c.proto}') : null) {
                    0 => tr('Не отвечает', 'No answer'),
                    final int ms => '$ms ${tr('мс', 'ms')}',
                    null => c.ready ? null : stateText(c.state, c.reason),
                  },
                  enabled: c.ready || chosen == c.proto,
                  selected: chosen == c.proto,
                  onTap: () => choose(c.proto),
                ),
            ],
          ),
        ],
      ),
    );
  }
}
