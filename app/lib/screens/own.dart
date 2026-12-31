import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../others.dart';
import '../own.dart';
import '../ui.dart';
import '../words.dart';
import 'connect.dart';
import 'others.dart';
import 'servers.dart';
import 'subs.dart';

String ownSettingsText(AppModel model) => model.own.isEmpty
    ? tr('Файл WireGuard, ключ или подписка', 'A WireGuard file, a key or a subscription')
    : [
        ...model.own.where((o) => model.sub(o.from) == null).map((o) => o.name),
        ...model.subs.map((s) => s.name),
      ].join(', ');

/// One quiet line on the main screen: what else works next to the VPN.
class OwnLine extends StatelessWidget {
  const OwnLine({super.key, required this.onTap});
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return QuietLine(Icons.hub_outlined, ownText(model), warn: model.ownNetworks.any(model.ownSilent), onTap: onTap);
  }
}

/// The WireGuard files, keys and subscriptions of the person.
class OwnScreen extends StatelessWidget {
  const OwnScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model, alone = [...model.own.where((o) => model.sub(o.from) == null)];
    return Page2(
      title: tr('Свои подключения', 'Your own connections'),
      intro: tr(
        'Файл WireGuard от рабочей сети, учебного проекта или домашнего роутера: через него идут только его сети, остальное как обычно. Ключ или подписка купленного VPN станет ещё одним городом.',
        'A WireGuard file for a network at work, a study project or a router at home: only its networks go through it, the rest as usual. A key or a subscription of a VPN you have bought becomes one more city.',
      ),
      bottom: BigButton(tr('Добавить', 'Add'), onPressed: () => addOwn(context)),
      children: [
        if (alone.isNotEmpty)
          Rows(
            note: model.status.off && model.ownNetworks.isNotEmpty
                ? tr('Работают, пока включён VPN.', 'They work while the VPN is on.')
                : null,
            [for (final o in alone) OwnTile(o)],
          ),
        if (model.subs.isNotEmpty)
          Rows(title: tr('Подписки', 'Subscriptions'), [
            for (final sub in model.subs)
              RowTile(
                sub.name,
                subtitle: [
                  count(model.filesOf(sub).length, ('сервер', 'сервера', 'серверов'), ('server', 'servers')),
                  if (subText(sub) case final text when text.isNotEmpty) text,
                ].join(', '),
                subtitleColor: sub.over || sub.spent ? context.c.warn : null,
                onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => SubScreen(sub.id))),
              ),
          ]),
      ],
    );
  }
}

/// One file or key with its switch.
class OwnTile extends StatelessWidget {
  const OwnTile(this.own, {super.key});
  final Own own;

  @override
  Widget build(BuildContext context) {
    final model = context.model, gone = model.sub(own.from)?.gone.contains(own.id) ?? false;
    return RowTile(
      own.name,
      subtitle: gone ? goneText : _about(model, own),
      subtitleColor: gone || model.ownSilent(own) ? context.c.warn : null,
      onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => OwnFileScreen(own.id))),
      trailing: Semantics(
        label: own.name,
        child: ExcludeFocus(
          excluding: onTv,
          child: Switch(value: own.on, onChanged: (on) => turnOwn(context, own, on)),
        ),
      ),
    );
  }

  static String get goneText => tr('В подписке этого сервера больше нет', 'The subscription no longer has this server');

  static String _about(AppModel model, Own o) => !o.on
      ? tr('Выключено', 'Off')
      : model.ownSilent(o) && (!o.whole || model.active?.server == o.id || model.leadsWays(o))
      ? tr('Сервер не отвечает', 'The server does not answer')
      : o.whole && o.from.isNotEmpty
      ? protocolName(o.proto)
      : o.whole
      ? tr('Весь интернет: есть в списке городов', 'The whole internet: it is among the cities')
      : [...o.networks, ...o.names].take(3).join(', ');
}

String get addServerText => tr('Добавить ключ или подписку', 'Add a key or a subscription');

