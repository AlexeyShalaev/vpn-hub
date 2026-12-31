import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../api.dart';
import '../browser.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../moving.dart';
import '../native.dart';
import '../pairing.dart';
import '../setup.dart';
import '../tv.dart';
import '../ui.dart';
import '../words.dart';
import 'move.dart';
import 'own.dart';
import 'setup.dart';
import 'tv.dart';

/// The first screen: a hub, a key of one's own, or another device. An iPhone knows only hubs, and a television shows a code.
class StartScreen extends StatelessWidget {
  const StartScreen({super.key});

  @override
  Widget build(BuildContext context) {
    if (onTv) return const TvScreen();
    if (onIPhone) return const ConnectScreen();
    void open(Widget screen) => Navigator.push(context, MaterialPageRoute<void>(builder: (_) => screen));
    return Scaffold(
      body: SafeArea(
        child: ListView(
          padding: EdgeInsets.fromLTRB(20, onComputer ? 14 : 20, 20, 24),
          children: [
            Row(
              children: [
                Logo(size: onComputer ? 24 : 28),
                const SizedBox(width: 10),
                Text('VPN Hub', style: Styles.row.copyWith(fontWeight: FontWeight.w600)),
              ],
            ),
            SizedBox(height: onComputer ? 22 : 32),
            Semantics(header: true, child: Text(tr('С чего начнём?', 'Where do we start?'), style: Styles.title)),
            const SizedBox(height: 18),
            Rows(
              title: tr('Есть хаб', 'With a hub'),
              note: [
                tr(
                  'Хаб — это сервер с панелью VPN Hub: ваш или того, кто дал вам VPN. Ключи и новые серверы приходят от него сами.',
                  'A hub is a server with the VPN Hub panel: yours, or of the person who gave you the VPN. Keys and new servers come from it by themselves.',
                ),
                if (!onComputer)
                  trDevice(
                    'Панель открыта на этом телефоне? Нажмите в ней «Открыть в приложении».',
                    'Is the panel open on this phone? Tap "Open in the app" there.',
                  ),
              ].join(' '),
              [
                if (!onComputer)
                  RowTile(
                    tr('Сканировать код', 'Scan the code'),
                    subtitle: tr('Из панели или с другого устройства', 'Of the panel or of another device'),
                    leading: const Icon(Icons.qr_code_scanner_rounded),
                    onTap: () => _scan(context, own: true),
                  ),
                RowTile(
                  connectHubText,
                  subtitle: tr('По адресу панели', 'With the address of the panel'),
                  leading: const Icon(Icons.home_outlined),
                  onTap: () => open(const AddressScreen()),
                ),
              ],
            ),
            Rows(title: tr('Хаба нет', 'Without a hub'), [
              const SetupTile(),
              RowTile(
                addServerText,
                subtitle: tr(
                  'От друга, продавца VPN или из другой программы',
                  'Of a friend, a seller or another program',
                ),
                leading: const Icon(Icons.vpn_key_outlined),
                onTap: () => addOwn(context),
              ),
            ]),
            Rows([
              RowTile(
                moveHereText,
                subtitle: tr('Свои подключения и настройки', 'Your own connections and settings'),
                leading: const Icon(Icons.devices_rounded),
                onTap: () => open(const MoveScreen(gives: false)),
              ),
            ]),
          ],
        ),
      ),
    );
  }
}

String get connectHubText => tr('Подключиться к хабу', 'Connect to a hub');
String get moveHereText => tr('Перенести с другого устройства', 'Move from another device');

/// For one more hub, or the first one of a device that has lived without.
class AddHubScreen extends StatelessWidget {
  const AddHubScreen({super.key});

  @override
  Widget build(BuildContext context) => onTv ? const TvScreen() : const ConnectScreen();
}

