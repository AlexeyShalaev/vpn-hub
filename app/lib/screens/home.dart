import 'dart:math';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../help.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../others.dart';
import '../own.dart';
import '../ui.dart';
import '../words.dart';
import 'blocked.dart';
import 'help.dart';
import 'others.dart';
import 'own.dart';
import 'servers.dart';
import 'settings.dart';
import 'sites.dart';
import 'ways.dart';

/// The way of the internet as a picture: this device, the city, the internet, and the line that goes past the city.
class HomeScreen extends StatelessWidget {
  const HomeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model, status = context.model.status;
    final view = SwitchView.of(model);
    final trouble = view.look == Look.trouble || (status.off && status.error.isNotEmpty);
    final left = status.beside == 'both' && status.others.isNotEmpty && model.rival == null; // nothing to decide
    // the picture tells the rest when everything is fine
    final fine =
        view.look == Look.on && status.error.isEmpty && (status.beside.isEmpty || left) && status.lock != 'failed';
    final text = fine ? '' : view.text;
    final two = _firstStop(model) != null, paused = status.pause != null;
    final letters = MediaQuery.textScalerOf(context).scale(1);
    // a long name and large letters take more lines, and the label of the line past the VPN must not cover them
    final city = _Stop.heightOf(context, _Route._city(model, view.look).$1, '', _width(context), large: true);
    final long = city > 40 * letters;
    final alone = letters > 1.2 && MediaQuery.sizeOf(context).width < 400
        ? 370
        : onComputer
        ? (long ? 320 : 240)
        : (long ? 345 : 300);
    final least = letters * (alone + (two ? (long ? 130 : 90) : 0));
    void open(Widget screen) => Navigator.push(context, MaterialPageRoute(builder: (_) => screen));

    // everything between the picture and the switch
    final notices = [
      if (model.rival case final other?) ...[
        QuietLine(Icons.call_split_rounded, rivalText(other), warn: true, onTap: () => open(const OthersScreen())),
        const SizedBox(height: 6),
      ],
      if (model.profile(model.asked)?.request case final request?) ...[
        HelpLine(request, onTap: () => open(const HelpScreen())),
        const SizedBox(height: 6),
      ],
      if (bothText(model) case final both when both.isNotEmpty && !status.off) ...[
        QuietLine(Icons.alt_route_rounded, both, warn: false, onTap: () => _chooseWay(context, model, open)),
        const SizedBox(height: 6),
      ] else ...[
        if (!status.off && model.ownNetworks.isNotEmpty) ...[
          OwnLine(onTap: () => open(const OwnScreen())),
          const SizedBox(height: 6),
        ],
        if (!status.off && model.ways.isNotEmpty && !onIPhone) ...[
          WaysLine(onTap: () => open(const WaysScreen())),
          const SizedBox(height: 6),
        ],
      ],
      if (!status.off && model.closedNews != null) ...[
        GuardLine(
          onTap: () {
            model.looked();
            open(const BlockedScreen());
          },
        ),
        const SizedBox(height: 6),
      ],
      if ((trouble && !status.shut) || (onTv && model.canPause) || paused) ...[
        Wrap(
          alignment: WrapAlignment.center,
          spacing: 12,
          children: [
            if (trouble && !status.shut) TextButton(onPressed: () => open(const HelpScreen()), child: Text(helpText)),
            if (onTv && model.canPause) // the others have it at the top
              TextButton(onPressed: () => _choosePause(context, model), child: Text(tr('Пауза', 'Pause'))),
            if (paused) TextButton(onPressed: model.keepOff, child: Text(keepOffText)),
          ],
        ),
        const SizedBox(height: 6),
      ],
      if (throughFails(model)) ...[
        BigButton(withoutSecondText, quiet: true, onPressed: model.goStraight),
        const SizedBox(height: 10),
      ],
      if (status.shut) ...[
        BigButton(openInternetText, quiet: true, onPressed: () => _open(context, model)),
        const SizedBox(height: 10),
      ],
    ];
    // the switch stays in its place also when the rest has to be scrolled
    final toggle = BigButton(
      paused
          ? turnOnNowText
          : status.off
          ? tr('Включить VPN', 'Turn the VPN on')
          : status.lock == 'closed' && view.look != Look.on
          ? tr('Выключить и открыть интернет', 'Turn off and open the internet')
          : tr('Выключить', 'Turn off'),
      color: status.off ? context.c.ok : null,
      quiet: !status.off,
      first: true,
      onPressed: () => _toggle(context, model),
    );
    final route = _Route(
      view.look,
      onFirst: () => open(const ThroughScreen()),
      onCity: () => open(const ServersScreen()),
      onDirect: () => open(const SitesScreen()),
    );
    if (onTv) return _television(context, view.title, text, notices, toggle, route);
    final icon = onComputer ? 21.0 : 24.0;

