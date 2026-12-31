import 'package:material_ui/material_ui.dart';

import '../check.dart';
import '../help.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../report.dart';
import '../ui.dart';
import '../words.dart';
import 'help.dart';

/// Tries every connection of the active hub by loading a little data through it.
class CheckScreen extends StatefulWidget {
  const CheckScreen({super.key});

  @override
  State<CheckScreen> createState() => _CheckScreenState();
}

class _CheckScreenState extends State<CheckScreen> {
  final _look = ConnectionCheck();

  @override
  void initState() {
    super.initState();
    _look.addListener(() => setState(() {}));
    WidgetsBinding.instance.addPostFrameCallback((_) => _check());
  }

  @override
  void dispose() {
    _look.dispose();
    super.dispose();
  }

  void _check() => _look.run(context.model);

  Future<void> _save() async {
    final sure = await confirm(
      context,
      title: context.model.hubs.isEmpty
          ? tr('Отчёт о связи', 'A report about the connection')
          : tr('Отчёт для владельца хаба', 'A report for the owner of the hub'),
      text: context.model.hubs.isEmpty
          ? tr(
              'Сохранится файл: версии, итог проверки и последние события. Названий и адресов серверов, ключей и посещённых сайтов в нём нет. Отправьте его тому, кто помогает вам с VPN.',
              'A file will be saved: versions, results of this check and the last events. It has no names or addresses of servers, no keys and no visited sites. Send it to the person who helps you with the VPN.',
            )
          : tr(
              'Сохранится файл: версии, серверы, итог проверки и последние события. Паролей, ключей и посещённых сайтов в нём нет. Отправьте его тому, кто дал вам VPN.',
              'A file will be saved: versions, servers, results of this check and the last events. It has no passwords, keys or visited sites. Send it to the person who gave you the VPN.',
            ),
      action: tr('Сохранить', 'Save'),
      danger: false,
    );
    if (!sure || !mounted) return;
    final text = await report(context.model, _look.results, hubAnswers: _look.hub);
    if (await Native.exportFile('vpn-hub-report.txt', text) && mounted) say(context, tr('Сохранено', 'Saved'));
  }

  void _help(BuildContext context) =>
      Navigator.push(context, MaterialPageRoute<void>(builder: (_) => HelpScreen(check: _look)));

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final servers = ConnectionCheck.servers(model), worked = _look.worked(model), hub = model.active;
    final usable = _look.usable(model), results = _look.present(model);
    final trouble = _look.done && results.isNotEmpty && !usable;
    return Page2(
      title: tr('Проверка связи', 'Connection check'),
      intro: _look.running
          ? tr(
              'Пробуем каждый способ подключения. Это занимает до минуты.',
              'Trying every way of connecting. This takes up to a minute.',
            )
          : results.isEmpty
          ? tr('Готовых серверов пока нет, проверять нечего.', 'No server is ready yet, there is nothing to check.')
          : worked == results.length
          ? tr('Всё работает.', 'Everything works.')
          : worked > 0 && !usable && hub!.protocolSkipped.values.any((off) => off.isNotEmpty)
          ? tr(
              'То, что вы выбрали, не отвечает, а другое работает. Выберите в «Сервере» и в способе подключения «Авто» и включите способы, которые вы убрали.',
              'What you chose does not answer, but something else works. Choose "Automatic" for the server and the protocol, and turn on the ways that you left out.',
            )
          : worked > 0 && !usable
          ? tr(
              'То, что вы выбрали, не отвечает, а другое работает. Выберите в «Сервере» и в способе подключения «Авто».',
              'What you chose does not answer, but something else works. Choose "Automatic" for the server and the protocol.',
            )
          : usable && (hub!.server.isNotEmpty || hub.protocols.isNotEmpty)
          ? tr('Выбранный сервер работает.', 'The chosen server works.')
          : worked > 0
          ? tr('VPN работает: «Авто» сам выберет рабочий способ.', 'The VPN works: "Automatic" picks a way that works.')
          : model.status.listed
          ? tr(
              'Оператор сейчас пропускает только разрешённые сайты, и VPN через него не подключится. Подключитесь к Wi-Fi.',
              'Your operator lets through only permitted sites now, so the VPN cannot connect. Use Wi-Fi.',
            )
          : _look.frozen(model)
          ? tr(
              'Сеть пропускает подключение, но останавливает данные. ${otherNetwork()}',
              'This network lets connections start but stops the data. ${otherNetwork()}',
            )
          : tr('Ни один способ не сработал. ${otherNetwork()}', 'Nothing worked. ${otherNetwork()}'),
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (trouble) ...[BigButton(helpText, onPressed: () => _help(context)), const SizedBox(height: 10)],
          BigButton(tr('Проверить ещё раз', 'Check again'), quiet: trouble, onPressed: _check, busy: _look.running),
          if (!lacks.contains('files')) ...[
            const SizedBox(height: 10),
            BigButton(tr('Сохранить отчёт', 'Save a report'), quiet: true, onPressed: _look.running ? null : _save),
          ],
        ],
      ),
      children: [
        Rows([
          if (model.hubs.isNotEmpty)
            RowTile(
              tr('Хаб', 'Hub'),
              subtitle: _look.hub == false
                  ? tr('Не отвечает. VPN работает и без него', 'No answer. The VPN works without it')
                  : null,
              trailing: _mark(context, _look.hub),
            ),
          if (model.status.picking)
            RowTile(pickingText, subtitle: tr('Обычные здесь не проходят', 'The usual ones do not get through here'))
          else if (model.status.picked.isNotEmpty)
            RowTile(
              tr('Подобраны настройки для этой сети', 'Settings were found for this network'),
              subtitle: _picked(model),
            ),
        ]),
        for (final s in servers)
          Rows(title: s.name, [
            for (final c in s.connections)
              if (c.ready)
                RowTile(
                  protocolName(c.proto),
                  subtitle: switch (_look.results['${s.id}/${c.proto}']) {
                    null => null,
                    {'ms': final int ms} => tr('Работает, $ms мс', 'Works, $ms ms'),
                    {'error': 'frozen'} => tr('Подключается, но данные не идут', 'Connects, but no data comes'),
                    _ => tr('Не отвечает', 'No answer'),
                  },
                  trailing: _mark(context, _look.results['${s.id}/${c.proto}']?.containsKey('ms')),
                )
              else
                RowTile(protocolName(c.proto), subtitle: stateText(c.state, c.reason), color: context.c.text2),
          ]),
      ],
    );
  }

  /// "Амстердам, Xray Reality: похож на Safari".
  String _picked(AppModel model) {
    final status = model.status, way = (status.entry.isEmpty ? status.connection : status.entry).split('/');
    final city = model.server(model.hub(status.hub), way.first)?.name;
    return '${city ?? way.first}, ${protocolName(way.last)}: ${pickedText(status.picked)}';
  }

  Widget _mark(BuildContext context, bool? ok) => switch (ok) {
    null when _look.running => const SizedBox.square(dimension: 22, child: CircularProgressIndicator(strokeWidth: 2.5)),
    null => const SizedBox.shrink(),
    true => Icon(Icons.check_circle_rounded, color: context.c.ok),
    false => Icon(Icons.cancel_rounded, color: context.c.danger),
  };
}