/// Reads a code of the panel or of another device. With [own] a key does too.
Future<void> _scan(BuildContext context, {bool own = false}) async {
  final hubs = [for (final hub in context.model.hubs) ...context.model.addressesOf(hub)];
  final found = await Navigator.push<Object>(
    context,
    MaterialPageRoute(
      builder: (_) => ScanScreen<Object>(
        read: (text) =>
            parseInvitation(text) ??
            parseTv(text) ??
            parseMove(text) ??
            (isTvHubPage(text, hubs) ? text : null) ??
            (own && ownKey(text) != null ? (key: text) : null),
        hint: own
            ? tr(
                'Наведите камеру на код в панели, на другом устройстве или на QR-код ключа',
                'Point the camera at the code in the panel, on another device, or at the QR code of a key',
              )
            : tr('Наведите камеру на код в панели', 'Point the camera at the code in the panel'),
        wrong: own
            ? tr('Это другой код, в нём нет ни хаба, ни ключа', 'This is another code, it has neither a hub nor a key')
            : tr(
                'Это другой код. Нужен код из панели VPN Hub',
                'This is another code. Use the one from the VPN Hub panel',
              ),
        instead: tr('Введите адрес хаба вручную.', 'Enter the address of the hub.'),
      ),
    ),
  );
  if (!context.mounted) return;
  switch (found) {
    case final Invitation invitation:
      await Navigator.push(context, MaterialPageRoute(builder: (_) => ConfirmScreen(invitation)));
    case final TvCall call:
      await Navigator.push(context, MaterialPageRoute(builder: (_) => ConnectTvScreen(call)));
    case final MoveCall call:
      await Navigator.push(context, MaterialPageRoute(builder: (_) => MoveScreen.met(call)));
    case (key: final String text):
      await takeOwn(context, text);
    case final String page:
      await Native.openUrl(page);
  }
}

/// Ways to connect a hub: scan the code from the panel, or type the address.
class ConnectScreen extends StatelessWidget {
  const ConnectScreen({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: Navigator.canPop(context) ? AppBar(backgroundColor: context.c.bg, toolbarHeight: 52) : null,
    body: SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 20, 20, 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Expanded(
              child: Center(
                child: SingleChildScrollView(
                  child: Column(
                    children: [
                      const Logo(size: 84),
                      const SizedBox(height: 28),
                      Text(tr('Подключите хаб', 'Connect a hub'), style: Styles.title, textAlign: TextAlign.center),
                      const SizedBox(height: 10),
                      Text(
                        onComputer
                            ? tr(
                                'Введите адрес панели и войдите. Серверы и ключи появятся здесь сами.',
                                'Enter the address of the panel and sign in. Servers and keys will appear here by themselves.',
                              )
                            : tr(
                                'Нажмите в панели «Добавить устройство» и отсканируйте код. Серверы и ключи появятся здесь сами.',
                                'Tap "Add device" in the panel and scan the code. Servers and keys will appear here by themselves.',
                              ),
                        textAlign: TextAlign.center,
                        style: Styles.body(context),
                      ),
                    ],
                  ),
                ),
              ),
            ),
            if (!onComputer) ...[
              BigButton(tr('Сканировать код', 'Scan the code'), onPressed: () => _scan(context)),
              const SizedBox(height: 10),
            ],
            BigButton(
              tr('Ввести адрес хаба', 'Enter the address'),
              quiet: !onComputer,
              onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const AddressScreen())),
            ),
            if (canSetup) ...[
              const SizedBox(height: 10),
              BigButton(
                context.model.settingUp
                    ? tr('Вернуться к установке', 'Back to the installation')
                    : tr('Поставить свой хаб на сервер', 'Put a hub of your own on a server'),
                quiet: true,
                onPressed: () => Navigator.push(
                  context,
                  MaterialPageRoute<void>(
                    builder: (_) => context.model.settingUp ? const SetupScreen() : const ServerScreen(),
                  ),
                ),
              ),
            ],
            const SizedBox(height: 10),
            Text(
              trDevice(
                'Панель открыта на этом телефоне? Нажмите в ней «Открыть в приложении».',
                'Is the panel open on this phone? Tap "Open in the app" there.',
              ),
              textAlign: TextAlign.center,
              style: Styles.small(context),
            ),
          ],
        ),
      ),
    ),
  );
}

/// Looks for a code with the camera, until [read] understands one.
class ScanScreen<T extends Object> extends StatefulWidget {
  const ScanScreen({super.key, required this.read, required this.hint, required this.wrong, required this.instead});
  final T? Function(String text) read;
  final String hint, wrong;
  final String instead; // what to do without a camera

  @override
  State<ScanScreen<T>> createState() => _ScanScreenState<T>();
}

