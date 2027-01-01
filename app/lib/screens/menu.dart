import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../ui.dart';
import '../wide.dart';
import 'ai.dart';
import 'copies.dart';
import 'home.dart';
import 'home_hub.dart';
import 'hubs.dart';
import 'own.dart';
import 'routes.dart';
import 'servers.dart';
import 'settings.dart';
import 'traffic.dart';

/// What the menu knows a page by.
Object sectionOf(Widget screen) => screen is PartScreen ? screen.part : screen.runtimeType;

/// A page that the menu may show too: it lights up there, wherever the person has opened it from.
Route<T> pageOf<T>(Widget screen) => MaterialPageRoute<T>(
  settings: RouteSettings(arguments: sectionOf(screen)),
  builder: (_) => screen,
);

typedef _Line = ({IconData icon, String title, Widget? screen});

List<({String? title, List<_Line> lines})> _menu(AppModel model) => [
  (
    title: null,
    lines: [
      (icon: Icons.home_outlined, title: tr('Главная', 'Home'), screen: null),
      if (model.started) ...[
        (icon: Icons.location_on_outlined, title: tr('Город', 'City'), screen: const ServersScreen()),
        (icon: Icons.alt_route_rounded, title: routesTitle, screen: const RoutesScreen()),
        (icon: Icons.swap_vert_rounded, title: tr('Открыто сейчас', 'Open now'), screen: const TrafficScreen()),
      ],
    ],
  ),
  (
    title: tr('Серверы и ключи', 'Servers and keys'),
    lines: [
      if (model.home.there) (icon: Icons.computer_rounded, title: myVpnText, screen: const MyVpnScreen()),
      if (model.hubs.isNotEmpty) (icon: Icons.dns_outlined, title: tr('Хабы', 'Hubs'), screen: const HubsScreen()),
      (icon: Icons.vpn_key_outlined, title: tr('Свои подключения', 'Your own connections'), screen: const OwnScreen()),
      if (canMove(model)) (icon: Icons.move_up_rounded, title: copiesText, screen: const CopiesScreen()),
    ],
  ),
  (
    title: tr('Настройки', 'Settings'),
    lines: [
      (icon: Icons.search_rounded, title: tr('Найти настройку', 'Find a setting'), screen: const SettingsScreen()),
      (icon: Icons.shield_outlined, title: Part.guard.title, screen: const PartScreen(Part.guard)),
      (icon: Icons.cable_rounded, title: Part.connection.title, screen: const PartScreen(Part.connection)),
      (icon: Icons.web_asset_rounded, title: Part.app.title, screen: const PartScreen(Part.app)),
      (icon: Icons.auto_awesome_outlined, title: aiTitle, screen: const AiScreen()),
      (icon: Icons.help_outline_rounded, title: Part.help.title, screen: const PartScreen(Part.help)),
    ],
  ),
];

/// The left side of a wide window. It stands beside the navigator, so a click there replaces what is open.
class SideMenu extends StatelessWidget {
  const SideMenu({super.key});

  static void _go(Widget? screen) {
    final open = navigator.currentState;
    if (open == null) return;
    open.popUntil((route) => route.isFirst);
    if (screen == null) return;
    open.push(
      PageRouteBuilder<void>(
        settings: RouteSettings(arguments: sectionOf(screen)),
        transitionDuration: Duration.zero,
        reverseTransitionDuration: Duration.zero,
        pageBuilder: (_, _, _) => screen,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, screens = Wide.screensOf(context);
    final section = screens?.section, asks = screens?.asks ?? false;
    return IgnorePointer(
      ignoring: asks,
      child: Material(
        color: context.c.surface,
        child: Stack(
          children: [
            Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(20, 18, 16, 14),
                  child: Row(
                    children: [
                      const Logo(size: 26),
                      const SizedBox(width: 10),
                      Text('VPN Hub', style: Styles.row.copyWith(fontWeight: FontWeight.w600)),
                    ],
                  ),
                ),
                Expanded(
                  child: SingleChildScrollView(
                    padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        for (final group in _menu(model)) ...[
                          if (group.title case final title?)
                            Padding(
                              padding: const EdgeInsets.fromLTRB(12, 16, 12, 6),
                              child: Semantics(header: true, child: Text(title, style: Styles.small(context))),
                            ),
                          for (final line in group.lines)
                            _MenuTile(
                              line.icon,
                              line.title,
                              chosen: line.screen == null ? section == null : section == sectionOf(line.screen!),
                              onTap: () => _go(line.screen),
                            ),
                        ],
                      ],
                    ),
                  ),
                ),
                if (model.update case final offer?)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(10, 0, 10, 8),
                    child: _MenuTile(
                      Icons.download_rounded,
                      model.updating
                          ? updatingText(model)
                          : tr('Обновить до ${offer.version}', 'Update to ${offer.version}'),
                      color: context.c.ok,
                      onTap: model.updating ? null : () => offerUpdate(navigator.currentContext!, offer),
                    ),
                  ),
                if (canSwitch(model) && section != null) _State(model), // the first screen has a button of its own
              ],
            ),
            if (asks) const Positioned.fill(child: ColoredBox(color: Colors.black54)),
          ],
        ),
      ),
    );
  }
}

class _MenuTile extends StatelessWidget {
  const _MenuTile(this.icon, this.title, {this.chosen = false, this.color, required this.onTap});
  final IconData icon;
  final String title;
  final bool chosen;
  final Color? color;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    container: true,
    button: true,
    selected: chosen,
    child: Material(
      color: chosen ? context.c.surface2 : Colors.transparent,
      borderRadius: BorderRadius.circular(10),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
          child: Row(
            children: [
              Icon(icon, size: 19, color: color ?? (chosen ? context.c.text : context.c.text2)),
              const SizedBox(width: 12),
              Expanded(
                child: Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Styles.row.copyWith(color: color, fontWeight: chosen ? FontWeight.w600 : null),
                ),
              ),
            ],
          ),
        ),
      ),
    ),
  );
}

/// The VPN is always at hand, on whatever page the person is.
class _State extends StatelessWidget {
  const _State(this.model);
  final AppModel model;

  @override
  Widget build(BuildContext context) {
    final view = SwitchView.of(model), c = context.c;
    return Container(
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: c.border)),
      ),
      child: MergeSemantics(
        child: InkWell(
          onTap: _toggle,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(20, 10, 12, 10),
            child: Row(
              children: [
                Container(
                  width: 9,
                  height: 9,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: switch (view.look) {
                      Look.on || Look.wait => c.ok,
                      Look.trouble => c.warn,
                      Look.off => c.track,
                    },
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Text(view.title, maxLines: 2, overflow: TextOverflow.ellipsis, style: Styles.small(context)),
                ),
                Switch(value: !model.status.off, onChanged: (_) => _toggle()),
              ],
            ),
          ),
        ),
      ),
    );
  }

  void _toggle() => toggleVpn(navigator.currentContext!, model);
}
