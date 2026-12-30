import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../moving.dart';
import '../native.dart';
import '../pairing.dart';
import '../tv.dart';
import '../ui.dart';
import 'connect.dart';
import 'tv.dart';

enum _Stage { choose, code, ask, busy, done, failed }

/// Connections and settings go to another device of the person, or come from it. One of the two shows a code, the other one
/// reads it: a phone has a camera, a computer and a television can only show. Both persons say yes.
class MoveScreen extends StatefulWidget {
  const MoveScreen({super.key, required this.gives, this.call});

  /// The other device has shown this code, and it knows whether it gives.
  MoveScreen.met(MoveCall this.call, {super.key}) : gives = !call.gives;

  final bool gives;
  final MoveCall? call;

  @override
  State<MoveScreen> createState() => _MoveScreenState();
}

class _MoveScreenState extends State<MoveScreen> {
  late MoveCall? _call = widget.call;
  _Stage _stage = _Stage.choose;
  String? _code, _wrong;
  String _other = '';
  Parcel? _parcel;
  Taken? _taken;
  bool _connections = true, _settings = true;

  bool get _gives => widget.gives;

  @override
  void initState() {
    super.initState();
    if (!_gives) {
      _stage = _Stage.busy;
      WidgetsBinding.instance.addPostFrameCallback((_) => _call == null ? _show() : _meet());
    }
  }

  @override
  void dispose() {
    unawaited(Native.move({'do': 'close'}).catchError((_) => const <String, dynamic>{}));
    super.dispose();
  }

  void _go(_Stage stage) {
    if (mounted) setState(() => _stage = stage);
  }

  void _fail(String text) {
    _wrong = text;
    _go(_Stage.failed);
  }

  /// Null when it has failed, and the screen says why.
  Future<Map<String, dynamic>?> _ask(Map<String, Object?> what) async {
    try {
      final answer = await Native.move(what);
      if (!mounted) return null;
      switch (answer['failed']) {
        case null:
          return answer;
        case 'closed' when what['do'] == 'next':
          if (_stage == _Stage.code) unawaited(_show()); // the code has become old
        case 'closed':
          _fail(
            tr(
              'Этот код уже не действует. Откройте на другом устройстве новый.',
              'This code is no longer valid. Open a new one on the other device.',
            ),
          );
        case 'refused':
          _fail(tr('На «$_other» нажали «Нет».', '$_other has said no.'));
        case 'lost':
          _fail(
            tr(
              'Другое устройство отключилось раньше времени. Попробуйте ещё раз.',
              'The other device has left too early. Try again.',
            ),
          );
        case _ when what['do'] == 'show':
          _fail(
            trDevice(
              'Телефон не подключён к домашней сети. Подключите его к Wi-Fi и попробуйте ещё раз.',
              'The phone is not in a home network. Connect it to the Wi-Fi and try again.',
            ),
          );
        case _:
          _fail(
            trDevice(
              'Телефон не видит «$_other». Оба устройства должны быть в одной домашней сети, а на другом открыт код. Гостевой Wi-Fi не подойдёт.',
              'The phone does not see $_other. Both devices must be in the same home network, and the code must be on the screen. A guest Wi-Fi will not do.',
            ),
          );
      }
    } on PlatformException catch (e) {
      debugPrint('move: ${e.message}');
      if (mounted) _fail(tr('Не получилось. Попробуйте ещё раз.', 'It did not work. Try again.'));
    }
    return null;
  }

  Parcel _own() => Parcel.of(context.model, connections: _connections, settings: _settings);
  String get _me => context.model.device['name'] ?? '';

  /// This device shows its code and waits.
  Future<void> _show() async {
    final shown = await _ask({
      'do': 'show', 'name': _me, 'gives': _gives, //
      'at': onComputer ? const <String>[] : await homeAddresses(),
    });
    if (shown == null) return;
    setState(() {
      _code = shown['code'] as String;
      _stage = _Stage.code;
    });
    final came = await _ask({'do': 'next'});
    if (came == null) return;
    _other = _named(came['name']);
    if (!_gives && !_takes(came['bundle'])) return;
    _go(_Stage.ask);
  }

  /// This device has read the code of the other one.
  Future<void> _meet() async {
    _other = _call!.name;
    _go(_Stage.busy);
    final answer = await _ask({
      'do': 'meet', 'name': _me, 'code': _call!.code, //
      if (_gives) 'bundle': _own().json,
    });
    if (answer == null) return;
    _other = _named(answer['name']);
    if (!_gives && !_takes(answer['bundle'])) return;
    _go(_gives ? _Stage.done : _Stage.ask);
  }

  String _named(Object? name) => name is String && name.isNotEmpty ? name : tr('Другое устройство', 'Another device');