/// Asks for a file or a key and shows what is in it. [instead] is the VPN of another program that it comes from.
Future<void> addOwn(BuildContext context, {OtherVpn? instead}) async {
  final how = await showModalBottomSheet<String>(
    context: context,
    isScrollControlled: true,
    builder: (context) => SingleChildScrollView(
      padding: EdgeInsets.fromLTRB(20, 24, 20, MediaQuery.viewPaddingOf(context).bottom),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            instead == null
                ? tr('Откуда взять файл или ключ', 'Where the file or the key is')
                : tr('Перенести ${instead.title}', 'Move ${instead.title}'),
            style: Styles.sheet,
          ),
          if (instead != null) ...[const SizedBox(height: 6), Text(_whereFrom(instead), style: Styles.body(context))],
          const SizedBox(height: 14),
          Rows(
            note: tr(
              'Подойдёт файл .conf от WireGuard и AmneziaWG, ключ vless://, trojan://, vmess://, ss://, hysteria2:// или vpn:// и ссылка на подписку https://. Всё это останется только на этом устройстве.',
              'A .conf file of WireGuard or AmneziaWG, a vless://, trojan://, vmess://, ss://, hysteria2:// or vpn:// key, or the https:// link of a subscription. All of it stays on this device only.',
            ),
            [
              for (final (id, icon, text) in [
                if (!lacks.contains('files'))
                  ('file', Icons.insert_drive_file_outlined, tr('Выбрать файл', 'Choose a file')),
                ('text', Icons.content_paste_rounded, tr('Вставить текст', 'Paste the text')),
                if (hasCamera) ('code', Icons.qr_code_scanner_rounded, tr('Сканировать QR-код', 'Scan a QR code')),
              ])
                RowTile(text, leading: Icon(icon), onTap: () => Navigator.pop(context, id)),
            ],
          ),
        ],
      ),
    ),
  );
  if (how == null || !context.mounted) return;
  var name = '';
  String? text;
  switch (how) {
    case 'file':
      try {
        final file = await Native.openFile();
        text = file?.text;
        name = (file?.name ?? '').replaceFirst(RegExp(r'\.[^.]{1,5}$'), '');
      } on Exception {
        if (context.mounted) {
          say(context, tr('Файл не прочитан, попробуйте ещё раз', 'The file was not read, try again'));
        }
        return;
      }
    case 'text':
      text = await askText(
        context,
        title: tr('Файл, ключ или ссылка', 'A file, a key or a link'),
        action: tr('Дальше', 'Next'),
        hint: '[Interface]\nPrivateKey = …\n\n${tr('или', 'or')} vless://…, https://…',
        lines: 8,
        check: (text) async => (await Native.own(text)).error(language),
      );
    default:
      text = await Navigator.push<String>(
        context,
        MaterialPageRoute(
          builder: (_) => ScanScreen(
            read: ownKey,
            hint: tr(
              'Наведите камеру на QR-код с ключом, файлом WireGuard или ссылкой на подписку',
              'Point the camera at the QR code of a key, a WireGuard file or a subscription',
            ),
            wrong: tr(
              'Это другой код, в нём нет ни файла WireGuard, ни ключа, ни ссылки',
              'This is another code, it has no WireGuard file, no key and no link',
            ),
            instead: tr('Выберите файл или вставьте его текст.', 'Choose the file or paste its text.'),
          ),
        ),
      );
  }
  if (text != null && context.mounted) await takeOwn(context, text, name: name, instead: instead);
}

/// A text that may be a file, a key or the link of a subscription. Null for anything else.
String? ownKey(String text) => _known.hasMatch(text) ? text : null;

/// Shows what is in such a text, and adds it when the person agrees.
Future<void> takeOwn(BuildContext context, String text, {String name = '', OtherVpn? instead}) async {
  final model = context.model;
  final answer = await Native.own(text);
  if (!context.mounted) return;
  if (answer.error(language) case final error?) return notFitting(context, error);
  if (answer.link.isNotEmpty) return addSub(context, answer.link);
  if (answer.list case final list?) {
    await Navigator.push(context, MaterialPageRoute(builder: (_) => ListScreen(list)));
    return;
  }
  name = [
    name,
    answer.name,
    instead?.tunnel ?? '',
  ].firstWhere((n) => n.isNotEmpty && n.length <= longestName, orElse: () => '');
  final own = answer.own('');
  own.name = model.freeName(
    name.isNotEmpty
        ? name
        : own.isLink
        ? tr('Свой сервер', 'My server')
        : tr('Работа', 'Work'),
  );
  if (model.twin(own) case (:final hub, :final server)?) {
    final choose = await confirm(
      context,
      title: tr('Этот сервер у вас уже есть', 'You have this server already'),
      text: tr(
        'Это ${server.name} из «${hub.name}». Второй раз добавлять его не нужно, выберите его в списке городов.',
        'It is ${server.name} of ${hub.name}. There is no need to add it once more, choose it among the cities.',
      ),
      action: tr('Выбрать: ${server.name}', 'Choose ${server.name}'),
      danger: false,
    );
    if (choose) await model.choose(hub, server.id);
    return;
  }
  await Navigator.push(context, MaterialPageRoute(builder: (_) => NewOwnScreen(own, answer, instead: instead)));
}

