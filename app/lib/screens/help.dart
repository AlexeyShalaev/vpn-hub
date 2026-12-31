import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../check.dart';
import '../help.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../ui.dart';
import 'others.dart';
import 'own.dart';
import 'servers.dart';
import 'hubs.dart';
import 'settings.dart';

/// Finds out what is wrong and offers one button for it. When that does not help, the person writes to the owner of
/// the hub, and the answer comes back here.
class HelpScreen extends StatefulWidget {
  const HelpScreen({super.key, this.check});

  /// What the connection check has just found, so it is not made twice.
  final ConnectionCheck? check;

  @override
  State<HelpScreen> createState() => _HelpScreenState();
}

class _HelpScreenState extends State<HelpScreen> {
  late final _look = widget.check ?? ConnectionCheck();
  bool _busy = false, _repaired = false;

  @override
  void initState() {
    super.initState();
    _look.addListener(_draw);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final model = context.model;
      if (model.asked case final hub?) unawaited(model.refresh(hub));
      if (!_look.done && !_look.running) unawaited(_look.run(model));
    });
  }

  @override
  void dispose() {
    _look.removeListener(_draw);
    if (widget.check == null) _look.dispose();
    super.dispose();
  }

  void _draw() => setState(() {});

  void _open(Widget screen) => Navigator.push(context, MaterialPageRoute<void>(builder: (_) => screen));

  Future<void> _work(Future<void> Function() work) async {
    setState(() => _busy = true);
    try {
      await work();
    } on ApiError catch (e) {
      if (mounted) say(context, e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _lookAgain() async {
    await Future<void>.delayed(const Duration(seconds: 3)); // the VPN connects meanwhile
    if (!mounted) return;
    _repaired = true;
    unawaited(_look.run(context.model));
  }

  Future<void> _repair(Finding finding) async {
    final model = context.model;
    switch (finding.repair) {
      case Repair.again:
        _repaired = false;
        await model.poll();
        await _look.run(model);
      case Repair.update:
        await offerUpdate(context, model.update!);
      case Repair.cities:
        _open(const ServersScreen());
      case Repair.hubs:
        _open(const HubsScreen());
      case Repair.others:
        _open(const OthersScreen());
      case Repair.own:
        _open(const OwnScreen());
      default:
        await _work(() async {
          await repair(model, finding, _look);
          await _lookAgain();
        });
    }
  }

  Future<void> _take(Hub hub, HelpRequest request) async {
    final model = context.model;
    if (request.offer['do'] != 'update') {
      return _work(() async {
        await takeOffer(model, hub, request);
        await _lookAgain();
        if (mounted) say(context, tr('Готово', 'Done'));
      });
    }
    await _work(() => model.checkUpdate(again: true));
    if (!mounted) return;
    model.update == null
        ? say(context, tr('У вас уже последняя версия', 'You have the latest version already'))
        : await offerUpdate(context, model.update!);
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, hub = model.asked, request = model.profile(hub)?.request;
    final finding = _look.done ? findTrouble(model, _look) : knownTrouble(model);
    final waits = request?.waits ?? true;
    final mended = _repaired && _look.done && finding?.trouble == Trouble.fine;
    void write() => _open(WriteScreen(check: _look));

    return Page2(
      title: helpText,
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (request != null && !waits) ...[
            if (offerText(model, hub!, request) case final offer? when !request.closed) ...[
              BigButton(offer, busy: _busy, onPressed: () => _take(hub, request)),
              const SizedBox(height: 10),
            ],
            BigButton(
              request.closed ? tr('Понятно', 'Got it') : tr('Всё работает, спасибо', 'It works, thanks'),
              quiet: true,
              onPressed: _busy ? null : () => _work(() => model.closeHelp(hub)),
            ),
            const SizedBox(height: 4),
            TextButton(
              onPressed: write,
              child: Text(tr('Не помогло, написать ещё раз', 'It did not help, write again')),
            ),
          ] else ...[
            if (finding != null && finding.repair != Repair.none) ...[
              BigButton(finding.button, busy: _busy || _look.running, onPressed: () => _repair(finding)),
              const SizedBox(height: 10),
            ],
            if (model.hubs.isNotEmpty) // or there is nobody to write to
              BigButton(
                request == null ? writeText : tr('Уже не нужно', 'No longer needed'),
                quiet: finding == null || finding.repair != Repair.none || request != null,
                onPressed: _busy
                    ? null
                    : request == null
                    ? write
                    : () => _work(() => model.closeHelp(hub!)),
              ),
          ],
        ],
      ),
      children: [
        if (request != null) _Request(request),
        if (waits)
          finding == null || _look.running && !_look.done && knownTrouble(model) == null
              ? _Card(
                  title: tr('Смотрим, в чём дело', 'Looking for the reason'),
                  text: tr('Это занимает до минуты.', 'This takes up to a minute.'),
                  leading: const SizedBox.square(dimension: 22, child: CircularProgressIndicator(strokeWidth: 2.5)),
                )
              : _Card(
                  title: mended ? tr('Готово, VPN работает', 'Done, the VPN works') : finding.title,
                  text: finding.text,
                  leading: finding.trouble == Trouble.fine
                      ? Icon(Icons.check_circle_rounded, color: context.c.ok)
                      : Icon(Icons.error_rounded, color: context.c.warn),
                ),
      ],
    );
  }
}

