import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../needs.dart';
import '../ui.dart';
import '../ways.dart';
import 'ways.dart';

String get needsTitle => tr('Трафик по сервисам', 'Traffic of services');
String get _days => tr('за 30 дней', 'in 30 days');

/// What took the traffic in the last month, the largest first, and which way each service goes.
class NeedsScreen extends StatefulWidget {
  const NeedsScreen({super.key});

  @override
  State<NeedsScreen> createState() => _NeedsScreenState();
}

/// A line of the list. A service that was chosen and not used yet has no bytes.
class _Line {
  _Line(this.id, this.name, this.vpn, this.direct);
  final String id, name;
  final int vpn, direct;

  int get all => vpn + direct;

  /// Where it goes: by the choice, or as it went until now.
  bool past(AppModel model) => switch (model.needNow(id)) {
    final need? => need == Need.direct,
    null => direct > vpn,
  };

  String text(AppModel model) => switch (model.needs[id]) {
    Need.auto =>
      past(model)
          ? tr('Само, сейчас напрямую', 'By itself, now direct')
          : tr('Само, сейчас через VPN', 'By itself, now in the VPN'),
    final need? => needText(need),
    null when all > 0 && (vpn < direct ? vpn : direct) > all * 0.2 => tr('Частью напрямую', 'Partly direct'),
    null => needText(past(model) ? Need.direct : Need.vpn),
  };
}

class _NeedsScreenState extends State<NeedsScreen> {
  static const _short = 12;
  late final Timer _timer;
  List<Used>? _items;
  Map<String, String> _names = const {}; // of the chosen ones that nobody has used
  bool _all = false, _asking = false;

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(const Duration(seconds: 10), (_) => _load());
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  @override
  void dispose() {
    _timer.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    if (!mounted || _asking || WidgetsBinding.instance.lifecycleState == AppLifecycleState.paused) return;
    _asking = true;
    final model = ModelScope.read(context);
    try {
      final items = model.usage ? (await Native.used(30)).items : const <Used>[];
      final names = {
        for (final id in model.needs.keys.where((id) => !items.any((i) => i.id == id)))
          id: _names[id] ?? (await Native.aboutService(id))?.name ?? id,
      };
      await model.lookPast();
      if (mounted) {
        setState(() {
          _items = items;
          _names = names;
        });
      }
    } on PlatformException {
      // the service is starting again
    } finally {
      _asking = false;
    }
  }

