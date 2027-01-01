import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../setup.dart';
import '../ui.dart';
import 'connect.dart';
import 'copies.dart';
import 'home_hub.dart';

String get ownVpnText => tr('Создать свой VPN', 'Make a VPN of your own');

void _open(BuildContext context, Widget screen) =>
    Navigator.push(context, MaterialPageRoute<void>(builder: (_) => screen));

/// The first question of a computer is where the hub will live, a phone cannot keep one.
Widget setupStart() => onComputer ? const ManageWhereScreen() : const ServerScreen();

/// Leads to [setupStart], or back to what is going on already.
class SetupTile extends StatelessWidget {
  const SetupTile({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    if (!model.settingUp) {
      return RowTile(
        ownVpnText,
        subtitle: tr(
          'Поможем выбрать сервер и всё на нём настроим',
          'We help to choose a server and set it all up there',
        ),
        leading: const Icon(Icons.dns_outlined),
        onTap: () => _open(context, setupStart()),
      );
    }
    final setup = model.setup;
    return RowTile(
      setup.moving
          ? tr('Переезд хаба на ${setup.host}', 'The hub moves to ${setup.host}')
          : tr('Установка на ${setup.host}', 'Installation on ${setup.host}'),
      subtitle: switch (setup.stage) {
        SetupStage.help => tr('Нужна ваша помощь', 'Your help is needed'),
        SetupStage.done => tr('Готово', 'Done'),
        _ => tr('Идёт сейчас', 'Going on now'),
      },
      subtitleColor: setup.stage == SetupStage.help ? context.c.warn : null,
      leading: const Icon(Icons.dns_outlined),
      onTap: () => _open(context, const SetupScreen()),
    );
  }
}

/// A server is there already, or it has to be rented first.
class ServerScreen extends StatefulWidget {
  const ServerScreen({super.key, this.purpose = Purpose.hub, this.copy = const {}});
  final Purpose purpose;
  final Map<String, String> copy; // see [Setup.copy]

  @override
  State<ServerScreen> createState() => _ServerScreenState();
}

class _ServerScreenState extends State<ServerScreen> {
  static const _few = 8;
  static const _russian = 'ru_card sbp';
  Hosters? _hosters;
  String _country = 'NL', _payment = language == 'ru' ? _russian : '';
  bool _all = false;

  static Map<String, String> get _payments => {
    '': tr('Любая', 'Any'),
    _russian: tr('Карта РФ или СБП', 'A Russian card or SBP'),
    'crypto': tr('Криптовалюта', 'Crypto'),
    'card': tr('Зарубежная карта', 'An international card'),
    'paypal': 'PayPal',
  };

  @override
  void initState() {
    super.initState();
    Hosters.load().then((found) {
      if (mounted) setState(() => _hosters = found);
    }, onError: (Object e) => debugPrint('hosters: $e'));
  }