  bool _takes(Object? bundle) {
    final parcel = Parcel(bundle is Map<String, dynamic> ? bundle : const {});
    if (!parcel.hasConnections && parcel.settings == null) {
      _fail(tr('«$_other» ничего не передало.', '$_other has given nothing.'));
      return false;
    }
    _parcel = parcel;
    return true;
  }

  Future<void> _yes() async {
    final model = context.model;
    _go(_Stage.busy);
    if (_call == null) {
      final answer = await _ask({
        'do': 'answer', 'yes': true, //
        if (_gives) 'bundle': _own().json,
      });
      if (answer == null && _gives) return;
    }
    if (_gives) return _go(_Stage.done);
    try {
      _taken = await takeParcel(model, _parcel!, connections: _connections, settings: _settings);
      _go(_Stage.done);
    } on PlatformException catch (e) {
      debugPrint('move: ${e.message}');
      if (mounted) _fail(tr('Не получилось. Попробуйте ещё раз.', 'It did not work. Try again.'));
    }
  }

  void _no() {
    if (_call == null) {
      unawaited(Native.move({'do': 'answer', 'yes': false}).catchError((_) => const <String, dynamic>{}));
    }
    Navigator.pop(context);
  }

  Future<void> _scan() async {
    final found = await scanMove(context, gives: _gives);
    if (found == null || !mounted) return;
    _go(_Stage.busy); // the code of this device is no longer needed
    unawaited(Native.move({'do': 'close'}).catchError((_) => const <String, dynamic>{}));
    if (found.gives == _gives) {
      return _fail(
        _gives
            ? tr(
                'Оба устройства хотят передать. На другом выберите «Получить с другого устройства».',
                'Both devices want to give. Choose "Get from another device" on the other one.',
              )
            : tr(
                'Оба устройства ждут. На другом выберите «Передать на другое устройство».',
                'Both devices are waiting. Choose "Give to another device" on the other one.',
              ),
      );
    }
    _call = found;
    await _meet();
  }

  @override
  Widget build(BuildContext context) => switch (_stage) {
    _Stage.choose => _choose(context),
    _Stage.code => _showsCode(context),
    _Stage.ask => _asks(context),
    _Stage.busy => _works(context),
    _Stage.done => _gives ? _given(context) : _took(context),
    _Stage.failed => Page2(
      title: tr('Не получилось', 'It did not work'),
      intro: _wrong,
      bottom: BigButton(tr('Понятно', 'Got it'), first: true, onPressed: () => Navigator.pop(context)),
      children: const [],
    ),
  };

  // --- what to give ---

