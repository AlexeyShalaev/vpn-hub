import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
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
        onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const AddHubScreen())),
      ),
      children: [
        for (final hub in model.hubs) _HubServers(hub),
        if (model.active case final hub? when model.ownCities.isNotEmpty) _OwnCities(hub),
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
  model.ownFile(hub.server) == null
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
    void order() => Navigator.push(context, MaterialPageRoute(builder: (_) => AutomaticScreen(hub.id)));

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
      if ((model.delay(hub, s) ?? 0) == 0) ?blockedText(s),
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

    void use(Server s, bool on) {
      if (!on && used == 1) return say(context, tr('Нужен хотя бы один город', 'At least one city is needed'));
      change(() => on ? hub.skipped.remove(s.id) : hub.skipped.add(s.id));
    }

    void move(int from, int to) => change(() {
      final ids = [for (final s in servers) s.id];
      ids.insert(to, ids.removeAt(from));
      hub.order = ids;
    });

    // a remote does not drag
    void ask(int i, Server s) => chooseOne(
      context,
      s.name,
      {
        if (i > 0) 'up': tr('Поднять выше', 'Move up'),
        if (i < servers.length - 1) 'down': tr('Опустить ниже', 'Move down'),
        'use': hub.skipped.contains(s.id) ? tr('Использовать', 'Use it') : tr('Не использовать', 'Do not use it'),
      },
      '',
      (what) => switch (what) {
        'up' => move(i, i - 1),
        'down' => move(i, i + 1),
        _ => use(s, hub.skipped.contains(s.id)),
      },
    );

    var place = 0;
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
          note: tr(
            'Когда владелец хаба добавит новый город, он встанет в конец списка.',
            'A city that the owner of the hub adds later goes to the end of the list.',
          ),
          [
            if (onTv)
              for (final (i, s) in servers.indexed)
                RowTile(
                  s.name,
                  subtitle: _aboutCity(s),
                  color: hub.skipped.contains(s.id) ? context.c.text2 : null,
                  value: hub.skipped.contains(s.id) ? tr('Не используется', 'Not used') : '${++place}',
                  onTap: () => ask(i, s),
                )
            else
              ReorderableListView(
                shrinkWrap: true,
                physics: const NeverScrollableScrollPhysics(),
                buildDefaultDragHandles: false,
                proxyDecorator: (child, _, _) =>
                    Material(color: context.c.surface2, borderRadius: BorderRadius.circular(16), child: child),
                onReorderItem: move,
                children: [
                  for (final (i, s) in servers.indexed)
                    _AutomaticTile(
                      key: ValueKey(s.id),
                      index: i,
                      server: s,
                      place: hub.skipped.contains(s.id) ? null : ++place,
                      onChanged: (on) => use(s, on),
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

String? _aboutCity(Server server) {
  final about = switch (server) {
    Server(ready: false) => stateText(server.state, server.reason),
    Server(blocked: _?) => takenLastText(server),
    _ => server.location == server.name ? '' : server.location,
  };
  return about.isEmpty ? null : about;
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
    return SwitchTile(
      server.name,
      subtitle: _aboutCity(server),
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