  @override
  Widget build(BuildContext context) {
    final hosters = _hosters, countries = hosters?.countries ?? const <String, String>{};
    final found =
        hosters?.find(_country, _payment.isEmpty ? const {} : _payment.split(' ').toSet()) ?? const <Hoster>[];
    return Page2(
      title: tr('Сервер', 'A server'),
      intro: tr(
        'VPN работает на сервере в другой стране. Его арендуют у хостера помесячно, а настроит его приложение.',
        'The VPN works on a server in another country. A hosting company rents it out by the month, and the app sets it up.',
      ),
      children: [
        Rows([
          RowTile(
            tr('Сервер уже есть', 'I have a server'),
            subtitle: tr('Введу адрес и пароль или ключ', 'With its address and a password or a key'),
            leading: const Icon(Icons.key_rounded),
            onTap: () => _open(context, SetupScreen(purpose: widget.purpose, copy: widget.copy)),
          ),
        ]),
        if (hosters != null) ...[
          Rows(
            title: tr('Подобрать и купить', 'Choose and rent'),
            note: tr(
              'Хватит самого дешёвого: 1 ядро, 1–2 ГБ памяти, система Ubuntu 24.04. Берите на месяц: часть зарубежных сетей в России закрыта, и это видно только на деле.',
              'The cheapest one will do: 1 core, 1–2 GB of memory, the system Ubuntu 24.04. Take it for a month first: some networks are closed in some countries, and only a trial shows it.',
            ),
            [
              RowTile(
                tr('Страна', 'Country'),
                value: countries[_country],
                onTap: () => chooseOne(
                  context,
                  tr('Страна', 'Country'),
                  countries,
                  _country,
                  (code) => setState(() => (_country = code, _all = false)),
                ),
              ),
              RowTile(
                tr('Оплата', 'Payment'),
                value: _payments[_payment],
                onTap: () => chooseOne(
                  context,
                  tr('Оплата', 'Payment'),
                  _payments,
                  _payment,
                  (way) => setState(() => (_payment = way, _all = false)),
                ),
              ),
            ],
          ),
          if (found.isEmpty)
            Text(
              tr('Таких хостеров там нет. Попробуйте другую страну.', 'Nobody there. Try another country.'),
              style: Styles.body(context),
            )
          else
            Rows(
              title: tr('Подходят', 'These will do'),
              note: tr(
                'Сервер покупают на сайте хостера, цены там же. Он пришлёт письмо с адресом и паролем: вернитесь с ним сюда.',
                'You rent the server on the site of the company, the prices are there too. It sends a letter with an address and a password: come back here with it.',
              ),
              [
                for (final one in _all ? found : found.take(_few))
                  RowTile(
                    one.name,
                    subtitle: hosters.paid(one),
                    trailing: Icon(Icons.open_in_new_rounded, size: 19, color: context.c.text2),
                    onTap: () => Native.openUrl(one.url),
                  ),
                if (!_all && found.length > _few)
                  RowTile(
                    tr('Показать все', 'Show all'),
                    value: '${found.length}',
                    onTap: () => setState(() => _all = true),
                  ),
              ],
            ),
        ],
      ],
    );
  }
}

/// From the letter of the hosting company to a hub that works.
class SetupScreen extends StatefulWidget {
  const SetupScreen({super.key, this.purpose = Purpose.hub, this.copy = const {}});
  final Purpose purpose;
  final Map<String, String> copy;

  @override
  State<SetupScreen> createState() => _SetupScreenState();
}

class _SetupScreenState extends State<SetupScreen> {
  final _host = TextEditingController(), _user = TextEditingController(), _password = TextEditingController();
  final _fresh = TextEditingController(text: strongPassword());
  final _key = TextEditingController(), _passphrase = TextEditingController();
  final _phone = TextEditingController(), _panel = TextEditingController();
  late final Setup _setup = context.model.setup;
  bool _read = false, _byKey = false;
  SetupStage? _seen;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    context.model; // it tells about every change
    if (_seen == null) {
      if (!_setup.ongoing) {
        _setup
          ..purpose = widget.purpose
          ..copy = widget.copy;
        final begun = context.model.home.place?.host ?? '';
        if (widget.purpose == Purpose.move && begun.isNotEmpty) _setup.host = begun;
      }
      _phone.text = _setup.phone;
    }
    // the password may have become another one since the fields were seen the last time
    if (_seen != _setup.stage && _setup.stage == SetupStage.access) _fill();
    _seen = _setup.stage;
  }

  @override
  void dispose() {
    for (final one in [_host, _user, _password, _key, _passphrase, _fresh, _phone, _panel]) {
      one.dispose();
    }
    super.dispose();
  }

  void _fill() {
    _host.text = _setup.port == 0 || _setup.port == 22 ? _setup.host : '${_setup.host}:${_setup.port}';
    _user.text = _setup.user;
    // a server may say that it lets nobody in without a key
    _byKey = _setup.key.isNotEmpty || _setup.trouble?.id == 'only_key';
    _key.text = _setup.key;
    (_byKey ? _passphrase : _password).text = _setup.password;
  }

  /// A whole letter in the field of the address fills in everything.
  Future<void> _typed(String text) async {
    if (!text.contains('\n')) return;
    if (text.contains('PRIVATE KEY-----')) {
      _host.clear();
      return setState(() {
        _byKey = true;
        _key.text = text.trim();
      });
    }
    if (text.trim().contains(RegExp(r'\s'))) {
      _setup
        ..host = ''
        ..port = 0;
      final understood = await _setup.letter(text);
      if (!mounted) return;
      setState(() => _read = understood);
      _fill();
      if (!understood) {
        say(
          context,
          tr(
            'В письме не нашлось адреса и пароля. Введите их сами',
            'The letter tells no address and no password. Type them',
          ),
        );
      }
    } else {
      _host.text = text.trim(); // "Enter" on a phone
      FocusScope.of(context).nextFocus();
    }
  }

