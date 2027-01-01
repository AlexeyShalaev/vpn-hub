import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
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
import 'copies.dart';
import 'menu.dart';
import 'setup.dart';
import 'tv.dart';

String get myVpnText => tr('Мой VPN', 'My VPN');

void _open(BuildContext context, Widget screen) => Navigator.push(context, pageOf<void>(screen));

/// Carries out something of the hub and says what went wrong. True when nothing did.
Future<bool> _try(BuildContext context, Future<void> Function() work) async {
  try {
    await work();
    return true;
  } on ApiError catch (e) {
    if (context.mounted) say(context, e.message);
  } on PlatformException {
    final text = tr('Браузер не открылся. Попробуйте ещё раз.', 'The browser did not open. Try again.');
    if (context.mounted) say(context, text);
  }
  return false;
}

Future<void> _copy(BuildContext context, String text, [String? told]) async {
  await Clipboard.setData(ClipboardData(text: text));
  if (context.mounted) say(context, told ?? tr('Скопировано', 'Copied'));
}

/// Where the settings and the keys live: on a server or here. Only a computer can keep a hub.
class ManageWhereScreen extends StatelessWidget {
  const ManageWhereScreen({super.key});

  Future<void> _here(BuildContext context) async {
    final home = context.model.home;
    if (!home.there && !await _try(context, home.run)) return;
    if (context.mounted) {
      await Navigator.pushReplacement(context, pageOf<void>(const MyVpnScreen()));
    }
  }

  @override
  Widget build(BuildContext context) => Page2(
    title: tr('Откуда управлять?', 'Where to manage it from?'),
    intro: tr(
      'Сам VPN в обоих случаях работает на вашем сервере. Разница в том, где живут настройки и ключи людей.',
      'The VPN itself works on your server either way. The difference is where the settings and the keys live.',
    ),
    children: [
      Rows([
        RowTile(
          tr('На сервере', 'On the server'),
          subtitle: tr(
            'Проще для семьи. Панель открывается с любого устройства, лимиты, новые ключи и слежение работают всегда',
            'Simpler for a family. The panel opens on any device; limits, new keys and monitoring always work',
          ),
          leading: const Icon(Icons.public_rounded),
          onTap: () => _open(context, const ServerScreen()),
        ),
      ]),
      Rows([
        RowTile(
          tr('На этом компьютере', 'On this computer'),
          subtitle: tr(
            'Ничего лишнего в интернете: всё хранится здесь. Пока компьютер выключен, VPN работает, но новые ключи и лимиты ждут',
            'Nothing extra on the internet: everything is kept here. While the computer is off the VPN works, but new keys and limits wait',
          ),
          leading: const Icon(Icons.computer_rounded),
          onTap: () => _here(context),
        ),
      ]),
      Rows(title: tr('Хаб уже был', 'There was a hub before'), const [RestoreTile()]),
    ],
  );
}

/// Leads to the hub on this computer from the first screen and from the settings.
class MyVpnTile extends StatelessWidget {
  const MyVpnTile({super.key});

  @override
  Widget build(BuildContext context) => RowTile(
    myVpnText,
    subtitle: tr('Серверы и ключи на этом компьютере', 'Servers and keys on this computer'),
    leading: const Icon(Icons.computer_rounded),
    onTap: () => _open(context, const MyVpnScreen()),
  );
}

class MyVpnScreen extends StatefulWidget {
  const MyVpnScreen({super.key});

  @override
  State<MyVpnScreen> createState() => _MyVpnScreenState();
}

class _MyVpnScreenState extends State<MyVpnScreen> {
  bool _loading = false, _busy = false;
  String? _error;
  late final Timer _again = Timer.periodic(const Duration(seconds: 15), (_) {
    // the panel is open next to this window, and something changes there
    final home = context.model.home;
    if (home.ready && home.listed && ModalRoute.of(context)?.isCurrent == true) home.list().ignore();
  });

  @override
  void dispose() {
    _again.cancel();
    super.dispose();
  }

