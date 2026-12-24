import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../own.dart';
import '../report.dart';
import '../ui.dart';
import '../words.dart';

/// Tries every connection of the active hub by loading a little data through it.
class CheckScreen extends StatefulWidget {
  const CheckScreen({super.key});

  @override
  State<CheckScreen> createState() => _CheckScreenState();
}

class _CheckScreenState extends State<CheckScreen> {
  final _results = <String, Map<String, dynamic>>{};
  bool? _hub;
  bool _running = false;
  int _run = 0;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _check());
  }

  static List<Server> _servers(AppModel model) => [
    ...?model.profile(model.active)?.servers,
    for (final o in model.ownCities) o.city,
  ];

  Future<void> _check() async {
    final model = context.model, hub = model.active, servers = _servers(model);
    if (hub == null) return;
    final run = ++_run;
    bool gone() => !mounted || run != _run;
    setState(() {
      _running = true;
      _results.clear();
      _hub = null;
    });
    final answers = Api.answers(hub.url).then((ok) => gone() ? null : setState(() => _hub = ok));
    // servers side by side, the ways of one server in turn: they compete for the same line
    await Future.wait([
      for (final s in servers)
        () async {
          for (final c in s.connections.where((c) => c.ready)) {
            if (gone()) return;
            final own = model.ownFile(s.id);
            final result = await (own == null ? Native.probe(hub.id, '${s.id}/${c.proto}') : Native.ownProbe(own));
            if (gone()) return;
            setState(() => _results['${s.id}/${c.proto}'] = result);
          }
        }(),
    ]);
    await answers;
    if (!gone()) setState(() => _running = false);
  }

  Future<void> _save() async {
    final sure = await confirm(
      context,
      title: tr('Отчёт для владельца хаба', 'A report for the owner of the hub'),
      text: tr(
        'Сохранится файл: версии, серверы, итог проверки и последние события. Паролей, ключей и посещённых сайтов в нём нет. Отправьте его тому, кто дал вам VPN.',
        'A file will be saved: versions, servers, results of this check and the last events. It has no passwords, keys or visited sites. Send it to the person who gave you the VPN.',
      ),
      action: tr('Сохранить', 'Save'),
      danger: false,
    );
    if (!sure || !mounted) return;
    final text = await report(context.model, _results, hubAnswers: _hub);
    if (await Native.exportFile('vpn-hub-report.txt', text) && mounted) say(context, tr('Сохранено', 'Saved'));
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final servers = _servers(model);
    final worked = _results.values.where((r) => r['ms'] != null).length;
    final hub = model.active;
    // what the VPN may use with the server and the protocol that the person has chosen
    final usable = servers.any(
      (s) =>
          (hub!.server.isEmpty && model.ownFile(s.id) == null || hub.server == s.id) &&
          s.connections.any(
            (c) =>
                (hub.protocols[s.id] ?? c.proto) == c.proto &&
                _results['${s.id}/${c.proto}']?.containsKey('ms') == true,
          ),
    );
    final frozen = _results.values.any((r) => r['error'] == 'frozen');
    return Page2(
      title: tr('Проверка связи', 'Connection check'),
      intro: _running
          ? tr(
              'Пробуем каждый способ подключения. Это занимает до минуты.',
              'Trying every way of connecting. This takes up to a minute.',
            )
          : _results.isEmpty
          ? tr('Готовых серверов пока нет, проверять нечего.', 'No server is ready yet, there is nothing to check.')
          : worked == _results.length
          ? tr('Всё работает.', 'Everything works.')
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
          : frozen
          ? tr(
              'Сеть пропускает подключение, но останавливает данные. Попробуйте другую сеть: мобильный интернет вместо Wi-Fi или наоборот.',
              'This network lets connections start but stops the data. Try another one: mobile data instead of Wi-Fi, or the other way round.',
            )
          : tr(
              'Ни один способ не сработал. Попробуйте другую сеть: мобильный интернет вместо Wi-Fi или наоборот.',
              'Nothing worked. Try another network: mobile data instead of Wi-Fi, or the other way round.',
            ),
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          BigButton(tr('Проверить ещё раз', 'Check again'), onPressed: _check, busy: _running),
          const SizedBox(height: 10),
          BigButton(tr('Сохранить отчёт', 'Save a report'), quiet: true, onPressed: _running ? null : _save),
        ],
      ),
      children: [
        Rows([
          RowTile(
            tr('Хаб', 'Hub'),
            subtitle: _hub == false
                ? tr('Не отвечает. VPN работает и без него', 'No answer. The VPN works without it')
                : null,
            trailing: _mark(context, _hub),
          ),
        ]),
        for (final s in servers)
          Rows(title: s.name, [
            for (final c in s.connections)
              if (c.ready)
                RowTile(
                  protocolName(c.proto),
                  subtitle: switch (_results['${s.id}/${c.proto}']) {
                    null => null,
                    {'ms': final int ms} => tr('Работает, $ms мс', 'Works, $ms ms'),
                    {'error': 'frozen'} => tr('Подключается, но данные не идут', 'Connects, but no data comes'),
                    _ => tr('Не отвечает', 'No answer'),
                  },
                  trailing: _mark(context, _results['${s.id}/${c.proto}']?.containsKey('ms')),
                )
              else
                RowTile(protocolName(c.proto), subtitle: stateText(c.state, c.reason), color: context.c.text2),
          ]),
      ],
    );
  }

  Widget _mark(BuildContext context, bool? ok) => switch (ok) {
    null when _running => const SizedBox.square(dimension: 22, child: CircularProgressIndicator(strokeWidth: 2.5)),
    null => const SizedBox.shrink(),
    true => Icon(Icons.check_circle_rounded, color: context.c.ok),
    false => Icon(Icons.cancel_rounded, color: context.c.danger),
  };
}
