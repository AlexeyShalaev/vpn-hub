import 'dart:async';
import 'dart:io' show IOException;

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:qr/qr.dart';

import '../api.dart';
import '../browser.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../pairing.dart';
import '../tv.dart';
import '../ui.dart';
import 'connect.dart';
import 'move.dart';
import 'own.dart';

/// The first screen on a television: a code for the phone. The television listens for the phone only while this is seen.
class TvScreen extends StatefulWidget {
  const TvScreen({super.key});

  @override
  State<TvScreen> createState() => _TvScreenState();
}

class _TvScreenState extends State<TvScreen> with WidgetsBindingObserver {
  TvWait? _wait;
  List<String> _at = const [];
  bool _awake = true, _looking = false, _looked = false;
  DateTime _since = DateTime.now();
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _timer = Timer.periodic(const Duration(seconds: 4), (_) => _look());
    WidgetsBinding.instance.addPostFrameCallback((_) => _look());
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _timer?.cancel();
    _wait?.close();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _awake = state == AppLifecycleState.resumed || state == AppLifecycleState.inactive;
    _look();
  }

  /// A new code when the network has changed, and after a while: somebody may have photographed the last one.
  Future<void> _look() async {
    if (_looking || !mounted) return;
    if (!_awake || !(ModalRoute.of(context)?.isCurrent ?? true)) return _close();
    _looking = true;
    try {
      final at = await homeAddresses();
      final old = _wait != null && DateTime.now().difference(_since).inMinutes >= 30;
      if (!mounted || (_looked && !old && listEquals(at, _at) && (_wait != null || at.isEmpty))) return;
      _close();
      final next = at.isEmpty ? null : await TvWait.open(context.model.device['name'] ?? '', at, _answered);
      if (!mounted || !_awake) return next?.close();
      setState(() {
        _wait = next;
        _at = at;
        _since = DateTime.now();
        _looked = true;
      });
    } on IOException {
      // once more in some seconds
    } finally {
      _looking = false;
    }
  }

  void _close() {
    _wait?.close();
    _wait = null;
  }

  void _answered(BrowserAnswer answer) {
    if (mounted) _open(ConfirmScreen((url: answer.url, code: answer.code), secret: answer.secret));
  }

  Future<void> _open(Widget screen) async {
    _close();
    await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => screen));
    await _look();
  }

  @override
  Widget build(BuildContext context) {
    final call = _wait?.call;
    return CodeScreen(
      code: call == null ? null : tvCode(call),
      number: call == null ? null : tvNumber(call.challenge),
      title: tr('Подключите телевизор', 'Connect the TV'),
      instead: _looked && _at.isEmpty
          ? tr(
              'Телевизор не подключён к домашней сети. Подключите его в настройках телевизора, и здесь появится код.',
              'The TV is not in a home network. Connect it in the settings of the TV, and the code appears here.',
            )
          : null,
      steps: [
        tr('Наведите камеру телефона на код', 'Point the camera of your phone at the code'),
        tr('Подтвердите на телефоне', 'Say yes on the phone'),
        tr('Нажмите «ОК» на пульте', 'Press OK on the remote'),
      ],
      note: tr(
        'На телефоне нужен VPN Hub, и телефон должен быть в том же Wi-Fi. Если это не так, введите адрес хаба.',
        'The phone needs VPN Hub and the same Wi-Fi. If it has not, enter the address of the hub.',
      ),
      button: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          BigButton(
            tr('Ввести адрес хаба', 'Enter the address'),
            first: true,
            quiet: true,
            onPressed: () => _open(const AddressScreen()),
          ),
          if (!context.model.started) ...[
            const SizedBox(height: 10),
            BigButton(tr('Хаба нет', 'I have no hub'), quiet: true, onPressed: () => _open(const WithoutHubScreen())),
          ],
        ],
      ),
    );
  }
}

/// A key is long for a remote, so it comes from a phone or a computer.
class WithoutHubScreen extends StatelessWidget {
  const WithoutHubScreen({super.key});

  @override
  Widget build(BuildContext context) => Page2(
    title: tr('Без хаба', 'Without a hub'),
    intro: tr(
      'Хватит ключа или подписки. Проще всего добавить их в VPN Hub на телефоне или компьютере и перенести сюда.',
      'A key or a subscription is enough. The easiest way is to add it to VPN Hub on a phone or a computer and move it here.',
    ),
    children: [
      Rows([
        RowTile(
          tr('Перенести с телефона или компьютера', 'Move from a phone or a computer'),
          subtitle: tr('Здесь появится код', 'A code appears here'),
          onTap: () => Navigator.pushReplacement(
            context,
            MaterialPageRoute<void>(builder: (_) => const MoveScreen(gives: false)),
          ),
        ),
        RowTile(
          addServerText,
          subtitle: tr('Набрать пультом', 'Type it with the remote'),
          onTap: () => addOwn(context),
        ),
      ]),
    ],
  );
}