  /// The lists are asked for when the hub is ready, also when it becomes so while the person looks.
  Future<void> _load(HomeHub home) async {
    _loading = true;
    try {
      await home.list();
      _error = null;
    } on ApiError catch (e) {
      _error = e.message;
    }
    if (mounted) setState(() {});
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final home = context.model.home;
    _again.isActive;
    if (home.ready && !_loading) _load(home);
    if (!home.ready) _loading = false;
  }

  Future<void> _do(Future<void> Function() work) async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      await _try(context, work);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, home = model.home, place = home.place;
    if (place?.halfway == true || model.moves.running) {
      return Page2(title: myVpnText, children: [HalfwayRows(home)]);
    }
    if (place != null && place.to.isNotEmpty) return _moved(context, home, place.to);
    return Page2(
      title: myVpnText,
      intro: tr('Управление на этом компьютере', 'Managed on this computer'),
      columns: true,
      onRefresh: home.ready ? () => _load(home) : null,
      bottom: home.starting || home.ready
          ? null
          : BigButton(
              switch (home) {
                HomeHub(there: false) => tr('Создать', 'Make it'),
                HomeHub(stage: 'trouble') => tr('Попробовать ещё раз', 'Try again'),
                _ => tr('Включить', 'Turn on'),
              },
              busy: _busy,
              onPressed: () => _do(home.run),
            ),
      children: [
        if (home.trouble case final trouble?)
          Padding(
            padding: const EdgeInsets.only(bottom: 18),
            child: ErrorText(
              [
                '${trouble.title}. ${trouble.text}',
                if (trouble.said.isNotEmpty && home.stage == 'trouble') trouble.said,
              ].join('\n'),
            ),
          ),
        if (home.starting)
          _progress(context, home)
        else if (home.ready)
          ..._lists(context, model)
        else if (home.stage == 'off')
          Rows([
            RowTile(
              tr('Хаб выключен', 'The hub is off'),
              subtitle: tr(
                'VPN у всех работает. Чтобы выдать ключ или что-то поменять, включите его',
                'The VPN works for everybody. To give a key or to change something, turn it on',
              ),
              leading: const Icon(Icons.power_settings_new_rounded),
            ),
          ]),
        if (home.there && !home.starting) _rest(context, home),
      ],
    );
  }

  /// It works on a server now, and here is what it was before.
  Widget _moved(BuildContext context, HomeHub home, String to) => Page2(
    title: myVpnText,
    children: [
      Rows([
        RowTile(
          tr('Хаб переехал', 'The hub has moved'),
          subtitle: tr('Теперь он на сервере: ${hostOf(to)}', 'It is on a server now: ${hostOf(to)}'),
          leading: const Icon(Icons.public_rounded),
          onTap: () => _do(() => Native.openUrl(to)),
        ),
        if (home.hub == null && context.model.hubs.any((h) => h.url == to && context.model.profile(h)?.manage != null))
          RowTile(
            tr('Вернуть на этот компьютер', 'Move it back to this computer'),
            leading: const Icon(Icons.undo_rounded),
            onTap: () => _open(context, HereScreen(context.model.hubs.firstWhere((h) => h.url == to))),
          ),
      ]),
      Rows(title: tr('Если сервера больше нет', 'If the server is gone'), [
        RowTile(
          tr('Включить хаб здесь', 'Turn the hub on here'),
          subtitle: tr('Таким, каким он был перед переездом', 'As it was before the move'),
          leading: const Icon(Icons.power_settings_new_rounded),
          onTap: () async {
            final sure = await confirm(
              context,
              title: tr('Хаба на сервере точно нет?', 'Is the hub on the server gone for good?'),
              text: tr(
                'Если он ещё работает, два хаба станут управлять одними серверами и стирать ключи друг друга.',
                'If it still works, two hubs will manage the same servers and erase the keys of each other.',
              ),
              action: tr('Включить здесь', 'Turn on here'),
            );
            if (sure) await _do(() => home.run('start', true));
          },
        ),
        RowTile(
          tr('Удалить старые данные', 'Delete the old data'),
          color: context.c.danger,
          leading: Icon(Icons.delete_outline_rounded, color: context.c.danger),
          onTap: () async {
            final sure = await confirm(
              context,
              title: tr('Удалить то, что осталось здесь?', 'Delete what is left here?'),
              text: tr('Хаб на сервере продолжит работать.', 'The hub on the server goes on working.'),
              action: tr('Удалить', 'Delete'),
            );
            if (!sure) return;
            await _do(home.remove);
            if (context.mounted && !home.there) Navigator.popUntil(context, (route) => route.isFirst);
          },
        ),
      ]),
    ],
  );

  Widget _progress(BuildContext context, HomeHub home) => Rows(
    note: home.version.isEmpty
        ? tr(
            'Скачается около 60 МБ, один раз. Окно можно закрыть, приложение продолжит работу.',
            'About 60 MB are downloaded, once. You may close the window, the app goes on.',
          )
        : null,
    [
      RowTile(
        switch (home.step) {
          'file' => tr('Скачиваем', 'Downloading'),
          'unpack' => tr('Распаковываем', 'Unpacking'),
          'make' => tr('Готовим хранилище', 'Preparing the storage'),
          'copy' => tr('Сохраняем копию данных', 'Saving a copy of the data'),
          _ => tr('Запускаем', 'Starting'),
        },
        value: home.step == 'file' && home.percent > 0 ? '${home.percent}%' : null,
        leading: SizedBox.square(
          dimension: 24,
          child: Padding(
            padding: const EdgeInsets.all(2),
            child: CircularProgressIndicator(
              strokeWidth: 2.5,
              value: home.step == 'file' && home.percent > 0 ? home.percent / 100 : null,
            ),
          ),
        ),
      ),
    ],
  );

  List<Widget> _lists(BuildContext context, AppModel model) {
    final home = model.home;
    if (!home.listed) {
      return [
        if (_error != null)
          ErrorText(_error!)
        else
          const Padding(
            padding: EdgeInsets.all(40),
            child: Center(child: CircularProgressIndicator()),
          ),
      ];
    }
    final servers = home.servers, usable = servers.any((one) => one.protocols.isNotEmpty);
    return [
      Rows(
        title: tr('Серверы', 'Servers'),
        note: servers.isEmpty
            ? tr(
                'VPN работает на сервере в другой стране. Его арендуют помесячно, а настроит его приложение.',
                'The VPN works on a server in another country. It is rented by the month, and the app sets it up.',
              )
            : null,
        [
          for (final one in servers)
            RowTile(
              one.name,
              subtitle: [
                one.silent ? tr('Не отвечает', 'Does not answer') : tr('Работает', 'Works'),
                one.protocols.isEmpty
                    ? tr('VPN не установлен', 'no VPN there')
                    : {for (final id in one.protocols) protocolName(id).split(' ').first}.join(', '),
              ].join(' · '),
              subtitleColor: one.silent || one.protocols.isEmpty ? context.c.warn : null,
              leading: const Icon(Icons.dns_outlined),
              onTap: () => _do(() => home.open('/servers/${one.id}')),
            ),
          if (model.settingUp)
            const SetupTile()
          else
            RowTile(
              tr('Добавить сервер', 'Add a server'),
              leading: const Icon(Icons.add_rounded),
              onTap: () => _open(context, const ServerScreen(purpose: Purpose.vpn)),
            ),
        ],
      ),
      if (usable && home.hub == null)
        Rows([
          RowTile(
            tr('Подключить этот компьютер', 'Connect this computer'),
            subtitle: tr('Он получит ключи от этих серверов сам', 'It takes the keys of these servers by itself'),
            leading: const Icon(Icons.shield_outlined),
            onTap: () => _do(() async {
              final hub = await home.join();
              if (context.mounted) openPreparing(context, hub);
            }),
          ),
        ]),
      if (usable || home.devices.isNotEmpty)
        Rows(title: tr('Люди и устройства', 'People and devices'), [
          for (final one in home.devices)
            RowTile(
              one.name,
              subtitle: _about(one),
              subtitleColor: one.keys.any((key) => key.old) && !one.app ? context.c.warn : null,
              leading: Icon(_platforms[one.platform]?.icon ?? Icons.devices_rounded),
              onTap: one.app ? null : () => _open(context, DeviceScreen(one.id)),
            ),
          if (usable)
            RowTile(
              tr('Выдать ключ', 'Give a key'),
              subtitle: tr('Код, текст или файл', 'A code, a text or a file'),
              leading: const Icon(Icons.vpn_key_outlined),
              onTap: () => _open(context, const GiveScreen()),
            ),
        ]),
    ];
  }

  static String _about(HomeDevice one) => [
    if (one.app)
      tr('Берёт ключи сам', 'Takes its keys by itself')
    else if (one.keys.any((key) => key.old))
      tr('Адрес сервера сменился, выдайте ключ заново', 'The server has another address, give the key again')
    else if (one.keys.isEmpty)
      tr('Ключа пока нет', 'No key yet')
    else
      {for (final key in one.keys) key.serverName}.join(', '),
    if (one.online) tr('сейчас в сети', 'online now'),
  ].join(' · ');

  Widget _rest(BuildContext context, HomeHub home) => Rows(
    note: tr(
      'Хаб работает, пока открыто приложение. Когда компьютер выключен, VPN у всех работает, а лимиты, новые ключи и слежение за серверами ждут.',
      'The hub runs while the app is open. When the computer is off, the VPN works for everybody, and limits, new keys and monitoring wait.',
    ),
    [
      if (home.ready)
        RowTile(
          tr('Панель целиком', 'The whole panel'),
          subtitle: tr('Протоколы, лимиты, расходы', 'Protocols, limits, costs'),
          leading: const Icon(Icons.dashboard_outlined),
          onTap: () => _do(home.open),
        ),
      if (home.stage != 'trouble')
        RowTile(
          copiesText,
          subtitle: tr('На сервер и обратно, хаб из копии', 'To a server and back, a hub from a copy'),
          leading: const Icon(Icons.move_up_rounded),
          onTap: () => _open(context, const CopiesScreen()),
        ),
      if (home.newer.isNotEmpty)
        RowTile(
          tr('Обновить хаб до ${home.newer}', 'Update the hub to ${home.newer}'),
          subtitle: tr('Сейчас ${home.version}. VPN не прервётся', 'Now ${home.version}. The VPN will not stop'),
          leading: const Icon(Icons.system_update_alt_rounded),
          onTap: () => _do(() => home.run('update')),
        ),
      if (home.stage != 'trouble')
        RowTile(
          tr('Ключ восстановления', 'The recovery key'),
          subtitle: tr(
            'Им открываются копии хаба. Скопируйте и храните в менеджере паролей',
            'It opens the copies of the hub. Copy it and keep it in a password manager',
          ),
          leading: const Icon(Icons.key_rounded),
          onTap: () => _do(() async {
            final key = await home.key();
            if (context.mounted) await _copy(context, key);
          }),
        ),
      if (home.ready)
        RowTile(
          tr('Выключить хаб', 'Turn the hub off'),
          leading: const Icon(Icons.power_settings_new_rounded),
          onTap: () => _do(home.stop),
        ),
      RowTile(
        tr('Удалить хаб', 'Delete the hub'),
        color: context.c.danger,
        leading: Icon(Icons.delete_outline_rounded, color: context.c.danger),
        onTap: () => _remove(context, home),
      ),
    ],
  );

  Future<void> _remove(BuildContext context, HomeHub home) async {
    final sure = await confirm(
      context,
      title: tr('Удалить хаб с этого компьютера?', 'Delete the hub on this computer?'),
      text: tr(
        'Вместе с ним сотрутся доступы к серверам и список ключей. VPN на серверах останется, но управлять им будет нечем.',
        'The access to the servers and the list of keys go with it. The VPN on the servers stays, but nothing will manage it.',
      ),
      action: tr('Удалить', 'Delete'),
    );
    if (!sure) return;
    await _do(home.remove);
    if (context.mounted && !home.there) Navigator.popUntil(context, (route) => route.isFirst);
  }
}

