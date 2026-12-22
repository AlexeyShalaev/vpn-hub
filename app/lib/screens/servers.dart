import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../pairing.dart';
import '../ui.dart';
import '../words.dart';
import 'connect.dart';

/// Servers of all hubs. Choosing one also chooses its hub.
class ServersScreen extends StatelessWidget {
  const ServersScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return Page2(
      title: tr('Серверы', 'Servers'),
      onRefresh: model.refreshAll,
      bottom: BigButton(
        tr('Добавить хаб', 'Add a hub'),
        quiet: true,
        onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const ConnectScreen())),
      ),
      children: [
        for (final hub in model.hubs) _HubServers(hub),
        Text(
          tr(
            '«Авто» сам переходит на другой сервер этого же хаба, если текущий перестал отвечать.',
            '"Automatic" moves to another server of the same hub when the current one stops answering.',
          ),
          style: Styles.small(context),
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
    void choose(String server) => model.change(() {
      model.activeId = hub.id;
      hub.server = server;
    });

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
            subtitle: tr('Самый надёжный вариант', 'The most reliable choice'),
            selected: active && hub.server.isEmpty,
            onTap: () => choose(''),
          ),
          for (final s in profile.servers)
            ChoiceTile(
              s.name,
              subtitle: _about(model, s),
              enabled: s.ready,
              selected: active && hub.server == s.id,
              onTap: () => choose(s.id),
              trailing: IconButton(
                tooltip: tr('Способ подключения', 'Way of connecting'),
                onPressed: () => showModalBottomSheet<void>(
                  context: context,
                  isScrollControlled: true,
                  useSafeArea: true,
                  builder: (_) => ProtocolSheet(hub, s.id),
                ),
                icon: Icon(Icons.more_horiz_rounded, color: context.c.text2),
              ),
            ),
        ],
      ],
    );
  }

  String _about(AppModel model, Server s) {
    if (!s.ready) return stateText(s.state, s.reason);
    final delays = [
      if (model.status.hub == hub.id)
        for (final c in s.connections) ?model.status.delay('${s.id}/${c.proto}'),
    ];
    final working = delays.where((d) => d > 0);
    return [
      if (s.location.isNotEmpty && s.location != s.name) s.location,
      if (working.isNotEmpty)
        '${working.reduce((a, b) => a < b ? a : b)} ${tr('мс', 'ms')}'
      else if (delays.isNotEmpty)
        tr('не отвечает', 'no answer'),
      if (hub.protocols[s.id] case final p?) protocolName(p),
      usageText(s),
    ].join(' · ');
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
          Text(server.name, style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w600)),
          const SizedBox(height: 4),
          Text(tr('Способ подключения', 'Way of connecting'), style: Styles.body(context)),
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