/// The same for a phone in another network or without the app: the code leads straight to the page of the hub, and the
/// hub keeps the answer until this television comes for it with its secret.
class TvHubScreen extends StatefulWidget {
  const TvHubScreen(this.url, {super.key});
  final String url;

  @override
  State<TvHubScreen> createState() => _TvHubScreenState();
}

class _TvHubScreenState extends State<TvHubScreen> {
  final _secret = newSecret();
  Timer? _timer;
  bool _asking = false;

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(const Duration(seconds: 4), (_) => _ask());
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _ask() async {
    if (_asking) return;
    _asking = true;
    try {
      final code = await Api.waiting(widget.url, _secret);
      if (code == null || !mounted) return;
      _timer?.cancel(); // the hub gives it once
      await Navigator.pushReplacement(
        context,
        MaterialPageRoute<void>(builder: (_) => ConfirmScreen((url: widget.url, code: code), secret: _secret)),
      );
    } on ApiError {
      // once more in some seconds
    } finally {
      _asking = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final challenge = challengeOf(_secret);
    return CodeScreen(
      code: tvHubPage(widget.url, challenge, context.model.device['name'] ?? ''),
      number: tvNumber(challenge),
      title: hostOf(widget.url),
      steps: [
        tr('Наведите камеру телефона на код', 'Point the camera of your phone at the code'),
        tr('Войдите в хаб и подтвердите', 'Sign in to the hub and say yes'),
        tr('Нажмите «ОК» на пульте', 'Press OK on the remote'),
      ],
      note: tr('Подойдёт любой телефон с интернетом.', 'Any phone with internet will do.'),
      button: BigButton(
        tr('Ввести код из панели', 'Enter a code from the panel'),
        first: true,
        quiet: true,
        onPressed: () => Navigator.pushReplacement(
          context,
          MaterialPageRoute<void>(builder: (_) => AddressScreen(known: widget.url)),
        ),
      ),
    );
  }
}

/// A large code on the left, what to do with it on the right.
class CodeScreen extends StatelessWidget {
  const CodeScreen({
    super.key,
    required this.code,
    required this.number,
    required this.title,
    required this.steps,
    required this.note,
    required this.button,
    this.instead,
  });
  final String? code, number, instead; // [instead] stands in the place of the code
  final String title, note;
  final List<String> steps;
  final Widget button;

  @override
  Widget build(BuildContext context) => Scaffold(
    body: Padding(
      padding: const EdgeInsets.fromLTRB(48, 32, 48, 32),
      child: Row(
        children: [
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 476),
            child: AspectRatio(aspectRatio: 1, child: CodePicture(code, instead: instead)),
          ),
          const SizedBox(width: 48),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Expanded(
                  // smaller rather than cut off when the letters of the television are large
                  child: LayoutBuilder(
                    builder: (context, room) => FittedBox(
                      fit: BoxFit.scaleDown,
                      alignment: Alignment.topLeft,
                      child: SizedBox(
                        width: room.maxWidth,
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            const SizedBox(height: 4),
                            Row(
                              children: [
                                const Logo(size: 30),
                                const SizedBox(width: 10),
                                Text('VPN Hub', style: Styles.row.copyWith(fontWeight: FontWeight.w600)),
                              ],
                            ),
                            const SizedBox(height: 20),
                            Semantics(
                              header: true,
                              child: Text(title, maxLines: 2, overflow: TextOverflow.ellipsis, style: Styles.title),
                            ),
                            const SizedBox(height: 18),
                            for (final (i, step) in steps.indexed)
                              Padding(
                                padding: const EdgeInsets.only(bottom: 12),
                                child: Row(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    SizedBox(
                                      width: 28,
                                      child: Text('${i + 1}', style: Styles.row.copyWith(color: context.c.text2)),
                                    ),
                                    Expanded(child: Text(step, style: Styles.row)),
                                  ],
                                ),
                              ),
                            if (number != null) ...[
                              const SizedBox(height: 6),
                              Text(
                                tr('На телефоне будет то же число', 'The phone shows the same number'),
                                style: Styles.small(context),
                              ),
                              Text(
                                number!,
                                style: Styles.title.copyWith(
                                  fontSize: 38,
                                  fontFeatures: const [FontFeature.tabularFigures()],
                                ),
                              ),
                            ],
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
                const SizedBox(height: 10),
                Text(note, style: Styles.small(context)),
                const SizedBox(height: 14),
                button,
              ],
            ),
          ),
        ],
      ),
    ),
  );
}