/// What the person wrote and what the owner answered.
class _Request extends StatelessWidget {
  const _Request(this.request);
  final HelpRequest request;

  @override
  Widget build(BuildContext context) {
    final words = helpWords(request.kind, request.text), answered = request.answeredAt;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (answered != null || request.closed)
          _Card(
            title: answered == null
                ? tr('Владелец отметил: решено', 'The owner marked it as solved')
                : tr('Владелец ответил', 'The owner has answered'),
            text: request.answer.isNotEmpty
                ? request.answer
                : request.offer.isNotEmpty
                ? tr('Попробуйте кнопку ниже.', 'Try the button below.')
                : '',
            large: true,
            leading: Icon(Icons.mark_chat_read_rounded, color: context.c.ok),
          )
        else
          _Card(
            title: tr('Отправлено ${ago(request.at)}', 'Sent ${ago(request.at)}'),
            text: tr('Ответ владельца появится здесь.', 'The answer of the owner appears here.'),
            leading: Icon(Icons.schedule_rounded, color: context.c.text2),
          ),
        if (words.isNotEmpty)
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 0, 4, 18),
            child: Text(tr('Вы писали: $words', 'You wrote: $words'), style: Styles.small(context)),
          ),
      ],
    );
  }
}

class _Card extends StatelessWidget {
  const _Card({required this.title, required this.text, required this.leading, this.large = false});
  final String title, text;
  final Widget leading;
  final bool large;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 14),
    child: Semantics(
      container: true,
      liveRegion: true,
      child: Material(
        color: context.c.surface,
        borderRadius: BorderRadius.circular(16),
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              leading,
              const SizedBox(width: 14),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(title, style: Styles.row.copyWith(fontWeight: FontWeight.w600)),
                    if (text.isNotEmpty) ...[
                      const SizedBox(height: 4),
                      ExcludeFocus(
                        excluding: onTv,
                        child: SelectionArea(
                          child: Text(
                            text,
                            style: large ? Styles.body(context).copyWith(color: context.c.text) : Styles.body(context),
                          ),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    ),
  );
}

String get writeText => tr('Написать владельцу', 'Write to the owner');

/// One line in own words, and below it everything that is sent. Nothing leaves the device before the button.
class WriteScreen extends StatefulWidget {
  const WriteScreen({super.key, required this.check});
  final ConnectionCheck check;

  @override
  State<WriteScreen> createState() => _WriteScreenState();
}

class _WriteScreenState extends State<WriteScreen> {
  final _text = TextEditingController();
  String _kind = '';
  bool _busy = false, _lost = false;

  @override
  void initState() {
    super.initState();
    widget.check.addListener(_draw);
    _text.addListener(_draw);
  }

  @override
  void dispose() {
    widget.check.removeListener(_draw);
    _text.dispose();
    super.dispose();
  }

  void _draw() => setState(() {});

  Future<void> _send(Map<String, Object> facts) async {
    final model = context.model;
    setState(() => _busy = true);
    try {
      await model.askForHelp(model.active!, _kind, _text.text.trim(), facts);
      if (!mounted) return;
      say(context, tr('Отправлено', 'Sent'));
      Navigator.pop(context);
    } on ApiError catch (e) {
      if (!mounted) return;
      if (e.understood) {
        say(context, e.message);
      } else {
        setState(() => _lost = true);
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _share(Map<String, Object> facts) async {
    final shared = await Native.share(helpLetter(context.model, facts, _kind, _text.text.trim()));
    if (!shared && mounted) {
      say(context, tr('Скопировано. Вставьте в сообщение владельцу', 'Copied. Paste it into a message to the owner'));
    }
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, profile = model.profile(model.active);
    final byHand = _lost || profile?.takesHelp != true || profile!.revoked;
    final facts = helpFacts(model, widget.check), words = helpWords(_kind, _text.text.trim());
    return Page2(
      title: writeText,
      intro: byHand && onTv
          ? tr(
              'Хаб сейчас не примет просьбу. Сфотографируйте этот экран и отправьте тому, кто дал вам VPN.',
              'The hub does not take requests now. Photograph this screen and send it to the person who gave you the VPN.',
            )
          : _lost
          ? tr(
              'Хаб сейчас не отвечает. Отправьте этот текст сами тому, кто дал вам VPN.',
              'The hub does not answer now. Send this text yourself to the person who gave you the VPN.',
            )
          : byHand
          ? tr(
              'Отправьте этот текст тому, кто дал вам VPN: этот хаб сам его не примет.',
              'Send this text to the person who gave you the VPN: this hub does not take it itself.',
            )
          : tr('Прочтёт тот, кто дал вам VPN.', 'The person who gave you the VPN reads it.'),
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          byHand && onTv
              ? const SizedBox()
              : byHand
              ? BigButton(
                  onComputer ? tr('Скопировать текст', 'Copy the text') : tr('Отправить через…', 'Send with…'),
                  onPressed: () => _share(facts),
                )
              : BigButton(tr('Отправить', 'Send'), busy: _busy, onPressed: () => _send(facts)),
          if (_lost) ...[
            const SizedBox(height: 10),
            BigButton(tr('Попробовать ещё раз', 'Try again'), quiet: true, busy: _busy, onPressed: () => _send(facts)),
          ],
        ],
      ),
      children: [
        Wrap(
          spacing: 8,
          runSpacing: onComputer ? 8 : 0, // on a phone each one has room to touch around it
          children: [
            for (final MapEntry(key: kind, value: text) in helpKinds.entries)
              ChoiceChip(
                label: Text(text),
                selected: _kind == kind,
                showCheckmark: false,
                onSelected: (on) => setState(() => _kind = on ? kind : ''),
              ),
          ],
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _text,
          minLines: 1,
          maxLines: 4,
          maxLength: 500,
          keyboardType: TextInputType.multiline,
          textCapitalization: TextCapitalization.sentences,
          decoration: InputDecoration(
            hintText: _kind == 'site'
                ? tr('Какой сайт? Можно не писать', 'Which site? You may leave this empty')
                : tr('Своими словами, если хочется', 'In your own words, if you like'),
            counterText: '',
          ),
        ),
        const SizedBox(height: 18),
        Rows(
          title: byHand && onTv ? null : tr('Будет отправлено', 'This will be sent'),
          note: byHand && onTv
              ? null
              : tr(
                  'Больше ничего: ни сайтов, ни адресов, ни названий сетей, ни ключей. И только когда вы нажмёте кнопку.',
                  'Nothing else: no sites, addresses, names of networks or keys. And only when you press the button.',
                ),
          [
            Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (words.isNotEmpty) Text(words, style: Styles.row),
                  for (final line in helpLines(model, facts))
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 2),
                      child: Text(line, style: Styles.small(context)),
                    ),
                ],
              ),
            ),
          ],
        ),
      ],
    );
  }
}

/// On the main screen while a request is on its way.
class HelpLine extends StatelessWidget {
  const HelpLine(this.request, {super.key, required this.onTap});
  final HelpRequest request;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => QuietLine(
    request.waits ? Icons.schedule_rounded : Icons.mark_chat_unread_rounded,
    request.waits
        ? tr('Просьба о помощи отправлена', 'Your request for help is sent')
        : tr('Владелец ответил на вашу просьбу', 'The owner has answered your request'),
    warn: !request.waits,
    onTap: onTap,
  );
}
