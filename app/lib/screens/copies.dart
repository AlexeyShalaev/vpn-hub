import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../copies.dart';
import '../home_hub.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../pairing.dart';
import '../setup.dart';
import '../ui.dart';
import '../words.dart';
import 'connect.dart';
import 'home_hub.dart';
import 'setup.dart';

String get copiesText => tr('Перенос и копия', 'Move and copy');

void _open(BuildContext context, Widget screen) =>
    Navigator.push(context, MaterialPageRoute<void>(builder: (_) => screen));

/// The hubs on servers that this person looks after.
List<Hub> _managed(AppModel model) => [
  for (final hub in model.hubs)
    if (!hub.atHome && model.profile(hub)?.manage != null) hub,
];

/// Only a computer keeps copies and hubs, and only for somebody who has one.
bool canMove(AppModel model) => onComputer && (model.home.there || _managed(model).isNotEmpty);

/// Null is good: the sheet closes.
Future<String?> _tried(Future<void> Function() work) async {
  try {
    await work();
    return null;
  } on ApiError catch (e) {
    return e.message;
  }
}

Future<String?> _askPassword(BuildContext context, String action, [Future<void> Function(String)? work]) => askText(
  context,
  title: tr('Ваш пароль от панели', 'Your password of the panel'),
  action: action,
  secret: true,
  check: work == null ? null : (typed) => _tried(() => work(typed)),
);

class CopiesScreen extends StatefulWidget {
  const CopiesScreen({super.key});

  @override
  State<CopiesScreen> createState() => _CopiesScreenState();
}

