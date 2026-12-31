import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../ui.dart';
import '../ways.dart';
import 'sites.dart';

String guardSettingsText(AppModel model) => switch ((model.closesFraud, model.noAds)) {
  (true, true) => tr('Закрываем сайты мошенников и рекламу', 'Fraud sites and ads are closed'),
  (true, false) => tr('Закрываем сайты мошенников', 'Fraud sites are closed'),
  (false, true) => tr('Закрываем рекламу', 'Ads are closed'),
  _ => tr('Ничего не закрываем', 'Nothing is closed'),
};

String get fraudText =>
    tr('Поддельные магазины и банки, финансовые пирамиды, вирусы', 'Fake shops and banks, pyramid schemes, viruses');

String get adsText => tr(
  'Рекламные сети и счётчики посещений. Если сайт сломался, разрешите закрытое в списке ниже',
  'Advertising and tracking networks. If a site breaks, allow what was closed in the list below',
);

/// On the main screen, a short time after a site of fraud was closed.
class GuardLine extends StatelessWidget {
  const GuardLine({super.key, required this.onTap});
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => QuietLine(
    Icons.gpp_maybe_outlined,
    tr('Закрыт сайт мошенников: ${context.model.closedNews}', 'A fraud site was closed: ${context.model.closedNews}'),
    warn: true,
    onTap: onTap,
  );
}

/// Ads and fraud: what is closed, what was closed just now and what the person lets through. See core/guard.go.
class BlockedScreen extends StatefulWidget {
  const BlockedScreen({super.key});

  @override
  State<BlockedScreen> createState() => _BlockedScreenState();
}

