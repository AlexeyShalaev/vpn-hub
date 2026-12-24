import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../hotkey.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../ui.dart';

/// The keys that work in every program, in the settings of a computer.
class HotkeyTile extends StatelessWidget {
  const HotkeyTile({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model, title = tr('Горячая клавиша', 'Hotkey');
    if (model.hotkeyState == 'no') {
      return RowTile(
        title,
        subtitle: tr('Рабочий стол на Wayland её не поддерживает', 'A Wayland desktop does not support it'),
      );
    }
    final taken = model.hotkeyState == 'taken';
    return RowTile(
      title,
      subtitle: taken
          ? tr('Это сочетание занято. Выберите другое', 'These keys are taken. Choose others')
          : tr('Включает и выключает VPN из любой программы', 'Turns the VPN on and off from any program'),
      subtitleColor: taken ? context.c.danger : null,
      value: model.hotkey.isEmpty ? tr('Не задана', 'None') : keySigns(model.hotkey),
      onTap: () =>
          showModalBottomSheet<void>(context: context, isScrollControlled: true, builder: (_) => _HotkeySheet(model)),
    );
  }
}

/// Waits for new keys. The app gives the old ones back for that time, or they would switch the VPN here too.
class _HotkeySheet extends StatefulWidget {
  const _HotkeySheet(this.model);
  final AppModel model;

  @override
  State<_HotkeySheet> createState() => _HotkeySheetState();
}

class _HotkeySheetState extends State<_HotkeySheet> {
  late String _keys = widget.model.hotkey;

  @override
  void initState() {
    super.initState();
    Native.hotkey('');
  }

  @override
  void dispose() {
    widget.model.takeHotkey();
    super.dispose();
  }

  KeyEventResult _pressed(FocusNode _, KeyEvent event) {
    final keys = event is KeyDownEvent ? pressedKeys(event.physicalKey) : null;
    if (keys == null) return KeyEventResult.ignored;
    setState(() => _keys = keys);
    return KeyEventResult.handled;
  }

  void _take(String keys) {
    Navigator.pop(context);
    widget.model.change(() => widget.model.hotkey = keys, reconnect: false);
  }

  @override
  Widget build(BuildContext context) {
    final good = goodHotkey(_keys);
    return Focus(
      autofocus: true,
      onKeyEvent: _pressed,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(20, 24, 20, 20),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(tr('Горячая клавиша', 'Hotkey'), style: Styles.sheet),
            const SizedBox(height: 6),
            Text(
              tr(
                'Нажмите новое сочетание прямо сейчас. Если здесь ничего не меняется, его уже занимает другая программа.',
                'Press the new keys now. If nothing changes here, another program already uses them.',
              ),
              style: Styles.body(context),
            ),
            const SizedBox(height: 18),
            Wrap(
              alignment: WrapAlignment.center,
              spacing: 8,
              runSpacing: 8,
              children: [for (final name in keyNames(_keys)) _Key(name)],
            ),
            const SizedBox(height: 12),
            Text(
              good
                  ? ''
                  : tr(
                      'Нужны буква или цифра и две клавиши из ${_helpers('и')}',
                      'A letter or a digit is needed, with two of ${_helpers('and')}',
                    ),
              textAlign: TextAlign.center,
              style: Styles.small(context),
            ),
            const SizedBox(height: 12),
            BigButton(tr('Сохранить', 'Save'), onPressed: good ? () => _take(_keys) : null),
            if (widget.model.hotkey.isNotEmpty) ...[
              const SizedBox(height: 8),
              BigButton(tr('Не использовать', 'Do not use one'), quiet: true, onPressed: () => _take('')),
            ],
          ],
        ),
      ),
    );
  }

  static String _helpers(String and) {
    final names = keyNames('ctrl+alt+shift');
    return '${names[0]}, ${names[1]} $and ${names[2]}';
  }
}

class _Key extends StatelessWidget {
  const _Key(this.name);
  final String name;

  @override
  Widget build(BuildContext context) => Container(
    constraints: const BoxConstraints(minWidth: 46),
    padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 9),
    decoration: BoxDecoration(
      color: context.c.surface,
      borderRadius: BorderRadius.circular(9),
      border: Border.all(color: context.c.border),
    ),
    child: Text(
      name,
      textAlign: TextAlign.center,
      style: Styles.row.copyWith(fontWeight: FontWeight.w600),
    ),
  );
}
