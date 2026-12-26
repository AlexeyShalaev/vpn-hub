import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../native.dart';
import '../others.dart';
import '../ui.dart';
import 'own.dart';

/// What came of turning another VPN off.
enum _End { fine, silent, stays, failed }

/// The other VPNs that are on on this computer, and what the person can do with those that are in the way.
class OthersScreen extends StatefulWidget {
  const OthersScreen({super.key, this.turnOff});

  /// The person has pressed "turn off" for this one already.
  final OtherVpn? turnOff;

  @override
  State<OthersScreen> createState() => _OthersScreenState();
}

class _OthersScreenState extends State<OthersScreen> {
  OtherVpn? _turned; // the one that the person turns off
  _End? _end;

  @override
  void initState() {
    super.initState();
    if (widget.turnOff case final other?) WidgetsBinding.instance.addPostFrameCallback((_) => _turnOff(other));
  }

  static const _patience = 15; // seconds for the other VPN to go, and again for ours to answer

  Future<void> _turnOff(OtherVpn o) async {
    if (o.work &&
        !await confirm(
          context,
          title: tr('Выключить ${o.name}?', 'Turn ${o.name} off?'),
          text: tr(
            'Похоже, это рабочий VPN. Пока он выключен, рабочие сайты и программы не откроются.',
            'This looks like the VPN of a company. While it is off, the sites and programs of the company do not open.',
          ),
          action: tr('Выключить', 'Turn off'),
        )) {
      return;
    }
    if (!mounted) return;
    if (o.stops) {
      _wait(o);
      try {
        await Native.otherOff(o.card);
      } on PlatformException catch (e) {
        debugPrint('another VPN: $e');
        if (mounted) setState(() => _end = _End.failed);
        return;
      }
      return _follow(o, _patience);
    }
    final open = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(tr('Выключить ${o.title}', 'Turn ${o.title} off'), style: Styles.sheet),
        content: Text(_how(o), style: Styles.body(context)),
        actions: [
          if (o.open.isNotEmpty)
            TextButton(onPressed: () => Navigator.pop(context), child: Text(tr('Отмена', 'Cancel'))),
          TextButton(
            onPressed: () => Navigator.pop(context, true),
            child: Text(o.open.isEmpty ? tr('Понятно', 'Got it') : tr('Открыть ${o.program}', 'Open ${o.program}')),
          ),
        ],
      ),
    );
    if (open != true || !mounted) return;
    if (o.open.isNotEmpty) {
      try {
        await Native.openProgram(o.open);
      } on PlatformException {
        if (mounted) {
          say(context, tr('Не открылась. Найдите её среди программ', 'It did not open. Find it among the programs'));
        }
      }
    }
    if (!mounted) return;
    _wait(o);
    await _follow(o, 180); // the person looks for the button
  }

  void _wait(OtherVpn o) => setState(() {
    _turned = o;
    _end = null;
  });

  static String _how(OtherVpn o) => o.program == 'AmneziaVPN'
      ? tr(
          'Выключить его может только сама программа. Нажмите в ней большую круглую кнопку, чтобы отключиться, и вернитесь сюда.',
          'Only the program itself can turn it off. Press the large round button in it to disconnect, and come back here.',
        )
      : o.known
      ? tr(
          'Выключить его может только сама программа. Отключитесь в ней и вернитесь сюда.',
          'Only the program itself can turn it off. Disconnect in it and come back here.',
        )
      : tr(
          'Компьютер не говорит, какая программа его включила. Посмотрите на значки у часов: отключитесь в той, что показывает VPN.',
          'The computer does not tell which program has turned it on. Look at the icons next to the clock and disconnect in the one that shows a VPN.',
        );

  /// Waits until the other VPN is gone, and then until the internet goes through ours.
  Future<void> _follow(OtherVpn o, int patience) async {
    final model = context.model;
    // without our VPN nobody looks at the others, so nothing is known about them
    bool gone() => model.status.off || !model.status.others.any((other) => other.id == o.id);
    Future<bool> becomes(bool Function() ok, int seconds) async {
      for (var left = seconds; left > 0 && mounted && _turned == o; left--) {
        await model.poll();
        if (ok()) return true;
        await Future<void>.delayed(const Duration(seconds: 1));
      }
      return ok();
    }

    final left = await becomes(gone, patience);
    if (!mounted || _turned != o) return;
    if (model.status.off) return setState(() => _turned = null);
    if (!left) return setState(() => _end = _End.stays);
    // its connections break off, and the VPN needs a moment to notice that its own are fine
    final fine = await becomes(() => model.status.off || model.status.health == 'ok', _patience);
    if (!mounted || _turned != o) return;
    setState(() => model.status.off ? _turned = null : _end = fine ? _End.fine : _End.silent);
  }

  (IconData, Color, String, String) _result(BuildContext context, OtherVpn o) => switch (_end) {
    null => (
      Icons.hourglass_top_rounded,
      context.c.text2,
      o.stops
          ? tr('Выключаем ${o.title}', 'Turning ${o.title} off')
          : tr('Ждём, пока он выключится', 'Waiting until it is off'),
      o.stops ? '' : _how(o),
    ),
    _End.fine => (
      Icons.check_circle_rounded,
      context.c.ok,
      tr('${o.title} выключен', '${o.title} is off'),
      tr('Интернет идёт через VPN Hub.', 'Your internet goes through VPN Hub.'),
    ),
    _End.silent => (
      Icons.error_rounded,
      context.c.warn,
      tr('${o.title} выключен, но интернета нет', '${o.title} is off, but there is no internet'),
      tr(
        'Скорее всего, в нём включён Kill Switch: он закрывает интернет, пока этот VPN выключен. Откройте программу и выключите Kill Switch в её настройках.',
        'It probably has a Kill Switch that closes the internet while that VPN is off. Open the program and turn the Kill Switch off in its settings.',
      ),
    ),
    _End.stays => (
      Icons.error_rounded,
      context.c.warn,
      tr('${o.title} всё ещё включён', '${o.title} is still on'),
      o.known
          ? tr(
              'Возможно, он включается снова сам. Откройте программу, отключитесь и выключите в ней автоматическое подключение.',
              'It may turn on again by itself. Open the program, disconnect and turn off its automatic connection.',
            )
          : _how(o),
    ),
    _End.failed => (
      Icons.error_rounded,
      context.c.warn,
      tr('Выключить не получилось', 'It could not be turned off'),
      o.system
          ? tr('Отключите этот VPN в настройках компьютера.', 'Disconnect this VPN in the settings of the computer.')
          : _how(o),
    ),
  };

  @override
  Widget build(BuildContext context) {
    final model = context.model, others = model.status.others, turned = _turned;
    return Page2(
      title: tr('Другие VPN', 'Other VPNs'),
      intro: tr(
        'Те, что включены на этом компьютере сейчас. Хаб о них не узнаёт.',
        'Those that are on on this computer now. The hub does not hear about them.',
      ),
      children: [
        if (turned != null)
          if (_result(context, turned) case (final icon, final color, final title, final text))
            Semantics(
              liveRegion: true,
              child: Rows([
                RowTile(
                  title,
                  subtitle: text.isEmpty ? null : text,
                  leading: Icon(icon, color: color),
                ),
                if (_end != null && _end != _End.fine && turned.open.isNotEmpty)
                  RowTile(
                    tr('Открыть ${turned.program}', 'Open ${turned.program}'),
                    onTap: () => unawaited(Native.openProgram(turned.open).onError<PlatformException>((_, _) {})),
                  ),
              ]),
            ),
        for (final o in others)
          if (o.id != turned?.id || _end != null) _About(o, onTurnOff: () => _turnOff(o)),
        if (others.isEmpty && turned == null)
          Rows([
            RowTile(
              model.status.off
                  ? tr('Их видно, пока включён VPN Hub', 'They are seen while VPN Hub is on')
                  : tr('Других VPN сейчас нет', 'There is no other VPN now'),
            ),
          ]),
      ],
    );
  }
}