class _CopiesScreenState extends State<CopiesScreen> {
  String _busy = ''; // the id of a hub
  bool _asked = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!_asked) context.model.moves.list();
    _asked = true;
  }

  Future<void> _do(Hub hub, Future<void> Function() work, [String? told]) async {
    if (_busy.isNotEmpty) return;
    setState(() => _busy = hub.id);
    final wrong = await _tried(work);
    if (!mounted) return;
    setState(() => _busy = '');
    if (wrong ?? told case final text?) say(context, text);
  }

  Future<void> _keep(Hub hub, bool on) async {
    final moves = context.model.moves;
    if (!on) return _do(hub, () => moves.forbid(hub));
    await _askPassword(context, tr('Включить', 'Turn on'), (password) => moves.allow(hub, password));
  }

  Future<void> _back(HomePlace place) async {
    final model = context.model, host = hostOf(place.from);
    final sure = await confirm(
      context,
      title: tr('Вернуть хаб на $host?', 'Move the hub back to $host?'),
      text: tr(
        'Здесь он выключится, а его панель на сервере снова заработает, со всем, что изменилось.',
        'It turns off here, and its panel on the server works again, with everything that has changed.',
      ),
      action: tr('Вернуть', 'Move back'),
      danger: false,
    );
    if (!sure || !mounted) return;
    final password = await _askPassword(context, tr('Вернуть', 'Move back'));
    if (password == null || !mounted) return;
    _open(
      context,
      _WorkScreen(
        work: ({sure = false}) => model.moves.back(password),
        done: tr('Хаб вернулся на сервер', 'The hub is back on the server'),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, home = model.home, moves = model.moves, managed = _managed(model);
    final several = managed.length > 1, there = managed.where((hub) => model.profile(hub)!.manage!.moved.isEmpty);
    final place = home.place, came = place?.from ?? '';
    return Page2(
      title: copiesText,
      children: [
        if (place?.halfway == true || moves.running)
          HalfwayRows(home)
        else ...[
          if (managed.isNotEmpty)
            Rows(
              note: moves.files.isEmpty
                  ? null
                  : tr(
                      'Копии лежат в папке ${moves.folder}. Открывает их только ключ восстановления хаба.',
                      'The copies are in the folder ${moves.folder}. Only the recovery key of the hub opens them.',
                    ),
              [
                for (final hub in managed) ...[
                  SwitchTile(
                    several
                        ? tr('Хранить копию: ${hub.name}', 'Keep a copy: ${hub.name}')
                        : tr('Хранить копию хаба здесь', 'Keep a copy of the hub here'),
                    subtitle: _kept(moves.kept[hub.id]),
                    leading: _busy == hub.id
                        ? const SizedBox.square(
                            dimension: 24,
                            child: Padding(
                              padding: EdgeInsets.all(2),
                              child: CircularProgressIndicator(strokeWidth: 2.5),
                            ),
                          )
                        : const Icon(Icons.copy_all_rounded),
                    on: moves.kept.containsKey(hub.id),
                    onChanged: (on) => _keep(hub, on),
                  ),
                  if (moves.kept.containsKey(hub.id))
                    RowTile(
                      several
                          ? tr('Сохранить сейчас: ${hub.name}', 'Save one now: ${hub.name}')
                          : tr('Сохранить копию сейчас', 'Save a copy now'),
                      onTap: () => _do(hub, () => moves.take(hub), tr('Копия сохранена', 'The copy is saved')),
                    ),
                ],
              ],
            ),
          if (there.isNotEmpty || home.ready)
            Rows(
              title: tr('Переехать', 'Move'),
              note: tr(
                'Люди, ключи и серверы переезжают целиком, выданные ключи работают дальше. Но с компьютера новые серверы сами к близким не приходят: ключ придётся передать.',
                'People, keys and servers move as a whole, and the keys you have given go on working. But from a computer new servers do not reach your family by themselves: you hand over a key.',
              ),
              [
                for (final hub in there)
                  RowTile(
                    several
                        ? tr('${hub.name}: на этот компьютер', '${hub.name}: to this computer')
                        : tr('С сервера на этот компьютер', 'From the server to this computer'),
                    subtitle: tr(
                      'Панель на сервере выключится, VPN продолжит работать',
                      'The panel on the server turns off, the VPN goes on working',
                    ),
                    leading: const Icon(Icons.computer_rounded),
                    onTap: () => _open(context, HereScreen(hub)),
                  ),
                if (home.ready && came.isNotEmpty)
                  RowTile(
                    tr('Вернуть на сервер', 'Back to the server'),
                    subtitle: tr(
                      'Туда, откуда хаб переехал: ${hostOf(came)}',
                      'To where the hub came from: ${hostOf(came)}',
                    ),
                    leading: const Icon(Icons.undo_rounded),
                    onTap: () => _back(place!),
                  ),
                if (home.ready)
                  RowTile(
                    came.isEmpty
                        ? tr('С компьютера на сервер', 'From the computer to a server')
                        : tr('На другой сервер', 'To another server'),
                    subtitle: tr(
                      'Поставим хаб и перенесём всё в него',
                      'We set a hub up there and move everything into it',
                    ),
                    leading: const Icon(Icons.public_rounded),
                    onTap: () => _open(context, const ServerScreen(purpose: Purpose.move)),
                  ),
              ],
            ),
          Rows(title: tr('Если сервер с хабом пропал', 'If the server with the hub is lost'), const [RestoreTile()]),
        ],
      ],
    );
  }

  static String _kept(KeptHub? one) => switch (one) {
    null => tr(
      'Каждый день, последние 14 копий. Пригодится, если сервер пропадёт',
      'Every day, the last 14 copies. For the day the server is lost',
    ),
    KeptHub(:final trouble?) => '${trouble.title}. ${trouble.text}',
    KeptHub(:final at?) => tr(
      'Каждый день, последние 14 копий. Сейчас: ${whenText(at)}',
      'Every day, the last 14 copies. The latest: ${whenText(at)}',
    ),
    _ => tr('Каждый день, последние 14 копий', 'Every day, the last 14 copies'),
  };
}

/// Leads to a hub from a copy, also on a computer that has never seen that hub.
class RestoreTile extends StatelessWidget {
  const RestoreTile({super.key});

  @override
  Widget build(BuildContext context) => RowTile(
    tr('Поднять из копии', 'Bring it back from a copy'),
    subtitle: tr('На этом компьютере или на новом сервере', 'On this computer or on a new server'),
    leading: const Icon(Icons.settings_backup_restore_rounded),
    onTap: () => _open(context, const CopyScreen()),
  );
}

/// A move that has not come to its end.
class HalfwayRows extends StatefulWidget {
  const HalfwayRows(this.home, {super.key});
  final HomeHub home;

  @override
  State<HalfwayRows> createState() => _HalfwayRowsState();
}

class _HalfwayRowsState extends State<HalfwayRows> {
  bool _busy = false;

  Future<void> _stay() async {
    final model = context.model, setup = model.setup, host = model.home.place?.host ?? '';
    final elsewhere = host.isNotEmpty && model.home.place?.back == false;
    final known = elsewhere && setup.host == host && (setup.password.isNotEmpty || setup.key.isNotEmpty);
    final sure = await confirm(
      context,
      title: tr('Отменить переезд?', 'Call the move off?'),
      text: elsewhere && !known
          ? tr(
              'Приложение не помнит доступ к серверу $host и не проверит, не работает ли хаб уже там. Двум хабам нельзя управлять одними серверами. Не уверены? Нажмите «Продолжить переезд» и введите доступ.',
              'The app does not remember the access to the server $host and cannot check whether the hub works there already. Two hubs must not manage the same servers. Not sure? Press “Go on with the move” and enter the access.',
            )
          : tr('Хаб продолжит работать там, где был.', 'The hub goes on working where it was.'),
      action: tr('Отменить переезд', 'Call it off'),
    );
    if (!sure || !mounted) return;
    setState(() => _busy = true);
    String? wrong;
    try {
      await model.moves.stay(access: known ? setup.access : null, sure: elsewhere && !known);
    } on Troubled catch (e) {
      wrong = e.message;
      if (mounted && !_known.contains(e.trouble.id) && await _anyway(wrong)) {
        wrong = await _tried(() => model.moves.stay(sure: true));
      }
    } on ApiError catch (e) {
      wrong = e.message;
    }
    if (wrong == null && elsewhere) setup.close();
    if (!mounted) return;
    setState(() => _busy = false);
    if (wrong != null) say(context, wrong);
  }

  /// With one of these it is clear where the hub is, and the person cannot know better.
  static const _known = {'leaving', 'elsewhere', 'moved_already', 'place'};

  /// The server that nobody reaches may be gone for good.
  Future<bool> _anyway(String wrong) async {
    final comes = widget.home.place?.comes == true;
    return confirm(
      context,
      title: tr('Отменить всё равно?', 'Call it off anyway?'),
      text: comes
          ? tr(
              '$wrong\n\nХаб на сервере может остаться выключенным. Включить его можно в его панели.',
              '$wrong\n\nThe hub on the server may stay off. You can turn it on in its panel.',
            )
          : tr(
              '$wrong\n\nОтменяйте, только если сервера больше нет или хаб на нём выключен: два хаба с одними серверами стирают ключи друг друга.',
              '$wrong\n\nDo it only when that server is gone or its hub is off: two hubs with the same servers erase the keys of each other.',
            ),
      action: tr('Всё равно отменить', 'Call it off anyway'),
    );
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, place = widget.home.place, host = place?.host ?? '';
    if (model.moves.running) {
      return model.moves.steps.isEmpty
          ? const Padding(
              padding: EdgeInsets.all(40),
              child: Center(child: CircularProgressIndicator()),
            )
          : StepRows(model.moves.steps, going: true);
    }
    return Rows([
      RowTile(
        host.isEmpty
            ? tr('Переезд прервался', 'The move was cut off')
            : tr('Хаб переезжает на $host', 'The hub is moving to $host'),
        subtitle: tr('VPN у всех работает', 'The VPN works for everybody'),
        leading: const Icon(Icons.move_up_rounded),
      ),
      if (host.isNotEmpty && place?.back == false)
        RowTile(
          tr('Продолжить переезд', 'Go on with the move'),
          onTap: () => _open(context, const SetupScreen(purpose: Purpose.move)),
        ),
      RowTile(
        tr('Отменить переезд', 'Call the move off'),
        trailing: _busy
            ? const SizedBox.square(dimension: 20, child: CircularProgressIndicator(strokeWidth: 2.5))
            : null,
        onTap: _busy ? null : _stay,
      ),
    ]);
  }
}

/// Starts [begin], which brings a hub to this computer. The hub that is here is given up only with a word of the person.
Future<void> _bring(BuildContext context, Future<void> Function({bool sure}) begin) async {
  await Navigator.push(
    context,
    MaterialPageRoute<void>(
      builder: (_) =>
          _WorkScreen(work: begin, done: tr('Хаб теперь на этом компьютере', 'The hub is on this computer now')),
    ),
  );
}

/// From a server to this computer.
class HereScreen extends StatefulWidget {
  const HereScreen(this.hub, {super.key});
  final Hub hub;

  @override
  State<HereScreen> createState() => _HereScreenState();
}

class _HereScreenState extends State<HereScreen> {
  final _password = TextEditingController(), _key = TextEditingController();
  String? _wrong;

  @override
  void dispose() {
    _password.dispose();
    _key.dispose();
    super.dispose();
  }

  void _go() {
    if (_password.text.isEmpty || _key.text.trim().isEmpty) {
      return setState(() => _wrong = tr('Нужны и пароль, и ключ', 'Both the password and the key are needed'));
    }
    setState(() => _wrong = null);
    final moves = context.model.moves;
    _bring(
      context,
      ({sure = false}) => moves.here(hub: widget.hub, password: _password.text, key: _key.text.trim(), sure: sure),
    );
  }

  @override
  Widget build(BuildContext context) => Page2(
    title: tr('Переезд на этот компьютер', 'The move to this computer'),
    intro: tr(
      'Хаб «${widget.hub.name}» перестанет открываться на сервере и заработает здесь. Вернуть его можно в любой момент.',
      'The hub “${widget.hub.name}” no longer opens on the server and works here instead. You can move it back at any time.',
    ),
    bottom: BigButton(tr('Перенести', 'Move'), onPressed: _go),
    children: [
      PasswordField(_password, tr('Ваш пароль от панели', 'Your password of the panel'), onDone: _go),
      const SizedBox(height: 12),
      PasswordField(_key, tr('Ключ восстановления', 'The recovery key'), onDone: _go),
      if (_wrong != null) ErrorText(_wrong!),
      const SizedBox(height: 18),
      Rows([
        RowTile(
          tr('Где взять ключ', 'Where the key is'),
          subtitle: tr(
            'Его показали в конце установки хаба. Не сохранили? На сервере он в файле .env в папке хаба, строка VPNHUB_MASTER_KEY',
            'The end of the installation has shown it. Not kept? On the server it is in the file .env in the folder of the hub, the line VPNHUB_MASTER_KEY',
          ),
          leading: const Icon(Icons.key_rounded),
        ),
      ]),
    ],
  );
}

/// How far it is, and what went wrong.
class _WorkScreen extends StatefulWidget {
  const _WorkScreen({required this.work, required this.done});
  final Future<void> Function({bool sure}) work;
  final String done;

  @override
  State<_WorkScreen> createState() => _WorkScreenState();
}

class _WorkScreenState extends State<_WorkScreen> {
  String? _wrong;
  List<SetupStep> _last = const [];

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _start());
  }

  Future<void> _start({bool sure = false}) async {
    final model = context.model;
    try {
      await widget.work(sure: sure);
      if (!mounted) return;
      say(context, widget.done);
      Navigator.popUntil(context, (route) => route.isFirst);
      if (model.home.ready) _open(context, const MyVpnScreen());
    } on Troubled catch (e) {
      if (!mounted) return;
      if (e.trouble.id != 'taken' || sure) return _stop(model, e.message);
      final agreed = await confirm(
        context,
        title: tr('Заменить хаб на этом компьютере?', 'Replace the hub on this computer?'),
        text: tr(
          'Здесь уже есть хаб с серверами. Новый займёт его место, а доступы и ключи прежнего сотрутся.',
          'There is a hub with servers here already. The new one takes its place, and the access and the keys of the old one are erased.',
        ),
        action: tr('Заменить', 'Replace'),
      );
      if (!mounted) return;
      agreed ? await _start(sure: true) : Navigator.pop(context);
    } on ApiError catch (e) {
      if (mounted) _stop(model, e.message);
    }
  }

  void _stop(AppModel model, String wrong) => setState(() {
    _wrong = wrong;
    _last = model.moves.steps;
  });

  @override
  Widget build(BuildContext context) {
    final steps = _wrong == null ? context.model.moves.steps : _last;
    return PopScope(
      canPop: _wrong != null,
      child: Page2(
        title: _wrong == null ? tr('Переносим хаб', 'Moving the hub') : tr('Не получилось', 'It did not work'),
        intro: _wrong == null
            ? tr(
                'Это несколько минут. Не выходите из приложения и не выключайте компьютер.',
                'It takes a few minutes. Do not quit the app or turn the computer off.',
              )
            : context.model.home.place?.halfway == true
            ? tr(
                'Переезд прервался на полпути, а VPN у всех работает. Отменить переезд можно на прошлом экране.',
                'The move was cut off halfway, and the VPN works for everybody. You can call it off on the last screen.',
              )
            : tr('Хаб работает там, где был.', 'The hub works where it was.'),
        bottom: _wrong == null
            ? null
            : BigButton(tr('Назад', 'Back'), quiet: true, onPressed: () => Navigator.pop(context)),
        children: [
          if (steps.isNotEmpty)
            StepRows(steps, going: _wrong == null)
          else if (_wrong == null)
            const Padding(
              padding: EdgeInsets.all(40),
              child: Center(child: CircularProgressIndicator()),
            ),
          if (_wrong != null) ErrorText(_wrong!),
        ],
      ),
    );
  }
}

