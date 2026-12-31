import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../native.dart';
import '../own.dart';
import '../ui.dart';
import '../words.dart';
import 'own.dart';

/// "12,0 ГБ из 50,0 ГБ, до 3 февраля". Empty when the seller tells nothing.
String subText(Sub s) => [
  if (s.over) tr('срок закончился', 'it has expired'),
  if (s.spent) tr('трафик закончился', 'no traffic left') else if (s.limit > 0) subTraffic(s),
  if (s.expires case final until? when !s.over) tr('до ${dateText(until)}', 'until ${dateText(until)}'),
].join(', ');

String subTraffic(Sub s) =>
    s.limit > 0 ? tr('${bytes(s.used)} из ${bytes(s.limit)}', '${bytes(s.used)} of ${bytes(s.limit)}') : bytes(s.used);

/// Loads the list behind a link and lets the person choose the servers. One that they already have opens instead.
Future<void> addSub(BuildContext context, String url) async {
  final model = context.model;
  final had = model.subs.where((s) => s.url == url).firstOrNull;
  if (had != null) {
    await Navigator.push(context, MaterialPageRoute(builder: (_) => SubScreen(had.id)));
    return;
  }
  final list = await _load(context, Native.ownLoad(url));
  if (list == null || !context.mounted) return;
  if (list.error(language) case final error?) return notFitting(context, error);
  await Navigator.push(
    context,
    MaterialPageRoute(
      builder: (_) => ListScreen(
        list,
        sub: Sub(id: Sub.newId(), name: list.title, url: url),
      ),
    ),
  );
}

/// Waits under a small window that can be closed. Null when it was.
Future<OwnList?> _load(BuildContext context, Future<OwnList> loading) =>
    showDialog<OwnList>(context: context, builder: (_) => _Loading(loading));

class _Loading extends StatefulWidget {
  const _Loading(this.loading);
  final Future<OwnList> loading;

  @override
  State<_Loading> createState() => _LoadingState();
}

class _LoadingState extends State<_Loading> {
  @override
  void initState() {
    super.initState();
    widget.loading.then((list) {
      if (mounted) Navigator.pop(context, list);
    });
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    content: Row(
      children: [
        const SizedBox.square(dimension: 22, child: CircularProgressIndicator(strokeWidth: 2.5)),
        const SizedBox(width: 16),
        Expanded(
          child: Text(tr('Загружаем список серверов…', 'Loading the list of servers…'), style: Styles.body(context)),
        ),
      ],
    ),
    actions: [TextButton(onPressed: () => Navigator.pop(context), child: Text(tr('Отмена', 'Cancel')))],
  );
}

/// The servers of a list with a switch at each. Without a [sub] the person has pasted several keys at once.
class ListScreen extends StatefulWidget {
  const ListScreen(this.list, {super.key, this.sub, this.had});
  final OwnList list;
  final Sub? sub;

  /// What the person has from it already. Null when the subscription is new.
  final Set<String>? had;

  @override
  State<ListScreen> createState() => _ListScreenState();
}

class _ListScreenState extends State<ListScreen> {
  static const _few = 5, _many = 12;
  late final _chosen = {...widget.had ?? (_servers.length <= _few ? _servers.map((o) => o.item) : const <String>[])};
  late final _name = TextEditingController(text: widget.sub?.name);
  String? _wrong;
  String _filter = '';
  bool _busy = false;

  List<Own> get _servers => widget.list.servers;
  bool get _new => widget.had == null;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _done() async {
    final model = context.model, sub = widget.sub, name = _name.text.trim();
    if (sub != null && _new) {
      if (name.isEmpty || name.length > longestName) {
        return setState(() => _wrong = tr('От 1 до $longestName знаков', '1 to $longestName characters'));
      }
      sub.name = name;
    }
    setState(() => _busy = true);
    await model.takeServers(widget.list, _servers.where((o) => _chosen.contains(o.item)), sub: sub);
    if (!mounted) return;
    if (sub == null || !_new) return Navigator.pop(context);
    unawaited(Navigator.pushReplacement(context, MaterialPageRoute(builder: (_) => SubScreen(sub.id, added: true))));
  }