  void _check() {
    final typed = parseServer(_host.text);
    if (typed.host.isEmpty || _setup.busy) return; // "Enter" in a field works during a check too
    _setup
      ..host = typed.host
      ..port = typed.port
      ..user = typed.user.isEmpty ? _user.text.trim() : typed.user
      ..key = _byKey ? _key.text.trim() : ''
      ..password = (_byKey ? _passphrase : _password).text.trim();
    if (_byKey && _setup.key.isEmpty) {
      return say(context, tr('Вставьте ключ или выберите файл', 'Paste the key or choose its file'));
    }
    _setup.check(anew: true);
  }

  Future<void> _chooseKey() async {
    try {
      final text = (await Native.openFile())?.text ?? '';
      if (mounted && text.trim().isNotEmpty) setState(() => _key.text = text.trim());
    } on Exception {
      if (mounted) say(context, tr('Файл не прочитан, попробуйте ещё раз', 'The file was not read, try again'));
    }
  }

  /// The hub here is off from now on and until the end.
  Future<void> _move() async {
    final sure =
        _setup.purpose == Purpose.copy ||
        context.model.home.place?.host == _setup.host || // it was agreed before
        await confirm(
          context,
          title: tr('Перенести хаб на ${_setup.host}?', 'Move the hub to ${_setup.host}?'),
          text: tr(
            'Здесь хаб сразу выключится. VPN у всех продолжит работать, выданные ключи останутся в силе.',
            'The hub turns off here at once. The VPN goes on working for everybody, and the keys you have given stay good.',
          ),
          action: tr('Перенести', 'Move'),
          danger: false,
        );
    if (sure) await _setup.start();
  }

  void _install() {
    if (_setup.busy) return;
    _setup
      ..phone = _phone.text.trim()
      ..panelPassword = _panel.text;
    _setup.start();
  }

  /// Back goes to the step before, and out of the screen while the server is at work.
  void _back() {
    switch (_setup.stage) {
      case SetupStage.login:
        _setup.go(SetupStage.found);
      default:
        _setup.go(SetupStage.access);
    }
  }

  @override
  Widget build(BuildContext context) {
    final setup = _setup;
    context.model; // it tells about every change
    return PopScope(
      canPop: setup.ongoing || setup.stage == SetupStage.access,
      onPopInvokedWithResult: (popped, _) => popped ? null : _back(),
      child: KeyedSubtree(
        key: ValueKey(setup.stage),
        child: switch (setup.stage) {
          SetupStage.access => _access(context),
          SetupStage.renew => _renew(context),
          SetupStage.found => _found(context),
          SetupStage.login => _login(context),
          SetupStage.works => _works(context),
          SetupStage.help => _help(context),
          SetupStage.done => _done(context),
        },
      ),
    );
  }

  Widget _trouble(BuildContext context) => switch (_setup.trouble) {
    null when _setup.wrong == null => const SizedBox(),
    null => ErrorText(_setup.wrong!),
    final trouble => ErrorText(
      [
        '${trouble.title}. ${trouble.text}',
        for (final (i, step) in trouble.steps.indexed) '${i + 1}. $step',
        if (trouble.said.isNotEmpty) trouble.said,
      ].join('\n'),
    ),
  };

  // --- the way in ---