/// A code for the camera, or [instead] in its place.
class CodePicture extends StatelessWidget {
  const CodePicture(this.code, {super.key, this.instead});
  final String? code, instead;

  @override
  Widget build(BuildContext context) => Semantics(
    image: true,
    label: tr('Код для камеры телефона', 'The code for the camera of a phone'),
    child: Container(
      padding: const EdgeInsets.all(26), // a code needs a light margin
      decoration: BoxDecoration(
        color: instead == null ? Colors.white : context.c.surface,
        borderRadius: BorderRadius.circular(24),
      ),
      child: switch (code) {
        final text? => CustomPaint(painter: _QrPainter(text)),
        null => Center(
          child: instead == null
              ? const CircularProgressIndicator(color: Colors.black26) // the card is white in both themes
              : Text(instead!, textAlign: TextAlign.center, style: Styles.row),
        ),
      },
    ),
  );
}

class _QrPainter extends CustomPainter {
  _QrPainter(this.text)
    : _code = QrImage(QrCode(payload: QrPayload.fromString(text), errorCorrectLevel: QrErrorCorrectLevel.low));
  final String text;
  final QrImage _code;

  @override
  void paint(Canvas canvas, Size size) {
    final n = _code.moduleCount, step = size.shortestSide / n, dark = Paint()..color = Colors.black;
    for (var y = 0; y < n; y++) {
      for (var x = 0; x < n; x++) {
        // a hair wider, or light lines stay between them
        if (_code.isDark(y, x)) canvas.drawRect(Rect.fromLTWH(x * step, y * step, step + 0.3, step + 0.3), dark);
      }
    }
  }

  @override
  bool shouldRepaint(_QrPainter old) => old.text != text;
}

/// On the phone: a television shows a code, and one of the hubs of this phone takes it in.
class ConnectTvScreen extends StatefulWidget {
  const ConnectTvScreen(this.call, {super.key});
  final TvCall call;

  @override
  State<ConnectTvScreen> createState() => _ConnectTvScreenState();
}

enum _Step { looking, ready, silent, asking, sending, done }

class _ConnectTvScreenState extends State<ConnectTvScreen> {
  _Step _step = _Step.looking;
  Hub? _hub;
  BrowserSignIn? _browser;
  Invitation? _answer; // of the hub, until the television has taken it
  String? _error;

  @override
  void initState() {
    super.initState();
    _look();
  }

  @override
  void dispose() {
    _browser?.cancel();
    super.dispose();
  }

  Future<void> _look() async {
    setState(() => _step = _Step.looking);
    final there = await tellTv(widget.call, null);
    if (mounted) setState(() => _step = there == TvReply.taken ? _Step.ready : _Step.silent);
  }

  Future<void> _ask(Hub hub) async {
    _browser?.cancel();
    final browser = _browser = BrowserSignIn.forTv(hub.at, widget.call);
    setState(() {
      _step = _Step.asking;
      _error = null;
    });
    try {
      await browser.open('', _answered);
    } on PlatformException {
      if (!mounted) return;
      setState(() {
        _step = _Step.ready;
        _error = tr('Браузер не открылся', 'The browser did not open');
      });
    }
  }

  void _answered(Object answer) {
    if (!mounted) return;
    if (answer is BrowserAnswer) {
      _answer = (url: answer.url, code: answer.code);
      _send();
    } else {
      setState(() => _error = (answer as ApiError).message);
    }
  }

