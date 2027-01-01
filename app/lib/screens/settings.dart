import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../help.dart';
import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../transfer.dart';
import '../ui.dart';
import '../update.dart';
import '../words.dart';
import 'ai.dart';
import 'apps.dart';
import 'blocked.dart';
import 'check.dart';
import 'connect.dart';
import 'copies.dart';
import 'help.dart';
import 'hotkey.dart';
import 'home_hub.dart';
import 'hubs.dart';
import 'menu.dart';
import 'move.dart';
import 'needs.dart';
import 'others.dart';
import 'own.dart';
import 'routes.dart';
import 'sites.dart';
import 'traffic.dart';
import 'tuning.dart';
import 'tv.dart';

const _source = 'https://github.com/AlexeyShalaev/vpn-hub/tree/master/app';

/// A row, and in both languages the words that people look for when they do not know its name.
typedef Setting = ({Widget tile, String words});

/// Rows on one card.
typedef Group = ({String? title, String? note, List<Setting> settings});

Group card(List<Setting> settings, {String? title, String? note}) => (title: title, note: note, settings: settings);

Widget settingRows(Group group) =>
    Rows(title: group.title, note: group.note, [for (final one in group.settings) one.tile]);

/// The settings by what they are about. The first screen and the search show the same rows.
enum Part { guard, connection, app, help }

extension PartGroups on Part {
  String get title => switch (this) {
    Part.guard => tr('Защита', 'Protection'),
    Part.connection => tr('Подключение', 'Connection'),
    Part.app => tr('Приложение', 'The app'),
    Part.help => tr('Помощь', 'Help'),
  };

  List<Group> groups(BuildContext context) => switch (this) {
    Part.guard => _guard(context),
    Part.connection => _connection(context),
    Part.app => _app(context),
    Part.help => _help(context),
  };
}

void _open(BuildContext context, Widget screen) {
  if (!onTv) FocusManager.instance.primaryFocus?.unfocus(); // or the keyboard is back together with this page
  Navigator.push(context, pageOf<void>(screen));
}

class SettingsScreen extends StatefulWidget {
  const SettingsScreen({super.key});

  @override
  State<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends State<SettingsScreen> {
  final _text = TextEditingController();

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final searches = _text.text.trim().isNotEmpty;
    final found = searches ? findSettings(_all(context), _text.text) : const <Setting>[];
    return Page2(
      title: tr('Настройки', 'Settings'),
      columns: true,
      children: [
        if (!onTv) ...[
          // a remote types slowly, and there the list is short enough
          TextField(
            controller: _text,
            onChanged: (_) => setState(() {}),
            autocorrect: false,
            textInputAction: TextInputAction.search,
            style: Styles.row,
            decoration: InputDecoration(
              isDense: true,
              contentPadding: EdgeInsets.symmetric(vertical: onComputer ? 13 : 16),
              hintText: tr('Найти настройку', 'Find a setting'),
              prefixIcon: Icon(Icons.search_rounded, color: context.c.text2, size: 21),
              suffixIcon: _text.text.isEmpty
                  ? null
                  : IconButton(
                      tooltip: tr('Стереть', 'Clear'),
                      onPressed: () => setState(_text.clear),
                      icon: Icon(Icons.close_rounded, color: context.c.text2, size: 20),
                    ),
            ),
          ),
          const SizedBox(height: 14),
        ],
        if (!searches)
          for (final group in _parts(context)) settingRows(group)
        else if (found.isNotEmpty)
          settingRows(card(found))
        else
          Text(
            tr(
              'Ничего не нашлось. Попробуйте другое слово: «банк», «медленно», «принтер».',
              'Nothing found. Try another word: "bank", "slow", "printer".',
            ),
            style: Styles.body(context),
          ),
      ],
    );
  }
}

class PartScreen extends StatelessWidget {
  const PartScreen(this.part, {super.key});
  final Part part;

