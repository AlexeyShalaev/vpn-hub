import 'dart:convert';

import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../ui.dart';
import '../ways.dart';
import '../words.dart';
import 'apps.dart';

Future<String?> _askSites(BuildContext context) => askText(
  context,
  title: tr('Добавить сайты', 'Add sites'),
  action: tr('Добавить', 'Add'),
  hint: 'example.ru',
  help: tr(
    'Сайт вместе с поддоменами, адрес или подсеть. Можно вставить ссылку или сразу несколько, по одному в строке',
    'A site with its subdomains, an address or a network. You can paste a link, or several lines at once',
  ),
  lines: 6,
  check: (text) async {
    final (good, _) = await cleanSites(text.split(RegExp(r'[\s,;]+')));
    return good.isEmpty ? tr('Здесь нет адреса сайта', 'There is no site here') : null;
  },
);

/// The sites that the person types in, empty when there are none.
Future<List<String>> askSites(BuildContext context) async {
  final text = await _askSites(context);
  return text == null ? const [] : (await cleanSites(text.split(RegExp(r'[\s,;]+')))).$1.toSet().toList();
}

/// The good ones, and how many are not sites.
Future<(List<String>, int)> cleanSites(Iterable<String> lines) async {
  final good = <String>[];
  var bad = 0;
  for (final line in lines.where((l) => l.trim().isNotEmpty)) {
    final site = await Native.site(line);
    site == null ? bad++ : good.add(site);
  }
  return (good, bad);
}

/// Which sites go past the VPN, or which are the only ones in it. Each way has its own list.
class SitesScreen extends StatelessWidget {
  const SitesScreen({super.key});

  Future<void> _add(BuildContext context, AppModel model) async {
    final text = await _askSites(context);
    if (text != null && context.mounted) await _take(context, model, text.split(RegExp(r'[\s,;]+')));
  }

  static Future<void> _take(BuildContext context, AppModel model, Iterable<String> lines) async {
    final (good, bad) = await cleanSites(lines.take(5000));
    final list = model.onlySites ? model.vpnSites : model.sites;
    final fresh = good.toSet().difference(list.toSet());
    if (fresh.isNotEmpty) {
      await model.change(() {
        list.insertAll(0, fresh);
        if (!model.onlySites) model.inside.removeWhere(fresh.contains);
      });
    }
    final led = await model.led(fresh);
    if (!context.mounted) return;
    if (led.entries.firstOrNull case MapEntry(:final key, :final value)?) {
      return say(
        context,
        tr('${shownSite(key)}: свой путь важнее, $value', '${shownSite(key)}: its own way comes first, $value'),
      );
    }
    if (fresh.length == 1 && bad == 0) return;
    final added = tr('Добавлено: ${fresh.length}', 'Added: ${fresh.length}');
    say(context, bad == 0 ? added : '$added. ${tr('Не похоже на сайт: $bad', 'Not a site: $bad')}');
  }

  /// One site per line, or the file that Amnezia saves: [{"hostname": "example.ru", "ip": "…"}].
  static List<String> parseFile(String text) {
    try {
      if (jsonDecode(text) case final List<dynamic> items) {
        return [
          for (final item in items)
            if (item is String) item else if (item is Map && item['hostname'] is String) item['hostname'] as String,
        ];
      }
    } on FormatException {
      // plain text
    }
    return [for (final line in const LineSplitter().convert(text)) line.split('#').first.trim()];
  }

  Future<void> _import(BuildContext context, AppModel model) async {
    final text = await Native.importFile();
    if (text != null && context.mounted) await _take(context, model, parseFile(text));
  }

  @override
  Widget build(BuildContext context) => FutureBuilder(
    future: context.model.led([
      ...(context.model.onlySites ? context.model.vpnSites : context.model.sites).take(5000),
      ...context.model.inside,
    ]),
    builder: (context, led) => _page(context, led.data ?? const {}),
  );