  Widget _choose(BuildContext context) {
    final model = context.model, has = model.own.isNotEmpty || model.subs.isNotEmpty;
    final any = _settings || (has && _connections), call = _call;
    return Page2(
      title: call == null
          ? tr('Передать на другое устройство', 'Give to another device')
          : tr('Передать на «${call.name}»?', 'Give to ${call.name}?'),
      intro: tr(
        'Напрямую по домашней сети, в зашифрованном виде. В интернет и в хаб ничего не уходит.',
        'Straight through the home network, encrypted. Nothing goes to the internet or to the hub.',
      ),
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (call != null)
            BigButton(tr('Передать', 'Give'), onPressed: any ? _meet : null)
          else ...[
            if (_hasCamera) ...[
              BigButton(tr('Сканировать код', 'Scan the code'), onPressed: any ? _scan : null),
              const SizedBox(height: 10),
            ],
            BigButton(tr('Показать код', 'Show a code'), quiet: _hasCamera, onPressed: any ? _show : null),
          ],
        ],
      ),
      children: [
        Rows(title: tr('Что передать', 'What to give'), [
          if (has)
            SwitchTile(
              tr('Свои подключения', 'Your own connections'),
              subtitle: _countOf(model.own.length, model.subs.length),
              on: _connections,
              onChanged: (on) => setState(() => _connections = on),
            ),
          SwitchTile(
            tr('Настройки', 'Settings'),
            subtitle: tr('Списки сайтов, свой путь, DNS и вид', 'Lists of sites, own ways, DNS and the look'),
            on: _settings,
            onChanged: (on) => setState(() => _settings = on),
          ),
        ]),
        if (has && _connections && model.own.any((o) => !o.isLink)) _wireguardNote(context),
        if (call == null)
          Text(
            tr(
              'На другом устройстве откройте «Настройки», потом «Перенос и сброс» и «Получить с другого устройства». Оно покажет код. Компьютеру и телевизору сканировать нечем, поэтому код показывают они.',
              'On the other device open "Settings", then "Moving and reset" and "Get from another device". It shows a code. A computer or a TV cannot scan, so they are the ones that show it.',
            ),
            style: Styles.small(context),
          ),
      ],
    );
  }

  // --- the code of this device ---

  Widget _showsCode(BuildContext context) {
    final title = _gives
        ? tr('Передать на другое устройство', 'Give to another device')
        : tr('Получить с другого устройства', 'Get from another device');
    final cancel = BigButton(tr('Отмена', 'Cancel'), quiet: true, first: true, onPressed: () => Navigator.pop(context));
    if (onTv) {
      return CodeScreen(
        code: _code,
        number: null,
        title: title,
        steps: [
          tr('Наведите камеру телефона на код', 'Point the camera of your phone at the code'),
          _gives
              ? tr('Откройте приложение на телефоне', 'Open the app on the phone')
              : tr('Выберите на телефоне, что передать', 'Choose on the phone what to give'),
          tr('Нажмите «ОК» на пульте', 'Press OK on the remote'),
        ],
        note: tr(
          'На телефоне нужен VPN Hub, и телефон должен быть в той же домашней сети.',
          'The phone needs VPN Hub and the same home network.',
        ),
        button: cancel,
      );
    }
    return Page2(
      title: title,
      bottom: _hasCamera && !_gives
          ? BigButton(tr('Сканировать код', 'Scan the code'), quiet: true, onPressed: _scan)
          : onComputer
          ? BigButton(tr('Скопировать ссылку', 'Copy the link'), quiet: true, onPressed: _copy)
          : null,
      children: [
        Center(
          child: ConstrainedBox(
            constraints: BoxConstraints(maxWidth: onComputer ? 230 : 300), // the window is low, the words must fit too
            child: AspectRatio(aspectRatio: 1, child: CodePicture(_code)),
          ),
        ),
        const SizedBox(height: 18),
        Text(
          _gives
              ? tr(
                  'Наведите на код камеру другого телефона, на котором есть VPN Hub.',
                  'Point the camera of another phone that has VPN Hub at the code.',
                )
              : tr(
                  'Наведите на код камеру телефона, с которого переносите. На нём должен быть VPN Hub.',
                  'Point the camera of the phone that has your things at the code. It needs VPN Hub.',
                ),
          style: Styles.row,
        ),
        const SizedBox(height: 10),
        Text(
          onComputer
              ? tr(
                  'Другой компьютер? Скопируйте ссылку и откройте её на нём. Оба устройства должны быть в одной домашней сети. Код действует 10 минут, никому его не отправляйте.',
                  'Another computer? Copy the link and open it there. Both devices must be in the same home network. The code is valid for 10 minutes, send it to nobody.',
                )
              : _gives
              ? tr(
                  'Оба устройства должны быть в одной домашней сети. Код действует 10 минут.',
                  'Both devices must be in the same home network. The code is valid for 10 minutes.',
                )
              : tr(
                  'Переносите с компьютера или телевизора? Выберите на нём «Передать на другое устройство» и отсканируйте его код. Оба устройства должны быть в одной домашней сети.',
                  'Moving from a computer or a TV? Choose "Give to another device" there and scan its code. Both devices must be in the same home network.',
                ),
          style: Styles.small(context),
        ),
      ],
    );
  }

  Future<void> _copy() async {
    await Clipboard.setData(ClipboardData(text: _code!));
    if (mounted) say(context, tr('Ссылка скопирована', 'The link is copied'));
  }

  // --- the question ---

  Widget _asks(BuildContext context) {
    final parcel = _parcel;
    final buttons = Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        BigButton(
          _gives ? tr('Передать', 'Give') : tr('Взять', 'Take'),
          first: true,
          onPressed: _gives || _settingsHere(parcel!) || _connectionsHere(parcel) ? _yes : null,
        ),
        const SizedBox(height: 10),
        BigButton(tr('Нет', 'No'), quiet: true, onPressed: _no),
      ],
    );
    if (_gives) {
      return Page2(
        title: tr('Передать на «$_other»?', 'Give to $_other?'),
        intro: tr(
          'Нажимайте «Передать», только если сами сейчас навели на код это устройство.',
          'Press "Give" only if you have just pointed this device at the code yourself.',
        ),
        bottom: buttons,
        children: const [],
      );
    }
    return Page2(
      title: tr('Взять с «$_other»?', 'Take from $_other?'),
      bottom: buttons,
      children: [
        Rows([
          if (parcel!.hasConnections)
            SwitchTile(
              tr('Свои подключения', 'Your own connections'),
              subtitle: _names([for (final o in parcel.own) o.name]),
              on: _connections,
              onChanged: (on) => setState(() => _connections = on),
            ),
          if (parcel.settings != null)
            SwitchTile(
              tr('Настройки', 'Settings'),
              subtitle: trDevice('Встанут вместо настроек этого телефона', 'They replace the settings of this phone'),
              on: _settings,
              onChanged: (on) => setState(() => _settings = on),
            ),
        ]),
      ],
    );
  }

  bool _connectionsHere(Parcel parcel) => _connections && parcel.hasConnections;
  bool _settingsHere(Parcel parcel) => _settings && parcel.settings != null;

  // --- the rest ---

  Widget _works(BuildContext context) => Page2(
    title: _call == null ? tr('Одну секунду', 'One second') : tr('Подтвердите на «$_other»', 'Say yes on $_other'),
    intro: _call == null ? null : tr('Там появился вопрос.', 'There is a question on it.'),
    bottom: BigButton(tr('Отмена', 'Cancel'), quiet: true, first: true, onPressed: () => Navigator.pop(context)),
    children: const [
      Padding(
        padding: EdgeInsets.all(40),
        child: Center(child: CircularProgressIndicator()),
      ),
    ],
  );

  Widget _given(BuildContext context) => Page2(
    title: tr('Готово', 'Done'),
    intro: tr('Теперь это есть и на «$_other».', '$_other has it now too.'),
    bottom: BigButton(tr('Готово', 'Done'), first: true, onPressed: () => Navigator.pop(context)),
    children: const [],
  );

  Widget _took(BuildContext context) {
    final taken = _taken!, hub = context.model.hubs.isEmpty ? _parcel!.hub : null;
    final nothing = taken.added.isEmpty && taken.renewed.isEmpty && !taken.settings;
    return Page2(
      title: nothing ? tr('Всё это здесь уже есть', 'All of it is here already') : tr('Готово', 'Done'),
      intro: hub == null
          ? null
          : tr(
              'Осталось войти в хаб: у каждого устройства свои ключи, поэтому они не переносятся.',
              'Sign in to the hub now: every device has keys of its own, so they do not move.',
            ),
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (hub != null) ...[
            BigButton(
              tr('Войти в ${hostOf(hub)}', 'Sign in to ${hostOf(hub)}'),
              first: true,
              onPressed: () => Navigator.pushReplacement(
                context,
                MaterialPageRoute<void>(builder: (_) => AddressScreen(start: hub)),
              ),
            ),
            const SizedBox(height: 10),
          ],
          BigButton(
            hub == null ? tr('Готово', 'Done') : tr('Позже', 'Later'),
            first: hub == null,
            quiet: hub != null,
            onPressed: () => Navigator.pop(context),
          ),
        ],
      ),
      children: [
        if (!nothing)
          Rows([
            if (taken.added.isNotEmpty) RowTile(tr('Добавлено', 'Added'), subtitle: _names(taken.added)),
            if (taken.renewed.isNotEmpty) RowTile(tr('Обновлены ключи', 'New keys'), subtitle: _names(taken.renewed)),
            if (taken.off.isNotEmpty)
              RowTile(
                tr('Пока выключено', 'Off for now'),
                subtitle: tr(
                  '${_names(taken.off)}: те же сети уже идут через другое подключение',
                  '${_names(taken.off)}: the same networks already go through another connection',
                ),
              ),
            if (taken.settings) RowTile(tr('Настройки', 'Settings'), subtitle: tr('Взяты', 'Taken')),
          ]),
        if (taken.wireguard) _wireguardNote(context),
      ],
    );
  }

  Widget _wireguardNote(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(4, 0, 4, 14),
    child: Text(
      tr(
        'Файл WireGuard обычно рассчитан на одно устройство. Если включить его на двух сразу, связь будет пропадать на обоих.',
        'A WireGuard file is usually made for one device. When it is on at two of them, both keep losing the connection.',
      ),
      style: Styles.small(context),
    ),
  );
}

