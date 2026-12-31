import 'hotkey.dart';
import 'i18n.dart';
import 'model.dart';
import 'others.dart';
import 'own.dart';
import 'screens/home.dart';
import 'words.dart';

/// A line of the menu at the icon next to the clock. [does] comes back when it is clicked, see _do in main.dart; an
/// empty one is only for reading. [hint] stands on the right. A line without a title divides the others.
typedef MenuLine = ({String title, String hint, String does, bool? tick});

const _most = 10; // cities, the others are in the window

List<MenuLine> trayMenu(AppModel model) {
  MenuLine line(String title, String does, {String hint = '', bool? tick}) =>
      (title: title, hint: hint, does: does, tick: tick);
  final divider = line('', ''), hub = model.active, status = model.status;
  return [
    line(SwitchView.of(model).title, ''),
    if (hub != null)
      line(
        status.pause != null
            ? turnOnNowText
            : status.off
            ? tr('Включить', 'Turn on')
            : tr('Выключить', 'Turn off'),
        status.off ? 'on' : 'off',
        hint: model.hotkey.isNotEmpty && model.hotkeyState == 'yes' ? keySigns(model.hotkey) : '',
      ),
    if (status.pause != null) line(keepOffText, 'stay'),
    if (model.canPause) ...[
      for (final length in model.pauses)
        line(tr('Пауза: ${pauseLength(length)}', 'Pause: ${pauseLength(length)}'), 'pause ${length.inMinutes}'),
      line(tr('Пауза: своё время…', 'Pause: another time…'), 'length'),
    ],
    if (status.shut) line(openInternetText, 'internet'),
    divider,
    if (hub != null) ...[
      ..._cities(model, hub, line),
      if (_all(model, hub).length > _most || model.hubs.length > 1) line(tr('Ещё…', 'More…'), 'cities'),
      divider,
    ],
    line(tr('Открыть VPN Hub', 'Open VPN Hub'), 'open'),
    line(tr('Выйти', 'Quit'), 'exit'),
  ];
}

/// The ones that can be used now, and the chosen one also when it cannot.
List<Server> _all(AppModel model, Hub hub) => [
  ...?model.profile(hub)?.servers.where((s) => s.ready || s.id == hub.server),
  for (final o in model.besideCities) o.city,
];

Iterable<MenuLine> _cities(
  AppModel model,
  Hub hub,
  MenuLine Function(String title, String does, {String hint, bool? tick}) line,
) sync* {
  final all = _all(model, hub), shown = all.take(_most).toList();
  if (all.isEmpty) return;
  final chosen = all.where((s) => s.id == hub.server).firstOrNull;
  if (chosen != null && !shown.contains(chosen)) shown.last = chosen;
  final now = model.status.hub == hub.id ? model.serverInUse?.name : null;
  yield line(
    tr('Авто', 'Automatic'),
    'city ${hub.id} ',
    hint: hub.server.isEmpty ? now ?? '' : '',
    tick: hub.server.isEmpty,
  );
  for (final s in shown) {
    yield line(
      s.name,
      'city ${hub.id} ${s.id}',
      hint: switch (model.delay(hub, s)) {
        null => '',
        0 => tr('не отвечает', 'no answer'),
        final ms => '$ms ${tr('мс', 'ms')}',
      },
      tick: hub.server == s.id,
    );
  }
}

/// What helps when the VPN has a problem. Nothing for the ones that only the owner of the hub or a new start can solve.
List<({String title, String does})> troubleButtons(AppModel model) {
  final status = model.status;
  final again = status.off && (status.error == 'failed' || status.error == 'permission');
  // another VPN or the operator is in the way in every city
  final everywhere = const ['both', 'theirs', 'names'].contains(status.beside) || status.listed;
  return [
    if (!again && !everywhere && status.error != 'no_hub' && status.error != 'no_service')
      (title: tr('Сменить город', 'Change city'), does: 'cities'),
    if (model.rival case final other?) (title: rivalText(other), does: 'others'),
    if (throughFails(model)) (title: withoutSecondText, does: 'straight'),
    if (again) (title: tr('Включить', 'Turn on'), does: 'on'),
    if (status.shut) (title: openInternetText, does: 'internet'),
    if (!status.off) (title: tr('Выключить', 'Turn off'), does: 'off'),
  ];
}