Future<void> notFitting(BuildContext context, String why) => showDialog<void>(
  context: context,
  builder: (context) => AlertDialog(
    title: Text(tr('Не подходит', 'This does not fit'), style: Styles.sheet),
    content: Text(why, style: Styles.body(context)),
    actions: [TextButton(onPressed: () => Navigator.pop(context), child: Text(tr('Понятно', 'Got it')))],
  ),
);

/// Where the person finds the keys of another VPN. The app does not look into the stores of other programs.
String _whereFrom(OtherVpn o) => switch (o.program) {
  'AmneziaVPN' => tr(
    'Подойдёт ключ vpn:// или файл .conf, с которым вы настраивали AmneziaVPN. Если сервер ваш, новый ключ для AmneziaWG или XRay даст «Поделиться» в самой программе.',
    'The vpn:// key or the .conf file that you set AmneziaVPN up with. If the server is yours, "Share" in the program gives a new key for AmneziaWG or XRay.',
  ),
  'WireGuard' || 'AmneziaWG' => tr(
    'Подойдёт файл .conf, с которым вы его настраивали. Или нажмите в ${o.program} «Изменить» у туннеля, скопируйте весь текст и вставьте здесь.',
    'The .conf file that you set it up with. Or press Edit at the tunnel in ${o.program}, copy the whole text and paste it here.',
  ),
  _ => tr(
    'Подойдёт файл .conf, ключ или ссылка на подписку, с которыми вы его настраивали. Перенести можно WireGuard, AmneziaWG, Xray, Shadowsocks и Hysteria2.',
    'The .conf file, the key or the link of the subscription that you set it up with. WireGuard, AmneziaWG, Xray, Shadowsocks and Hysteria2 can be moved.',
  ),
};

const longestName = 40;
final _known = RegExp(r'\[interface\]|^\s*(vless|vpn|trojan|vmess|ss|hysteria2|hy2|https?)://', caseSensitive: false);

String? _wrongName(AppModel model, String name, {String? except}) => name.isEmpty || name.length > longestName
    ? tr('От 1 до 40 знаков', '1 to 40 characters')
    : model.own.any((o) => o.id != except && o.name.toLowerCase() == name.toLowerCase())
    ? tr('Такое название уже есть', 'There is such a name already')
    : null;

/// Turns a file on or off. When another one has the same networks, the person chooses between them.
Future<bool> turnOwn(BuildContext context, Own o, bool on) async {
  final model = context.model;
  if (!on) {
    await model.turnOwn(o.id, false);
    return true;
  }
  final rivals = (await model.obstacles(o)).clash;
  if (rivals.isNotEmpty) {
    if (!context.mounted || !await _instead(context, o, rivals)) return false;
  }
  await model.turnOwn(o.id, true, instead: rivals.map((r) => r.file));
  return true;
}

Future<bool> _instead(BuildContext context, Own o, List<({Own file, List<String> what})> rivals) {
  final names = rivals.map((r) => tr('«${r.file.name}»', r.file.name)).join(', '),
      what = rivals.expand((r) => r.what).toSet();
  final shown = [...what.take(3), if (what.length > 3) '…'].join(', ');
  return confirm(
    context,
    title: tr('Одни и те же сети', 'The same networks'),
    text: tr(
      '$shown уже идёт через $names. Работать может только одно подключение. Включить «${o.name}» вместо него?',
      '$shown already goes through $names. Only one connection can have it. Turn ${o.name} on instead?',
    ),
    action: tr('Включить «${o.name}»', 'Turn ${o.name} on'),
    danger: false,
  );
}