class _ScanScreenState<T extends Object> extends State<ScanScreen<T>> {
  bool _found = false, _wrong = false;

  void _detected(BarcodeCapture capture) {
    if (_found || !mounted) return;
    for (final code in capture.barcodes) {
      if (widget.read(code.rawValue ?? '') case final found?) {
        _found = true;
        return Navigator.pop(context, found);
      }
    }
    if (!_wrong) setState(() => _wrong = true);
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    backgroundColor: Colors.black,
    appBar: AppBar(backgroundColor: Colors.black, foregroundColor: Colors.white, toolbarHeight: 52),
    body: Stack(
      fit: StackFit.expand,
      children: [
        MobileScanner(
          onDetect: _detected,
          overlayBuilder: (context, _) => Align(
            alignment: Alignment.bottomCenter,
            child: SafeArea(
              child: Container(
                margin: const EdgeInsets.all(24),
                padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
                decoration: BoxDecoration(color: Colors.black87, borderRadius: BorderRadius.circular(14)),
                child: Text(
                  _wrong ? widget.wrong : widget.hint,
                  textAlign: TextAlign.center,
                  style: const TextStyle(color: Colors.white, fontSize: 16),
                ),
              ),
            ),
          ),
          errorBuilder: (context, error) => Center(
            child: Padding(
              padding: const EdgeInsets.all(32),
              child: Text(
                error.errorCode == MobileScannerErrorCode.permissionDenied
                    ? trDevice(
                        'Нет доступа к камере. Разрешите его в настройках телефона. Или так: ${widget.instead}',
                        'No access to the camera. Allow it in the phone settings. Or: ${widget.instead}',
                      )
                    : tr('Камера не открылась. ${widget.instead}', 'The camera did not open. ${widget.instead}'),
                textAlign: TextAlign.center,
                style: const TextStyle(color: Colors.white, fontSize: 17, height: 1.4),
              ),
            ),
          ),
        ),
      ],
    ),
  );
}

/// The address, then the phone and password or the code.
class AddressScreen extends StatefulWidget {
  const AddressScreen({super.key, this.known, this.start});
  final String? known; // the hub of a television that asks only for a code
  final String? start; // the person has chosen this hub already

  @override
  State<AddressScreen> createState() => _AddressScreenState();
}

class _AddressScreenState extends State<AddressScreen> {
  final _address = TextEditingController(), _phone = TextEditingController();
  final _password = TextEditingController(), _code = TextEditingController();
  late String? _url = widget.known;
  String? _error;
  BrowserSignIn? _browser; // null for a hub without a page for this
  bool _busy = false, _opened = false, _hidden = true;
  bool _byCode = onTv; // a password is long for a remote

  @override
  void initState() {
    super.initState();
    if (widget.start case final start?) {
      _address.text = start;
      WidgetsBinding.instance.addPostFrameCallback((_) => _next());
    }
  }

  @override
  void dispose() {
    _browser?.cancel();
    for (final c in [_address, _phone, _password, _code]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _next() => _try(() async {
    if (_url == null) {
      final (:url, :browser, :waiting) = await Api.find(_address.text);
      if (!mounted) return;
      if (onTv && waiting) {
        await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => TvHubScreen(url)));
        return;
      }
      setState(() {
        _url = url;
        _browser = browser && !onTv ? BrowserSignIn(url) : null;
      });
    } else {
      final model = context.model;
      await _add(
        _byCode
            ? Api.pair((url: _url!, code: _code.text.trim()), model.device)
            : Api.login(_url!, _phone.text.trim(), _password.text, model.device),
      );
    }
  });

  Future<void> _openBrowser() async {
    final model = context.model;
    setState(() {
      _error = null;
      _opened = true; // Linux may tell about the browser only after it is closed
    });
    try {
      await _browser!.open(model.device['name'] ?? '', _answered);
    } on PlatformException {
      if (mounted) {
        setState(() {
          _opened = false;
          _error = tr(
            'Браузер не открылся. Войдите с телефоном и паролем',
            'The browser did not open. Sign in with the phone and password',
          );
        });
      }
    }
  }

  void _answered(Object answer) {
    if (!mounted) return;
    if (answer is BrowserAnswer) {
      // the code is spent now, whatever comes of it
      setState(() {
        _browser = BrowserSignIn(_url!);
        _opened = false;
      });
      _try(() => _add(Api.pairFromBrowser(answer, context.model.device)));
    } else {
      setState(() => _error = (answer as ApiError).message);
    }
  }