  Widget _page(BuildContext context, Map<String, String> led) {
    final model = context.model;
    final hub = model.active, hubSites = model.profile(hub)?.sites ?? const [];
    final own = model.onlySites ? model.vpnSites : model.sites;
    final phoneCloses = model.status.lockdown && !model.onlyApps;
    SwitchTile ready(String id, String title, String about) => SwitchTile(
      title,
      subtitle: about,
      on: model.lists.contains(id),
      onChanged: (on) => model.change(() => on ? model.lists.add(id) : model.lists.remove(id)),
    );

    return Page2(
      title: tr('Напрямую', 'Direct'),
      intro: usesOnlyChosen(model)
          ? tr(
              'Через VPN идёт только то, что вы выбрали. Всё остальное видит ваш обычный адрес.',
              'Only what you have chosen uses the VPN. Everything else sees your own address.',
            )
          : tr(
              'Эти сайты и приложения идут мимо VPN и видят ваш обычный адрес.',
              'These sites and apps go past the VPN and see your own address.',
            ),
      children: [
        if (!onIPhone)
          Rows([
            RowTile(
              tr('Приложения', 'Apps'),
              value: model.onlyApps && model.vpnApps.isNotEmpty
                  ? tr('Только ${model.vpnApps.length}', 'Only ${model.vpnApps.length}')
                  : model.russianAppsPast
                  ? tr('Российские', 'Russian') + (model.apps.isEmpty ? '' : ' + ${model.apps.length}')
                  : model.onlyApps || model.apps.isEmpty
                  ? tr('Все через VPN', 'All in the VPN')
                  : '${model.apps.length}',
              onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const AppsScreen())),
            ),
          ]),
        Rows(title: tr('Сайты', 'Sites'), [
          ChoiceTile(
            tr('Всё через VPN, кроме списка', 'Everything in the VPN except the list'),
            selected: !model.onlySites,
            onTap: () => model.change(() => model.onlySites = false),
          ),
          ChoiceTile(
            tr('Через VPN только список', 'Only the list in the VPN'),
            selected: model.onlySites,
            onTap: () => model.change(() => model.onlySites = true),
          ),
        ]),
        if (!model.onlySites) ...[
          Rows(title: tr('Напрямую, без VPN', 'Directly, without the VPN'), [
            ready(
              'ru',
              tr('Российские сайты', 'Russian sites'),
              tr('Яндекс, VK, магазины, банки, Госуслуги', 'Yandex, VK, shops, banks, state services'),
            ),
            if (onAndroid && !model.onlyApps)
              SwitchTile(
                tr('Российские приложения', 'Russian apps'),
                subtitle: phoneCloses
                    ? tr(
                        'Сейчас через VPN: телефону запрещён интернет без него',
                        'In the VPN now: the phone forbids the internet without it',
                      )
                    : tr('И те, что вы установите потом', 'Also those you install later'),
                on: model.russianApps,
                onChanged: (on) => model.change(() => model.russianApps = on),
              ),
            if (!model.lists.contains('ru')) ...[
              ready(
                'banks',
                tr('Российские банки', 'Russian banks'),
                tr('Сбер, Т-Банк, ВТБ и другие', 'Sber, T-Bank, VTB and others'),
              ),
              ready('gov', tr('Госуслуги и госсайты', 'Government sites'), 'gosuslugi.ru, nalog.gov.ru, mos.ru'),
            ],
            if (hub != null && hubSites.isNotEmpty)
              SwitchTile(
                tr('Список хаба «${hub.name}»', 'List of ${hub.name}'),
                subtitle: count(hubSites.length, ('адрес', 'адреса', 'адресов'), ('address', 'addresses')),
                on: hub.hubSites,
                onChanged: (on) => model.change(() => hub.hubSites = on),
              ),
          ]),
          if (model.inside.isNotEmpty)
            Rows(title: tr('Всё равно через VPN', 'In the VPN anyway'), [
              for (final site in model.inside)
                _row(context, site, led, () => model.change(() => model.inside.remove(site))),
            ]),
        ],
        Rows(
          title: tr('Свои сайты', 'Your sites'),
          note:
              onIPhone // iOS does not tell which app opens a site
              ? null
              : tr(
                  'Банк или магазин всё равно не открывается? Добавьте его приложение в список приложений мимо VPN.',
                  'A bank or a shop still does not open? Add its app to the apps that go past the VPN.',
                ),
          [
            RowTile(
              tr('Добавить', 'Add'),
              leading: const Icon(Icons.add_rounded),
              onTap: () => _add(context, model),
              trailing: const SizedBox.shrink(),
            ),
            for (final site in own) _row(context, site, led, () => model.change(() => own.remove(site))),
          ],
        ),
        Row(
          children: [
            Expanded(
              child: BigButton(tr('Из файла', 'From a file'), quiet: true, onPressed: () => _import(context, model)),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: BigButton(
                tr('В файл', 'To a file'),
                quiet: true,
                onPressed: own.isEmpty
                    ? null
                    : () async {
                        if (await Native.exportFile('vpn-hub-sites.txt', '${own.map(shownSite).join('\n')}\n') &&
                            context.mounted) {
                          say(context, tr('Сохранено', 'Saved'));
                        }
                      },
              ),
            ),
          ],
        ),
      ],
    );
  }

  static Widget _row(BuildContext context, String site, Map<String, String> led, VoidCallback remove) => RowTile(
    shownSite(site),
    subtitle: led[site] == null ? null : tr('Свой путь: ${led[site]}', 'Its own way: ${led[site]}'),
    trailing: IconButton(
      tooltip: tr('Убрать $site', 'Remove $site'),
      onPressed: remove,
      icon: Icon(Icons.close_rounded, color: context.c.text2, size: 22),
    ),
  );
}