  @override
  Widget build(BuildContext context) =>
      Page2(title: part.title, columns: true, children: [for (final group in part.groups(context)) settingRows(group)]);
}

/// Every word of [text] begins a word of the setting, or a word of the setting begins it: "банки" finds "банк". What has
/// it in the name comes first.
List<Setting> findSettings(List<Setting> all, String text) {
  List<String> words(String text) => text
      .toLowerCase()
      .replaceAll('ё', 'е')
      .split(RegExp(r'[^\p{L}\p{N}]+', unicode: true))
      .where((w) => w != '')
      .toList();
  final asked = words(text);
  bool has(String text) {
    final own = words(text);
    return asked.every((a) => own.any((w) => w.startsWith(a) || w.length > 3 && a.startsWith(w)));
  }

  if (asked.isEmpty) return const [];
  final named = [
    for (final one in all)
      if (has(_nameOf(one.tile))) one,
  ];
  return [
    ...named,
    for (final one in all)
      if (!named.contains(one) && has('${_nameOf(one.tile)} ${one.words}')) one,
  ];
}

String _nameOf(Widget tile) => switch (tile) {
  SwitchTile(:final title) || RowTile(:final title) => title,
  _ => '',
};

List<Setting> _all(BuildContext context) => [
  for (final group in [
    ..._parts(context),
    _ways(context),
    for (final part in Part.values) ...part.groups(context),
    if (context.model.hubs.isNotEmpty) hubSettings(context),
    ..._moving(context),
    ..._about(context),
  ])
    ...group.settings,
];

class _Sign extends StatelessWidget {
  const _Sign(this.icon, {this.color, this.back});
  final IconData icon;
  final Color? color, back;

  @override
  Widget build(BuildContext context) => Container(
    width: onComputer ? 30 : 36,
    height: onComputer ? 30 : 36,
    decoration: BoxDecoration(color: back ?? context.c.surface2, borderRadius: BorderRadius.circular(10)),
    child: Icon(icon, size: onComputer ? 18 : 21, color: color ?? context.c.text),
  );
}

Setting _own(BuildContext context, [Widget? sign]) => (
  tile: RowTile(
    tr('Свои подключения', 'Your own connections'),
    subtitle: ownSettingsText(context.model),
    leading: sign,
    onTap: () => _open(context, const OwnScreen()),
  ),
  words: 'wireguard vless trojan vmess shadowsocks hysteria файл ключ подписка ссылка работа учёба file key subscription link work school',
);

