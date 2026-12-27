import 'dart:math' as math;

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../model.dart';
import '../native.dart';
import '../ui.dart';
import '../words.dart';

/// The usual lengths, the one that the person has set last, and the way to set another one.
void choosePause(BuildContext home, AppModel model) => showModalBottomSheet<void>(
  context: home,
  isScrollControlled: true,
  builder: (context) => SingleChildScrollView(
    padding: EdgeInsets.fromLTRB(20, 24, 20, MediaQuery.viewPaddingOf(context).bottom),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(tr('Пауза', 'Pause'), style: Styles.sheet),
        const SizedBox(height: 6),
        Text(
          tr('VPN выключится, а потом включится сам.', 'The VPN goes off and then comes back by itself.') +
              (model.lock
                  ? tr(
                      ' На это время интернет откроется без VPN, потом снова закроется.',
                      ' Meanwhile the internet is open without the VPN, after that it closes again.',
                    )
                  : ''),
          style: Styles.body(context),
        ),
        const SizedBox(height: 14),
        Rows([
          for (final length in model.pauses)
            RowTile(
              pauseLength(length),
              value: untilText(DateTime.now().add(length)),
              trailing: const SizedBox(),
              onTap: () {
                Navigator.pop(context);
                HapticFeedback.mediumImpact();
                model.pause(length);
              },
            ),
          RowTile(
            ownPauseText,
            onTap: () {
              Navigator.pop(context);
              chooseOwnPause(home, model);
            },
          ),
        ]),
      ],
    ),
  ),
);

/// Asks for hours and minutes. The length is remembered, so next time it stands next to the usual ones.
Future<void> chooseOwnPause(BuildContext context, AppModel model) async {
  final minutes = await showModalBottomSheet<int>(
    context: context,
    isScrollControlled: true,
    builder: (_) => _OwnPause(model.ownPause > 0 ? model.ownPause : 30),
  );
  if (minutes == null) return;
  HapticFeedback.mediumImpact();
  await model.pauseOwn(minutes);
}

class _OwnPause extends StatefulWidget {
  const _OwnPause(this.minutes);
  final int minutes;

  @override
  State<_OwnPause> createState() => _OwnPauseState();
}

class _OwnPauseState extends State<_OwnPause> {
  late final _hours = TextEditingController(text: '${widget.minutes ~/ 60}');
  late final _minutes = TextEditingController(text: '${widget.minutes % 60}');

  /// Whoever writes 90 minutes means an hour and a half.
  int get _all => (int.tryParse(_hours.text) ?? 0) * 60 + (int.tryParse(_minutes.text) ?? 0);
  bool get _good => _all >= 1 && _all <= longestPause;

  @override
  void dispose() {
    _hours.dispose();
    _minutes.dispose();
    super.dispose();
  }

  void _set(int all) => setState(() {
    all = all.clamp(1, longestPause);
    _hours.text = '${all ~/ 60}';
    _minutes.text = '${all % 60}';
  });

  void _done() {
    if (_good) Navigator.pop(context, _all);
  }

  @override
  Widget build(BuildContext context) => SingleChildScrollView(
    padding: EdgeInsets.fromLTRB(
      20,
      24,
      20,
      20 + math.max(0, MediaQuery.viewInsetsOf(context).bottom) + MediaQuery.viewPaddingOf(context).bottom,
    ),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(tr('На сколько выключить VPN', 'How long to pause the VPN'), style: Styles.sheet),
        const SizedBox(height: 14),
        Rows([
          _line(
            tr('Часы', 'Hours'),
            _hours,
            less: _all > 60 ? () => _set(_all - 60) : null,
            more: () => _set(_all + 60),
          ),
          // to the next five minutes, so 12 becomes 15 or 10
          _line(
            tr('Минуты', 'Minutes'),
            _minutes,
            less: _all > 1 ? () => _set((_all - 1) ~/ 5 * 5) : null,
            more: () => _set((_all ~/ 5 + 1) * 5),
          ),
        ]),
        Text(
          _good
              ? tr(
                  'VPN включится сам в\u00a0${momentText(DateTime.now().add(Duration(minutes: _all)))}',
                  'The VPN comes back by itself at ${momentText(DateTime.now().add(Duration(minutes: _all)))}',
                )
              : tr('Пауза бывает от минуты до суток', 'A pause lasts from a minute to a day'),
          style: Styles.body(context).copyWith(color: _good ? null : context.c.danger),
        ),
        const SizedBox(height: 16),
        BigButton(tr('Поставить на паузу', 'Pause'), first: true, onPressed: _good ? _done : null),
      ],
    ),
  );

  Widget _line(String name, TextEditingController text, {required VoidCallback? less, required VoidCallback more}) =>
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 6, 8, 6),
        child: Row(
          children: [
            Expanded(
              child: FittedBox(
                fit: BoxFit.scaleDown, // large letters on a small phone
                alignment: Alignment.centerLeft,
                child: Text(name, style: Styles.row),
              ),
            ),
            IconButton(
              tooltip: tr('$name: меньше', '$name: less'),
              onPressed: less,
              icon: const Icon(Icons.remove_rounded),
            ),
            SizedBox(
              width: 64,
              child:
                  onTv // its keyboard would cover the screen, and the buttons are enough
                  ? Text(text.text, textAlign: TextAlign.center, style: Styles.row)
                  : Semantics(
                      label: name,
                      child: TextField(
                        controller: text,
                        textAlign: TextAlign.center,
                        keyboardType: TextInputType.number,
                        inputFormatters: [FilteringTextInputFormatter.digitsOnly, LengthLimitingTextInputFormatter(4)],
                        decoration: const InputDecoration(
                          isDense: true,
                          contentPadding: EdgeInsets.symmetric(horizontal: 6, vertical: 10),
                        ),
                        onTap: () => text.selection = TextSelection(baseOffset: 0, extentOffset: text.text.length),
                        onChanged: (_) => setState(() {}),
                        onSubmitted: (_) => _done(),
                      ),
                    ),
            ),
            IconButton(
              tooltip: tr('$name: больше', '$name: more'),
              onPressed: _all < longestPause ? more : null,
              icon: const Icon(Icons.add_rounded),
            ),
          ],
        ),
      );
}