    return Scaffold(
      body: SafeArea(
        child: Padding(
          padding: EdgeInsets.fromLTRB(20, onComputer ? 6 : 8, 20, 16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Logo(size: onComputer ? 24 : 28),
                  const SizedBox(width: 10),
                  Expanded(
                    // the buttons next to it never change their width, so nothing here can run into them
                    child: model.updating
                        ? FittedBox(
                            fit: BoxFit.scaleDown,
                            alignment: Alignment.centerLeft,
                            child: Text(
                              updatingText(model),
                              maxLines: 1,
                              style: Styles.row.copyWith(fontWeight: FontWeight.w600),
                            ),
                          )
                        : Text(
                            model.hubs.length > 1 ? model.active?.name ?? 'VPN Hub' : 'VPN Hub',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: Styles.row.copyWith(fontWeight: FontWeight.w600),
                          ),
                  ),
                  Transform.translate(
                    offset: const Offset(10, 0),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        if (model.updating)
                          _Loading(model.status.loading)
                        else if (model.update case final offer?)
                          IconButton(
                            tooltip: tr('Обновить', 'Update'),
                            onPressed: () => offerUpdate(context, offer),
                            icon: Icon(Icons.download_rounded, size: icon, color: context.c.ok),
                          ),
                        if (model.canPause)
                          IconButton(
                            tooltip: tr('Пауза', 'Pause'),
                            onPressed: () => _choosePause(context, model),
                            icon: Icon(Icons.pause_rounded, size: icon + 2),
                          ),
                        IconButton(
                          tooltip: tr('Настройки', 'Settings'),
                          onPressed: () => open(const SettingsScreen()),
                          icon: Icon(Icons.tune_rounded, size: icon),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              Expanded(
                child: CustomScrollView(
                  slivers: [
                    // fills the screen, and scrolls when the phone is small or the text is large
                    SliverFillRemaining(
                      hasScrollBody: false,
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          SizedBox(height: onComputer ? 8 : 16),
                          Semantics(
                            liveRegion: true,
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                Text(view.title, style: Styles.title),
                                if (text.isNotEmpty) ...[
                                  const SizedBox(height: 6),
                                  Text(text, style: Styles.body(context)),
                                ],
                              ],
                            ),
                          ),
                          if (model.news) ...[
                            const SizedBox(height: 12),
                            _News(onOpen: () => open(const SitesScreen())),
                          ],
                          Expanded(
                            child: Center(
                              child: ConstrainedBox(
                                constraints: BoxConstraints(minHeight: least, maxHeight: max(480, least)),
                                child: Padding(
                                  padding: EdgeInsets.symmetric(vertical: onComputer ? 14 : 24),
                                  child: route,
                                ),
                              ),
                            ),
                          ),
                          ...notices,
                        ],
                      ),
                    ),
                  ],
                ),
              ),
              toggle,
            ],
          ),
        ),
      ),
    );
  }

  /// The state and the switch on the left, the way of the internet on the right.
  Widget _television(
    BuildContext context,
    String title,
    String text,
    List<Widget> notices,
    Widget toggle,
    Widget route,
  ) {
    final model = context.model;
    void open(Widget screen) => Navigator.push(context, MaterialPageRoute(builder: (_) => screen));
    return Scaffold(
      body: Padding(
        padding: const EdgeInsets.fromLTRB(48, 32, 48, 32),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    children: [
                      const Logo(size: 30),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Text(
                          model.hubs.length > 1 ? model.active?.name ?? 'VPN Hub' : 'VPN Hub',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Styles.row.copyWith(fontWeight: FontWeight.w600),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 24),
                  Expanded(
                    child: CustomScrollView(
                      slivers: [
                        SliverFillRemaining(
                          hasScrollBody: false,
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              Text(title, style: Styles.title.copyWith(fontSize: 34)),
                              if (text.isNotEmpty) ...[
                                const SizedBox(height: 8),
                                Text(text, style: Styles.body(context)),
                              ],
                              if (model.news) ...[
                                const SizedBox(height: 14),
                                _News(onOpen: () => open(const SitesScreen())),
                              ],
                              const Spacer(),
                              const SizedBox(height: 12),
                              ...notices,
                            ],
                          ),
                        ),
                      ],
                    ),
                  ),
                  toggle,
                  const SizedBox(height: 12),
                  Row(
                    children: [
                      Expanded(
                        child: BigButton(
                          tr('Настройки', 'Settings'),
                          quiet: true,
                          onPressed: () => open(const SettingsScreen()),
                        ),
                      ),
                      if (model.update case final offer?) ...[
                        const SizedBox(width: 12),
                        Expanded(
                          child: BigButton(
                            model.updating ? updatingText(model) : tr('Обновить', 'Update'),
                            quiet: true,
                            onPressed: model.updating ? null : () => offerUpdate(context, offer),
                          ),
                        ),
                      ],
                    ],
                  ),
                ],
              ),
            ),
            const SizedBox(width: 56),
            SizedBox(width: 380, child: route),
          ],
        ),
      ),
    );
  }

  static Future<void> _open(BuildContext context, AppModel model) async {
    if (!await model.openInternet() && context.mounted) {
      say(
        context,
        tr(
          'Интернет ещё закрыт: компьютер не дал разрешения',
          'The internet is still closed: the computer did not allow it',
        ),
      );
    }
  }

  /// The line on the main screen stands for both kinds of own ways.
  static void _chooseWay(BuildContext context, AppModel model, void Function(Widget) open) =>
      showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        builder: (context) => SingleChildScrollView(
          padding: EdgeInsets.fromLTRB(20, 24, 20, MediaQuery.viewPaddingOf(context).bottom + 20),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(tr('Идёт своим путём', 'Goes its own way'), style: Styles.sheet),
              const SizedBox(height: 14),
              Rows([
                for (final (title, text, screen) in [
                  (tr('Сайты и программы', 'Sites and programs'), waysText(model), const WaysScreen()),
                  (tr('Свои подключения', 'Your own connections'), ownText(model), const OwnScreen()),
                ])
                  RowTile(
                    title,
                    subtitle: text,
                    onTap: () {
                      Navigator.pop(context);
                      open(screen);
                    },
                  ),
              ]),
            ],
          ),
        ),
      );

  static void _choosePause(BuildContext context, AppModel model) => showModalBottomSheet<void>(
    context: context,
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
            for (final length in pauses)
              RowTile(
                pauseLength(length),
                value: tr('до ${clock(DateTime.now().add(length))}', 'until ${clock(DateTime.now().add(length))}'),
                trailing: const SizedBox(),
                onTap: () {
                  Navigator.pop(context);
                  HapticFeedback.mediumImpact();
                  model.pause(length);
                },
              ),
          ]),
        ],
      ),
    ),
  );

  static Future<void> _toggle(BuildContext context, AppModel model) async {
    HapticFeedback.mediumImpact();
    if (model.status.off && await Native.otherVpn()) {
      final sure =
          context.mounted &&
          await confirm(
            context,
            title: tr('Сейчас включён другой VPN', 'Another VPN is on'),
            text: trDevice(
              'Телефон держит только один VPN: когда включится VPN Hub, другой выключится. Если он вернётся сам, уберите у него «Постоянную VPN» в настройках телефона.',
              'The phone keeps only one VPN: when VPN Hub turns on, the other one goes off. If it comes back by itself, turn off "Always-on VPN" for it in the phone settings.',
            ),
            action: tr('Включить VPN Hub', 'Turn VPN Hub on'),
            danger: false,
          );
      if (!sure) return;
    }
    if (!await model.toggle() && context.mounted) {
      say(context, trDevice('Без разрешения телефона VPN не включить', 'The VPN needs the permission of the phone'));
    }
  }
}