List<Group> _parts(BuildContext context) {
  final model = context.model, c = context.c;
  Setting part(Part part, String? subtitle, _Sign sign, String words) => (
    tile: RowTile(part.title, subtitle: subtitle, leading: sign, onTap: () => _open(context, PartScreen(part))),
    words: words,
  );
  return [
    if (model.update case final offer?)
      card([
        (
          tile: RowTile(
            tr('Обновить до ${offer.version}', 'Update to ${offer.version}'),
            value: model.updating ? updatingText(model) : null,
            onTap: model.updating ? null : () => offerUpdate(context, offer),
          ),
          words: 'новая версия new version',
        ),
      ]),
    card([
      (
        tile: RowTile(
          routesTitle,
          subtitle: usesOnlyChosen(model) || directText(model).isEmpty ? bypassText(model) : directText(model),
          leading: _Sign(Icons.alt_route_rounded, color: c.onDirectBg, back: c.directBg),
          onTap: () => _open(context, const RoutesScreen()),
        ),
        words:
            'напрямую мимо vpn свой путь город российские банк госуслуги игра steam youtube telegram chatgpt claude ии '
            'сайт сервис программа приложение список только direct own ways city russian bank game site service program app '
            'bypass ai list only',
      ),
      part(
        Part.guard,
        guardSettingsText(model),
        const _Sign(Icons.shield_outlined),
        'безопасность утечка security leak',
      ),
      part(
        Part.connection,
        onComputer
            ? tr('Автозапуск, домашняя сеть, плохая связь', 'Start with the computer, home network, bad networks')
            : tr('Домашняя сеть, плохая связь', 'Home network, bad networks'),
        const _Sign(Icons.cable_rounded),
        '',
      ),
    ]),
    card([
      if (model.hubs.isEmpty) _own(context, const _Sign(Icons.vpn_key_outlined)), // the servers themselves
      (
        tile: model.hubs.isEmpty
            ? RowTile(
                connectHubText,
                subtitle: tr('Серверы и ключи придут от него сами', 'Servers and keys come from it by themselves'),
                leading: const _Sign(Icons.home_outlined),
                onTap: () => _open(context, const AddHubScreen()),
              )
            : RowTile(
                tr('Хабы', 'Hubs'),
                value: model.hubs.length == 1 ? model.hubs.single.name : '${model.hubs.length}',
                leading: const _Sign(Icons.home_outlined),
                onTap: () => _open(context, const HubsScreen()),
              ),
        words: 'добавить отключить переименовать сервер add disconnect rename server',
      ),
      if (model.home.there)
        (
          tile: RowTile(
            myVpnText,
            subtitle: tr('Серверы и ключи на этом компьютере', 'Servers and keys on this computer'),
            leading: const _Sign(Icons.computer_rounded),
            onTap: () => _open(context, const MyVpnScreen()),
          ),
          words: 'хаб панель выдать ключ близкие hub panel give key family',
        ),
      if (canMove(model))
        (
          tile: RowTile(
            copiesText,
            subtitle: tr('Копия хаба здесь, переезд хаба', 'A copy of the hub here, moving the hub'),
            leading: const _Sign(Icons.move_up_rounded),
            onTap: () => _open(context, const CopiesScreen()),
          ),
          words: 'резервная копия бэкап восстановить переехать сервер backup restore move server',
        ),
      part(Part.app, tr('Вид, обновления, перенос', 'Look, updates, moving'), const _Sign(Icons.web_asset_rounded), ''),
      if (onComputer)
        (
          tile: RowTile(
            aiTitle,
            subtitle: tr('Настроит VPN за вас', 'Sets the VPN up for you'),
            leading: const _Sign(Icons.auto_awesome_outlined),
            onTap: () => _open(context, const AiScreen()),
          ),
          words:
              'нейросеть чат claude chatgpt codex cursor lm studio jan mcp агент терминал команды нейронка '
              'chat agent terminal commands model',
        ),
      part(
        Part.help,
        null,
        const _Sign(Icons.help_outline_rounded),
        'не работает не открывается медленно тормозит broken does not work slow',
      ),
    ]),
  ];
}

/// What stands at the end of the screen "What goes where", for the search.
Group _ways(BuildContext context) {
  final model = context.model;
  Setting screen(String title, Widget screen, String words) =>
      (tile: RowTile(title, onTap: () => _open(context, screen)), words: words);
  return card([
    screen(tr('Открыто сейчас', 'Open now'), const TrafficScreen(), 'трафик сайты соединения traffic connections'),
    screen(
      needsTitle,
      const NeedsScreen(),
      'что идёт через vpn статистика сколько занимает игры what uses the statistics games',
    ),
    if (!onIPhone)
      screen(tr('Приложения', 'Apps'), const AppsScreen(), 'программы напрямую банк российские programs bank russian'),
    screen(sitesTitle, const SitesScreen(), 'напрямую импорт экспорт файл import export file direct'),
    if (model.usage || model.hubs.isNotEmpty)
      screen(
        settingsTitle,
        const CountingScreen(),
        'считать трафик синхронизация устройства приватность count traffic sync devices privacy',
      ),
  ]);
}