  Future<void> _open(String id, String name) async {
    await openService(context, id, name);
    await _load();
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, items = _items ?? const <Used>[];
    final lines = [
      for (final i in items)
        if (canChoose(i.kind)) _Line(i.id, i.name, i.vpn, i.direct),
      for (final MapEntry(:key, :value) in _names.entries)
        if (model.needs.containsKey(key)) _Line(key, value, 0, 0),
    ];
    final shown = _all || lines.length <= _short + 1 ? lines : lines.take(_short).toList();
    return Page2(
      title: needsTitle,
      intro: !model.usage
          ? trDevice(
              'Телефон может считать, какой сервис сколько занимает, и подсказывать, чему VPN не нужен. Решаете вы.',
              'The phone can count how much every service takes and tell what may do without the VPN. You decide.',
            )
          : items.isEmpty && _items != null
          ? tr(
              'Пока пусто. Пользуйтесь интернетом как обычно, и числа появятся.',
              'Nothing yet. Use the internet as usual and the numbers appear.',
            )
          : trDevice(
              'За 30 дней. Это считает сам телефон, на хаб числа не уходят.',
              'In 30 days. The phone itself counts this, the numbers never go to the hub.',
            ),
      children: [
        if (!model.usage) ...[
          BigButton(
            tr('Считать трафик по сервисам', 'Count the traffic of services'),
            first: true,
            onPressed: () async {
              await model.count(on: true);
              await _load();
            },
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 8, 4, 18),
            child: Text(countedText, style: Styles.small(context)),
          ),
        ],
        if (items.isNotEmpty) _Split(items, lines),
        if (lines.isNotEmpty)
          Rows(title: tr('Сервисы', 'Services'), [
            for (final line in shown)
              RowTile(
                line.name,
                leading: wayIcon(context, past: line.past(model)),
                subtitle: line.text(model),
                value: line.all == 0 ? null : bytes(line.all),
                onTap: () => _open(line.id, line.name),
              ),
            if (shown.length < lines.length)
              RowTile(
                tr('Ещё ${lines.length - shown.length}', '${lines.length - shown.length} more'),
                trailing: Icon(Icons.expand_more_rounded, color: context.c.text2, size: 22),
                onTap: () => setState(() => _all = true),
              ),
          ]),
        if (_rest(context, items) case final rest when rest.isNotEmpty)
          Rows(
            title: tr('Остальное', 'Everything else'),
            note: tr(
              'Здесь выбирать нечего: оно идёт по общим настройкам.',
              'There is nothing to choose here: it goes by the general settings.',
            ),
            rest,
          ),
        if (model.usage || model.hubs.isNotEmpty)
          Rows([
            RowTile(
              settingsTitle,
              subtitle: model.hubs.isEmpty
                  ? tr('Что помнит это устройство', 'What this device remembers')
                  : tr('Что помнит это устройство и что хаб', 'What this device remembers and what the hub does'),
              onTap: () async {
                await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => const CountingScreen()));
                await _load();
              },
            ),
          ]),
      ],
    );
  }

  static List<Widget> _rest(BuildContext context, List<Used> items) => [
    for (final (kinds, title, about) in [
      (
        ['cdn'],
        tr('Общие серверы', 'Shared servers'),
        tr('Одни и те же у многих сайтов', 'The same ones for many sites'),
      ),
      (['program'], tr('Программы', 'Programs'), ''),
      (
        ['noname', 'rest'],
        tr('Без имени и мелочи', 'Nameless and small'),
        tr('Сайт себя не назвал или занял совсем мало', 'The site gave no name or took very little'),
      ),
    ])
      if (items.where((i) => kinds.contains(i.kind)).toList() case final some when some.isNotEmpty)
        RowTile(
          title,
          leading: wayIcon(
            context,
            past: some.fold(0, (n, i) => n + i.direct) > some.fold(0, (n, i) => n + i.vpn),
            spoken: true,
          ),
          subtitle: about.isNotEmpty ? about : some.take(3).map((i) => i.name).join(', '),
          value: bytes(some.fold<int>(0, (n, i) => n + i.vpn + i.direct)),
        ),
  ];
}

/// The words of the row say the way too. Only where they do not, the icon is [spoken]: it would come before the name.
Widget wayIcon(BuildContext context, {required bool past, bool spoken = false}) => Icon(
  past ? Icons.public_rounded : Icons.shield_outlined,
  color: past ? context.c.direct : context.c.ok,
  semanticLabel: !spoken ? null : needText(past ? Need.direct : Need.vpn),
);

String get countedText => tr(
  'Считается сервис, путь и сколько прошло за день. Время, адреса страниц и части сайтов не запоминаются. Числа хранятся 30 дней только здесь и на хаб не уходят.',
  'Only the service, its way and the amount of a day are counted. Never the time, the address of a page or a part of a site. The numbers stay here for 30 days and never go to the hub.',
);

/// How much went each way, and what the choices change about it.
class _Split extends StatelessWidget {
  const _Split(this.items, this.lines);
  final List<Used> items;
  final List<_Line> lines;