/// Which copy, and where the hub will live.
class CopyScreen extends StatefulWidget {
  const CopyScreen({super.key});

  @override
  State<CopyScreen> createState() => _CopyScreenState();
}

class _CopyScreenState extends State<CopyScreen> {
  static const _few = 5;
  bool _asked = false, _all = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!_asked) context.model.moves.list();
    _asked = true;
  }

  Future<void> _take(String path, String name) async {
    final moves = context.model.moves;
    var sent = '';
    final key = await askText(
      context,
      title: tr('Ключ восстановления', 'The recovery key'),
      action: tr('Дальше', 'Next'),
      secret: true,
      help: tr(
        'Его показали в конце установки хаба: длинная строка из букв и цифр.',
        'The end of the installation of the hub has shown it: a long line of letters and digits.',
      ),
      check: (typed) => _tried(() async => sent = await moves.open(path, typed)),
    );
    if (key != null && mounted) _open(context, _WhereScreen({'copy': path, 'key': key.trim(), 'sent': sent}, name));
  }

  Future<void> _other() async {
    final path = await Native.chooseFile();
    if (path != null && mounted) await _take(path, path.split(RegExp(r'[/\\]')).last);
  }

  @override
  Widget build(BuildContext context) {
    final files = context.model.moves.files;
    return Page2(
      title: tr('Из какой копии?', 'From which copy?'),
      intro: tr(
        'В копии люди, серверы и ключи. Всё, что изменилось после неё, придётся повторить.',
        'A copy has the people, the servers and the keys. What has changed after it has to be done again.',
      ),
      children: [
        if (files.isNotEmpty)
          Rows(title: tr('На этом компьютере', 'On this computer'), [
            for (final one in _all ? files : files.take(_few))
              RowTile(
                whenText(one.at),
                subtitle: one.hub.replaceAll('_', ':'),
                leading: const Icon(Icons.copy_all_rounded),
                onTap: () => _take(one.path, whenText(one.at)),
              ),
            if (!_all && files.length > _few)
              RowTile(
                tr('Показать все', 'Show all'),
                value: '${files.length}',
                onTap: () => setState(() => _all = true),
              ),
          ]),
        Rows([
          RowTile(
            tr('Выбрать файл', 'Choose a file'),
            subtitle: tr('С окончанием .vhb, такие делает и панель', 'It ends with .vhb, the panel makes them too'),
            leading: const Icon(Icons.folder_open_rounded),
            onTap: _other,
          ),
        ]),
      ],
    );
  }
}

