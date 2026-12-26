import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../help.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../pairing.dart';
import '../transfer.dart';
import '../ui.dart';
import '../update.dart';
import '../words.dart';
import 'blocked.dart';
import 'check.dart';
import 'help.dart';
import 'connect.dart';
import 'hotkey.dart';
import 'others.dart';
import 'own.dart';
import 'sites.dart';
import 'traffic.dart';
import 'tv.dart';
import 'tuning.dart';
import 'ways.dart';

const _source = 'https://github.com/AlexeyShalaev/vpn-hub/tree/master/app';

class SettingsScreen extends StatelessWidget {
  const SettingsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model;
    void open(Widget screen) => Navigator.push(context, MaterialPageRoute(builder: (_) => screen));
    final themes = {
      if (!onTv) 'system': trDevice('Как в системе', 'Same as the phone'),
      'light': tr('Светлая', 'Light'),
      'dark': tr('Тёмная', 'Dark'),
    };
    final theme = onTv && model.theme == 'system' ? 'dark' : model.theme;
    final languages = {'system': trDevice('Как в системе', 'Same as the phone'), 'ru': 'Русский', 'en': 'English'};

    final files = !lacks.contains('files');
    return Page2(
      title: tr('Настройки', 'Settings'),
      children: [
        Rows([
          RowTile(tr('Хабы', 'Hubs'), value: '${model.hubs.length}', onTap: () => open(const HubsScreen())),
          RowTile(tr('Напрямую', 'Direct'), subtitle: bypassText(model), onTap: () => open(const SitesScreen())),
          if (!onIPhone)
            RowTile(
              tr('Свой путь', 'Own ways'),
              subtitle: waysSettingsText(model),
              onTap: () => open(const WaysScreen()),
            ),
          if (!onIPhone && (!lacks.contains('files') || model.own.isNotEmpty))
            RowTile(
              tr('Свои подключения', 'Your own connections'),
              subtitle: ownSettingsText(model),
              onTap: () => open(const OwnScreen()),
            ),
          if (model.status.others.isNotEmpty)
            RowTile(
              tr('Другие VPN', 'Other VPNs'),
              subtitle: model.status.others.map((o) => o.title).join(', '),
              onTap: () => open(const OthersScreen()),
            ),
        ]),
        Rows(title: tr('Подключение', 'Connection'), [
          if (onComputer) ...[
            SwitchTile(
              tr('Включать вместе с компьютером', 'Turn on with the computer'),
              subtitle: tr('Если VPN был включён перед выключением', 'If the VPN was on before the shutdown'),
              on: model.autoStart,
              onChanged: (on) => model.change(() => model.autoStart = on, reconnect: false),
            ),
            const HotkeyTile(),
            SwitchTile(
              tr('Без VPN интернета нет', 'No internet without the VPN'),
              subtitle: tr(
                'Если VPN прервётся, программы не выйдут в интернет мимо него, даже после перезагрузки. Выключите VPN сами, и интернет откроется',
                'If the VPN breaks off, programs do not get past it, even after a restart. Turn the VPN off yourself, and the internet opens',
              ),
              on: model.lock,
              onChanged: (on) => model.change(() => model.lock = on, reconnect: false),
            ),
          ] else if (onIPhone)
            RowTile(
              tr('VPN остаётся включённым', 'The VPN stays on'),
              subtitle: tr(
                'И после перезагрузки. Выключайте его здесь: из настроек iPhone он включится снова',
                'Also after a restart. Turn it off here: from the iPhone settings it turns on again',
              ),
            ),
          if (onIPhone)
            RowTile(
              tr('Другой VPN', 'Another VPN'),
              subtitle: tr(
                'iPhone держит один VPN: когда включится этот, другой выключится. Если другой включается сам, выключите автоматическое подключение в его приложении',
                'An iPhone keeps one VPN: when this one turns on, the other one goes off. If the other one comes back by itself, turn off the automatic connection in its app',
              ),
            ),
          if (!onComputer && !onIPhone) ...[
            if (onTv)
              SwitchTile(
                tr('Включать вместе с телевизором', 'Turn on with the television'),
                subtitle: tr('Если VPN был включён перед выключением', 'If the VPN was on before the shutdown'),
                on: model.autoStart,
                onChanged: (on) => model.change(() => model.autoStart = on, reconnect: false),
              ),
            if (!lacks.contains('vpn'))
              RowTile(
                tr('Держать VPN включённым', 'Keep the VPN on'),
                subtitle: trDevice(
                  'В настройках телефона: шестерёнка рядом с VPN Hub → «Постоянная VPN». Запрет интернета без VPN там же, но он отключит и приложения, которые идут мимо VPN',
                  'In the phone settings: the gear next to VPN Hub → "Always-on VPN". Forbidding the internet without the VPN there also stops the apps that go past the VPN',
                ),
                onTap: Native.openVpnSettings,
              ),
          ],
          SwitchTile(
            tr('Доступ к домашней сети', 'Home network'),
            subtitle: onTv
                ? tr('Телефон, медиасервер, роутер', 'Phone, media server, router')
                : tr('Принтер, телевизор, роутер', 'Printer, TV, router'),
            on: model.lan,
            onChanged: (on) => model.change(() => model.lan = on),
          ),
          RowTile(
            tr('Реклама и мошенники', 'Ads and fraud'),
            subtitle: guardSettingsText(model),
            onTap: () => open(const BlockedScreen()),
          ),
          RowTile(
            'DNS',
            subtitle: tr('Запросы всегда идут через VPN', 'Requests always go through the VPN'),
            value: model.dns.isEmpty ? 'Cloudflare' : model.dns,
            onTap: () async {
              final text = await askText(
                context,
                title: 'DNS',
                action: tr('Сохранить', 'Save'),
                value: model.dns,
                hint: '1.1.1.1',
                help: tr(
                  'Адрес сервера, https://… или tls://…. Пусто — Cloudflare. Ошибка здесь оставит без интернета',
                  'Address of a server, https://… or tls://…. Empty means Cloudflare. A mistake here leaves you offline',
                ),
                check: (text) async => text.isEmpty || await Native.dns(text) != null
                    ? null
                    : tr('Это не адрес DNS-сервера', 'This is not a DNS server'),
              );
              if (text != null) await model.change(() => model.dns = text);
            },
          ),
          RowTile(
            tr('Тонкая настройка', 'Fine tuning'),
            subtitle: onComputer
                ? tr('Для плохих сетей и отдельных программ', 'For bad networks and single programs')
                : tr('Для сетей, где VPN работает плохо', 'For networks where the VPN works badly'),
            onTap: () => open(const TuningScreen()),
          ),
          RowTile(
            helpText,
            subtitle: tr('Найти причину или написать владельцу', 'Find the reason or write to the owner'),
            onTap: () => open(const HelpScreen()),
          ),
          RowTile(tr('Проверить соединение', 'Check the connection'), onTap: () => open(const CheckScreen())),
          RowTile(
            tr('Что идёт через VPN', 'What uses the VPN'),
            subtitle: tr('Открытые сейчас сайты и их путь', 'The sites open now and the way they go'),
            onTap: () => open(const TrafficScreen()),
          ),
          SwitchTile(
            tr('Сообщать хабу, какие серверы не отвечают', 'Tell the hub which servers do not answer'),
            subtitle: tr(
              'Владелец увидит, что сервер заблокирован, а другие устройства первыми попробуют настройки, которые помогли у вас. Хаб узнает о своих серверах: какой отвечает, каким способом и с какими настройками, как быстро, и мобильный ли интернет. Сайты, оператор и место не сообщаются',
              'The owner sees that a server is blocked, and other devices first try the settings that have helped here. The hub learns about its own servers: which one answers, which way and with which settings, how fast, and whether the internet is mobile. Never sites, the operator or the place',
            ),
            on: model.reports,
            onChanged: (on) => model.change(() => model.reports = on, reconnect: false),
          ),
        ]),
        Rows(title: tr('Вид', 'Look'), [
          RowTile(
            tr('Тема', 'Theme'),
            value: themes[theme],
            onTap: () => chooseOne(
              context,
              tr('Тема', 'Theme'),
              themes,
              theme,
              (v) => model.change(() => model.theme = v, reconnect: false),
            ),
          ),
          RowTile(
            tr('Язык', 'Language'),
            value: languages[chosenLanguage],
            onTap: () => chooseOne(
              context,
              tr('Язык', 'Language'),
              languages,
              chosenLanguage,
              (v) => model.change(() => chosenLanguage = v, reconnect: false),
            ),
          ),
          if (onAndroid && !onTv)
            RowTile(
              tr('Виджет на экран телефона', 'Widget for the home screen'),
              subtitle: tr(
                'Включать VPN и менять город, не открывая приложение',
                'The switch and the city without opening the app',
              ),
              onTap: () => chooseOne(
                context,
                tr('Виджет', 'Widget'),
                {
                  'small': tr('Маленький: кнопка и город', 'Small: the button and the city'),
                  'wide': tr('Широкий: кнопка и смена города', 'Wide: the button and changing the city'),
                  'large': tr('Большой: кнопка и список городов', 'Large: the button and the list of cities'),
                },
                '',
                (kind) async {
                  if (await Native.addWidget(kind) || !context.mounted) return;
                  say(
                    context,
                    tr(
                      'Добавьте его сами: задержите палец на пустом месте экрана телефона и откройте «Виджеты»',
                      'Add it yourself: hold a finger on an empty place of the home screen and open Widgets',
                    ),
                  );
                },
              ),
            ),
        ]),
        if (onAndroid && !onTv && model.hubs.isNotEmpty)
          Rows([
            RowTile(
              tr('Подключить телевизор', 'Connect a television'),
              subtitle: tr('По коду на его экране', 'With the code on its screen'),
              onTap: () => scanTv(context),
            ),
          ]),
        Rows(
          title: files ? tr('Перенос настроек', 'Moving the settings') : null,
          note: files
              ? trDevice(
                  'Списки сайтов, DNS и вид для другого устройства. Хабы и ключи в файл не попадают',
                  'Lists of sites, DNS and the look for another device. Hubs and keys are not in the file',
                )
              : null,
          [
            if (files) ...[
              RowTile(tr('Сохранить в файл', 'Save to a file'), onTap: () => _export(context, model)),
              RowTile(tr('Взять из файла', 'Take from a file'), onTap: () => _import(context, model)),
            ],
            RowTile(tr('Вернуть исходные', 'Back to the defaults'), onTap: () => _reset(context, model)),
          ],
        ),
        Rows(title: tr('О приложении', 'About'), [
          RowTile(tr('Версия', 'Version'), value: model.device['version']),
          if (model.update case final offer?)
            RowTile(
              tr('Обновить до ${offer.version}', 'Update to ${offer.version}'),
              value: model.updating ? updatingText(model) : null,
              onTap: model.updating ? null : () => offerUpdate(context, offer),
            ),
          if (!onIPhone)
            SwitchTile(
              tr('Обновлять автоматически', 'Update automatically'),
              subtitle: onComputer
                  ? tr(
                      'Новая версия ставится, когда через VPN ничего не идёт. Он прервётся меньше чем на минуту',
                      'A new version is installed when nothing goes through the VPN. It is off for less than a minute',
                    )
                  : onTv
                  ? tr(
                      'Когда телевизором не пользуются. Если Android требует разрешения, скажет кнопка «Обновить»',
                      'While nobody uses the television. If Android needs a permission, there is an "Update" button',
                    )
                  : tr(
                      'По Wi-Fi, пока телефон лежит без дела. Если Android требует разрешения, придёт уведомление',
                      'On Wi-Fi, while nobody uses the phone. If Android needs a permission, you get a notification',
                    ),
              on: model.autoUpdate,
              onChanged: (on) => model.change(() => model.autoUpdate = on, reconnect: false),
            ),
          lacks.contains('browser')
              ? RowTile(tr('Исходный код, GPL-3.0', 'Source code, GPL-3.0'), subtitle: _source.split('//').last)
              : RowTile(tr('Исходный код, GPL-3.0', 'Source code, GPL-3.0'), onTap: () => Native.openUrl(_source)),
          RowTile(
            tr('Лицензии', 'Licences'),
            onTap: () => showLicensePage(context: context, applicationName: 'VPN Hub'),
          ),
          if (Native.canUninstall)
            RowTile(
              tr('Удалить приложение', 'Remove the app'),
              color: context.c.danger,
              onTap: () => _uninstall(context),
            ),
        ]),
      ],
    );
  }

  static Future<void> _export(BuildContext context, AppModel model) async {
    try {
      final done = await Native.exportFile('vpn-hub-settings.json', settingsFile(model));
      if (done && context.mounted) say(context, tr('Сохранено', 'Saved'));
    } on Exception {
      if (context.mounted) say(context, tr('Файл не сохранён', 'The file was not saved'));
    }
  }

  static Future<void> _import(BuildContext context, AppModel model) async {
    final bool done;
    try {
      final text = await Native.importFile();
      if (text == null) return;
      done = await takeSettings(model, text);
    } on Exception {
      if (context.mounted) say(context, tr('Файл не прочитан, попробуйте ещё раз', 'The file was not read, try again'));
      return;
    }
    if (!context.mounted) return;
    say(
      context,
      done
          ? tr('Настройки взяты из файла', 'The settings are taken from the file')
          : tr('Это не файл настроек VPN Hub', 'This is not a file with VPN Hub settings'),
    );
  }

  static Future<void> _reset(BuildContext context, AppModel model) async {
    final sure = await confirm(
      context,
      title: tr('Вернуть исходные настройки?', 'Back to the default settings?'),
      text: tr(
        'Свои списки сайтов и приложений сотрутся. Хабы, свои подключения, выбранные серверы и ключи останутся.',
        'Your lists of sites and apps are erased. Hubs, your own connections, chosen servers and keys stay.',
      ),
      action: tr('Вернуть', 'Reset'),
    );
    if (sure) await resetSettings(model);
  }

  static Future<void> _uninstall(BuildContext context) async {
    final sure = await confirm(
      context,
      title: tr('Удалить VPN Hub с компьютера?', 'Remove VPN Hub from the computer?'),
      text: tr(
        'VPN выключится, ключи и настройки сотрутся. Компьютер спросит пароль. В панели хаба устройство останется, удалите его там.',
        'The VPN goes off, keys and settings are erased. The computer asks for the password. The device stays in the panel of the hub, delete it there.',
      ),
      action: tr('Удалить', 'Remove'),
    );
    if (!sure) return;
    try {
      await Native.uninstall();
    } on PlatformException {
      if (context.mounted) say(context, tr('Приложение не удалено', 'The app was not removed'));
    }
  }
}