/// One of them. A VPN with networks of its own gets no buttons: there is nothing to decide.
class _About extends StatelessWidget {
  const _About(this.other, {required this.onTurnOff});
  final OtherVpn other;
  final VoidCallback onTurnOff;

  @override
  Widget build(BuildContext context) {
    final model = context.model, o = other, left = model.leaves(o);
    final leave = left
        ? RowTile(
            tr('Оставлен как есть', 'Left as it is'),
            subtitle: tr('Нажмите, чтобы снова предлагать выбор', 'Press to be asked again'),
            trailing: Icon(Icons.check_rounded, color: context.c.ok),
            onTap: () => model.leave(o, false),
          )
        : RowTile(
            tr('Оставить как есть', 'Leave it'),
            subtitle: tr('Больше не спрашивать об этом VPN', 'Do not ask about this VPN any more'),
            onTap: () => model.leave(o, true),
          );
    final off = RowTile(
      tr('Выключить', 'Turn off'),
      subtitle: o.stops
          ? null
          : o.open.isEmpty
          ? tr('Это делается в его программе', 'This is done in its program')
          : tr('Откроется ${o.program}', '${o.program} opens'),
      onTap: onTurnOff,
    );
    return Rows(
      title: o.title,
      note: o.known
          ? null
          : tr(
              'Чей он, компьютер не говорит. Его сетевая карта называется ${o.card}.',
              'The computer does not tell whose it is. Its network card is called ${o.card}.',
            ),
      [
        if (!o.clashes)
          RowTile(
            tr('Работают вместе', 'They work together'),
            subtitle: tr(
              'Через него идут только его сети, остальное через VPN Hub',
              'Only its networks go through it, the rest through VPN Hub',
            ),
            leading: Icon(Icons.check_circle_rounded, color: context.c.ok),
          )
        else ...[
          RowTile(
            model.status.beside == 'names'
                ? tr('Забирает себе имена всех сайтов', 'It takes the names of all sites')
                : tr('Забирает весь трафик', 'It takes all the traffic'),
            subtitle: tr(
              'Вместе с VPN Hub такой работать не может: сайты или его сети не откроются',
              'It cannot work together with VPN Hub: sites or its networks do not open',
            ),
            leading: Icon(Icons.error_rounded, color: context.c.warn),
          ),
          if (o.work) leave,
          off,
          if (o.moves)
            RowTile(
              tr('Перенести сюда', 'Move it here'),
              subtitle: tr('Понадобится его файл или ключ', 'You need its file or its key'),
              onTap: () => addOwn(context, instead: o),
            ),
          if (!o.work) leave,
        ],
      ],
    );
  }
}
