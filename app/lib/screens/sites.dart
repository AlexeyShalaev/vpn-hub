import 'dart:convert';

import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../ui.dart';
import '../ways.dart';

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

String get sitesTitle => tr('Сайты списком', 'Sites as a list');

Future<void> addSites(BuildContext context, AppModel model, Iterable<String> lines) =>
    SitesScreen._take(context, model, lines);

/// The sites that the person has typed in or taken from a file: past the VPN, or the only ones in it. Each way has its own
/// list. One by one they stand in screens/routes.dart.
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
    final own = model.onlySites ? model.vpnSites : model.sites;
    return Page2(
      title: sitesTitle,
      intro: model.onlySites
          ? tr('Эти сайты идут через VPN, остальные напрямую.', 'These sites use the VPN, all others go direct.')
          : tr(
              'Эти сайты идут мимо VPN и видят ваш обычный адрес.',
              'These sites go past the VPN and see your own address.',
            ),
      children: [
        if (!model.onlySites && model.inside.isNotEmpty)
          Rows(title: tr('Всё равно через VPN', 'In the VPN anyway'), [
            for (final site in model.inside)
              _row(context, site, led, () => model.change(() => model.inside.remove(site))),
          ]),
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
        if (!lacks.contains('files'))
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

  static Widget _row(BuildContext context, String site, Map<String, String> led, VoidCallback remove) => RemoveTile(
    shownSite(site),
    subtitle: led[site] == null ? null : tr('Свой путь: ${led[site]}', 'Its own way: ${led[site]}'),
    onRemove: remove,
  );
}