Future<void> offerUpdate(BuildContext context, Offer offer) async {
  final model = context.model;
  final sure = await confirm(
    context,
    title: tr('Версия ${offer.version}', 'Version ${offer.version}'),
    text: onComputer
        ? tr(
            'Приложение само скачает и установит новую версию, потом откроется снова. VPN прервётся меньше чем на минуту. Хабы и настройки останутся.',
            'The app downloads and installs the new version itself and then opens again. The VPN is off for less than a minute. Hubs and settings stay.',
          )
        : tr(
                'Приложение скачает новую версию, а Android спросит, можно ли её установить. Потом откройте приложение снова: VPN включится сам. Хабы и настройки останутся.',
                'The app downloads the new version, and Android asks whether to install it. Then open the app again: the VPN turns on by itself. Hubs and settings stay.',
              ) +
              (onTv
                  ? tr(
                      '\n\nВ первый раз телевизор откроет список приложений, которым можно устанавливать другие. Включите в нём VPN Hub и вернитесь назад.',
                      '\n\nThe first time, the television opens a list of apps that may install others. Turn VPN Hub on in it and go back.',
                    )
                  : ''),
    action: tr('Обновить', 'Update'),
    danger: false,
  );
  if (sure) await model.install(offer);
}

String updatingText(AppModel model) => switch (model.status.loading) {
  final int percent => tr('Скачиваем… $percent%', 'Downloading… $percent%'),
  null => tr('Устанавливаем…', 'Installing…'),
};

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
            RowTile(hostOf(hub.url), subtitle: tr('Адрес', 'Address')),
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