/// What the person sees before a file is added.
class NewOwnScreen extends StatefulWidget {
  const NewOwnScreen(this.own, this.answer, {super.key, this.instead});
  final Own own;
  final OwnAnswer answer;
  final OtherVpn? instead;

  @override
  State<NewOwnScreen> createState() => _NewOwnScreenState();
}

class _NewOwnScreenState extends State<NewOwnScreen> {
  late final _name = TextEditingController(text: widget.own.name);
  Obstacles? _obstacles;
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) async {
      final found = await context.model.obstacles(widget.own);
      if (mounted) setState(() => _obstacles = found);
    });
  }

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _add() async {
    final model = context.model, own = widget.own, name = _name.text.trim();
    final wrong = _wrongName(model, name);
    if (wrong != null) return setState(() => _error = wrong);
    setState(() => _busy = true);
    own.name = name;
    final rivals = (await model.obstacles(own)).clash;
    if (rivals.isNotEmpty) {
      if (!mounted) return;
      own.on = await _instead(context, own, rivals); // it is added all the same
    }
    await model.addOwn(own, instead: own.on ? rivals.map((r) => r.file) : const []);
    if (mounted) {
      unawaited(
        Navigator.pushReplacement(
          context,
          MaterialPageRoute(
            builder: (_) => OwnFileScreen(own.id, check: own.on, instead: widget.instead),
          ),
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final own = widget.own, answer = widget.answer;
    return Page2(
      title: tr('Новое подключение', 'A new connection'),
      bottom: BigButton(tr('Добавить', 'Add'), busy: _busy, onPressed: _add),
      children: [
        TextField(
          controller: _name,
          textCapitalization: TextCapitalization.sentences,
          onSubmitted: (_) => _add(),
          decoration: InputDecoration(labelText: tr('Название', 'Name'), errorText: _error),
        ),
        const SizedBox(height: 18),
        _Networks(own),
        if (_obstacles?.home case final home? when home.isNotEmpty) _HomeNote(home),
        if (answer.commands.isNotEmpty)
          _Note(
            tr(
              'Команды из файла (${answer.commands.join(', ')}) приложение не выполняет.',
              'The app does not run the commands of the file (${answer.commands.join(', ')}).',
            ),
          ),
        if (answer.unchecked)
          _Note(
            tr(
              'Ключ просит не проверять сертификат сервера. Приложение проверяет его всегда, иначе сервер можно подменить. Если подключение не заработает, попросите ключ с настоящим сертификатом.',
              'The key asks not to check the certificate of the server. The app always checks it, or somebody else could take the place of the server. If the connection does not work, ask for a key with a valid certificate.',
            ),
          ),
        if (answer.rest.isNotEmpty)
          _Note(
            tr(
              'Приложению не нужно и пропущено: ${answer.rest.join(', ')}.',
              'The app has no use for this and left it out: ${answer.rest.join(', ')}.',
            ),
          ),
      ],
    );
  }
}

class _Networks extends StatelessWidget {
  const _Networks(this.own);
  final Own own;

  @override
  Widget build(BuildContext context) => own.whole
      ? Rows(
          note: context.model.hubs.isEmpty
              ? null
              : tr('«Авто» этот город сам не выберет.', '"Automatic" does not choose this city by itself.'),
          [
            RowTile(
              tr('Весь интернет', 'The whole internet'),
              subtitle: tr('Появится в списке городов', 'It is among the cities'),
              onTap: context.model.ownFile(own.id) == null
                  ? null
                  : () => Navigator.push(context, MaterialPageRoute(builder: (_) => const ServersScreen())),
            ),
          ],
        )
      : Rows(
          title: tr('Что идёт через это подключение', 'What goes through this connection'),
          note: tr(
            'Остальное идёт как обычно. Если сервер молчит, эти адреса не откроются: по другому пути приложение их не пустит.',
            'The rest goes as usual. If the server is silent, these addresses do not open: the app does not lead them another way.',
          ),
          [RowTile(own.networks.take(12).join('\n') + (own.networks.length > 12 ? '\n…' : ''))],
        );
}

class _Note extends StatelessWidget {
  const _Note(this.text, {this.color});
  final String text;
  final Color? color;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(4, 0, 4, 14),
    child: Text(text, style: Styles.small(context).copyWith(color: color)),
  );
}

class _HomeNote extends StatelessWidget {
  const _HomeNote(this.networks);
  final List<String> networks;

  @override
  Widget build(BuildContext context) => _Note(
    onComputer
        ? tr(
            'В сети, где сейчас компьютер, есть те же адреса: ${networks.join(', ')}. Они откроются в ней, а не через это подключение.',
            'The network around the computer has the same addresses: ${networks.join(', ')}. They open there and not through this connection.',
          )
        : trDevice(
            'В сети Wi-Fi, где сейчас телефон, есть те же адреса: ${networks.join(', ')}. Пока подключение включено, принтер и другие устройства с ними не откроются.',
            'The Wi-Fi around the phone has the same addresses: ${networks.join(', ')}. While this connection is on, the printer and other devices there do not open.',
          ),
    color: context.c.warn,
  );
}

/// After something was added on a device without a hub: the switch is on the main screen.
Widget? toTheSwitch(BuildContext context) => context.model.hubs.isNotEmpty || !context.model.status.off
    ? null
    : BigButton(tr('Продолжить', 'Continue'), onPressed: () => Navigator.popUntil(context, (route) => route.isFirst));

/// One file: the switch, what goes through it, and the names inside.
class OwnFileScreen extends StatefulWidget {
  const OwnFileScreen(this.id, {super.key, this.check = false, this.instead});
  final String id;
  final bool check; // at once

  /// The VPN of another program that this one replaces. It is no longer needed when this one works.
  final OtherVpn? instead;

  @override
  State<OwnFileScreen> createState() => _OwnFileScreenState();
}

class _OwnFileScreenState extends State<OwnFileScreen> {
  bool? _answers;
  bool _checking = false;
  List<String> _home = const [];

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) async {
      final own = context.model.ownFile(widget.id);
      if (own == null) return;
      if (widget.check) unawaited(_check());
      final found = await context.model.obstacles(own);
      if (mounted) setState(() => _home = found.home);
    });
  }

  Future<void> _check() async {
    final own = context.model.ownFile(widget.id);
    if (own == null || _checking) return;
    setState(() => _checking = true);
    final result = await Native.ownProbe(own);
    if (!mounted) return;
    setState(() {
      _checking = false;
      _answers = result.containsKey('ms');
    });
  }

  Future<void> _name(Own own) async {
    final model = context.model;
    final text = await askText(
      context,
      title: tr('Название', 'Name'),
      action: tr('Сохранить', 'Save'),
      value: own.name,
      check: (text) async => _wrongName(model, text, except: own.id),
    );
    if (text != null) await model.renameOwn(own.id, text);
  }

  Future<void> _addNames(Own own) async {
    final model = context.model;
    Future<Set<String>> clean(String text) async => {
      for (final one in text.split(RegExp(r'[\s,;]+')))
        if (one.isNotEmpty) ?await Native.ownName(one),
    };
    final text = await askText(
      context,
      title: tr('Имена внутри', 'Names inside'),
      action: tr('Добавить', 'Add'),
      hint: 'cluster.local',
      help: tr(
        'Имя вместе со всем, что в нём: cluster.local — это и node1.cluster.local. Можно несколько, по одному в строке',
        'A name with everything in it: cluster.local is also node1.cluster.local. Several are fine, one on a line',
      ),
      lines: 4,
      check: (text) async =>
          (await clean(text)).isEmpty ? tr('Здесь нет имени сети', 'There is no name of a network here') : null,
    );
    if (text != null) await model.nameInOwn(own.id, await clean(text));
  }

  Future<void> _remove(Own own) async {
    final model = context.model;
    final sure = await confirm(
      context,
      title: tr('Удалить «${own.name}»?', 'Remove ${own.name}?'),
      text: tr(
        'Ключи сотрутся с этого устройства. Чтобы вернуть подключение, понадобится сам ${own.isLink ? 'ключ' : 'файл'}.${model.leadsWays(own) ? ' Сайты, которым вы дали этот путь, закроются.' : ''}',
        'The keys are erased from this device. To get the connection back you need the ${own.isLink ? 'key' : 'file'} itself.${model.leadsWays(own) ? ' The sites that go this way will be closed.' : ''}',
      ),
      action: tr('Удалить', 'Remove'),
    );
    if (!sure || !mounted) return;
    Navigator.pop(context);
    await model.removeOwn(own.id);
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, own = model.ownFile(widget.id);
    if (own == null) return const Scaffold();
    final silent = _answers == null ? model.ownSilent(own) : !_answers!;
    final old = model.status.others.where((o) => o.id == widget.instead?.id).firstOrNull;
    final less = model.hubs.isEmpty && model.active == null && own.on; // it is on, and the VPN still has no server
    return Page2(
      title: own.name,
      intro: less ? nothingYet(model) : null,
      bottom: less
          ? BigButton(addServerText, onPressed: () => addOwn(context))
          : widget.check
          ? toTheSwitch(context)
          : null,
      children: [
        Rows([
          SwitchTile(
            tr('Включено', 'On'),
            subtitle: own.on && !own.whole && model.status.off
                ? tr('Заработает вместе с VPN', 'It works together with the VPN')
                : null,
            on: own.on,
            onChanged: (on) => turnOwn(context, own, on),
          ),
          RowTile(
            tr('Проверить сервер', 'Check the server'),
            subtitle: _checking
                ? tr('Ждём ответа…', 'Waiting for the answer…')
                : silent && own.isLink
                ? tr(
                    'Не отвечает. Проверьте, что ключ ещё действует, или попробуйте в другой сети',
                    'No answer. Check that the key is still valid, or try in another network',
                  )
                : silent
                ? tr(
                    'Не отвечает. Возможно, этот же файл включён в другой программе или на другом устройстве',
                    'No answer. The same file may be on in another program or on another device',
                  )
                : _answers == true || model.status.own(own.id) == 'ok'
                ? tr('Отвечает', 'It answers')
                : null,
            subtitleColor: silent && !_checking ? context.c.warn : null,
            onTap: _check,
            trailing: _checking
                ? const SizedBox.square(dimension: 22, child: CircularProgressIndicator(strokeWidth: 2.5))
                : !silent && _answers == true
                ? Icon(Icons.check_circle_rounded, color: context.c.ok)
                : null,
          ),
        ]),
        if (old != null && _answers == true)
          Rows(
            note: tr(
              'Подключение переехало и отвечает. Старое больше не нужно, а два сразу мешают друг другу.',
              'The connection has moved and answers. The old one is no longer needed, and two at once disturb each other.',
            ),
            [
              RowTile(
                tr('Выключить ${old.title}', 'Turn ${old.title} off'),
                onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => OthersScreen(turnOff: old))),
              ),
            ],
          ),
        _Networks(own),
        if (_home.isNotEmpty) _HomeNote(_home),
        if (!own.whole || own.names.isNotEmpty || own.dns.isNotEmpty)
          Rows(
            title: tr('Имена внутри', 'Names inside'),
            note: own.dns.isEmpty
                ? tr(
                    'В файле нет своего DNS-сервера, поэтому имена узнаёт обычный. Добавьте сюда имя, которое ведёт в эти сети.',
                    'The file has no DNS server of its own, so the usual one is asked. Add a name here that leads into these networks.',
                  )
                : tr(
                    'Их знает только DNS-сервер из файла, ${own.dns.join(', ')}. О других сайтах он не узнает. Имя пишите целиком: node1.cluster.local.',
                    'Only the DNS server of the file, ${own.dns.join(', ')}, knows them. It does not hear about other sites. Write a name in full: node1.cluster.local.',
                  ),
            [
              RowTile(
                tr('Добавить', 'Add'),
                leading: const Icon(Icons.add_rounded),
                onTap: () => _addNames(own),
                trailing: const SizedBox.shrink(),
              ),
              for (final name in own.names)
                RemoveTile(name, onRemove: () => model.nameInOwn(own.id, [name], remove: true)),
            ],
          ),
        Rows([
          RowTile(tr('Переименовать', 'Rename'), onTap: () => _name(own)),
          RowTile(tr('Удалить', 'Remove'), color: context.c.danger, onTap: () => _remove(own)),
        ]),
      ],
    );
  }
}