List<Group> _guard(BuildContext context) {
  final model = context.model;
  return [
    if (onComputer)
      card([
        (
          tile: SwitchTile(
            tr('Без VPN интернета нет', 'No internet without the VPN'),
            about: tr(
              'Если VPN прервётся, программы не выйдут в интернет мимо него, даже после перезагрузки. Выключите VPN сами, и интернет откроется',
              'If the VPN breaks off, programs do not get past it, even after a restart. Turn the VPN off yourself, and the internet opens',
            ),
            on: model.lock,
            onChanged: (on) => model.change(() => model.lock = on, reconnect: false),
          ),
          words: 'kill switch обрыв утечка блокировка интернета leak lock breaks',
        ),
      ])
    else if (onIPhone)
      card([
        (
          tile: RowTile(
            tr('VPN остаётся включённым', 'The VPN stays on'),
            subtitle: tr(
              'И после перезагрузки. Выключайте его здесь: из настроек iPhone он включится снова',
              'Also after a restart. Turn it off here: from the iPhone settings it turns on again',
            ),
          ),
          words: 'kill switch обрыв утечка leak always on',
        ),
      ])
    else if (!lacks.contains('vpn'))
      card([
        (
          tile: RowTile(
            tr('Держать VPN включённым', 'Keep the VPN on'),
            about: trDevice(
              'В настройках телефона: шестерёнка рядом с VPN Hub → «Постоянная VPN». Запрет интернета без VPN там же, но он отключит и приложения, которые идут мимо VPN',
              'In the phone settings: the gear next to VPN Hub → "Always-on VPN". Forbidding the internet without the VPN there also stops the apps that go past the VPN',
            ),
            onTap: Native.openVpnSettings,
          ),
          words: 'kill switch обрыв утечка блокировка интернета перезагрузка leak lock always on restart',
        ),
      ]),
    card(title: tr('Опасные сайты и реклама', 'Dangerous sites and ads'), [
      if (model.fraudList != null)
        (
          tile: SwitchTile(
            tr('Защита от мошенников', 'Protection from fraud'),
            about: fraudText,
            on: model.fraud,
            onChanged: (on) => model.guard(() => model.fraud = on),
          ),
          words: 'поддельные сайты фишинг вирусы безопасность fake phishing viruses security',
        ),
      (
        tile: SwitchTile(
          tr('Блокировать рекламу', 'Block ads'),
          about: adsText,
          on: model.noAds,
          onChanged: (on) => model.guard(() => model.noAds = on),
        ),
        words: 'баннеры счётчики слежка adblock banners trackers',
      ),
      (
        tile: RowTile(
          tr('Закрытые и разрешённые сайты', 'Closed and allowed sites'),
          onTap: () => _open(context, const BlockedScreen()),
        ),
        words: 'сайт сломался реклама мошенники разрешить list ads fraud allow broken site',
      ),
    ]),
    card([(tile: _dns(context), words: 'имена адреса cloudflare google names address')]),
  ];
}

Widget _dns(BuildContext context) {
  final model = context.model;
  return RowTile(
    'DNS',
    about: tr('Запросы всегда идут через VPN', 'Requests always go through the VPN'),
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
  );
}