  Future<void> _add(Future<Hub> connecting) async {
    final model = context.model, hub = await connecting;
    await model.add(hub, keepSites: true);
    if (mounted) openPreparing(context, hub);
  }

  Future<void> _try(Future<void> Function() what) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await what();
    } on ApiError catch (e) {
      if (mounted) setState(() => _error = _explained(context.model, _url, e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  void _back() => setState(() {
    _browser?.cancel();
    _browser = null;
    _opened = false;
    _url = null;
    _error = null;
  });

  @override
  Widget build(BuildContext context) => PopScope(
    canPop: _url == widget.known,
    onPopInvokedWithResult: (popped, _) => popped ? null : _back(),
    child: Page2(
      key: ValueKey('$_url$_byCode'),
      title: _url == null ? tr('Адрес хаба', 'Address of the hub') : hostOf(_url!),
      intro: _url == null
          ? tr('Тот же адрес, по которому открывается панель.', 'The address that opens the panel.')
          : _byCode
          ? onTv
                ? tr(
                    'Нажмите в панели «Добавить устройство» и введите код, который она покажет.',
                    'Press "Add device" in the panel and enter the code that it shows.',
                  )
                : tr('Введите код из панели.', 'Enter the code from the panel.')
          : tr('Войдите так же, как в панель.', 'Sign in the same way as in the panel.'),
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          BigButton(
            _url == null ? tr('Продолжить', 'Continue') : tr('Подключить', 'Connect'),
            quiet: _browser != null && !_byCode, // the browser is the easier way
            onPressed: _next,
            busy: _busy,
          ),
          if (_url != null) ...[
            const SizedBox(height: 10),
            BigButton(
              _byCode
                  ? tr('Войти по паролю', 'Use the password')
                  : tr('Ввести код из панели', 'Enter a code from the panel'),
              quiet: true,
              onPressed: () => setState(() {
                _byCode = !_byCode;
                _error = null;
              }),
            ),
          ],
        ],
      ),
      children: [
        if (_url == null)
          TextField(
            controller: _address,
            autofocus: true,
            autocorrect: false,
            keyboardType: TextInputType.url,
            onSubmitted: (_) => _next(),
            decoration: const InputDecoration(hintText: 'hub.example.com'),
          )
        else if (_byCode)
          TextField(
            controller: _code,
            autofocus: true,
            autocorrect: false,
            textCapitalization: TextCapitalization.characters,
            onSubmitted: (_) => _next(),
            decoration: InputDecoration(labelText: tr('Код', 'Code')),
          )
        else
          AutofillGroup(
            child: Column(
              children: [
                if (_browser != null) ...[
                  BigButton(
                    _opened
                        ? tr('Открыть браузер ещё раз', 'Open the browser again')
                        : tr('Войти через браузер', 'Sign in with the browser'),
                    onPressed: _busy ? null : _openBrowser,
                  ),
                  const SizedBox(height: 8),
                  Text(
                    _opened
                        ? tr(
                            'Войдите на открывшейся странице и нажмите «Подключить». Приложение продолжит само.',
                            'Sign in on the page that has opened and press "Connect". The app will go on by itself.',
                          )
                        : tr(
                            'По лицу или отпечатку, если в панели есть ключ доступа. Пароль тоже подойдёт.',
                            'With your face or fingerprint if the panel has your passkey. The password works there too.',
                          ),
                    textAlign: TextAlign.center,
                    style: Styles.small(context),
                  ),
                  const SizedBox(height: 26),
                ],
                TextField(
                  controller: _phone,
                  autofocus: _browser == null,
                  keyboardType: TextInputType.phone,
                  textInputAction: TextInputAction.next,
                  autofillHints: const [AutofillHints.telephoneNumber, AutofillHints.username],
                  decoration: InputDecoration(labelText: tr('Телефон', 'Phone')),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: _password,
                  obscureText: _hidden,
                  onSubmitted: (_) => _next(),
                  autofillHints: const [AutofillHints.password],
                  decoration: InputDecoration(
                    labelText: tr('Пароль', 'Password'),
                    suffixIcon: onTv
                        ? null
                        : IconButton(
                            tooltip: _hidden
                                ? tr('Показать пароль', 'Show the password')
                                : tr('Скрыть пароль', 'Hide the password'),
                            onPressed: () => setState(() => _hidden = !_hidden),
                            icon: Icon(_hidden ? Icons.visibility_outlined : Icons.visibility_off_outlined),
                          ),
                  ),
                ),
              ],
            ),
          ),
        if (_error != null) ErrorText(_error!),
      ],
    ),
  );
}