class _BlockedScreenState extends State<BlockedScreen> {
  static const _short = 8;
  var _closed = <Closed>[];
  bool _all = false, _asking = false;
  late final Timer _timer;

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
      final closed = await Native.closed();
      if (mounted) setState(() => _closed = closed);
    } on PlatformException {
      // the service is starting again
    } finally {
      _asking = false;
    }
  }

  Future<void> _allow(AppModel model, Closed closed) async {
    final site = closed.site;
    if (closed.fraud) {
      final sure = await confirm(
        context,
        title: tr('Открыть $site?', 'Open $site?'),
        text: tr(
          'Этот сайт есть в списке мошенников: там могут украсть деньги, пароли или данные карты. Если вы ему доверяете, он и всё на нём будет открываться, пока вы не уберёте его из разрешённых.',
          'This site is in a list of fraud sites: they may steal money, passwords or card details. If you trust it, the site with everything on it opens until you remove it from the allowed ones.',
        ),
        action: tr('Всё равно открыть', 'Open it anyway'),
      );
      if (!sure) return;
    }
    await model.guard(() => model.allowed.insert(0, site));
    if (mounted) say(context, tr('$site теперь открывается', '$site opens now'));
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, lists = model.profile(model.active)?.lists ?? const {};
    final closed = [..._closed.where((c) => !model.allowed.contains(c.site))];
    final inOrder = [...closed.where((c) => c.fraud), ...closed.where((c) => !c.fraud)];
    final shown = _all ? inOrder : inOrder.take(_short);
    return Page2(
      title: tr('Реклама и мошенники', 'Ads and fraud'),
      intro: tr(
        'Имена сайтов сверяются со списками на самом устройстве. Что вы открываете, приложение никому не сообщает.',
        'Names of sites are compared with lists on the device itself. The app tells nobody what you open.',
      ),
      children: [
        Rows(note: _about(model, lists), [
          if (model.fraudList != null)
            SwitchTile(
              tr('Защита от мошенников', 'Protection from fraud'),
              subtitle: fraudText,
              on: model.fraud,
              onChanged: (on) => model.guard(() => model.fraud = on),
            ),
          SwitchTile(
            tr('Блокировать рекламу', 'Block ads'),
            subtitle: adsText,
            on: model.noAds,
            onChanged: (on) => model.guard(() => model.noAds = on),
          ),
        ]),
        Rows(
          title: tr('Закрыто с включения VPN', 'Closed since the VPN is on'),
          note: inOrder.isEmpty
              ? null
              : tr(
                  '«Разрешить» открывает имя везде: на всех страницах и во всех приложениях, а не только там, где оно понадобилось. Потом обновите страницу. Этот список нигде не сохраняется.',
                  '"Allow" opens a name everywhere: on all pages and in all apps, not only where you needed it. Then load the page again. This list is not saved anywhere.',
                ),
          [
            if (inOrder.isEmpty)
              RowTile(
                model.status.off
                    ? tr('Включите VPN, и закрытое появится здесь', 'Turn the VPN on, and what is closed appears here')
                    : tr('Пока ничего', 'Nothing yet'),
                color: context.c.text2,
              ),
            for (final c in shown)
              RowTile(
                c.site,
                leading: Icon(
                  c.fraud ? Icons.gpp_maybe_outlined : Icons.block_rounded,
                  color: c.fraud ? context.c.danger : context.c.text2,
                ),
                subtitle: '${c.fraud ? tr('Мошенники', 'Fraud') : tr('Реклама', 'Ads')}, ${ago(c.at)}',
                value: onTv ? tr('Разрешить', 'Allow') : null,
                onTap: onTv ? () => _allow(model, c) : null, // a remote does not reach a button inside a row
                trailing: onTv
                    ? null
                    : TextButton(
                        onPressed: () => _allow(model, c),
                        child: Text(
                          tr('Разрешить', 'Allow'),
                          semanticsLabel: tr('Разрешить ${c.site}', 'Allow ${c.site}'),
                        ),
                      ),
              ),
            if (shown.length < inOrder.length)
              RowTile(
                tr('Показать все: ${inOrder.length}', 'Show all: ${inOrder.length}'),
                onTap: () => setState(() => _all = true),
              ),
          ],
        ),
        Rows(
          title: tr('Разрешено вами', 'Allowed by you'),
          note: tr(
            'Имя вместе с тем, что внутри него: разрешив example.ru, вы откроете и shop.example.ru.',
            'A name with everything inside it: allowing example.com also opens shop.example.com.',
          ),
          [
            RowTile(
              tr('Добавить', 'Add'),
              leading: const Icon(Icons.add_rounded),
              onTap: () async {
                final fresh = (await askSites(context)).where((s) => !model.allowed.contains(s)).toList();
                if (fresh.isNotEmpty) await model.guard(() => model.allowed.insertAll(0, fresh));
              },
              trailing: const SizedBox.shrink(),
            ),
            for (final site in model.allowed)
              RemoveTile(shownSite(site), onRemove: () => model.guard(() => model.allowed.remove(site))),
            if (model.allowed.length > 1)
              RowTile(
                tr('Убрать все', 'Remove all'),
                color: context.c.danger,
                onTap: () => model.guard(model.allowed.clear),
              ),
          ],
        ),
      ],
    );
  }

  static String _about(AppModel model, Map<String, HubList> lists) {
    String size(HubList list) => count(
      list.count,
      ('имя', 'имени', 'имён'),
      ('name', 'names'),
    ).replaceFirstMapped(RegExp(r'^(\d+)(\d{3})\b'), (m) => '${m[1]}${tr('\u00a0', ',')}${m[2]}');
    final fraud = model.fraudList, ads = onIPhone ? null : lists['ads'];
    return [
      if (fraud != null)
        tr(
          'В списке мошенников ${size(fraud)}, обновлён ${ago(fraud.at)}. Новых обманщиков в нём может не быть, поэтому адрес и отправителя всё равно проверяйте.',
          'The fraud list has ${size(fraud)}, updated ${ago(fraud.at)}. The newest ones may be missing, so still check the address and the sender.',
        )
      else if (model.hubs.isEmpty)
        tr(
          'Списка мошенников без хаба нет: его присылает хаб.',
          'There is no fraud list without a hub: a hub sends it.',
        )
      else if (!onIPhone)
        tr(
          'Списка мошенников нет: его даёт хаб, а этот не присылает.',
          'There is no fraud list: a hub gives it, and this one does not.',
        ),
      ads != null
          ? tr('В списке рекламы ${size(ads)}.', 'The list of ads has ${size(ads)}.')
          : tr('Список рекламы встроен в приложение.', 'The list of ads is a part of the app.'),
      if (!onIPhone && (model.apps.isNotEmpty || model.russianAppsPast || model.onlyApps) && onAndroid)
        tr('Приложения, которые идут мимо VPN, не проверяются.', 'Apps that go past the VPN are not checked.'),
    ].join(' ');
  }
}