Map<String, ({String name, IconData icon})> get _platforms => {
  'android': (name: 'Android', icon: Icons.phone_android_rounded),
  'ios': (name: 'iPhone', icon: Icons.phone_iphone_rounded),
  'windows': (name: 'Windows', icon: Icons.laptop_windows_rounded),
  'mac': (name: 'Mac', icon: Icons.laptop_mac_rounded),
  'linux': (name: 'Linux', icon: Icons.computer_rounded),
  'router': (name: tr('Роутер', 'A router'), icon: Icons.router_outlined),
};

/// Whose device it is. The key comes next.
class GiveScreen extends StatefulWidget {
  const GiveScreen({super.key});

  @override
  State<GiveScreen> createState() => _GiveScreenState();
}

class _GiveScreenState extends State<GiveScreen> {
  final _name = TextEditingController();
  String _platform = 'android';
  String? _error;
  bool _busy = false;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _make() async {
    final name = _name.text.trim();
    if (_busy) return;
    if (name.isEmpty) return setState(() => _error = tr('Назовите устройство', 'Name the device'));
    setState(() => (_busy = true, _error = null));
    try {
      final id = await context.model.home.addDevice(name, _platform);
      if (!mounted) return;
      await Navigator.pushReplacement(
        context,
        MaterialPageRoute<void>(
          builder: (_) => KeyScreen(id, name: name, platform: _platform),
        ),
      );
    } on ApiError catch (e) {
      if (mounted) setState(() => (_error = e.message, _busy = false));
    }
  }