  @override
  Widget build(BuildContext context) {
    final rows = [..._servers.where((o) => o.name.toLowerCase().contains(_filter))],
        chosen = _servers.where((o) => _chosen.contains(o.item)).length;
    final all = chosen == _servers.length;
    return Page2(
      title: _new
          ? tr('Какие серверы добавить', 'Which servers to add')
          : tr('Серверы подписки', 'Servers of the subscription'),
      intro: tr(
        'Каждый станет отдельным городом в списке. Лишние лучше не добавлять: так проще выбирать.',
        'Each becomes a city of its own in the list. Leave out what you do not need: it is easier to choose then.',
      ),
      bottom: BigButton(
        !_new
            ? tr('Готово', 'Done')
            : chosen == 0
            ? tr('Выберите хотя бы один', 'Choose at least one')
            : tr('Добавить: $chosen', 'Add $chosen'),
        busy: _busy,
        onPressed: _new && chosen == 0 ? null : _done,
      ),
      children: [
        if (widget.sub != null && _new) ...[
          TextField(
            controller: _name,
            textCapitalization: TextCapitalization.sentences,
            decoration: InputDecoration(
              labelText: tr('Название подписки', 'Name of the subscription'),
              errorText: _wrong,
            ),
          ),
          const SizedBox(height: 18),
        ],
        if (_servers.length > _many) ...[
          TextField(
            onChanged: (text) => setState(() => _filter = text.trim().toLowerCase()),
            decoration: InputDecoration(
              prefixIcon: const Icon(Icons.search_rounded),
              hintText: tr('Найти сервер', 'Find a server'),
            ),
          ),
          const SizedBox(height: 12),
        ],
        if (_servers.length > 1 && _filter.isEmpty)
          Rows([
            RowTile(
              all
                  ? tr('Снять все', 'Clear all')
                  : tr('Выбрать все: ${_servers.length}', 'Choose all ${_servers.length}'),
              onTap: () => setState(() => all ? _chosen.clear() : _chosen.addAll(_servers.map((o) => o.item))),
              trailing: const SizedBox.shrink(),
            ),
          ]),
        if (rows.isEmpty)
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
            for (final o in rows)
              SwitchTile(
                o.name,
                key: ValueKey(o.item),
                subtitle: protocolName(o.proto),
                on: _chosen.contains(o.item),
                onChanged: (on) => setState(() => on ? _chosen.add(o.item) : _chosen.remove(o.item)),
              ),
          ]),
        if (widget.list.skipped.isNotEmpty) LeftOut(widget.list),
      ],
    );
  }
}

/// The servers of a list that the app cannot use. The person sees why.
class LeftOut extends StatelessWidget {
  const LeftOut(this.list, {super.key});
  final OwnList list;

  @override
  Widget build(BuildContext context) => Rows([
    RowTile(
      tr('Не подходят: ${list.skipped.length}', 'Not usable: ${list.skipped.length}'),
      subtitle: tr('Посмотреть, почему', 'See why'),
      onTap: () => Navigator.push(
        context,
        MaterialPageRoute(
          builder: (_) => Page2(
            title: tr('Эти серверы не подходят', 'These servers do not fit'),
            children: [
              Rows([
                for (final one in list.skipped)
                  RowTile(
                    one.name.isEmpty ? tr('Без названия', 'Without a name') : one.name,
                    subtitle: one.why[language],
                    trailing: const SizedBox.shrink(),
                  ),
              ]),
            ],
          ),
        ),
      ),
    ),
  ]);
}

/// One subscription: what the seller tells about it, and its servers.
class SubScreen extends StatefulWidget {
  const SubScreen(this.id, {super.key, this.added = false});
  final String id;
  final bool added; // a moment ago

  @override
  State<SubScreen> createState() => _SubScreenState();
}

class _SubScreenState extends State<SubScreen> {
  bool _loading = false;
  String? _error;

  Future<OwnList?> _refresh() async {
    final model = context.model, sub = model.sub(widget.id);
    if (sub == null || _loading) return null;
    setState(() => _loading = true);
    final list = await model.refreshSub(sub);
    if (!mounted) return null;
    setState(() {
      _loading = false;
      _error = list.error(language);
    });
    return list;
  }

  Future<void> _choose() async {
    final model = context.model, list = await _refresh(), sub = model.sub(widget.id);
    if (list == null || list.failed || sub == null || !mounted) return;
    await Navigator.push(
      context,
      MaterialPageRoute(
        builder: (_) => ListScreen(list, sub: sub, had: {for (final o in model.filesOf(sub)) o.item}),
      ),
    );
  }