List<Group> _connection(BuildContext context) {
  final model = context.model;
  return [
    card([
      if (onComputer || onTv)
        (
          tile: SwitchTile(
            onTv
                ? tr('Включать вместе с телевизором', 'Turn on with the TV')
                : tr('Включать вместе с компьютером', 'Turn on with the computer'),
            about: tr('Если VPN был включён перед выключением', 'If the VPN was on before the shutdown'),
            on: model.autoStart,
            onChanged: (on) => model.change(() => model.autoStart = on, reconnect: false),
          ),
          words: 'автозапуск перезагрузка start restart boot',
        ),
      (
        tile: SwitchTile(
          tr('Доступ к домашней сети', 'Home network'),
          about: onTv
              ? tr('Телефон, медиасервер, роутер', 'Phone, media server, router')
              : tr('Принтер, телевизор, роутер', 'Printer, TV, router'),
          on: model.lan,
          onChanged: (on) => model.change(() => model.lan = on),
        ),
        words: 'принтер телевизор роутер локальная printer tv router local lan',
      ),
      if (model.hubs.isNotEmpty && !onIPhone && (!lacks.contains('files') || model.own.isNotEmpty)) _own(context),
      if (model.status.others.isNotEmpty)
        (
          tile: RowTile(
            tr('Другие VPN', 'Other VPNs'),
            subtitle: model.status.others.map((o) => o.title).join(', '),
            onTap: () => _open(context, const OthersScreen()),
          ),
          words: 'рабочий мешает конфликт work conflict',
        ),
      if (onIPhone)
        (
          tile: RowTile(
            tr('Другой VPN', 'Another VPN'),
            about: tr(
              'iPhone держит один VPN: когда включится этот, другой выключится. Если другой включается сам, выключите автоматическое подключение в его приложении',
              'An iPhone keeps one VPN: when this one turns on, the other one goes off. If the other one comes back by itself, turn off the automatic connection in its app',
            ),
          ),
          words: 'рабочий мешает конфликт work conflict',
        ),
    ]),
    ...tuningGroups(context),
  ];
}