/// A new version on its way, in the place of the button that has started it.
class _Loading extends StatelessWidget {
  const _Loading(this.percent);
  final int? percent;

  @override
  Widget build(BuildContext context) => ExcludeSemantics(
    // the title says it in words
    child: SizedBox.square(
      dimension: onComputer ? 40 : 48,
      child: Center(
        child: SizedBox.square(
          dimension: 18,
          child: CircularProgressIndicator(
            value: percent == null ? null : percent! / 100,
            strokeWidth: 2.5,
            color: context.c.ok,
            backgroundColor: context.c.track,
          ),
        ),
      ),
    ),
  );
}

/// Once after the update that led Russian sites and apps past the VPN.
class _News extends StatelessWidget {
  const _News({required this.onOpen});
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    void read() => model.change(() => model.news = false, reconnect: false);
    return Material(
      color: context.c.directBg,
      borderRadius: BorderRadius.circular(12),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: () {
          read();
          onOpen();
        },
        child: Row(
          children: [
            const SizedBox(width: 14),
            Expanded(
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 10),
                child: Text.rich(
                  TextSpan(
                    text: model.russianAppsPast
                        ? tr(
                            'Российские сайты и приложения теперь открываются без VPN. ',
                            'Russian sites and apps now open without the VPN. ',
                          )
                        : tr(
                            'Российские сайты теперь открываются без VPN. ',
                            'Russian sites now open without the VPN. ',
                          ),
                    children: [
                      TextSpan(
                        text: tr('Изменить', 'Change'),
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ],
                  ),
                  style: Styles.small(context).copyWith(color: context.c.onDirectBg, height: 1.3),
                ),
              ),
            ),
            if (onTv) // a remote does not reach a button inside a line, and the line itself is enough
              const SizedBox(width: 14)
            else
              IconButton(
                tooltip: tr('Понятно', 'Got it'),
                onPressed: read,
                icon: Icon(Icons.close_rounded, size: 20, color: context.c.onDirectBg),
              ),
          ],
        ),
      ),
    );
  }
}

