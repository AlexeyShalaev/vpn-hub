import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../ui.dart';
import '../words.dart';
import 'check.dart';
import 'servers.dart';
import 'settings.dart';
import 'sites.dart';

class HomeScreen extends StatelessWidget {
  const HomeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    final status = model.status, hub = model.active;
    final view = SwitchView.of(model);
    void open(Widget screen) => Navigator.push(context, MaterialPageRoute(builder: (_) => screen));

    return Scaffold(
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(20, 8, 20, 16),
          child: Column(
            children: [
              Row(
                children: [
                  const Logo(),
                  const SizedBox(width: 10),
                  const Text('VPN Hub', style: TextStyle(fontSize: 17, fontWeight: FontWeight.w600)),
                  Expanded(
                    child: model.update == null
                        ? const SizedBox()
                        : Align(
                            alignment: Alignment.centerRight,
                            child: TextButton(
                              onPressed: model.updating ? null : () => offerUpdate(context, model.update!),
                              child: Text(model.updating ? updatingText(model) : tr('Обновить', 'Update'), maxLines: 1),
                            ),
                          ),
                  ),
                  IconButton(
                    tooltip: tr('Настройки', 'Settings'),
                    onPressed: () => open(const SettingsScreen()),
                    icon: const Icon(Icons.tune_rounded),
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
                        children: [
                          const Spacer(),
                          Semantics(
                            liveRegion: true,
                            child: Column(
                              children: [
                                Text(
                                  view.title,
                                  textAlign: TextAlign.center,
                                  style: const TextStyle(
                                    fontSize: 32,
                                    fontWeight: FontWeight.w600,
                                    letterSpacing: -0.6,
                                    height: 1.15,
                                  ),
                                ),
                                const SizedBox(height: 8),
                                ConstrainedBox(
                                  constraints: const BoxConstraints(minHeight: 46, maxWidth: 310),
                                  child: Text(view.text, textAlign: TextAlign.center, style: Styles.body(context)),
                                ),
                              ],
                            ),
                          ),
                          const SizedBox(height: 32),
                          BigSwitch(
                            on: !status.off,
                            color: switch (view.look) {
                              Look.off => context.c.track,
                              Look.wait => context.c.text2,
                              Look.on => context.c.ok,
                              Look.trouble => context.c.warn,
                            },
                            onTap: () async {
                              HapticFeedback.mediumImpact();
                              if (!await model.toggle() && context.mounted) {
                                say(
                                  context,
                                  trDevice(
                                    'Без разрешения телефона VPN не включить',
                                    'The VPN needs the permission of the phone',
                                  ),
                                );
                              }
                            },
                          ),
                          const SizedBox(height: 28),
                          SizedBox(
                            height: 48,
                            child: view.look == Look.trouble || (status.off && status.error.isNotEmpty)
                                ? TextButton(
                                    onPressed: () => open(const CheckScreen()),
                                    child: Text(tr('Проверить соединение', 'Check the connection')),
                                  )
                                : view.look == Look.on
                                ? ExcludeSemantics(
                                    child: Text(
                                      '↓ ${bytes(status.down)}/${tr('с', 's')}   ↑ ${bytes(status.up)}/${tr('с', 's')}\n'
                                      '${tr('За сеанс', 'This session')} ${bytes(status.total)}',
                                      textAlign: TextAlign.center,
                                      style: Styles.small(context)
                                          .copyWith(fontFeatures: const [FontFeature.tabularFigures()]),
                                    ),
                                  )
                                : null,
                          ),
                          const Spacer(),
                          _Card(tr('Сервер', 'Server'), _serverText(model, hub), () => open(const ServersScreen())),
                          const SizedBox(height: 10),
                          _Card(tr('Мимо VPN', 'Past the VPN'), bypassText(model), () => open(const SitesScreen())),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  static String _serverText(AppModel model, Hub? hub) {
    if (hub == null) return tr('Не выбран', 'Not chosen');
    final name = hub.server.isEmpty
        ? tr('Авто', 'Automatic')
        : model.server(hub, hub.server)?.name ?? tr('Сервер убран из хаба', 'Removed from the hub');
    return model.hubs.length > 1 ? '${hub.name} · $name' : name;
  }
}

/// What the main screen and the icon next to the clock say about the VPN.
enum Look { off, wait, on, trouble }

class SwitchView {
  const SwitchView(this.look, this.title, this.text);
  final Look look;
  final String title, text;

  static SwitchView of(AppModel model) {
    final status = model.status, profile = model.profile(model.active);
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
        _ => tr('Нажмите, чтобы включить', 'Tap to turn it on'),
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
    if (status.state == 'on' && status.health == 'ok') {
      final id = status.connection.split('/').first;
      final name = model.server(model.hubs.where((h) => h.id == status.hub).firstOrNull, id)?.name;
      final on = tr('VPN включён', 'VPN is on');
      if (name == null) return SwitchView(Look.on, on, '');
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

String _noServer(AppModel model) => model.active?.server.isEmpty ?? true
    ? tr('На хабе сейчас нет готовых серверов. Попробуйте позже', 'The hub has no server ready now. Try again later')
    : tr(
        'Выбранный сервер сейчас недоступен. Выберите другой или «Авто»',
        'The chosen server is not available now. Choose another one or "Automatic"',
      );

/// The main switch, large enough for any finger.
class BigSwitch extends StatelessWidget {
  const BigSwitch({super.key, required this.on, required this.color, required this.onTap});
  final bool on;
  final Color color;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    toggled: on,
    button: true,
    label: 'VPN',
    onTap: onTap,
    child: GestureDetector(
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 220),
        width: 236,
        height: 124,
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(62)),
        child: AnimatedAlign(
          duration: const Duration(milliseconds: 220),
          curve: Curves.easeOutCubic,
          alignment: on ? Alignment.centerRight : Alignment.centerLeft,
          child: Container(
            width: 104,
            height: 104,
            decoration: const BoxDecoration(
              color: Colors.white,
              shape: BoxShape.circle,
              boxShadow: [BoxShadow(color: Color(0x2e111214), blurRadius: 10, offset: Offset(0, 2))],
            ),
            child: Center(
              child: SizedBox.square(
                dimension: 60,
                child: CustomPaint(painter: VMark(on ? color : const Color(0xff8f939c))),
              ),
            ),
          ),
        ),
      ),
    ),
  );
}

class _Card extends StatelessWidget {
  const _Card(this.label, this.value, this.onTap);
  final String label, value;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Material(
    color: context.c.surface,
    clipBehavior: Clip.antiAlias,
    shape: RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(18),
      side: BorderSide(color: context.c.border),
    ),
    child: InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(18, 12, 14, 12),
        child: Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(label, style: Styles.small(context)),
                  const SizedBox(height: 2),
                  Text(value, style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w600)),
                ],
              ),
            ),
            Icon(Icons.chevron_right_rounded, color: context.c.text2),
          ],
        ),
      ),
    ),
  );
}
