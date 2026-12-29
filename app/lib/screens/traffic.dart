import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../needs.dart';
import '../own.dart';
import '../ui.dart';
import '../ways.dart';
import '../words.dart';
import 'blocked.dart';
import 'needs.dart';
import 'own.dart';
import 'routes.dart';

/// A site and the way it goes, with the connections to it that are open now.
class _Visit {
  _Visit(this.site, this.way);
  final String site, way;
  Map<String, num> live = {};
  num _closed = 0;

  num get bytes => live.values.fold(_closed, (sum, n) => sum + n);

  void update(Map<String, num> now) {
    live.forEach((id, n) => _closed += now.containsKey(id) ? 0 : n);
    live = now;
  }
}

/// Which way the open sites go, and a quick way to change it. Nothing here outlives the screen.
class TrafficScreen extends StatefulWidget {
  const TrafficScreen({super.key});

  @override
  State<TrafficScreen> createState() => _TrafficScreenState();
}

class _TrafficScreenState extends State<TrafficScreen> {
  static const _most = 200;
  final _visits = <_Visit>[]; // the newest first
  late final Timer _timer;
  bool _asking = false;

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(const Duration(seconds: 1), (_) => _ask());
    _ask();
  }

  @override
  void dispose() {
    _timer.cancel();
    super.dispose();
  }

  Future<void> _ask() async {
    if (_asking || WidgetsBinding.instance.lifecycleState == AppLifecycleState.paused) return;
    _asking = true;
    try {
      final now = <(String, String), Map<String, num>>{};
      for (final c in await Native.connections()) {
        (now[(c.site, c.way)] ??= {})[c.id] = c.bytes;
      }
      if (!mounted) return;
      setState(() {
        for (final v in _visits) {
          v.update(now.remove((v.site, v.way)) ?? const {});
        }
        now.forEach((key, live) => _visits.insert(0, _Visit(key.$1, key.$2)..live = live));
        if (_visits.length > _most) _visits.removeRange(_most, _visits.length);
      });
    } on PlatformException {
      // the service is starting again
    } finally {
      _asking = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return Page2(
      title: tr('Открыто сейчас', 'Open now'),
      intro: model.status.off
          ? tr('Включите VPN, и здесь появятся открытые сайты.', 'Turn the VPN on to see the open sites here.')
          : _visits.isEmpty
          ? tr('Откройте сайт или приложение, и оно появится здесь.', 'Open a site or an app and it appears here.')
          : trDevice(
              'Нажмите на сайт, чтобы изменить его путь. Этот список телефон не запоминает.',
              'Tap a site to change its way. The phone does not remember this list.',
            ),
      children: [
        if (!model.status.off) Rows([RowTile(tr('За сеанс', 'This session'), value: bytes(model.status.total))]),
        if (_visits.isNotEmpty)
          Rows([
            for (final v in _visits)
              RowTile(
                v.site,
                leading: Icon(switch (v.way) {
                  'DIRECT' => Icons.public_rounded,
                  'REJECT' => Icons.block_rounded,
                  _ => Icons.shield_outlined,
                }, color: v.live.isEmpty ? context.c.text2 : null),
                subtitle: _way(model, v.way),
                value: bytes(v.bytes),
                color: v.live.isEmpty ? context.c.text2 : null,
                onTap: () => _change(context, model, v),
              ),
          ]),
      ],
    );
  }

  static bool _atHome(String site) =>
      RegExp(r'^(10|127|172\.(1[6-9]|2\d|3[01])|192\.168|169\.254|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7]))\.[\d./]+$')
          .hasMatch(site);

  static String _way(AppModel model, String way) => switch (way) {
    'DIRECT' => tr('Напрямую', 'Direct'),
    'REJECT' => tr('Заблокировано', 'Blocked'),
    _ when model.ownFile(way) != null => tr(
      'Через своё подключение: ${model.ownFile(way)!.name}',
      'Through your own connection: ${model.ownFile(way)!.name}',
    ),
    _ =>
      tr('Через VPN', 'In the VPN') +
          switch (way.split('/')) {
            [final id, final proto] when model.server(model.active, id) != null =>
              ': ${model.server(model.active, id)!.name}, ${protocolName(proto)}',
            _ => '',
          },
  };

  Future<void> _change(BuildContext context, AppModel model, _Visit v) async {
    if (model.ownFile(v.way) case final own?) {
      await Navigator.push(context, MaterialPageRoute(builder: (_) => OwnFileScreen(own.id)));
      return;
    }
    final site = await Native.site(v.site);
    if (site == null || !context.mounted) return;
    if ((await model.led([site])).isNotEmpty) {
      if (!context.mounted) return;
      await Navigator.push(context, MaterialPageRoute(builder: (_) => const RoutesScreen()));
      return;
    }
    if (v.way == 'REJECT') {
      final closed = await Native.closed();
      if (!context.mounted) return;
      if (closed.any((c) => site == c.site || site.endsWith('.${c.site}'))) {
        await Navigator.push(context, MaterialPageRoute(builder: (_) => const BlockedScreen()));
        return;
      }
    }
    // a whole service changes its way at once, and so does a site that the person has already chosen a way for
    final service = await Native.aboutService(site);
    if (service != null && canChoose(service.kind) && (service.kind != 'site' || model.needs.containsKey(service.id))) {
      if (context.mounted) await openService(context, service.id, service.name);
      return;
    }
    if (!context.mounted) return;
    final past = v.way == 'DIRECT', own = model.onlySites ? model.vpnSites : model.sites;
    bool about(String e) => e == site || e.endsWith('.$site') || site.endsWith('.$e');
    // what is direct because of a ready list goes back into the VPN by the list of exceptions
    final overruled = !model.onlySites && (model.inside.contains(site) || (past && !own.any(about) && !_atHome(site)));
    final list = overruled ? model.inside : own, listed = list.contains(site);
    final toVpn = (model.onlySites || overruled) != listed; // where the change leads
    if (!listed && (v.way == 'REJECT' || past != toVpn)) {
      // the rows show whole sites, and the list may have a part of this one or a zone around it
      final cause = list.where(about).firstOrNull;
      return say(
        context,
        cause != null && v.way != 'REJECT'
            ? tr('Так решает «$cause» в ваших сайтах', 'Because of $cause in your sites')
            : past
            ? tr(
                'Напрямую из-за другой настройки: готовый список, приложение или домашняя сеть',
                'Directly because of another setting: a ready-made list, an app or the home network',
              )
            : v.way == 'REJECT'
            ? tr('Для этого сайта сейчас нет пути', 'There is no way for this site now')
            : tr('Уже идёт через VPN', 'Already uses the VPN'),
      );
    }
    final sure = await confirm(
      context,
      title: v.site,
      text: toVpn
          ? tr(
              'Открывать этот сайт через VPN? VPN переподключится, это займёт пару секунд.',
              'Open this site through the VPN? The VPN reconnects, it takes a couple of seconds.',
            )
          : tr(
              'Открывать этот сайт напрямую, мимо VPN? VPN переподключится, это займёт пару секунд.',
              'Open this site directly, past the VPN? The VPN reconnects, it takes a couple of seconds.',
            ),
      action: toVpn ? tr('Через VPN', 'In the VPN') : tr('Напрямую', 'Direct'),
      danger: false,
    );
    if (sure) await model.change(() => listed ? list.remove(site) : list.insert(0, site));
  }
}