class _WhereScreen extends StatelessWidget {
  const _WhereScreen(this.copy, this.name);
  final Map<String, String> copy;
  final String name;

  @override
  Widget build(BuildContext context) {
    final moves = context.model.moves;
    return Page2(
      title: tr('Где поднять хаб?', 'Where will the hub be?'),
      intro: tr('Копия: $name', 'The copy: $name'),
      children: [
        Rows(
          note: tr(
            'Прежний хаб должен быть выключен насовсем: два хаба с одними серверами стирают ключи друг друга.',
            'The old hub has to be gone for good: two hubs with the same servers erase the keys of each other.',
          ),
          [
            RowTile(
              tr('На этом компьютере', 'On this computer'),
              subtitle: tr('Работает, пока открыто приложение', 'It works while the app is open'),
              leading: const Icon(Icons.computer_rounded),
              onTap: () =>
                  _bring(context, ({sure = false}) => moves.here(copy: copy['copy']!, key: copy['key']!, sure: sure)),
            ),
            RowTile(
              tr('На новом сервере', 'On a new server'),
              subtitle: tr('Панель открывается с любого устройства', 'The panel opens on any device'),
              leading: const Icon(Icons.public_rounded),
              onTap: () => _open(context, ServerScreen(purpose: Purpose.copy, copy: copy)),
            ),
          ],
        ),
      ],
    );
  }
}