  @override
  Widget build(BuildContext context) => Page2(
    title: tr('Выдать ключ', 'Give a key'),
    intro: tr(
      'Отдельный ключ на каждое устройство: потерянный телефон можно отключить, не трогая остальных.',
      'A key of its own for each device: a lost phone can be cut off without touching the others.',
    ),
    bottom: BigButton(tr('Создать ключ', 'Make a key'), busy: _busy, onPressed: _make),
    children: [
      TextField(
        controller: _name,
        autofocus: true,
        onSubmitted: (_) => _make(),
        decoration: InputDecoration(
          labelText: tr('Чьё это устройство', 'Whose device it is'),
          hintText: tr('Мамин телефон', "Mum's phone"),
          errorText: _error,
          errorMaxLines: 4,
        ),
      ),
      const SizedBox(height: 18),
      Rows([
        RowTile(
          tr('Что это', 'What it is'),
          value: _platforms[_platform]!.name,
          onTap: () => chooseOne(
            context,
            tr('Что это', 'What it is'),
            {for (final MapEntry(:key, :value) in _platforms.entries) key: value.name},
            _platform,
            (next) => setState(() => _platform = next),
          ),
        ),
      ]),
    ],
  );
}

/// The keys of one device.
class DeviceScreen extends StatelessWidget {
  const DeviceScreen(this.id, {super.key});
  final String id;

