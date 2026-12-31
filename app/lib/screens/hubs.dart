import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../pairing.dart';
import '../ui.dart';
import 'connect.dart';
import 'home_hub.dart';
import 'settings.dart';

class HubsScreen extends StatelessWidget {
  const HubsScreen({super.key});

  Future<void> _rename(BuildContext context, AppModel model, Hub hub) async {
    final name = await askText(
      context,
      title: tr('Название хаба', 'Name of the hub'),
      action: tr('Сохранить', 'Save'),
      value: hub.name,
      help: trDevice('Видно только на этом телефоне', 'Visible only on this phone'),
      check: (text) async => text.isEmpty || text.length > 40 ? tr('От 1 до 40 знаков', '1 to 40 characters') : null,
    );
    if (name != null) await model.change(() => hub.name = name, reconnect: false);
  }

  Future<void> _move(BuildContext context, AppModel model, Hub hub) async {
    final typed = await askText(
      context,
      title: tr('Адрес хаба', 'Address of the hub'),
      action: tr('Сохранить', 'Save'),
      value: hostOf(hub.url),
      help: tr(
        'Если хаб переехал, введите новый адрес. Входить заново не нужно.',
        'If the hub has moved, enter the new address. You do not have to sign in again.',
      ),
      check: (text) async {
        if (text == hostOf(hub.url)) return null;
        try {
          await model.move(hub, text);
          return null;
        } on ApiError catch (e) {
          return e.message;
        }
      },
    );
    if (typed == null || !context.mounted) return;
    say(context, tr('Адрес хаба: ${hostOf(hub.url)}', 'Address of the hub: ${hostOf(hub.url)}'));
  }

  Future<void> _remove(BuildContext context, AppModel model, Hub hub) async {
    final sure = await confirm(
      context,
      title: tr('Отключить «${hub.name}»?', 'Disconnect ${hub.name}?'),
      text: trDevice(
        'Ключи этого хаба сотрутся с телефона и снимутся с серверов. Чтобы вернуться, нужен новый код или пароль.',
        'The keys of this hub are erased from the phone and removed from the servers. To come back you need a new code or the password.',
      ),
      action: tr('Отключить', 'Disconnect'),
    );
    if (!sure) return;
    final told = await model.remove(hub);
    if (!context.mounted) return;
    if (!told) {
      say(
        context,
        trDevice(
          'С телефона стёрто, но хаб не ответил. Удалите это устройство и в панели',
          'Erased from the phone, but the hub did not answer. Delete this device in the panel too',
        ),
      );
    }
    if (model.hubs.isEmpty) Navigator.popUntil(context, (r) => r.isFirst);
  }

  static String _spare(AppModel model, Hub hub) {
    final others = [for (final url in model.addressesOf(hub).skip(1)) hostOf(url)];
    return others.isEmpty
        ? tr('Адрес', 'Address')
        : tr('Адрес. Запасные: ${others.join(', ')}', 'Address. Spare ones: ${others.join(', ')}');
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    return Page2(
      title: tr('Хабы', 'Hubs'),
      onRefresh: model.refreshAll,
      bottom: BigButton(
        tr('Добавить хаб', 'Add a hub'),
        onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const AddHubScreen())),
      ),
      children: [
        for (final hub in model.hubs)
          Rows(title: hub.name, [
            if (hub.atHome)
              const MyVpnTile()
            else
              RowTile(hostOf(hub.url), subtitle: _spare(model, hub), onTap: () => _move(context, model, hub)),
            if (hub.user.isNotEmpty) RowTile(hub.user, subtitle: tr('Учётная запись', 'Account')),
            if (model.profile(hub) case final p?)
              p.revoked
                  ? RowTile(
                      trDevice('Телефон отключён от этого хаба', 'This phone was disconnected from the hub'),
                      color: context.c.danger,
                    )
                  : RowTile(
                      p.device,
                      subtitle: tr(
                        'Это устройство. Обновлено ${ago(p.fetchedAt)}',
                        'This device. Updated ${ago(p.fetchedAt)}',
                      ),
                    ),
            RowTile(tr('Переименовать', 'Rename'), onTap: () => _rename(context, model, hub)),
            RowTile(tr('Отключить', 'Disconnect'), color: context.c.danger, onTap: () => _remove(context, model, hub)),
          ]),
        if (model.hubs.isNotEmpty) settingRows(hubSettings(context)),
        if (model.hubs.length > 1)
          Text(
            tr(
              'Хабы не знают друг о друге. VPN работает через один из них.',
              'Hubs do not know about each other. The VPN uses one of them.',
            ),
            style: Styles.small(context),
          ),
      ],
    );
  }
}