bool get _hasCamera => !onComputer && !onTv;

String _countOf(int files, int subs) => [
  count(files, ('подключение', 'подключения', 'подключений'), ('connection', 'connections')),
  if (subs > 0) count(subs, ('подписка', 'подписки', 'подписок'), ('subscription', 'subscriptions')),
].join(', ');

String _names(List<String> names) =>
    names.take(4).join(', ') +
    (names.length > 4 ? tr(' и ещё ${names.length - 4}', ' and ${names.length - 4} more') : '');

/// The camera of the app for a code of another device.
Future<MoveCall?> scanMove(BuildContext context, {required bool gives}) => Navigator.push<MoveCall>(
  context,
  MaterialPageRoute(
    builder: (_) => ScanScreen(
      read: parseMove,
      hint: tr('Наведите камеру на код другого устройства', 'Point the camera at the code of the other device'),
      wrong: gives
          ? tr(
              'Это другой код. На другом устройстве выберите «Получить с другого устройства»',
              'This is another code. Choose "Get from another device" on the other one',
            )
          : tr(
              'Это другой код. На другом устройстве выберите «Передать на другое устройство»',
              'This is another code. Choose "Give to another device" on the other one',
            ),
      instead: tr('Вернитесь и нажмите «Показать код».', 'Go back and press "Show a code".'),
    ),
  ),
);