/// The server that stands before the city: its name and what is known about it. Null without one.
(String, String)? _firstStop(AppModel model) {
  final hub = model.active, status = model.status;
  final chosen = hub?.entry ?? '';
  if (hub == null || chosen.isEmpty) return null;
  final running = status.state == 'on' && status.hub == hub.id;
  final id = chosen == Hub.anyServer && running && status.health == 'ok' ? status.entry.split('/').first : chosen;
  return (
    id == Hub.anyServer
        ? tr('Авто', 'Automatic')
        : model.server(hub, id)?.name ?? tr('Сервер убран из хаба', 'Removed from the hub'),
    running && status.entryDown ? tr('Нет ответа', 'No answer') : tr('Первый сервер', 'First server'),
  );
}

/// How much room the route has from left to right.
double _width(BuildContext context) => onTv ? 380 : MediaQuery.sizeOf(context).width - 40;

/// The label of the line past the VPN would cover the last stop of the route.
bool _narrow(BuildContext context) => MediaQuery.sizeOf(context).width < 350;

class _Route extends StatelessWidget {
  const _Route(this.look, {required this.onFirst, required this.onCity, required this.onDirect});
  final Look look;
  final VoidCallback onFirst, onCity, onDirect;

  @override
  Widget build(BuildContext context) {
    final model = context.model, status = model.status, c = context.c;
    final (city, about) = _city(model, look);
    final direct = status.shut ? '' : directText(model), off = look == Look.off, on = look == Look.on;
    final onlyChosen = usesOnlyChosen(model); // most of the internet goes past the VPN then
    final device = model.profile(model.active)?.device ?? '';
    final speed = '${tr('с', 's')}   ↑ ${bytes(status.up)}/${tr('с', 's')}';
    final place = _server(model, status.connection);
    final first = _firstStop(model), letters = MediaQuery.textScalerOf(context).scale(1);

    final start = on
        ? '↓ ${bytes(status.down)}/$speed'
        : device.isEmpty
        ? trDevice('Этот телефон', 'This phone')
        : device;
    final internet = tr('Интернет', 'Internet');
    final seen = on && !onlyChosen && place != null
        ? tr('Сайты видят адрес: ${_where(place)}', 'Sites see an address in ${_where(place)}')
        : on && onlyChosen
        ? tr('Через VPN идёт только выбранное', 'Only what you chose uses the VPN')
        : off
        ? tr('Сайты видят ваш адрес', 'Sites see your own address')
        : status.shut
        ? tr('Закрыт, пока VPN выключен', 'Closed while the VPN is off')
        : tr('Ждём связи', 'Waiting for the connection');

    return Stack(
      children: [
        Positioned.fill(
          child: _Lines(
            above: _Stop.heightOf(context, tr('Вы', 'You'), start, _width(context)),
            below: _Stop.heightOf(context, internet, seen, _width(context)),
            through: switch (look) {
              Look.on || Look.wait => c.ok,
              Look.off => c.track,
              Look.trouble => c.warn,
            },
            past: off || direct.isNotEmpty ? c.direct : null,
            wide: off || onlyChosen,
            moving: look == Look.wait || (on && status.up + status.down > 1000),
          ),
        ),
        Align(
          alignment: Alignment.topLeft,
          child: _Stop(
            icon: onComputer
                ? Icons.laptop_mac_rounded
                : onTv
                ? Icons.tv_rounded
                : Icons.smartphone_rounded,
            title: tr('Вы', 'You'),
            text: start,
            color: c.text,
            silent: on, // or it would be read aloud every second
            align: CrossAxisAlignment.start,
          ),
        ),
        if (first case (final name, final about))
          Align(
            alignment: const Alignment(-1, -0.28),
            child: Semantics(
              container: true,
              button: true,
              label: throughText,
              child: InkWell(
                onTap: onFirst,
                borderRadius: BorderRadius.circular(26),
                child: _Stop(
                  icon: Icons.alt_route_rounded,
                  title: name,
                  text: about,
                  color: off ? c.track : (look == Look.trouble ? c.warn : c.ok),
                  full: on || look == Look.trouble,
                ),
              ),
            ),
          ),
        Align(
          alignment: Alignment(-1, first == null ? 0 : 0.3),
          child: Semantics(
            container: true,
            button: true,
            label: tr('Сменить город', 'Change the city'),
            child: InkWell(
              onTap: onCity,
              borderRadius: BorderRadius.circular(26),
              child: _Stop(
                icon: Icons.location_on_rounded,
                title: city,
                text: about,
                color: off ? c.track : (look == Look.trouble ? c.warn : c.ok),
                full: on || look == Look.trouble,
                large: true,
              ),
            ),
          ),
        ),
        Align(
          alignment: Alignment.bottomLeft,
          child: _Stop(
            icon: Icons.language_rounded,
            title: internet,
            text: seen,
            color: c.text,
            align: CrossAxisAlignment.end,
          ),
        ),
        Align(
          alignment: Alignment(1, first == null ? 0.52 : 0.66),
          child: Material(
            color: off || direct.isNotEmpty ? c.directBg : c.surface2,
            borderRadius: BorderRadius.circular(12),
            clipBehavior: Clip.antiAlias,
            child: InkWell(
              onTap: onDirect,
              child: ConstrainedBox(
                constraints: BoxConstraints(maxWidth: _narrow(context) && letters <= 1.2 ? 148 : 176, minHeight: 34),
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
                  child: Text(
                    off
                        ? tr('Всё напрямую', 'Everything direct')
                        : onlyChosen
                        ? tr('Остальное напрямую', 'The rest direct')
                        : direct.isEmpty
                        ? tr('Всё через VPN', 'Everything in the VPN')
                        : direct,
                    textWidthBasis: TextWidthBasis.longestLine,
                    style: Styles.small(context).copyWith(
                      fontWeight: FontWeight.w600,
                      height: 1.25,
                      color: off || direct.isNotEmpty ? c.onDirectBg : c.text2,
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }

  /// A name like "Finland [FirstByte]" says the place first, and who rents the server out does not matter here.
  static String _where(Server s) {
    if (s.location.isNotEmpty) return s.location;
    final place = s.name.split('[').first.trim();
    return place.isEmpty ? s.name : place;
  }

  /// The server of a connection of the running VPN. It may still use the hub that was chosen before.
  static Server? _server(AppModel model, String connection) =>
      model.server(model.hubs.where((h) => h.id == model.status.hub).firstOrNull, connection.split('/').first);

  /// What stands next to the middle circle.
  static (String, String) _city(AppModel model, Look look) {
    final hub = model.active, status = model.status, profile = model.profile(hub);
    final auto = tr('Авто', 'Automatic');
    if (look == Look.on) {
      if (_server(model, status.connection) case final now?) {
        final delay = status.delay(status.connection) ?? 0;
        return (
          now.name,
          [
            if (hub?.server.isEmpty ?? false) auto,
            if (delay > 0) '$delay ${tr('мс', 'ms')}',
            if ((hub?.server.isNotEmpty ?? false) && delay == 0) now.location,
          ].join(' · '),
        );
      }
    }
    if (hub == null || profile == null) return (tr('Город', 'City'), tr('Не выбран', 'Not chosen'));
    final about = switch (look) {
      Look.trouble when !status.off && !status.entryDown => tr('Нет ответа', 'No answer'),
      _ => '',
    };
    if (hub.server.isNotEmpty) {
      final server = model.server(hub, hub.server);
      if (server == null) return (tr('Город', 'City'), tr('Сервер убран из хаба', 'Removed from the hub'));
      return (server.name, about.isEmpty ? server.location : about);
    }
    if (profile.servers.length == 1) return (profile.servers.single.name, about);
    return (auto, about.isEmpty ? namesOf(hub.automatic(profile)) : about);
  }
}

/// One circle of the route with its texts.
class _Stop extends StatelessWidget {
  const _Stop({
    required this.icon,
    required this.title,
    required this.text,
    required this.color,
    this.full = false,
    this.large = false,
    this.silent = false,
    this.align = CrossAxisAlignment.center,
  });
  final IconData icon;
  final String title, text;
  final Color color;
  final bool full, large, silent;
  final CrossAxisAlignment align;

  /// Where the lines start and end, see [_LinesPainter].
  static double get size => onComputer ? 42 : 48;

  static TextStyle _title(bool large) =>
      large ? Styles.title.copyWith(height: 1.1) : Styles.row.copyWith(fontWeight: FontWeight.w600);

  /// How high the texts are in a route of this width.
  static double heightOf(BuildContext context, String title, String text, double width, {bool large = false}) {
    final room = width - size - 14 - (large ? 44 : 0);
    double height(String line, TextStyle style, double room) {
      final painter = TextPainter(
        text: TextSpan(text: line, style: DefaultTextStyle.of(context).style.merge(style)),
        textDirection: TextDirection.ltr,
        textScaler: MediaQuery.textScalerOf(context),
        maxLines: 2,
        ellipsis: '…',
      )..layout(maxWidth: max(0, room));
      final height = painter.height;
      painter.dispose();
      return height;
    }

    return height(title, _title(large), room - (large ? 24 : 0)) +
        (text.isEmpty ? 0 : height(text, Styles.small(context), room));
  }

  @override
  Widget build(BuildContext context) => Row(
    mainAxisSize: MainAxisSize.min,
    crossAxisAlignment: align,
    children: [
      AnimatedContainer(
        duration: const Duration(milliseconds: 250),
        width: size,
        height: size,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: full ? color : context.c.bg,
          border: Border.all(color: color, width: 3),
        ),
        child: Icon(icon, size: size * 0.48, color: full ? context.c.bg : color),
      ),
      const SizedBox(width: 14),
      Flexible(
        child: Padding(
          padding: EdgeInsets.only(right: large ? 44 : 0), // the line past the VPN is there
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Flexible(
                    child: Text(
                      title,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      textWidthBasis: TextWidthBasis.longestLine, // the arrow stands right behind the name
                      style: _title(large),
                    ),
                  ),
                  if (large) Icon(Icons.chevron_right_rounded, color: context.c.text2, size: 24),
                ],
              ),
              if (text.isNotEmpty)
                ExcludeSemantics(
                  excluding: silent,
                  child: Text(
                    text,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: Styles.small(context).copyWith(fontFeatures: const [FontFeature.tabularFigures()]),
                  ),
                ),
            ],
          ),
        ),
      ),
    ],
  );
}

/// The dotted line through the city, which runs while something is loaded, and the line past it.
class _Lines extends StatefulWidget {
  const _Lines({
    required this.through,
    required this.past,
    required this.wide,
    required this.moving,
    required this.above,
    required this.below,
  });
  final Color through;
  final Color? past;
  final bool wide, moving;

  /// The heights of the texts at the first circle and at the last one.
  final double above, below;

  @override
  State<_Lines> createState() => _LinesState();
}

class _LinesState extends State<_Lines> with SingleTickerProviderStateMixin {
  late final _step = AnimationController(vsync: this, duration: const Duration(milliseconds: 700));

  void _run() {
    if (widget.moving && !MediaQuery.disableAnimationsOf(context)) {
      if (!_step.isAnimating) _step.repeat();
    } else {
      _step.stop();
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _run();
  }

  @override
  void didUpdateWidget(_Lines old) {
    super.didUpdateWidget(old);
    _run();
  }

  @override
  void dispose() {
    _step.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => RepaintBoundary(
    child: CustomPaint(
      painter: _LinesPainter(_step, widget.through, widget.past, widget.wide, widget.above, widget.below),
    ),
  );
}

class _LinesPainter extends CustomPainter {
  _LinesPainter(this.step, this.through, this.past, this.wide, this.above, this.below) : super(repaint: step);
  final Animation<double> step;
  final Color through;
  final Color? past;
  final bool wide;
  final double above, below;

  /// How far the line keeps from the circle so that it passes texts of this height.
  static double _room(double texts) => max(_Stop.size, (texts - _Stop.size / 2 + 6) * 2.05);

  @override
  void paint(Canvas canvas, Size size) {
    final middle = _Stop.size / 2, bottom = size.height - middle, right = size.width - 20;
    if (past case final color?) {
      // below the texts of the first circle and above those of the last one
      final low = middle + _room(above), high = bottom - _room(below);
      canvas.drawPath(
        Path()
          ..moveTo(middle, middle)
          ..cubicTo(middle + 4, low + 14, right, low - 26, right, low + 44)
          ..lineTo(right, high - 44)
          ..cubicTo(right, high + 26, middle + 4, high - 14, middle, bottom),
        Paint()
          ..color = color
          ..style = PaintingStyle.stroke
          ..strokeCap = StrokeCap.round
          ..strokeWidth = wide ? 5 : 3,
      );
    }
    const gap = 12.0;
    final dot = Paint()..color = through;
    // the circles are drawn over the ends
    for (var y = middle + step.value * gap; y < bottom; y += gap) {
      canvas.drawCircle(Offset(middle, y), 2.6, dot);
    }
  }

  @override
  bool shouldRepaint(_LinesPainter old) =>
      old.through != through || old.past != past || old.wide != wide || old.above != above || old.below != below;
}

/// What the main screen and the icon next to the clock say about the VPN.
enum Look { off, wait, on, trouble }

class SwitchView {
  const SwitchView(this.look, this.title, this.text);
  final Look look;
  final String title, text;

  static SwitchView of(AppModel model) {
    final view = _of(model);
    if (model.status.shut) {
      return SwitchView(
        Look.trouble,
        tr('Интернет закрыт', 'The internet is closed'),
        [
          if (view.text.isNotEmpty) '${view.text}.',
          tr(
            'Без VPN интернета нет: так вы выбрали в настройках.',
            'There is no internet without the VPN: you chose so in the settings.',
          ),
        ].join(' '),
      );
    }
    if (model.status.lock != 'failed') return view;
    return SwitchView(
      view.look,
      view.title,
      [
        if (view.text.isNotEmpty) '${view.text}.',
        tr(
          'Закрыть интернет без VPN не получилось: компьютер не принял запрет.',
          'The internet without the VPN could not be closed: the computer did not take the rules.',
        ),
      ].join(' '),
    );
  }

  static SwitchView _of(AppModel model) {
    final status = model.status, profile = model.profile(model.active), other = status.besideName;
    if (status.pause case final end? when status.off) {
      return SwitchView(
        Look.off,
        tr('Пауза до ${clock(end)}', 'Paused until ${clock(end)}'),
        tr('Потом VPN включится сам', 'Then the VPN comes back by itself'),
      );
    }
    if (status.off) {
      final off = tr('VPN выключен', 'VPN is off');
      if (profile?.revoked == true || status.error == 'no_hub') {
        return SwitchView(
          Look.off,
          off,
          trDevice(
            'Этот телефон отключён от хаба. Подключите его заново в настройках',
            'This phone was disconnected from the hub. Connect it again in the settings',
          ),
        );
      }
      return SwitchView(Look.off, off, switch (status.error) {
        'no_server' => _noServer(model),
        'no_service' => tr(
          'Служба VPN Hub не отвечает. Перезагрузите компьютер или установите приложение заново',
          'The VPN Hub service does not answer. Restart the computer or install the app again',
        ),
        'permission' => trDevice(
          'Телефон не разрешил включить VPN. Возможно, включён другой VPN',
          'The phone did not allow the VPN. Another VPN may be on',
        ),
        'failed' => tr('Включить не получилось. Попробуйте ещё раз', 'It did not turn on. Try again'),
        _ => '',
      });
    }
    if (status.state == 'on' && status.error.isNotEmpty && status.health == 'ok' && status.hub != model.activeId) {
      final before = model.hubs.where((h) => h.id == status.hub).firstOrNull?.name;
      return SwitchView(
        Look.on,
        tr('VPN включён', 'VPN is on'),
        before == null
            ? _noServer(model)
            : tr(
                'У «${model.active?.name}» пока нет готовых серверов, интернет идёт через «$before»',
                '${model.active?.name} has no server ready yet, your internet goes through $before',
              ),
      );
    }
    if (status.state == 'on' && status.error == 'no_hub') {
      return SwitchView(
        Look.trouble,
        trDevice('Телефон отключён от хаба', 'Disconnected from the hub'),
        tr(
          'Интернета нет, пока VPN включён. Подключите хаб заново в настройках или выключите VPN',
          'No internet while the VPN is on. Connect the hub again in the settings or turn the VPN off',
        ),
      );
    }
    if (status.state == 'on' && status.beside == 'names') {
      return SwitchView(
        Look.trouble,
        tr('Сайты не открываются', 'Sites do not open'),
        tr(
          '${other ?? 'Другой VPN'} забирает себе имена всех сайтов. Выключите один из двух',
          '${other ?? 'Another VPN'} takes the names of all sites. Turn one of the two off',
        ),
      );
    }
    if (status.state == 'on' && status.beside == 'theirs') {
      return SwitchView(
        Look.trouble,
        tr('Интернет идёт через ${other ?? 'другой VPN'}', '${other ?? 'Another VPN'} has your internet'),
        tr(
          'Он забирает весь трафик. Выключите его, если нужен этот',
          'It takes all the traffic. Turn it off to use this one',
        ),
      );
    }
    if (status.picking) {
      return SwitchView(
        Look.trouble,
        pickingText,
        status.health == 'ok'
            ? tr(
                'Подключение есть, но данные по нему останавливаются. Это может занять несколько минут',
                'It connects, but the data stops on the way. This can take a few minutes',
              )
            : tr(
                'Обычные здесь не проходят. Это может занять несколько минут',
                'The usual ones do not get through here. This can take a few minutes',
              ),
      );
    }
    if (status.state == 'on' && status.health == 'ok') {
      final id = status.connection.split('/').first;
      final name = model.server(model.hubs.where((h) => h.id == status.hub).firstOrNull, id)?.name;
      final on = tr('VPN включён', 'VPN is on');
      if (name == null) return SwitchView(Look.on, on, '');
      if (status.beside == 'both' && status.others.isNotEmpty && model.rival == null) {
        return SwitchView(
          Look.on,
          on,
          tr(
            'Интернет идёт через «$name». Рядом включён ${other ?? 'другой VPN'}, вы решили его оставить',
            'Your internet goes through $name. ${other ?? 'Another VPN'} is on as well, you chose to leave it',
          ),
        );
      }
      if (status.beside == 'both') {
        return SwitchView(
          Look.on,
          on,
          tr(
            '${other ?? 'Другой VPN'} тоже забирает весь трафик, его сети могут не открываться',
            '${other ?? 'Another VPN'} wants all the traffic too, its networks may not open',
          ),
        );
      }
      if (status.beside == 'split') {
        return SwitchView(
          Look.on,
          on,
          tr(
            'Интернет идёт через «$name», сети ${other ?? 'другого VPN'} — через него',
            'Your internet goes through $name, the networks of ${other ?? 'the other VPN'} go through it',
          ),
        );
      }
      return SwitchView(
        Look.on,
        on,
        model.onlySites || (model.onlyApps && model.vpnApps.isNotEmpty)
            ? tr('Через «$name» идёт только выбранное', 'Only what you chose goes through $name')
            : tr('Интернет идёт через «$name»', 'Your internet goes through $name'),
      );
    }
    if (status.state == 'on' && status.error == 'no_server') {
      return SwitchView(Look.trouble, tr('Интернета нет', 'No internet'), _noServer(model));
    }
    if (status.state == 'on' && status.health == 'down' && status.beside == 'both') {
      return SwitchView(
        Look.trouble,
        tr('Мешает ${other ?? 'другой VPN'}', '${other ?? 'Another VPN'} is in the way'),
        tr(
          'Он тоже забирает весь трафик. Выключите один из двух',
          'It wants all the traffic too. Turn one of the two off',
        ),
      );
    }
    if (status.state == 'on' && status.health == 'down' && status.listed) {
      return SwitchView(
        Look.trouble,
        tr('Открыты только разрешённые сайты', 'Only permitted sites open'),
        tr(
          'Оператор сейчас пропускает только их, и VPN здесь не подключится. Поможет Wi-Fi. Когда это закончится, VPN включится сам',
          'Your operator lets through nothing else now, so the VPN cannot connect here. Wi-Fi helps. The VPN comes back by itself when this ends',
        ),
      );
    }
    if (status.state == 'on' && status.health == 'down' && status.entryDown && throughFails(model)) {
      return SwitchView(
        Look.trouble,
        tr('Другой сервер не отвечает', 'The other server does not answer'),
        tr(
          'Вы выбрали путь через него, поэтому сразу в город VPN не пойдёт. Продолжаем пробовать',
          'You chose the way through it, so the VPN does not go straight to the city. Still trying',
        ),
      );
    }
    if (status.state == 'on' && status.health == 'down') {
      return SwitchView(
        Look.trouble,
        tr('Серверы не отвечают', 'No answer from the servers'),
        tr(
          'Продолжаем пробовать. Интернет откроется, когда появится связь или вы выключите VPN',
          'Still trying. The internet comes back when a server answers or you turn the VPN off',
        ),
      );
    }
    return SwitchView(
      Look.wait,
      tr('Подключаемся', 'Connecting'),
      tr('Подбираем рабочий способ подключения', 'Looking for a way that works'),
    );
  }
}

String get openInternetText => tr('Открыть интернет', 'Open the internet');

/// The person has left only some protocols of this server.
bool _narrowed(Hub hub, String server) =>
    hub.protocols.containsKey(server) || (hub.protocolSkipped[server]?.isNotEmpty ?? false);

String _noServer(AppModel model) => (model.active?.entry ?? '').isNotEmpty
    ? tr(
        'Город или другой сервер, через который вы к нему идёте, сейчас недоступен. Выберите другие или выключите второй сервер',
        'The city, or the other server on the way to it, is not available now. Choose others or turn the second server off',
      )
    : model.active?.server.isEmpty ?? true
    ? model.active?.skipped.isNotEmpty == true
          ? tr(
              'Города, которые вы оставили для «Авто», сейчас недоступны. Выберите другой или разрешите больше городов',
              'The cities you left for "Automatic" are not available now. Choose another one or allow more cities',
            )
          : model.active != null &&
                model.active!
                    .automatic(model.profile(model.active))
                    .any((s) => s.ready && _narrowed(model.active!, s.id))
          ? tr(
              'Способы подключения, которые вы оставили, сейчас недоступны. Разрешите другие в настройках города',
              'The ways of connecting that you left are not available now. Allow others in the settings of the city',
            )
          : tr(
              'На хабе сейчас нет готовых серверов. Попробуйте позже',
              'The hub has no server ready now. Try again later',
            )
    : _narrowed(model.active!, model.active!.server)
    ? tr(
        'Город или способ подключения, который вы для него оставили, сейчас недоступен. Выберите другие',
        'The city, or the way of connecting that you left for it, is not available now. Choose others',
      )
    : tr(
        'Выбранный город сейчас недоступен. Выберите другой или «Авто»',
        'The chosen city is not available now. Choose another one or "Automatic"',
      );