  Widget _access(BuildContext context) => Page2(
    title: tr('Доступ к серверу', 'Access to the server'),
    intro: tr(
      'Всё это есть в письме хостера. Письмо можно вставить в первое поле целиком, остальное заполнится само.',
      'The letter of the hosting company tells all this. You can paste the whole letter into the first field, the rest fills in by itself.',
    ),
    bottom: BigButton(
      _setup.busy ? tr('Проверяю…', 'Checking…') : tr('Проверить сервер', 'Check the server'),
      busy: _setup.busy,
      onPressed: _check,
    ),
    children: [
      TextField(
        controller: _host,
        autofocus: _setup.host.isEmpty,
        autocorrect: false,
        enableSuggestions: false,
        minLines: 1,
        maxLines: 3,
        keyboardType: TextInputType.multiline, // or a pasted letter would lose its lines
        onChanged: _typed,
        decoration: InputDecoration(labelText: tr('Адрес', 'Address'), hintText: '203.0.113.7'),
      ),
      const SizedBox(height: 12),
      TextField(
        controller: _user,
        autocorrect: false,
        enableSuggestions: false,
        textInputAction: TextInputAction.next,
        decoration: InputDecoration(labelText: tr('Пользователь', 'User'), hintText: 'root'),
      ),
      const SizedBox(height: 12),
      TwoWays(
        tr('Пароль', 'Password'),
        tr('SSH-ключ', 'SSH key'),
        second: _byKey,
        onChanged: (second) => setState(() => _byKey = second),
      ),
      const SizedBox(height: 12),
      if (_byKey) ...[
        TextField(
          controller: _key,
          minLines: 4,
          maxLines: 8,
          autocorrect: false,
          enableSuggestions: false,
          keyboardType: TextInputType.multiline,
          style: monospace.copyWith(fontSize: 12.5, height: 1.35),
          decoration: InputDecoration(
            labelText: tr('Закрытый ключ', 'The private key'),
            alignLabelWithHint: true,
            hintText: '-----BEGIN OPENSSH PRIVATE KEY-----',
            hintMaxLines: 1,
            helperText: tr('Вставьте его целиком', 'Paste the whole of it'),
          ),
        ),
        if (!lacks.contains('files'))
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(
              onPressed: _chooseKey,
              icon: const Icon(Icons.folder_open_rounded, size: 19),
              label: Text(tr('Взять из файла', 'Take it from a file')),
            ),
          ),
        const SizedBox(height: 8),
        PasswordField(
          _passphrase,
          tr('Пароль от ключа, если он есть', 'Password of the key, if any'),
          key: const ValueKey('passphrase'),
          onDone: _check,
        ),
      ] else
        PasswordField(_password, tr('Пароль', 'Password'), key: const ValueKey('password'), onDone: _check),
      if (_read) ...[
        const SizedBox(height: 10),
        Text(tr('Взято из письма, проверьте', 'Taken from the letter, have a look'), style: Styles.small(context)),
      ],
      _trouble(context),
      const SizedBox(height: 14),
      Text(
        tr(
          'Пароль и ключ остаются в памяти приложения, пока идёт установка, и никуда не записываются.',
          'The password and the key stay in the memory of the app during the installation and are not written down anywhere.',
        ),
        style: Styles.small(context),
      ),
    ],
  );

  Widget _renew(BuildContext context) => Page2(
    title: tr('Сервер просит новый пароль', 'The server wants a new password'),
    intro: tr(
      'Хостер выдал пароль на один вход. Вот новый: сохраните его, он понадобится, чтобы заходить на сервер самому. Можно придумать и свой.',
      'The hosting company gave a password for the first time only. Here is a new one: keep it, you need it to come in to the server yourself. You may think of another one.',
    ),
    bottom: BigButton(
      tr('Поменять и продолжить', 'Change it and go on'),
      busy: _setup.busy,
      onPressed: () => _setup.renew(_fresh.text.trim()),
    ),
    children: [
      TextField(
        controller: _fresh,
        autocorrect: false,
        enableSuggestions: false,
        decoration: InputDecoration(
          labelText: tr('Новый пароль от сервера', 'The new password of the server'),
          suffixIcon: IconButton(
            tooltip: tr('Скопировать', 'Copy'),
            icon: const Icon(Icons.copy_rounded),
            onPressed: () => _copy(_fresh.text),
          ),
        ),
      ),
      _trouble(context),
    ],
  );

  Future<void> _copy(String text, [String? told]) async {
    await Clipboard.setData(ClipboardData(text: text));
    if (mounted) say(context, told ?? tr('Скопировано', 'Copied'));
  }

  // --- the check ---

  Widget _found(BuildContext context) {
    final setup = _setup, asks = setup.findings.where((one) => one.level == 'ask').toList();
    final there = setup.hubThere.isNotEmpty;
    final c = context.c;
    return Page2(
      title: there
          ? tr('Хаб здесь уже есть', 'A hub is here already')
          : setup.ready
          ? tr('Сервер подходит', 'The server suits')
          : setup.home
          ? tr('Этот сервер не подойдёт', 'This server does not suit')
          : tr('Сюда хаб не поставить', 'A hub cannot be put here'),
      intro: there ? setup.hubThere : [setup.host, setup.country].where((one) => one.isNotEmpty).join(', '),
      bottom: there
          ? BigButton(connectHubText, onPressed: () => _open(context, AddressScreen(start: setup.hubThere)))
          : setup.ready
          ? BigButton(
              switch (setup.purpose) {
                Purpose.vpn => tr('Установить VPN', 'Install the VPN'),
                Purpose.move => tr('Перенести сюда', 'Move it here'),
                Purpose.copy => tr('Поднять хаб здесь', 'Bring the hub back here'),
                Purpose.hub => tr('Дальше', 'Next'),
              },
              busy: setup.busy,
              onPressed: !asks.every((one) => setup.agreed.contains(one.agree))
                  ? null
                  : setup.moving
                  ? _move
                  : setup.home
                  ? setup.start
                  : () => setup.go(SetupStage.login),
            )
          : BigButton(tr('Проверить ещё раз', 'Check again'), busy: setup.busy, onPressed: setup.check),
      children: [
        if (asks.isNotEmpty && setup.ready && !there)
          Rows(title: tr('Нужно ваше согласие', 'You have to agree'), [
            for (final one in asks)
              SwitchTile(
                one.title,
                subtitle: one.text,
                on: setup.agreed.contains(one.agree),
                onChanged: (on) => setState(() => on ? setup.agreed.add(one.agree) : setup.agreed.remove(one.agree)),
              ),
          ]),
        if (!there)
          Rows(
            note: setup.ready
                ? tr('На сервере пока ничего не изменилось.', 'Nothing has been changed on the server yet.')
                : null,
            [
              for (final one in [
                ...setup.findings.where((one) => one.level == 'stop'),
                ...setup.findings.where((one) => one.level == 'ok' || one.level == 'fix'),
              ])
                RowTile(
                  one.title,
                  subtitle: one.text,
                  leading: switch (one.level) {
                    'stop' => Icon(Icons.error_outline_rounded, color: c.danger),
                    'fix' => Icon(Icons.build_outlined, color: c.text2),
                    _ => Icon(Icons.check_circle_rounded, color: c.ok),
                  },
                ),
            ],
          ),
        if (setup.moving && setup.ready && !there) _domain(context),
        _trouble(context),
      ],
    );
  }

  Widget _login(BuildContext context) => Page2(
    title: tr('Вход в панель', 'Login of the panel'),
    intro: _setup.moving
        ? tr(
            'На компьютере хаб узнавал вас сам, а на сервере спросит телефон и пароль. Придумайте их.',
            'On the computer the hub knew you by itself, on the server it asks for a phone number and a password. Think of them.',
          )
        : tr(
            'В панели вы добавляете близких и следите за сервером. Придумайте, как в неё входить.',
            'In the panel you add your family and look after the server. Think of a login for it.',
          ),
    bottom: BigButton(
      _setup.moving ? tr('Перенести', 'Move') : tr('Установить', 'Install'),
      busy: _setup.busy,
      onPressed: _install,
    ),
    children: [
      AutofillGroup(
        child: Column(
          children: [
            TextField(
              controller: _phone,
              autofocus: true,
              keyboardType: TextInputType.phone,
              textInputAction: TextInputAction.next,
              autofillHints: const [AutofillHints.telephoneNumber, AutofillHints.username],
              decoration: InputDecoration(
                labelText: tr('Ваш телефон', 'Your phone number'),
                hintText: tr('+79001234567', '+12025550123'),
                helperText: tr('Это логин, сообщений на него не приходит', 'It is the login, nothing is sent to it'),
              ),
            ),
            const SizedBox(height: 18),
            PasswordField(
              _panel,
              tr('Новый пароль', 'A new password'),
              help: tr('От 8 знаков, буквы и цифры', '8 characters or more, letters and digits'),
              fresh: true,
              onDone: _install,
            ),
          ],
        ),
      ),
      _trouble(context),
      const SizedBox(height: 18),
      _domain(context),
    ],
  );

  Widget _domain(BuildContext context) => Rows(
    note: tr(
      'Без домена панель откроется по адресу сервера, тоже с настоящим сертификатом.',
      'Without a domain the panel opens at the address of the server, with a real certificate too.',
    ),
    [
      RowTile(
        tr('Свой домен', 'A domain of your own'),
        value: _setup.domain.isEmpty ? tr('Не нужен', 'Not needed') : _setup.domain,
        onTap: () async {
          final typed = await askText(
            context,
            title: tr('Свой домен', 'A domain of your own'),
            action: tr('Сохранить', 'Save'),
            value: _setup.domain,
            hint: 'vpn.example.com',
            help: tr(
              'Он уже должен указывать на ${_setup.host}. Пустое поле — без домена.',
              'It has to point at ${_setup.host} already. Empty means no domain.',
            ),
          );
          if (typed != null && mounted) setState(() => _setup.domain = typed);
        },
      ),
    ],
  );

  // --- the work ---

  Widget _steps(BuildContext context) => StepRows(
    _setup.steps,
    going: _setup.stage == SetupStage.works,
    more: [
      if (_setup.log.isNotEmpty)
        RowTile(tr('Подробный журнал', 'The whole log'), onTap: () => _open(context, const _LogScreen())),
    ],
  );

  Widget _anew() => RowTile(
    tr('Ввести доступ к серверу заново', 'Enter the access to the server again'),
    subtitle: tr(
      'Другой адрес, пароль или другой сервер. Сделанное не потеряется',
      'Another address, password or server. What is done will not be lost',
    ),
    onTap: _setup.leave,
  );

  Widget _works(BuildContext context) => Page2(
    title: _setup.moving ? tr('Переносим хаб', 'Moving the hub') : tr('Устанавливаем', 'Installing'),
    intro: _setup.home
        ? tr(
            'Это 5–10 минут. Окно можно закрыть, но не выходите из приложения и не выключайте компьютер.',
            'It takes 5–10 minutes. You may close the window, but do not quit the app or turn the computer off.',
          )
        : trDevice(
            'Это 5–10 минут. Приложение можно закрыть и выключить телефон: сервер работает сам.',
            'It takes 5–10 minutes. You may close the app and turn the phone off: the server works by itself.',
          ),
    children: [
      if (_setup.steps.isEmpty)
        const Padding(
          padding: EdgeInsets.all(40),
          child: Center(child: CircularProgressIndicator()),
        )
      else
        _steps(context),
      if (_setup.lost)
        Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: Text(
            tr(
              'Сервер сейчас не отвечает, пробуем снова. Работа на нём от этого не зависит.',
              'The server does not answer now, we are trying again. The work there does not depend on it.',
            ),
            style: Styles.body(context).copyWith(color: context.c.warn),
          ),
        ),
      if (_setup.lost) Rows([_anew()]),
      if (!_setup.home)
        Text(
          tr(
            'Закрыли приложение совсем? Введите доступ к серверу ещё раз, и вы увидите, что уже готово.',
            'Have you closed the app? Enter the access to the server once more, and you see what is ready.',
          ),
          style: Styles.small(context),
        ),
    ],
  );

  Widget _help(BuildContext context) {
    final trouble = _setup.trouble;
    return Page2(
      title: tr('Нужна ваша помощь', 'Your help is needed'),
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          BigButton(
            trouble != null && trouble.steps.isNotEmpty
                ? tr('Готово, проверить ещё раз', 'Done, check again')
                : tr('Продолжить', 'Go on'),
            busy: _setup.busy,
            onPressed: _setup.again,
          ),
          const SizedBox(height: 10),
          BigButton(
            tr('Скопировать для ИИ-помощника', 'Copy for an AI assistant'),
            quiet: true,
            onPressed: () =>
                _copy(_forAi(), tr('Скопировано. Вставьте в чат с ИИ', 'Copied. Paste it into a chat with an AI')),
          ),
        ],
      ),
      children: [
        if (trouble != null) ...[
          Rows([
            RowTile(
              trouble.title,
              subtitle: [trouble.text, trouble.said].where((one) => one.isNotEmpty).join('\n'),
              leading: Icon(Icons.error_outline_rounded, color: context.c.warn),
            ),
          ]),
          if (trouble.steps.isNotEmpty)
            Rows(title: tr('Что сделать', 'What to do'), [
              for (final (i, step) in trouble.steps.indexed) RowTile('${i + 1}. $step'),
            ]),
        ] else if (_setup.wrong != null)
          ErrorText(_setup.wrong!),
        Padding(
          padding: const EdgeInsets.only(bottom: 14),
          child: Text(
            tr(
              'Остальное уже сделано и не потеряется. Работа продолжится с этого места.',
              'The rest is done and will not be lost. The work goes on from this place.',
            ),
            style: Styles.body(context),
          ),
        ),
        if (_setup.steps.isNotEmpty) _steps(context),
        Rows([
          if (trouble?.id == 'https' || trouble?.id == 'port80')
            RowTile(
              tr('Изменить домен', 'Change the domain'),
              subtitle: tr(
                'Понадобятся телефон и пароль от панели, те же, что в прошлый раз',
                'It takes the phone number and the password of the panel, the same as the last time',
              ),
              onTap: () => _setup.go(SetupStage.login),
            ),
          _anew(),
        ]),
      ],
    );
  }

  /// Without the address: whoever reads it does not need to know where the server is.
  String _forAi() {
    final trouble = _setup.trouble;
    final lines = _setup.log.split('\n');
    final text = [
      _setup.home
          ? tr(
              'Я ставлю VPN на свой сервер из приложения VPN Hub (https://github.com/AlexeyShalaev/vpn-hub), хаб у меня на компьютере. Установка остановилась. Объясни простыми словами, что мне сделать.',
              'I am installing a VPN on my server from the app VPN Hub (https://github.com/AlexeyShalaev/vpn-hub), my hub is on my computer. The installation has stopped. Explain in simple words what I should do.',
            )
          : tr(
              'Я ставлю VPN Hub (https://github.com/AlexeyShalaev/vpn-hub) на свой сервер из приложения, и установка остановилась. Объясни простыми словами, что мне сделать.',
              'I am installing VPN Hub (https://github.com/AlexeyShalaev/vpn-hub) on my server from the app, and the installation has stopped. Explain in simple words what I should do.',
            ),
      if (trouble != null) '${trouble.title}. ${trouble.text} ${trouble.said}'.trim(),
      for (final one in _setup.findings) '- ${one.title}: ${one.text}',
      for (final one in _setup.steps) '- ${one.title}: ${one.state}',
      '```',
      ...lines.skip(lines.length > 60 ? lines.length - 60 : 0),
      '```',
    ].join('\n');
    return withoutAddresses(text, [_setup.host, _setup.domain, Uri.tryParse(_setup.url)?.host ?? '']);
  }

  // --- the end ---

  Widget _doneHome(BuildContext context, Hub? hub) {
    void leave(void Function() next) {
      _setup.close();
      next();
    }

    void toKeys() => leave(
      () => Navigator.pushAndRemoveUntil(
        context,
        MaterialPageRoute<void>(builder: (_) => const MyVpnScreen()),
        (route) => route.isFirst,
      ),
    );
    return Page2(
      title: tr('VPN на сервере готов', 'The VPN is on the server'),
      intro: hub == null
          ? tr('Осталось подключить к нему этот компьютер.', 'Connect this computer to it now.')
          : tr('Этот компьютер уже получил ключи.', 'This computer has its keys already.'),
      bottom: BigButton(
        tr('Дальше', 'Next'),
        onPressed: hub == null ? toKeys : () => leave(() => openPreparing(context, hub)),
      ),
      children: [
        Rows([
          RowTile(
            tr('Добавить близких', 'Add your family'),
            subtitle: tr('Выдать ключ на телефон или другой компьютер', 'Give a key to a phone or another computer'),
            leading: const Icon(Icons.group_outlined),
            onTap: toKeys,
          ),
        ]),
      ],
    );
  }

  Widget _done(BuildContext context) {
    final setup = _setup, hub = setup.hub;
    if (setup.home) return _doneHome(context, hub);
    return Page2(
      title: switch (setup.purpose) {
        Purpose.move => tr('Хаб переехал', 'The hub has moved'),
        Purpose.copy => tr('Хаб поднят из копии', 'The hub is back from the copy'),
        _ => tr('Хаб готов', 'The hub is ready'),
      },
      intro: hub == null
          ? tr('Осталось подключить к нему это устройство.', 'Connect this device to it now.')
          : tr('Это устройство уже подключено к нему.', 'This device is connected to it already.'),
      bottom: BigButton(
        hub == null ? connectHubText : tr('Дальше', 'Next'),
        onPressed: () {
          final url = setup.url;
          setup.close();
          if (hub != null && setup.moving) {
            Navigator.popUntil(context, (route) => route.isFirst); // it has its keys and its choices
          } else if (hub != null) {
            openPreparing(context, hub);
          } else {
            Navigator.pushReplacement(context, MaterialPageRoute<void>(builder: (_) => AddressScreen(start: url)));
          }
        },
      ),
      children: [
        if (setup.recoveryKey.isNotEmpty)
          Rows(
            title: tr('Сохраните сейчас', 'Keep this now'),
            note: tr(
              'С ним и с копией хаб поднимается на любом сервере. Лучшее место для него — менеджер паролей.',
              'With it and a copy the hub can be set up on any server. The best place for it is a password manager.',
            ),
            [
              RowTile(
                tr('Ключ восстановления', 'The recovery key'),
                subtitle: tr('В панели он называется мастер-ключом', 'The panel calls it the master key'),
                trailing: const Icon(Icons.copy_rounded, size: 19),
                onTap: () => _copy(setup.recoveryKey),
              ),
            ],
          ),
        Rows(
          note: setup.moving
              ? tr(
                  'Панель теперь открывается с любого устройства. Люди, серверы и ключи переехали, выданные ключи работают дальше.',
                  'The panel opens on any device now. People, servers and keys have moved, and the keys you have given go on working.',
                )
              : tr(
                  'Панель открывается с любого устройства. Телефон и пароль вы придумали перед установкой.',
                  'The panel opens on any device. You have thought of the phone number and the password before the installation.',
                ),
          [
            if (onComputer && hub != null && !setup.moving)
              RowTile(
                tr('Копия хаба', 'A copy of the hub'),
                subtitle: tr(
                  'Каждый день сохраняется на этот компьютер на случай, если сервер пропадёт',
                  'It is saved on this computer every day, in case the server is lost',
                ),
                value: context.model.moves.kept.containsKey(hub.id) ? tr('Включена', 'On') : null,
                leading: const Icon(Icons.copy_all_rounded),
                onTap: () => _open(context, const CopiesScreen()),
              ),
            RowTile(
              tr('Добавить близких', 'Add your family'),
              subtitle: tr('В панели: ${setup.url}', 'In the panel: ${setup.url}'),
              leading: const Icon(Icons.group_outlined),
              onTap: () => Native.openUrl(setup.url),
            ),
          ],
        ),
      ],
    );
  }
}