  Future<void> _remove(BuildContext context, HomeDevice one) async {
    final home = context.model.home;
    final sure = await confirm(
      context,
      title: tr('Удалить «${one.name}»?', 'Delete ${one.name}?'),
      text: tr('Его ключи перестанут работать.', 'Its keys stop working.'),
      action: tr('Удалить', 'Delete'),
    );
    if (!sure || !context.mounted) return;
    if (await _try(context, () => home.removeDevice(id)) && context.mounted) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) {
    final one = context.model.home.devices.where((one) => one.id == id).firstOrNull;
    if (one == null) return const Scaffold();
    void show({HomeKey? key}) => _open(context, KeyScreen(id, name: one.name, platform: one.platform, known: key));
    return Page2(
      title: one.name,
      intro: _platforms[one.platform]?.name,
      children: [
        Rows(title: tr('Ключи', 'Keys'), [
          for (final key in one.keys)
            RowTile(
              key.serverName,
              subtitle: key.old
                  ? tr(
                      'Адрес сервера сменился, передайте ключ заново',
                      'The server has another address, hand the key over again',
                    )
                  : key.way,
              subtitleColor: key.old ? context.c.warn : null,
              leading: const Icon(Icons.vpn_key_outlined),
              onTap: () => show(key: key),
            ),
          RowTile(
            one.keys.isEmpty ? tr('Выдать ключ', 'Give a key') : tr('Ещё один ключ', 'One more key'),
            subtitle: one.keys.isEmpty
                ? null
                : tr('От другого сервера или с другим способом', 'Of another server, or another way to connect'),
            leading: const Icon(Icons.add_rounded),
            onTap: show,
          ),
        ]),
        Rows([
          RowTile(
            tr('Удалить устройство', 'Delete the device'),
            color: context.c.danger,
            onTap: () => _remove(context, one),
          ),
        ]),
      ],
    );
  }
}