  Future<void> _send() async {
    setState(() {
      _step = _Step.sending;
      _error = null;
    });
    final reply = await tellTv(widget.call, _answer);
    if (!mounted) return;
    setState(() {
      _step = reply == TvReply.taken ? _Step.done : _Step.asking;
      if (reply != TvReply.silent) _answer = null;
      _error = switch (reply) {
        TvReply.taken => null,
        TvReply.refused => tr(
          'Телевизор уже показывает другой код. Отсканируйте его заново',
          'The TV shows another code by now. Scan it again',
        ),
        TvReply.silent => tr(
          'Телевизор не ответил. Проверьте, что он включён и на нём открыт VPN Hub',
          'The TV did not answer. Check that it is on and shows VPN Hub',
        ),
      };
    });
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, hubs = model.hubs, name = widget.call.name;
    final hub = _hub ?? (hubs.isEmpty ? null : model.active ?? hubs.first);
    final tv = name.isEmpty ? tr('телевизор', 'the TV') : tr('«$name»', name);
    void leave() => Navigator.popUntil(context, (route) => route.isFirst);

    if (hub == null) {
      return Page2(
        title: tr('Подключить $tv?', 'Connect $tv?'),
        intro: tr(
          'Сначала подключите к хабу этот телефон, потом отсканируйте код ещё раз. Если приложение на телефоне не нужно, выберите на телевизоре «Ввести адрес хаба».',
          'First connect this phone to a hub, then scan the code again. If you do not need the app on the phone, choose "Enter the address" on the TV.',
        ),
        bottom: BigButton(tr('Понятно', 'Got it'), onPressed: leave),
        children: const [],
      );
    }
    if (_step == _Step.done) {
      return Page2(
        title: tr('Нажмите «ОК» на пульте', 'Press OK on the remote'),
        intro: tr(
          'Телевизор уже спрашивает, подключить ли его к «${hub.name}». Дальше он всё сделает сам.',
          'The TV asks now whether to connect to ${hub.name}. It does the rest by itself.',
        ),
        bottom: BigButton(tr('Готово', 'Done'), onPressed: leave),
        children: const [],
      );
    }
    final busy = _step == _Step.looking || _step == _Step.sending;
    return Page2(
      title: tr('Подключить $tv?', 'Connect $tv?'),
      intro: tr(
        'Телевизор получит доступ к серверам этого хаба, как ещё одно ваше устройство. Подключайте только свой.',
        'The TV gets access to the servers of this hub as one more device of yours. Connect only your own.',
      ),
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          BigButton(
            _step == _Step.silent || _answer != null
                ? tr('Попробовать ещё раз', 'Try again')
                : tr('Подключить', 'Connect'),
            busy: busy,
            onPressed: () => _step == _Step.silent
                ? _look()
                : _answer != null
                ? _send()
                : _ask(hub),
          ),
          const SizedBox(height: 10),
          BigButton(tr('Отмена', 'Cancel'), quiet: true, onPressed: () => Navigator.pop(context)),
        ],
      ),
      children: [
        Rows([
          RowTile(
            tvNumber(widget.call.challenge),
            subtitle: tr('Такое же число должно быть на телевизоре', 'The TV must show the same number'),
          ),
        ]),
        if (hubs.length > 1)
          Rows(title: tr('К какому хабу', 'To which hub'), [
            for (final one in hubs)
              ChoiceTile(
                one.name,
                subtitle: one.name == hostOf(one.url) ? null : hostOf(one.url),
                selected: one == hub,
                onTap: () => setState(() {
                  _hub = one;
                  _answer = null;
                }),
              ),
          ])
        else
          Rows([RowTile(hub.name, subtitle: tr('Хаб', 'Hub'))]),
        if (_step == _Step.asking && _error == null)
          Text(
            tr(
              'Подтвердите на открывшейся странице хаба. Если она закрылась, нажмите «Подключить» ещё раз.',
              'Say yes on the page of the hub that has opened. If it is closed, press "Connect" once more.',
            ),
            style: Styles.small(context),
          ),
        if (_step == _Step.silent)
          ErrorText(
            tr(
              'Телефон не видит этот телевизор. Оба должны быть в одном Wi-Fi, а на телевизоре открыт код. Если Wi-Fi разный, выберите на телевизоре «Ввести адрес хаба».',
              'The phone does not see this TV. Both must be in the same Wi-Fi, and the code must be on the screen. If the networks differ, choose "Enter the address" on the TV.',
            ),
          ),
        if (_error != null) ErrorText(_error!),
      ],
    );
  }
}

/// From the camera of the app to the question above.
Future<void> scanTv(BuildContext context) async {
  final found = await Navigator.push<TvCall>(
    context,
    MaterialPageRoute(
      builder: (_) => ScanScreen(
        read: parseTv,
        hint: tr('Наведите камеру на код на телевизоре', 'Point the camera at the code on the TV'),
        wrong: tr('Это другой код. Откройте VPN Hub на телевизоре', 'This is another code. Open VPN Hub on the TV'),
        instead: tr('Выберите на телевизоре «Ввести адрес хаба».', 'Choose "Enter the address" on the TV.'),
      ),
    ),
  );
  if (found != null && context.mounted) {
    await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => ConnectTvScreen(found)));
  }
}