List<Group> _app(BuildContext context) {
  final model = context.model;
  final themes = {
    if (!onTv) 'system': trDevice('Как в системе', 'Same as the phone'),
    'light': tr('Светлая', 'Light'),
    'dark': tr('Тёмная', 'Dark'),
  };
  final theme = onTv && model.theme == 'system' ? 'dark' : model.theme;
  final languages = {'system': trDevice('Как в системе', 'Same as the phone'), 'ru': 'Русский', 'en': 'English'};
  return [
    card([
      (
        tile: RowTile(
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
        words: 'тёмная светлая вид цвет dark light look colour',
      ),
      (
        tile: RowTile(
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
        words: 'русский английский язык language russian english',
      ),
      if (onComputer)
        (tile: const HotkeyTile(), words: 'горячая клавиша сочетание клавиши hotkey hot key keys shortcut keyboard'),
      if (onAndroid && !onTv) (tile: _widget(context), words: 'экран плитка screen'),
    ]),
    card([
      if (!onIPhone)
        (
          tile: SwitchTile(
            tr('Обновлять автоматически', 'Update automatically'),
            about: onComputer
                ? tr(
                    'Новая версия ставится, когда через VPN ничего не идёт. Он прервётся меньше чем на минуту',
                    'A new version is installed when nothing goes through the VPN. It is off for less than a minute',
                  )
                : onTv
                ? tr(
                    'Когда телевизором не пользуются. Если Android требует разрешения, скажет кнопка «Обновить»',
                    'While nobody uses the TV. If Android needs a permission, there is an "Update" button',
                  )
                : tr(
                    'По Wi-Fi, пока телефон лежит без дела. Если Android требует разрешения, придёт уведомление',
                    'On Wi-Fi, while nobody uses the phone. If Android needs a permission, you get a notification',
                  ),
            on: model.autoUpdate,
            onChanged: (on) => model.change(() => model.autoUpdate = on, reconnect: false),
          ),
          words: 'новая версия new version',
        ),
      (
        tile: RowTile(
          onIPhone
              ? tr('Вернуть исходные настройки', 'Back to the default settings')
              : tr('Перенос и сброс', 'Moving and reset'),
          onTap: onIPhone ? () => _reset(context, model) : () => _open(context, const MovingScreen()),
        ),
        words: 'перенос настроек резервная копия файл backup file transfer defaults',
      ),
      (
        tile: RowTile(
          tr('О приложении', 'About'),
          value: model.device['version'],
          onTap: () => _open(context, const AboutAppScreen()),
        ),
        words: 'версия version',
      ),
    ]),
  ];
}

Widget _widget(BuildContext context) => RowTile(
  tr('Виджет на экран телефона', 'Widget for the home screen'),
  about: tr('Включать VPN и менять город, не открывая приложение', 'The switch and the city without opening the app'),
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
);

/// Below the hubs themselves.
Group hubSettings(BuildContext context) {
  final model = context.model;
  return card([
    if (onAndroid && !onTv && model.hubs.isNotEmpty)
      (
        tile: RowTile(
          tr('Подключить телевизор', 'Connect a TV'),
          subtitle: tr('По коду на его экране', 'With the code on its screen'),
          onTap: () => scanTv(context),
        ),
        words: 'android tv приставка box',
      ),
    (
      tile: SwitchTile(
        tr('Сообщать хабу, какие серверы не отвечают', 'Tell the hub which servers do not answer'),
        about: tr(
          'Владелец увидит, что сервер заблокирован, а другие устройства первыми попробуют настройки, которые помогли у вас. Хаб узнает о своих серверах: какой отвечает, каким способом и с какими настройками, как быстро, и мобильный ли интернет. Сайты, оператор и место не сообщаются',
          'The owner sees that a server is blocked, and other devices first try the settings that have helped here. The hub learns about its own servers: which one answers, which way and with which settings, how fast, and whether the internet is mobile. Never sites, the operator or the place',
        ),
        on: model.reports,
        onChanged: (on) => model.change(() => model.reports = on, reconnect: false),
      ),
      words: 'приватность данные отчёт privacy data report',
    ),
  ]);
}

List<Group> _help(BuildContext context) => [
  card([
    (
      tile: RowTile(
        helpText,
        subtitle: context.model.hubs.isEmpty
            ? tr('Найти причину', 'Find the reason')
            : tr('Найти причину или написать владельцу', 'Find the reason or write to the owner'),
        onTap: () => _open(context, const HelpScreen()),
      ),
      words: 'не работает не открывается медленно broken does not work slow',
    ),
    (
      tile: RowTile(
        tr('Проверить соединение', 'Check the connection'),
        subtitle: tr('Какой город отвечает и как быстро', 'Which city answers and how fast'),
        onTap: () => _open(context, const CheckScreen()),
      ),
      words: 'скорость отчёт журнал медленно speed report log slow',
    ),
  ]),
];

/// To another device and from it, the settings as a file, and the way back to the usual ones.
class MovingScreen extends StatelessWidget {
  const MovingScreen({super.key});

  @override
  Widget build(BuildContext context) => Page2(
    title: tr('Перенос и сброс', 'Moving and reset'),
    children: [for (final group in _moving(context)) settingRows(group)],
  );
}

List<Group> _moving(BuildContext context) {
  final model = context.model;
  if (onIPhone) return const [];
  return [
    card(
      note: tr(
        'Свои подключения вместе с ключами и настройки, напрямую по домашней сети',
        'Your own connections with their keys and the settings, straight through the home network',
      ),
      [
        (
          tile: RowTile(
            tr('Передать на другое устройство', 'Give to another device'),
            onTap: () => _open(context, const MoveScreen(gives: true)),
          ),
          words: 'перенести отправить новый телефон подключения ключи настройки код move send new phone keys code',
        ),
        (
          tile: RowTile(
            tr('Получить с другого устройства', 'Get from another device'),
            onTap: () => _open(context, const MoveScreen(gives: false)),
          ),
          words: 'перенести взять старый телефон подключения ключи настройки код move receive old phone keys code',
        ),
      ],
    ),
    if (!lacks.contains('files'))
      card(
        note: trDevice(
          'Списки сайтов, DNS и вид. Хабы и ключи в файл не попадают',
          'Lists of sites, DNS and the look. Hubs and keys are not in the file',
        ),
        [
          (
            tile: RowTile(
              tr('Сохранить настройки в файл', 'Save the settings to a file'),
              onTap: () => _export(context, model),
            ),
            words: 'резервная копия экспорт backup export',
          ),
          (
            tile: RowTile(
              tr('Взять настройки из файла', 'Take the settings from a file'),
              onTap: () => _import(context, model),
            ),
            words: 'восстановить импорт restore import',
          ),
        ],
      ),
    card([
      (
        tile: RowTile(tr('Вернуть исходные', 'Back to the defaults'), onTap: () => _reset(context, model)),
        words: 'настройки сброс стереть settings reset erase',
      ),
    ]),
  ];
}

/// Asks for a new version now. The app asks by itself too, but only once in a few hours.
class CheckUpdateTile extends StatefulWidget {
  const CheckUpdateTile({super.key});

  @override
  State<CheckUpdateTile> createState() => _CheckUpdateTileState();
}

class _CheckUpdateTileState extends State<CheckUpdateTile> {
  bool _asks = false;
  String? _answer;

  Future<void> _ask() async {
    final model = context.model;
    setState(() => _asks = true);
    final answered = await model.checkUpdate(again: true);
    if (!mounted) return;
    setState(() {
      _asks = false;
      _answer = answered
          ? tr('У вас последняя версия', 'You have the latest version')
          : tr('Не получилось узнать. Проверьте интернет', 'Cannot find out. Check the internet');
    });
    if (model.update case final offer? when !model.updating) await offerUpdate(context, offer);
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, offer = model.update;
    return RowTile(
      offer == null
          ? tr('Проверить обновление', 'Check for updates')
          : tr('Обновить до ${offer.version}', 'Update to ${offer.version}'),
      subtitle: _asks
          ? tr('Проверяем…', 'Checking…')
          : offer == null
          ? _answer
          : null,
      value: model.updating ? updatingText(model) : null,
      onTap: _asks || model.updating ? null : _ask,
    );
  }
}

class AboutAppScreen extends StatelessWidget {
  const AboutAppScreen({super.key});

  @override
  Widget build(BuildContext context) =>
      Page2(title: tr('О приложении', 'About'), children: [for (final group in _about(context)) settingRows(group)]);
}

List<Group> _about(BuildContext context) => [
  card([
    (tile: RowTile(tr('Версия', 'Version'), value: context.model.device['version']), words: ''),
    if (!onIPhone) (tile: const CheckUpdateTile(), words: 'обновить новая версия new version upgrade'),
    (
      tile: lacks.contains('browser')
          ? RowTile(tr('Исходный код, GPL-3.0', 'Source code, GPL-3.0'), subtitle: _source.split('//').last)
          : RowTile(tr('Исходный код, GPL-3.0', 'Source code, GPL-3.0'), onTap: () => Native.openUrl(_source)),
      words: 'github',
    ),
    (
      tile: RowTile(
        tr('Лицензии', 'Licences'),
        onTap: () => showLicensePage(context: context, applicationName: 'VPN Hub'),
      ),
      words: 'license',
    ),
  ]),
  if (Native.canUninstall)
    card([
      (
        tile: RowTile(
          tr('Удалить приложение', 'Remove the app'),
          color: context.c.danger,
          onTap: () => _uninstall(context),
        ),
        words: 'uninstall',
      ),
    ]),
];

Future<void> _export(BuildContext context, AppModel model) async {
  try {
    final done = await Native.exportFile('vpn-hub-settings.json', settingsFile(model));
    if (done && context.mounted) say(context, tr('Сохранено', 'Saved'));
  } on Exception {
    if (context.mounted) say(context, tr('Файл не сохранён', 'The file was not saved'));
  }
}

Future<void> _import(BuildContext context, AppModel model) async {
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

Future<void> _reset(BuildContext context, AppModel model) async {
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

Future<void> _uninstall(BuildContext context) async {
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
                      '\n\nThe first time, the TV opens a list of apps that may install others. Turn VPN Hub on in it and go back.',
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