/// How far something long is.
class StepRows extends StatelessWidget {
  const StepRows(this.steps, {super.key, required this.going, this.more = const []});
  final List<SetupStep> steps;
  final bool going; // or it has stopped
  final List<Widget> more;

  @override
  Widget build(BuildContext context) => Rows([
    for (final one in steps)
      RowTile(
        one.title,
        subtitle: one.text.isNotEmpty
            ? one.text
            : one.state == 'fail' && going
            ? tr('Пока не вышло, вернёмся к этому в конце', 'It has not worked yet, we come back to it at the end')
            : null,
        leading: SizedBox.square(
          dimension: 24,
          child: switch (one.state) {
            'ok' => Icon(Icons.check_circle_rounded, color: context.c.ok),
            'fail' => Icon(Icons.error_outline_rounded, color: context.c.warn),
            'run' when going => const Padding(
              padding: EdgeInsets.all(2),
              child: CircularProgressIndicator(strokeWidth: 2.5),
            ),
            _ => Icon(Icons.circle_outlined, color: context.c.track),
          },
        ),
      ),
    ...more,
  ]);
}

class PasswordField extends StatefulWidget {
  const PasswordField(this.controller, this.title, {super.key, this.help, this.fresh = false, required this.onDone});
  final TextEditingController controller;
  final String title;
  final String? help;
  final bool fresh; // nobody has it yet
  final VoidCallback onDone;