/// The hub counts the connection that this phone already has, so a full account refuses to connect it again.
String _explained(AppModel model, String? url, ApiError e) =>
    !e.refused || !model.hubs.any((h) => model.addressesOf(h).contains(url))
    ? e.message
    : '${e.message}\n\n${tr('Этот хаб здесь уже подключён. Чтобы подключить его заново, сначала отключите его в «Настройки → Хабы».', 'This hub is already connected here. To connect it again, first disconnect it in Settings → Hubs.')}';

class ErrorText extends StatelessWidget {
  const ErrorText(this.text, {super.key});
  final String text;

  @override
  Widget build(BuildContext context) => Semantics(
    liveRegion: true,
    child: Padding(
      padding: const EdgeInsets.only(top: 14, left: 4),
      child: Text(text, style: TextStyle(color: context.c.danger, fontSize: 15, height: 1.35)),
    ),
  );
}

/// A link or a code can come from anybody, so the person always sees whose hub it is before anything happens.
class ConfirmScreen extends StatefulWidget {
  const ConfirmScreen(this.invitation, {super.key, this.secret = ''});
  final Invitation invitation;
  final String secret; // of a television, when the code was made for it alone

  @override
  State<ConfirmScreen> createState() => _ConfirmScreenState();
}

class _ConfirmScreenState extends State<ConfirmScreen> {
  ({String user, String device})? _preview;
  String? _error;
  bool _busy = false, _sites = true;

  @override
  void initState() {
    super.initState();
    _look();
  }

  Future<void> _look() async {
    setState(() => _error = null);
    try {
      final preview = await Api.preview(widget.invitation, secret: widget.secret);
      if (mounted) setState(() => _preview = preview);
    } on ApiError catch (e) {
      if (!mounted) return;
      // a hub before 0.27 tells nothing about such a code, so there is only its address to show
      final older = widget.secret.isNotEmpty && e.understood;
      setState(() => older ? _preview = (user: '', device: '') : _error = e.message);
    }
  }

  Future<void> _connect() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    final model = context.model;
    try {
      final (:url, :code) = widget.invitation;
      final user = _preview!.user;
      final hub = await (widget.secret.isEmpty
          ? Api.pair(widget.invitation, model.device, user: user)
          : Api.pairFromBrowser((url: url, code: code, secret: widget.secret), model.device, user: user));
      hub.hubSites = _sites;
      await model.add(hub);
      if (mounted) openPreparing(context, hub);
    } on ApiError catch (e) {
      if (mounted) {
        setState(() {
          _error = _explained(model, widget.invitation.url, e);
          _busy = false;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) => Page2(
    title: tr('Подключить этот хаб?', 'Connect this hub?'),
    intro: trDevice(
      'Интернет телефона пойдёт через серверы этого хаба. Подключайте только тот, чьему владельцу доверяете.',
      'The internet traffic of this phone will go through the servers of this hub. Connect it only if you trust its owner.',
    ),
    bottom: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (_preview == null && _error != null)
          BigButton(tr('Попробовать ещё раз', 'Try again'), first: true, onPressed: _look)
        else
          BigButton(tr('Подключить', 'Connect'), first: true, onPressed: _connect, busy: _busy || _preview == null),
        const SizedBox(height: 10),
        BigButton(tr('Отмена', 'Cancel'), quiet: true, onPressed: () => Navigator.pop(context)),
      ],
    ),
    children: [
      Rows([
        RowTile(hostOf(widget.invitation.url), subtitle: tr('Адрес', 'Address')),
        if (_preview case final p?) ...[
          if (p.user.isNotEmpty) RowTile(p.user, subtitle: tr('Учётная запись', 'Account')),
          RowTile(
            p.device.isEmpty ? context.model.device['name'] ?? '' : p.device,
            subtitle: tr('Устройство', 'Device'),
          ),
        ],
      ]),
      Rows([
        SwitchTile(
          tr('Список сайтов от хаба', 'List of sites from the hub'),
          subtitle: tr(
            'Сайты, которые владелец советует открывать мимо VPN',
            'Sites that the owner suggests opening past the VPN',
          ),
          on: _sites,
          onChanged: (on) => setState(() => _sites = on),
        ),
      ]),
      if (_error != null) ErrorText(_error!),
    ],
  );
}

void openPreparing(BuildContext context, Hub hub) => Navigator.pushAndRemoveUntil(
  context,
  MaterialPageRoute(builder: (_) => PreparingScreen(hub)),
  (route) => route.isFirst,
);

/// The hub creates keys on every server for this phone. That takes from seconds to a minute.
class PreparingScreen extends StatelessWidget {
  const PreparingScreen(this.hub, {super.key});
  final Hub hub;