  @override
  Widget build(BuildContext context) {
    final model = context.model, c = context.c;
    final vpn = items.fold(0, (n, i) => n + i.vpn), direct = items.fold(0, (n, i) => n + i.direct);
    var next = vpn;
    for (final line in lines.where((l) => model.needs.containsKey(l.id))) {
      next += (line.past(model) ? 0 : line.all) - line.vpn;
    }
    final changes = (next - vpn).abs() > (vpn + direct) * 0.05;
    Widget side(String title, int n, CrossAxisAlignment align) => Column(
      crossAxisAlignment: align,
      children: [
        Text(title, style: Styles.small(context)),
        Text(bytes(n), style: Styles.sheet),
      ],
    );
    return Padding(
      padding: const EdgeInsets.only(bottom: 18),
      child: Semantics(
        container: true,
        child: Container(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 14),
          decoration: BoxDecoration(color: c.surface, borderRadius: BorderRadius.circular(16)),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Wrap(
                alignment: WrapAlignment.spaceBetween,
                spacing: 16,
                children: [
                  side(needText(Need.vpn), vpn, CrossAxisAlignment.start),
                  side(needText(Need.direct), direct, CrossAxisAlignment.end),
                ],
              ),
              const SizedBox(height: 8),
              _Bar([(vpn, c.ok), (direct, c.direct)]),
              if (changes) ...[
                const SizedBox(height: 10),
                Text(
                  tr(
                    'С вашим выбором через VPN пойдёт около ${bytes(next)} $_days',
                    'With your choices about ${bytes(next)} $_days will use the VPN',
                  ),
                  style: Styles.small(context),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _Bar extends StatelessWidget {
  const _Bar(this.parts);
  final List<(int, Color)> parts;

  @override
  Widget build(BuildContext context) {
    final all = parts.fold(0, (n, p) => n + p.$1);
    return ClipRRect(
      borderRadius: BorderRadius.circular(5),
      child: SizedBox(
        height: 10,
        child: Row(
          spacing: 2,
          children: [
            for (final (n, color) in parts)
              if (n > 0)
                Expanded(
                  flex: (n / all * 1000).ceil(),
                  child: ColoredBox(color: color, child: const SizedBox.expand()),
                ),
          ],
        ),
      ),
    );
  }
}

Future<void> openService(BuildContext context, String id, String name) =>
    Navigator.push(context, MaterialPageRoute<void>(builder: (_) => ServiceScreen(id, name)));

/// One service: which way it goes, and whether it opens here without the VPN.
class ServiceScreen extends StatefulWidget {
  const ServiceScreen(this.id, this.name, {super.key});
  final String id, name;

  @override
  State<ServiceScreen> createState() => _ServiceScreenState();
}

class _ServiceScreenState extends State<ServiceScreen> {
  late final Timer _timer;
  Service? _service;
  Used? _used;
  Past? _doubt; // is not remembered for the network
  Way? _way; // a city of its own
  bool _checking = false;

  @override
  void initState() {
    super.initState();
    // with "by itself" the VPN checks on its own, and the answer comes later
    _timer = Timer.periodic(const Duration(seconds: 3), (_) {
      if (_model.needs[widget.id] == Need.auto) _model.lookPast();
    });
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  AppModel get _model => ModelScope.read(context);

  @override
  void dispose() {
    _timer.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    final model = _model;
    try {
      var service = await Native.aboutService(widget.id);
      if (service?.id != widget.id) service = null; // a part of a bigger site has a way of its own
      final way = await model.leading(widget.id, service?.kind ?? 'site', service?.sites ?? [widget.id]);
      final used = model.usage ? (await Native.used(30)).items.where((i) => i.id == widget.id).firstOrNull : null;
      await model.lookPast();
      if (!mounted) return;
      setState(() {
        _service = service;
        _way = way;
        _used = used;
      });
    } on PlatformException {
      // the service is starting again
    }
  }

  List<String> get _sites => _service?.sites ?? [widget.id];

  Future<void> _go(Need? need) async {
    final model = _model;
    if (_way != null) await model.release(widget.id, _sites);
    await model.need(widget.id, need);
    await _load();
  }

  Future<void> _chooseCity() async {
    final ready = readySets.contains(widget.id);
    final way =
        _way ?? Way(set: ready ? widget.id : '', sites: ready ? const [] : [..._sites], title: widget.name, server: '');
    await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => WhereScreen(way)));
    if (mounted) await _load();
  }

  Future<void> _check() async {
    if (_checking) return;
    setState(() => _checking = true);
    final past = await checkPast(_model, widget.id);
    if (!mounted) return;
    setState(() {
      _checking = false;
      _doubt = past?.result == 'unsure' ? past : null;
    });
    if (past == null) say(context, tr('Не получилось проверить', 'The check did not work'));
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, id = widget.id, used = _used, way = _way;
    // the older lists have sites too
    final need = model.needs[id] ?? model.listed(id), wide = way != null && !way.leads(id, _sites);
    final line = _Line(id, widget.name, used?.vpn ?? 0, used?.direct ?? 0);
    final past = _doubt ?? model.past[id], known = need != null || line.all > 0;
    final chosen = way != null ? null : need ?? (known ? (line.past(model) ? Need.direct : Need.vpn) : null);
    final bad = past != null && past.result != 'opens' && past.result != 'unsure';
    final place = model.status.off ? null : model.serverInUse;
    final seen = place == null ? '' : (place.location.isEmpty ? place.name : place.location);
    final note = way != null
        ? null
        : need == Need.direct && bad
        ? tr(
            'Здесь без VPN он нормально не работает. Лучше «Само» или «Через VPN».',
            'It does not work well here without the VPN. Better choose "By itself" or "In the VPN".',
          )
        : need == Need.auto
        ? tr(
            '${line.past(model) ? 'В этой сети: напрямую' : 'В этой сети: через VPN'}. Каждую новую сеть приложение проверит само, и её провайдер увидит имя сайта.',
            '${line.past(model) ? 'In this network: direct' : 'In this network: in the VPN'}. The app checks every new network by itself, and its provider sees the name of the site.',
          )
        : null;
    final sites = _service?.sites ?? const <String>[];

    return Page2(
      title: widget.name,
      intro: line.all == 0
          ? null
          : '${bytes(line.all)} $_days, ${line.vpn >= line.direct ? tr('через VPN', 'in the VPN') : tr('напрямую', 'direct')}',
      children: [
        if (wide)
          Rows([
            RowTile(
              tr('Идёт своим путём', 'Goes its own way'),
              subtitle: '${way.what}. ${aboutWay(model, way)}',
              onTap: () async {
                await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => WayScreen(way.id)));
                await _load();
              },
            ),
          ])
        else
          Rows(title: tr('Куда пускать', 'Which way'), note: note, [
            for (final (one, about) in [
              (
                Need.vpn,
                seen.isEmpty
                    ? tr('Сайт видит адрес VPN', 'The site sees the address of the VPN')
                    : tr('Сайт видит адрес: $seen', 'The site sees an address in $seen'),
              ),
              (
                Need.direct,
                tr(
                  'Сайт видит ваш обычный адрес, провайдер видит имя сайта',
                  'The site sees your usual address, the provider sees the name of the site',
                ),
              ),
              (
                Need.auto,
                tr(
                  'Напрямую, где открывается без VPN. Иначе через VPN',
                  'Direct where it opens without the VPN. Otherwise in the VPN',
                ),
              ),
            ])
              ChoiceTile(needText(one), subtitle: about, selected: chosen == one, onTap: () => _go(one)),
            if (!onIPhone)
              ChoiceTile(
                tr('Через один город', 'Through one city'),
                subtitle: way == null
                    ? tr('Всегда через него, что бы ни было выбрано', 'Always through it, whatever else is chosen')
                    : aboutWay(model, way),
                selected: way != null,
                onTap: _chooseCity,
              ),
            if (need != null || way != null)
              RowTile(
                tr('Как в общих настройках', 'As in the general settings'),
                leading: Icon(Icons.undo_rounded, color: context.c.text2),
                trailing: const SizedBox.shrink(),
                onTap: () => _go(null),
              ),
          ]),
        if (way != null && !wide) WayDetails(way, after: _load),
        Rows(
          title: tr('Без VPN в этой сети', 'Without the VPN in this network'),
          note: tr(
            'Проверка идёт мимо VPN, поэтому провайдер увидит имя сайта: ${widget.name}.',
            'The check goes past the VPN, so the provider sees the name of the site: ${widget.name}.',
          ),
          [
            PastTile(past, checking: _checking),
            if (!_checking)
              RowTile(
                past == null ? tr('Проверить', 'Check') : tr('Проверить ещё раз', 'Check again'),
                leading: const Icon(Icons.refresh_rounded),
                trailing: const SizedBox.shrink(),
                onTap: _check,
              ),
          ],
        ),
        if (way == null && model.sharedHub != null)
          Rows([
            if (model.shared.on)
              SwitchTile(
                tr('Только на этом устройстве', 'Only on this device'),
                subtitle: tr(
                  'Не менять путь на других ваших устройствах',
                  'Do not change the way on your other devices',
                ),
                on: model.shared.alone.contains(id),
                onChanged: (on) => model.keepAlone(id, alone: on),
              )
            else
              RowTile(
                tr('Только на этом устройстве', 'Only on this device'),
                subtitle: tr('Общий выбор выключен в настройках', 'The common choice is off in the settings'),
                color: context.c.text2,
              ),
          ]),
        if (sites.length > 1)
          Rows([
            RowTile(
              tr('Сайты сервиса', 'Sites of the service'),
              subtitle: tr('Меняют путь только вместе', 'They change their way only together'),
              value: '${sites.length}',
              onTap: () => Navigator.push(
                context,
                MaterialPageRoute<void>(
                  builder: (_) => Page2(
                    title: widget.name,
                    intro: tr(
                      'Все эти сайты идут одним путём, иначе вход и видео пошли бы с разных адресов.',
                      'All these sites go one way, or the sign-in and the videos would come from different addresses.',
                    ),
                    children: [
                      Rows([for (final s in sites) RowTile(shownSite(s))]),
                    ],
                  ),
                ),
              ),
            ),
          ]),
      ],
    );
  }
}

/// Null when the core did not answer.
Future<Past?> checkPast(AppModel model, String id) async {
  try {
    final past = await Native.opensPast(id);
    await model.lookPast();
    return past;
  } on PlatformException {
    return null;
  }
}

class PastTile extends StatelessWidget {
  const PastTile(this.past, {super.key, required this.checking});
  final Past? past;
  final bool checking;

  @override
  Widget build(BuildContext context) {
    if (checking) {
      return RowTile(
        tr('Проверяем…', 'Checking…'),
        subtitle: tr('Обычно несколько секунд', 'Usually some seconds'),
        leading: SizedBox.square(
          dimension: 24,
          child: Padding(
            padding: const EdgeInsets.all(3),
            child: CircularProgressIndicator(strokeWidth: 2.5, color: context.c.ok),
          ),
        ),
      );
    }
    if (past == null) {
      return RowTile(
        tr('Ещё не проверяли', 'Not checked yet'),
        leading: Icon(Icons.help_outline_rounded, color: context.c.text2),
      );
    }
    final (title, about) = pastText(past!);
    return RowTile(
      title,
      subtitle: about,
      leading: switch (past!.result) {
        'opens' => Icon(Icons.check_rounded, color: context.c.ok),
        'unsure' => Icon(Icons.help_outline_rounded, color: context.c.text2),
        'closed' when past!.why != 'frozen' => Icon(Icons.close_rounded, color: context.c.warn),
        _ => Icon(Icons.error_outline_rounded, color: context.c.warn),
      },
    );
  }
}

String get settingsTitle => tr('Учёт и общий выбор', 'Counting and the common choice');

/// What this device remembers, and what the hub keeps for all devices of the person.
class CountingScreen extends StatelessWidget {
  const CountingScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return Page2(
      title: settingsTitle,
      children: [
        Rows(
          title: tr('На этом устройстве', 'On this device'),
          note: model.usage
              ? countedText
              : tr('Пока учёт выключен, советов не будет.', 'There is no advice while the counting is off.'),
          [
            SwitchTile(
              tr('Считать трафик по сервисам', 'Count the traffic of services'),
              subtitle: tr('И подсказывать, чему VPN не нужен', 'And tell what may do without the VPN'),
              on: model.usage,
              onChanged: (on) async {
                if (!on && !await _sure(context, tr('Выключить учёт?', 'Turn the counting off?'), turnOffText)) return;
                await model.count(on: on);
              },
            ),
            if (model.usage)
              RowTile(
                tr('Очистить учёт', 'Clear the counting'),
                color: context.c.danger,
                trailing: const SizedBox.shrink(),
                onTap: () async {
                  if (!await _sure(context, tr('Очистить учёт?', 'Clear the counting?'), tr('Очистить', 'Clear'))) {
                    return;
                  }
                  await model.forgetUsed();
                  if (context.mounted) say(context, tr('Учёт очищен', 'The counting is cleared'));
                },
              ),
          ],
        ),
        if (model.sharedHub case final hub?) ..._common(context, model, hub),
      ],
    );
  }

  static List<Widget> _common(BuildContext context, AppModel model, Hub hub) {
    final c = context.c, on = model.shared.on, movable = model.movable.length;
    Widget keeps(String title, String about, {required bool yes}) => RowTile(
      title,
      subtitle: about,
      leading: Icon(yes ? Icons.check_rounded : Icons.close_rounded, color: yes ? c.ok : c.text2),
    );
    return [
      Rows(
        title: tr('Между вашими устройствами', 'Between your devices'),
        note: switch (model.sharedTrouble) {
          'old' => tr(
            'Хаб «${hub.name}» пока так не умеет: ему нужна версия поновее. До тех пор выбор остаётся здесь.',
            'The hub "${hub.name}" cannot do this yet: it needs a newer version. Until then the choice stays here.',
          ),
          'answer' => tr(
            'Хаб сейчас не отвечает. Работает то, что сохранено здесь, остальное дойдёт позже.',
            'The hub does not answer now. What is saved here works, and the rest follows later.',
          ),
          _ => on ? null : tr('Каждое устройство живёт со своим выбором.', 'Every device has a choice of its own.'),
        },
        [
          SwitchTile(
            tr('Один выбор на всех устройствах', 'One choice on all devices'),
            subtitle: tr('Куда пускать каждый сервис', 'Which way every service goes'),
            on: on,
            onChanged: (on) => _switchCommon(context, model, on),
          ),
          if (on && model.hubs.length > 1)
            RowTile(tr('Где хранить', 'Where to keep it'), value: hub.name, onTap: () => _pickHub(context, model, hub)),
          if (on && movable > 0)
            RowTile(
              tr('Перенести прежние списки', 'Move the older lists'),
              subtitle: tr('Сайты из «Напрямую»: $movable', 'Sites from "Direct": $movable'),
              onTap: () => _moveLists(context, model, movable),
            ),
        ],
      ),
      if (on && model.sharedTrouble != 'old')
        Rows(
          title: tr('Что хранит хаб «${hub.name}»', 'What the hub "${hub.name}" keeps'),
          note: tr(
            'Выбор лежит зашифрованным, и панель его не показывает. Но технически владелец хаба может его прочитать.',
            'The choice is encrypted, and the panel does not show it. But technically the owner of the hub can read it.',
          ),
          [
            keeps(
              tr('Ваш выбор', 'Your choice'),
              tr(
                'Сервис или сайт и его путь. Например: Steam, напрямую',
                'A service or a site and its way. Such as: Steam, direct',
              ),
              yes: true,
            ),
            keeps(
              tr('Сколько вы скачали', 'How much you have loaded'),
              tr('Не хранит', 'Does not keep it'),
              yes: false,
            ),
            keeps(
              tr('Время и адреса страниц', 'Times and addresses of pages'),
              tr('Не хранит. Этого не помнит и само устройство', 'Does not keep them. Neither does this device'),
              yes: false,
            ),
          ],
        ),
    ];
  }

  static Future<void> _switchCommon(BuildContext context, AppModel model, bool on) async {
    if (!on &&
        !await confirm(
          context,
          title: tr('Выключить общий выбор?', 'Turn the common choice off?'),
          text: tr(
            'Хаб его забудет. На каждом устройстве останется то, что есть сейчас, и дальше они будут меняться отдельно.',
            'The hub forgets it. Every device keeps what it has now, and from then on they change apart.',
          ),
          action: turnOffText,
        )) {
      return;
    }
    final done = await model.switchCommon(on: on);
    if (!done && context.mounted) {
      say(context, tr('Хаб не ответил, ничего не изменилось', 'The hub did not answer, nothing has changed'));
    }
  }

  static void _pickHub(BuildContext context, AppModel model, Hub hub) => chooseOne(
    context,
    tr('Где хранить', 'Where to keep it'),
    {for (final h in model.hubs) h: h.name},
    hub,
    (next) async {
      if (next == hub ||
          !await confirm(
            context,
            title: tr('Хранить в «${next.name}»?', 'Keep it in "${next.name}"?'),
            text: tr(
              '«${hub.name}» ваш выбор забудет. На других устройствах выберите «${next.name}» тоже.',
              '"${hub.name}" forgets your choice. Pick "${next.name}" on your other devices too.',
            ),
            action: tr('Перенести', 'Move'),
            danger: false,
          )) {
        return;
      }
      await model.moveCommon(next);
    },
  );

  static Future<void> _moveLists(BuildContext context, AppModel model, int count) async {
    if (!await confirm(
      context,
      title: tr('Перенести прежние списки?', 'Move the older lists?'),
      text: tr(
        'Сайты, которые вы добавили сами ($count), станут общими для всех ваших устройств. Они останутся в «Что куда идёт». Подсети останутся на месте.',
        'The sites you have added yourself ($count) become common for all your devices. They stay in "What goes where". Networks stay where they are.',
      ),
      action: tr('Перенести', 'Move'),
      danger: false,
    )) {
      return;
    }
    await model.moveLists();
    if (context.mounted) say(context, tr('Списки перенесены', 'The lists have moved'));
  }

  static String get turnOffText => tr('Выключить', 'Turn off');

  static Future<bool> _sure(BuildContext context, String title, String action) => confirm(
    context,
    title: title,
    text: tr(
      'Числа и результаты проверок исчезнут с этого устройства. Ваш выбор путей останется.',
      'The numbers and the results of the checks go away from this device. The ways you have chosen stay.',
    ),
    action: action,
  );
}

// --- the advice ---

/// One quiet line on the main screen, not more often than once a week.
class AdviceLine extends StatelessWidget {
  const AdviceLine(this.advice, {super.key});
  final Advice advice;

  @override
  Widget build(BuildContext context) {
    final a = advice, opens = context.model.past[a.id]?.result == 'opens';
    return QuietLine(
      Icons.lightbulb_outline_rounded,
      tr(
        '${a.name} занял ${bytes(a.vpn)} из ${bytes(a.all)}. ${opens ? 'Без VPN он здесь открывается' : 'Нужен ли ему VPN?'}',
        '${a.name} took ${bytes(a.vpn)} of ${bytes(a.all)}. ${opens ? 'It opens here without the VPN' : 'Does it need the VPN?'}',
      ),
      warn: false,
      onTap: () => showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        builder: (_) => AdviceSheet(a),
      ),
    );
  }
}

/// Everything to know before the answer. The app asks before it checks, because the provider sees the name of the site.
class AdviceSheet extends StatefulWidget {
  const AdviceSheet(this.advice, {super.key});
  final Advice advice;