  @override
  State<PasswordField> createState() => _PasswordFieldState();
}

class _PasswordFieldState extends State<PasswordField> {
  bool _hidden = true;

  @override
  Widget build(BuildContext context) => TextField(
    controller: widget.controller,
    obscureText: _hidden,
    autocorrect: false,
    enableSuggestions: false,
    onSubmitted: (_) => widget.onDone(),
    autofillHints: widget.fresh ? const [AutofillHints.newPassword] : null,
    decoration: InputDecoration(
      labelText: widget.title,
      helperText: widget.help,
      suffixIcon: IconButton(
        tooltip: _hidden ? tr('Показать пароль', 'Show the password') : tr('Скрыть пароль', 'Hide the password'),
        onPressed: () => setState(() => _hidden = !_hidden),
        icon: Icon(_hidden ? Icons.visibility_outlined : Icons.visibility_off_outlined),
      ),
    ),
  );
}

class _LogScreen extends StatelessWidget {
  const _LogScreen();

  @override
  Widget build(BuildContext context) => Page2(
    title: tr('Подробный журнал', 'The whole log'),
    bottom: BigButton(
      tr('Скопировать', 'Copy'),
      quiet: true,
      onPressed: () async {
        await Clipboard.setData(ClipboardData(text: context.model.setup.log));
        if (context.mounted) say(context, tr('Скопировано', 'Copied'));
      },
    ),
    children: [
      SelectableText(context.model.setup.log, style: Styles.small(context).merge(monospace).copyWith(fontSize: 12)),
    ],
  );
}