  @override
  Widget build(BuildContext context) {
    final profile = context.model.profile(hub), servers = profile?.servers;
    final ready = servers?.where((s) => s.ready).length ?? 0;
    final silent = servers == null && context.model.offline.contains(hub.id);
    final done = ready > 0 && !profile!.preparing; // a server that will not be ready tells its reason
    final stuck = servers != null && servers.isNotEmpty && ready == 0 && !profile!.preparing;
    return Page2(
      title: servers?.isEmpty == true
          ? tr('Серверов пока нет', 'No servers yet')
          : done
          ? tr('Серверы готовы', 'The servers are ready')
          : stuck
          ? tr('Готовых серверов нет', 'No server is ready')
          : tr('Готовим серверы', 'Preparing the servers'),
      intro: servers?.isEmpty == true
          ? tr(
              'Хаб подключён, но доступных серверов у вас нет. Попросите владельца открыть доступ, серверы появятся сами.',
              'The hub is connected, but you have no access to servers. Ask the owner, and they will appear by themselves.',
            )
          : silent
          ? tr(
              'Хаб подключён, но сейчас не отвечает. Пробуем снова, ждать здесь не обязательно.',
              'The hub is connected but does not answer now. Trying again, you do not have to wait here.',
            )
          : stuck
          ? tr(
              'Хаб подключён, а причина указана у каждого сервера. Когда сервер заработает, он включится сам.',
              'The hub is connected, and every server below tells its reason. It will work here as soon as it is back.',
            )
          : trDevice(
              'Хаб создаёт для этого телефона отдельные ключи. Включить VPN можно, как только готов первый сервер.',
              'The hub creates separate keys for this phone. You can turn the VPN on once the first server is ready.',
            ),
      bottom: BigButton(
        tr('Продолжить', 'Continue'),
        first: true,
        onPressed: silent || (servers != null && (ready > 0 || !profile!.preparing))
            ? () => Navigator.popUntil(context, (r) => r.isFirst)
            : null,
      ),
      children: [
        if (servers == null)
          const Padding(
            padding: EdgeInsets.all(40),
            child: Center(child: CircularProgressIndicator()),
          )
        else if (servers.isNotEmpty)
          Rows(
            title: tr('Готово $ready из ${servers.length}', '$ready of ${servers.length} ready'),
            note: onComputer
                ? null
                : onIPhone
                ? tr(
                    'При первом включении iPhone спросит разрешение добавить VPN и код-пароль. Нажмите «Разрешить».',
                    'The first time, the iPhone asks for permission to add a VPN and for the passcode. Tap "Allow".',
                  )
                : trDevice(
                    'При первом включении телефон спросит разрешение добавить VPN. Нажмите «ОК».',
                    'The first time, the phone asks for permission to add a VPN. Tap "OK".',
                  ),
            [
              for (final s in servers)
                RowTile(
                  s.name,
                  subtitle: stateText(s.state, s.reason),
                  trailing: s.ready
                      ? Icon(Icons.check_circle_rounded, color: context.c.ok)
                      : s.state == 'preparing'
                      ? const SizedBox.square(dimension: 22, child: CircularProgressIndicator(strokeWidth: 2.5))
                      : Icon(Icons.remove_circle_outline_rounded, color: context.c.text2),
                ),
            ],
          ),
      ],
    );
  }
}