  Future<void> _rename(Sub sub) async {
    final model = context.model;
    final text = await askText(
      context,
      title: tr('Название', 'Name'),
      action: tr('Сохранить', 'Save'),
      value: sub.name,
      check: (text) async => text.isEmpty || text.length > longestName
          ? tr('От 1 до $longestName знаков', '1 to $longestName characters')
          : null,
    );
    if (text != null) await model.renameSub(sub.id, text);
  }

  Future<void> _remove(Sub sub) async {
    final model = context.model, files = model.filesOf(sub);
    final sure = await confirm(
      context,
      title: tr('Удалить «${sub.name}»?', 'Remove ${sub.name}?'),
      text: tr(
        'С этого устройства сотрутся ссылка и ${count(files.length, ('сервер', 'сервера', 'серверов'), ('server', 'servers'))} из неё. У продавца подписка останется.${files.any(model.leadsWays) ? ' Сайты, которым вы дали этот путь, закроются.' : ''}',
        'The link and ${count(files.length, ('', '', ''), ('server', 'servers'))} of it are erased from this device. The subscription itself stays with the seller.${files.any(model.leadsWays) ? ' The sites that go this way will be closed.' : ''}',
      ),
      action: tr('Удалить', 'Remove'),
    );
    if (!sure || !mounted) return;
    Navigator.pop(context);
    await model.removeSub(sub);
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, sub = model.sub(widget.id);
    if (sub == null) return const Scaffold();
    final files = model.filesOf(sub), bad = context.c.warn;
    return Page2(
      title: sub.name,
      onRefresh: _refresh,
      bottom: widget.added && model.active != null ? toTheSwitch(context) : null,
      children: [
        Rows(
          note: tr(
            'Приложение само проверяет список два раза в день и берёт новые ключи.',
            'The app looks at the list twice a day by itself and takes new keys.',
          ),
          [
            RowTile(
              tr('Обновить', 'Update'),
              subtitle: _loading
                  ? tr('Загружаем…', 'Loading…')
                  : _error ?? (sub.at == null ? null : tr('Обновлено ${ago(sub.at!)}', 'Updated ${ago(sub.at!)}')),
              subtitleColor: _error != null && !_loading ? bad : null,
              onTap: _refresh,
              trailing: _loading
                  ? const SizedBox.square(dimension: 22, child: CircularProgressIndicator(strokeWidth: 2.5))
                  : const SizedBox.shrink(),
            ),
            if (sub.used > 0 || sub.limit > 0)
              RowTile(
                tr('Трафик', 'Traffic'),
                subtitle: sub.spent
                    ? tr('${subTraffic(sub)}, закончился', '${subTraffic(sub)}, none left')
                    : subTraffic(sub),
                subtitleColor: sub.spent ? bad : null,
                trailing: const SizedBox.shrink(),
              ),
            if (sub.expires case final until?)
              RowTile(
                tr('Действует', 'Valid'),
                subtitle: sub.over
                    ? tr('Срок закончился ${dateText(until)}', 'Expired on ${dateText(until)}')
                    : tr('До ${dateText(until)}', 'Until ${dateText(until)}'),
                subtitleColor: sub.over ? bad : null,
                trailing: const SizedBox.shrink(),
              ),
          ],
        ),
        Rows(title: tr('Серверы', 'Servers'), note: tr('Они есть в списке городов.', 'They are among the cities.'), [
          for (final o in files) OwnTile(o),
          RowTile(
            tr('Выбрать серверы', 'Choose servers'),
            leading: const Icon(Icons.checklist_rounded),
            onTap: _choose,
          ),
        ]),
        Rows([
          if (sub.site.isNotEmpty)
            RowTile(
              tr('Сайт продавца', 'Site of the seller'),
              subtitle: _host(sub.site),
              onTap: () => Native.openUrl(sub.site),
            ),
          if (sub.support.isNotEmpty)
            RowTile(
              tr('Поддержка продавца', 'Support of the seller'),
              subtitle: _host(sub.support),
              onTap: () => Native.openUrl(sub.support),
            ),
          RowTile(tr('Переименовать', 'Rename'), onTap: () => _rename(sub)),
          RowTile(tr('Удалить', 'Remove'), color: context.c.danger, onTap: () => _remove(sub)),
        ]),
      ],
    );
  }

  static String _host(String url) => Uri.tryParse(url)?.host ?? url;
}