  @override
  State<AdviceSheet> createState() => _AdviceSheetState();
}

class _AdviceSheetState extends State<AdviceSheet> {
  bool _checking = false;
  Past? _doubt;

  Advice get _a => widget.advice;

  Future<void> _check() async {
    setState(() => _checking = true);
    final model = ModelScope.read(context), past = await checkPast(model, _a.id);
    final closed = past != null && past.result != 'opens' && past.result != 'unsure';
    if (closed) await model.answerAdvice(never: true); // the VPN is what it needs
    if (!mounted) return;
    setState(() {
      _checking = false;
      _doubt = past?.result == 'opens' ? null : past;
    });
    if (past == null) say(context, tr('Не получилось проверить', 'The check did not work'));
  }

  Future<void> _answer(String text, Future<void> Function(AppModel model) act) async {
    final messenger = ScaffoldMessenger.of(context), model = ModelScope.read(context);
    Navigator.pop(context);
    await act(model);
    messenger
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(text)));
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, a = _a, past = _doubt ?? model.past[a.id], place = model.serverInUse;
    final opens = past?.result == 'opens', needs = past != null && !opens && past.result != 'unsure';
    final seen = place == null ? '' : (place.location.isEmpty ? place.name : place.location);
    Widget fact(IconData icon, String title, String text) => RowTile(
      title,
      subtitle: text,
      leading: Icon(icon, color: context.c.text2),
    );
    return SingleChildScrollView(
      padding: EdgeInsets.fromLTRB(20, 24, 20, MediaQuery.viewPaddingOf(context).bottom + 12),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            opens
                ? tr('Пустить ${a.name} напрямую?', 'Let ${a.name} go direct?')
                : needs
                ? tr('Оставляем ${a.name} в VPN', '${a.name} stays in the VPN')
                : tr('Нужен ли ${a.name} VPN?', 'Does ${a.name} need the VPN?'),
            style: Styles.sheet,
          ),
          const SizedBox(height: 6),
          Text(
            opens
                ? tr(
                    'Без VPN он здесь открывается. Остальные сервисы пойдут как раньше.',
                    'It opens here without the VPN. Everything else goes as before.',
                  )
                : needs
                ? tr(
                    'Без VPN он здесь нормально не работает. Больше про него не спросим.',
                    'It does not work well here without the VPN. We will not ask about it again.',
                  )
                : tr(
                    '${_capital(_days)} через VPN прошло ${bytes(a.all)}, из них ${bytes(a.vpn)} занял ${a.name}. Если он открывается и без VPN, его можно пустить напрямую.',
                    '${bytes(a.all)} went through the VPN $_days, and ${a.name} took ${bytes(a.vpn)} of it. If it opens without the VPN, it can go direct.',
                  ),
            style: Styles.body(context),
          ),
          const SizedBox(height: 16),
          if (opens) ...[
            _Change(a),
            Rows([
              fact(
                Icons.public_rounded,
                tr('Сайт увидит', 'The site will see'),
                seen.isEmpty
                    ? tr('Ваш обычный адрес', 'Your usual address')
                    : tr('Ваш обычный адрес. Сейчас видит: $seen', 'Your usual address. Now it sees $seen'),
              ),
              fact(
                Icons.visibility_outlined,
                tr('Провайдер увидит', 'The provider will see'),
                tr('Имя сайта и сколько вы скачали', 'The name of the site and how much you load'),
              ),
              fact(
                Icons.wifi_find_rounded,
                tr('В других сетях', 'In other networks'),
                tr(
                  'Приложение само проверит, открывается ли он. Если нет, вернёт в VPN',
                  'The app checks by itself whether it opens. If not, it goes back into the VPN',
                ),
              ),
              fact(
                Icons.login_rounded,
                tr('Сразу после согласия', 'Right after your yes'),
                tr('${a.name} может попросить войти заново', '${a.name} may ask you to sign in again'),
              ),
            ]),
            BigButton(
              tr('Пустить напрямую', 'Let it go direct'),
              first: true,
              onPressed: () => _answer(
                tr(
                  '${a.name} теперь идёт напрямую. Вернуть можно в «Что куда идёт»',
                  '${a.name} goes direct now. You can change it in "What goes where"',
                ),
                (model) async {
                  await model.need(a.id, Need.auto);
                  await model.answerAdvice();
                },
              ),
            ),
          ] else if (needs) ...[
            Rows([PastTile(past, checking: false)]),
            BigButton(tr('Понятно', 'Got it'), first: true, onPressed: () => Navigator.pop(context)),
          ] else ...[
            Rows([
              if (_doubt != null && !_checking)
                PastTile(_doubt, checking: false)
              else
                fact(
                  Icons.visibility_outlined,
                  tr('Сначала проверим', 'A check comes first'),
                  tr(
                    'Проверка идёт мимо VPN. Провайдер увидит имя сайта: ${a.name}',
                    'It goes past the VPN. The provider sees the name of the site: ${a.name}',
                  ),
                ),
            ]),
            BigButton(tr('Проверить', 'Check'), first: true, busy: _checking, onPressed: _check),
          ],
          if (!needs) ...[
            const SizedBox(height: 10),
            BigButton(
              tr('Не сейчас', 'Not now'),
              quiet: true,
              onPressed: () =>
                  _answer(tr('Хорошо, спросим позже', 'All right, later'), (model) => model.answerAdvice()),
            ),
            TextButton(
              onPressed: () => _answer(
                tr('Про ${a.name} больше не спросим', 'No more questions about ${a.name}'),
                (model) => model.answerAdvice(never: true),
              ),
              child: Text(tr('Больше не советовать про ${a.name}', 'No more advice about ${a.name}')),
            ),
          ],
        ],
      ),
    );
  }

  static String _capital(String text) => '${text[0].toUpperCase()}${text.substring(1)}';
}

/// How much uses the VPN now and how much will.
class _Change extends StatelessWidget {
  const _Change(this.advice);
  final Advice advice;

  @override
  Widget build(BuildContext context) {
    final a = advice;
    Widget line(String title, int n, {String about = ''}) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 5),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(child: Text(title, style: Styles.small(context))),
              Text('$about${bytes(n)}', style: Styles.small(context).copyWith(color: context.c.text)),
            ],
          ),
          const SizedBox(height: 6),
          _Bar([(n, context.c.ok), (a.all - n, context.c.surface)]),
        ],
      ),
    );
    return Rows(title: tr('Через VPN $_days', 'In the VPN $_days'), [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
        child: Column(
          children: [
            line(tr('Сейчас', 'Now'), a.all),
            line(tr('Станет', 'Then'), a.all - a.vpn, about: '≈ '),
          ],
        ),
      ),
    ]);
  }
}