/// A key as a code for a camera, as a text and as a file.
class KeyScreen extends StatefulWidget {
  const KeyScreen(this.device, {super.key, required this.name, required this.platform, this.known});
  final String device, name, platform;
  final HomeKey? known; // it was given before

  @override
  State<KeyScreen> createState() => _KeyScreenState();
}

class _KeyScreenState extends State<KeyScreen> {
  static const _most = 1200; // a longer text makes a code that a phone does not read from a screen
  late String _server = widget.known?.server ?? '';
  late String _way = widget.known?.way ?? '';
  String _form = '';
  var _ways = const <String, String>{};
  HomeKeyText? _key;
  String? _error;
  bool _begun = false;
  int _turn = 0;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    context.model;
    if (_begun) return;
    _begun = true;
    _load();
  }

  /// [server] or [way] is another one than before.
  Future<void> _load({String? server, String? way}) async {
    final home = context.model.home, turn = ++_turn;
    if (mounted && _key != null || _error != null) setState(() => (_key = null, _error = null));
    try {
      if (!home.listed) await home.list();
      final usable = home.servers.where((one) => one.protocols.isNotEmpty);
      final chosen = server ?? (_server.isEmpty ? usable.firstOrNull?.id ?? '' : _server);
      final ways = _ways.isEmpty || chosen != _server ? await home.ways(chosen, widget.device) : _ways;
      if (ways.isEmpty) throw ApiError(tr('На этом сервере нет VPN', 'There is no VPN on this server'));
      final wanted = way ?? _way;
      // most apps take Xray, and it goes through where WireGuard is blocked
      final best = [wanted, 'Xray', ways.keys.first].firstWhere(ways.containsKey);
      if (!mounted || turn != _turn) return;
      setState(() => (_server = chosen, _ways = ways, _way = best));
      final key = await home.keyFor(widget.device, chosen, ways[best]!, best);
      if (!mounted || turn != _turn) return;
      setState(() {
        _key = key;
        // the own form of Amnezia is long and only for its app
        _form = (key.forms.where((one) => one.id != 'amnezia').firstOrNull ?? key.forms.first).id;
      });
      home.list().ignore();
    } on ApiError catch (e) {
      if (mounted && turn == _turn) setState(() => _error = e.message);
    }
  }

  Future<void> _save(String name, String text) async {
    try {
      if (await Native.exportFile(name, text) && mounted) say(context, tr('Сохранено', 'Saved'));
    } on Exception {
      if (mounted) say(context, tr('Файл не сохранился', 'The file was not saved'));
    }
  }

  static String get _page => tr(
    'https://alexeyshalaev.github.io/vpn-hub/member/app/',
    'https://alexeyshalaev.github.io/vpn-hub/en/member/app/',
  );

  @override
  Widget build(BuildContext context) {
    final home = context.model.home, key = _key, form = key?.forms.where((one) => one.id == _form).firstOrNull;
    final servers = {for (final one in home.servers.where((one) => one.protocols.isNotEmpty)) one.id: one.name};
    final own = !const {'ios', 'router'}.contains(widget.platform); // our app takes keys there
    final linkCopied = tr(
      'Ссылка скопирована, отправьте её вместе с ключом',
      'The link is copied, send it with the key',
    );
    return Page2(
      title: widget.name,
      intro: tr(
        'Наведите на код камеру того устройства или отправьте ключ. Он только для него: показывать его другим не нужно.',
        'Point the camera of that device at the code, or send the key. It is for this device only: do not show it to others.',
      ),
      bottom: _error == null
          ? BigButton(
              tr('Скопировать ключ', 'Copy the key'),
              onPressed: form == null ? null : () => _copy(context, form.text),
            )
          : BigButton(tr('Попробовать ещё раз', 'Try again'), onPressed: _load),
      children: [
        if (_error != null)
          Padding(padding: const EdgeInsets.only(bottom: 18), child: ErrorText(_error!))
        else ...[
          Center(
            child: SizedBox.square(
              dimension: 270,
              child: CodePicture(
                form != null && form.text.length <= _most ? form.text : null,
                instead: form == null || form.text.length <= _most
                    ? null
                    : tr(
                        'Этот ключ слишком длинный для кода. Скопируйте его или сохраните файлом.',
                        'This key is too long for a code. Copy it or save it as a file.',
                      ),
              ),
            ),
          ),
          const SizedBox(height: 10),
          Text(
            form == null
                ? tr(
                    'Кладём ключ на сервер, это несколько секунд',
                    'Putting the key on the server, it takes some seconds',
                  )
                : own
                ? tr(
                    'В приложении VPN Hub: «Добавить ключ или подписку»',
                    'In the VPN Hub app: "Add a key or a subscription"',
                  )
                : tr('Приложения, которые его откроют, ниже', 'The apps that open it are below'),
            textAlign: TextAlign.center,
            style: Styles.small(context),
          ),
          const SizedBox(height: 18),
        ],
        if (servers.length > 1 || _ways.length > 1 || form != null)
          Rows([
            if (servers.length > 1)
              RowTile(
                tr('Сервер', 'Server'),
                value: servers[_server],
                onTap: () =>
                    chooseOne(context, tr('Сервер', 'Server'), servers, _server, (next) => _load(server: next)),
              ),
            if (_ways.length > 1)
              RowTile(
                tr('Способ подключения', 'Way of connecting'),
                value: _way,
                onTap: () => chooseOne(
                  context,
                  tr('Способ подключения', 'Way of connecting'),
                  {for (final way in _ways.keys) way: way},
                  _way,
                  (next) => _load(way: next),
                ),
              ),
            if (key != null && key.forms.length > 1)
              RowTile(
                tr('Вид ключа', 'Kind of key'),
                value: form?.name,
                onTap: () => chooseOne(
                  context,
                  tr('Вид ключа', 'Kind of key'),
                  {for (final one in key.forms) one.id: one.name},
                  _form,
                  (next) => setState(() => _form = next),
                ),
              ),
            if (form != null)
              RowTile(tr('Сохранить файлом', 'Save as a file'), onTap: () => _save(form.file, form.text)),
          ]),
        if (key != null)
          Rows(title: tr('Приложение для него', 'An app for it'), [
            if (own)
              RowTile(
                'VPN Hub',
                subtitle: tr('Скопировать ссылку на приложение', 'Copy the link to the app'),
                onTap: () => _copy(context, _page, linkCopied),
              ),
            for (final app in key.apps)
              RowTile(app.name, subtitle: app.about, onTap: () => _copy(context, app.url, linkCopied)),
          ]),
      ],
    );
  }
}
