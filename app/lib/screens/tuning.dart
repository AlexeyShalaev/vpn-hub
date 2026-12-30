import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../ui.dart';
import '../words.dart';
import 'guests.dart';
import 'servers.dart';
import 'settings.dart';

String get _auto => tr('Авто', 'Auto');

/// For networks where the VPN works badly. It stands under the usual settings of the connection.
List<Group> tuningGroups(BuildContext context) {
  final model = context.model, tuning = model.tuning;
  final packets = {0: _auto, 1200: '1200', 1100: '1100', 1000: '1000'};
  final browsers = {
    '': _auto,
    'chrome': 'Chrome',
    'firefox': 'Firefox',
    'safari': 'Safari',
    'random': tr('Случайный', 'Random'),
  };

  Setting speed(String title, int now, void Function(int) set) => (
    tile: RowTile(
      title,
      about: tr(
        'Ускоряет Hysteria2 там, где связь теряет пакеты. Укажите настоящую скорость: если завысить, станет хуже.',
        'Makes Hysteria2 faster where packets get lost. Enter the real speed: a higher one makes it worse.',
      ),
      value: now == 0 ? _auto : tr('$now Мбит/с', '$now Mbit/s'),
      onTap: () async {
        final text = await askText(
          context,
          title: title,
          action: tr('Сохранить', 'Save'),
          value: now == 0 ? '' : '$now',
          hint: '100',
          help: tr(
            'Мбит/с, от 1 до 10000. Измерьте без VPN. Пусто — автоматически',
            'Mbit/s, from 1 to 10000. Measure it without the VPN. Empty means automatic',
          ),
          check: (text) async => text.isEmpty || _number(text, 1, 10000) != null
              ? null
              : tr('Нужно целое число от 1 до 10000', 'A whole number from 1 to 10000 is needed'),
        );
        if (text != null) await model.change(() => set(_number(text, 1, 10000) ?? 0));
      },
    ),
    words: 'тонкая настройка медленно hysteria2 fine tuning slow',
  );

  final hub = model.active, servers = model.profile(hub)?.servers ?? const [];
  return [
    card(
      title: tr('Для плохих сетей', 'For bad networks'),
      note: tr('Обычно здесь ничего менять не нужно.', 'Usually there is nothing to change here.'),
      [
        if (hub != null && servers.isNotEmpty)
          (
            tile: RowTile(
              tr('Способ подключения', 'Way of connecting'),
              value: servers.any((s) => hub.protocols[s.id] != null || hub.ownProtocols(s.id))
                  ? tr('Свой', 'Your own')
                  : _auto,
              onTap: () =>
                  Navigator.push(context, MaterialPageRoute<void>(builder: (_) => const ProtocolChoiceScreen())),
            ),
            words:
                'тонкая настройка протокол fine tuning protocol amneziawg xray vless reality hysteria2 openvpn outline',
          ),
        (
          tile: SwitchTile(
            tr('Подбирать настройки', 'Find settings automatically'),
            about: tr(
              'Если в этой сети не работает ни одно подключение, приложение само по одному пробует другие значения и запоминает для неё то, что помогло. Заданное здесь вами не меняется.',
              'When no connection works in a network, the app tries other values by itself, one at a time, and remembers for this network what has helped. What you set here stays.',
            ),
            on: tuning.pick,
            onChanged: (on) => model.change(() => tuning.pick = on),
          ),
          words: 'тонкая настройка fine tuning',
        ),
        (
          tile: RowTile(
            tr('Размер пакета', 'Packet size'),
            about: tr(
              'Для AmneziaWG и OpenVPN. Уменьшите, если VPN включён, но страницы открываются не до конца. Такое бывает в мобильных сетях.',
              'For AmneziaWG and OpenVPN. Make it smaller when the VPN is on but pages do not load to the end. It happens in mobile networks.',
            ),
            value: packets[tuning.mtu] ?? '${tuning.mtu}',
            onTap: () => chooseOne(
              context,
              tr('Размер пакета', 'Packet size'),
              packets,
              tuning.mtu,
              (v) => model.change(() => tuning.mtu = v),
            ),
          ),
          words: 'тонкая настройка медленно mtu fine tuning slow',
        ),
        (
          tile: RowTile(
            tr('Похож на браузер', 'Looks like the browser'),
            about: tr(
              'Провайдер видит подключение Xray так, будто его открыл этот браузер. Смените, если Xray перестал подключаться.',
              'The provider sees the connection of Xray as if this browser made it. Change it when Xray stops connecting.',
            ),
            value: browsers[tuning.browser],
            onTap: () => chooseOne(
              context,
              tr('Похож на браузер', 'Looks like the browser'),
              browsers,
              tuning.browser,
              (v) => model.change(() => tuning.browser = v),
            ),
          ),
          words: 'тонкая настройка маскировка fine tuning disguise xray chrome firefox safari',
        ),
        speed(tr('Скорость скачивания', 'Download speed'), tuning.down, (v) => tuning.down = v),
        speed(tr('Скорость отправки', 'Upload speed'), tuning.up, (v) => tuning.up = v),
      ],
    ),
    if (onComputer)
      card([
        (
          tile: RowTile(
            tr('Раздать VPN', 'Share the VPN'),
            subtitle: tr(
              'Приставке, телевизору или гостю без приложения',
              'With a console, a TV or a guest without the app',
            ),
            value: model.guests.on ? tr('Включено', 'On') : tr('Выключено', 'Off'),
            onTap: () => Navigator.push(context, MaterialPageRoute<void>(builder: (_) => const GuestsScreen())),
          ),
          words: 'приставка playstation xbox nintendo switch телевизор гость прокси раздача console tv television guest proxy lan socks5 http порт port',
        ),
        (
          tile: RowTile(
            tr('Прокси для программ', 'Proxy for programs'),
            subtitle: model.proxy.on && model.status.proxyBusy ? _busyText : null,
            subtitleColor: context.c.danger,
            value: model.proxy.on ? '127.0.0.1:${model.proxy.port}' : tr('Выключен', 'Off'),
            onTap: () => Navigator.push(context, MaterialPageRoute<void>(builder: (_) => const ProxyScreen())),
          ),
          words: 'тонкая настройка fine tuning socks5 http порт port',
        ),
      ]),
  ];
}

String get _busyText =>
    tr('Порт занят другой программой, выберите другой', 'Another program uses this port, choose another one');

int? _number(String text, int low, int high) {
  final n = int.tryParse(text);
  return n != null && n >= low && n <= high ? n : null;
}

class ProtocolChoiceScreen extends StatelessWidget {
  const ProtocolChoiceScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model, hub = model.active;
    return Page2(
      title: tr('Способ подключения', 'Way of connecting'),
      intro: tr(
        'Приложение само находит способ, который работает. Можно задать порядок, выключить лишние или оставить один.',
        'The app finds a way that works by itself. You can set the order, turn some off or keep only one.',
      ),
      children: [
        if (hub != null)
          Rows([
            for (final s in model.profile(hub)?.servers ?? const <Server>[])
              RowTile(
                s.name,
                value: switch (hub.protocols[s.id]) {
                  final only? => protocolName(only),
                  null when hub.ownProtocols(s.id) => tr('Свой порядок', 'Own order'),
                  null => _auto,
                },
                onTap: () => chooseProtocol(context, hub, s.id),
              ),
          ]),
      ],
    );
  }
}

class ProxyScreen extends StatelessWidget {
  const ProxyScreen({super.key});

  @override
  Widget build(BuildContext context) => Page2(
    title: tr('Прокси для программ', 'Proxy for programs'),
    intro: tr(
      'HTTP и SOCKS5 на этом компьютере. Программа с этим прокси всегда идёт через VPN, даже если сама она отмечена «мимо VPN». Без VPN прокси не отвечает.',
      'HTTP and SOCKS5 on this computer. A program with this proxy always uses the VPN, even when the program itself is marked to go past it. Without the VPN the proxy does not answer.',
    ),
    children: [_rows(context, context.model)],
  );

  static Widget _rows(BuildContext context, AppModel model) {
    final proxy = model.proxy;
    Future<void> copy(String text) async {
      await Clipboard.setData(ClipboardData(text: text));
      if (context.mounted) say(context, tr('Скопировано', 'Copied'));
    }

    return Rows([
      SwitchTile(
        tr('Включить прокси', 'Turn on the proxy'),
        on: proxy.on,
        onChanged: (on) => model.change(() {
          if (proxy.password.isEmpty) proxy.newPassword();
          proxy.on = on;
        }),
      ),
      if (proxy.on) ...[
        RowTile(
          '127.0.0.1:${proxy.port}',
          subtitle: model.status.proxyBusy ? _busyText : tr('Нажмите, чтобы сменить порт', 'Press to change the port'),
          subtitleColor: model.status.proxyBusy ? context.c.danger : null,
          onTap: () async {
            final text = await askText(
              context,
              title: tr('Порт', 'Port'),
              action: tr('Сохранить', 'Save'),
              value: '${proxy.port}',
              hint: '11080',
              check: (text) async => _number(text, 1024, 65535) == null
                  ? tr('Нужно число от 1024 до 65535', 'A number from 1024 to 65535 is needed')
                  : null,
            );
            if (text != null) await model.change(() => proxy.port = int.parse(text));
          },
        ),
        RowTile(tr('Логин', 'Login'), value: LocalProxy.user, onTap: () => copy(LocalProxy.user)),
        RowTile(tr('Скопировать пароль', 'Copy the password'), onTap: () => copy(proxy.password)),
        RowTile(tr('Скопировать адрес с паролем', 'Copy the address with the password'), onTap: () => copy(proxy.link)),
        RowTile(tr('Сменить пароль', 'Change the password'), onTap: () => model.change(proxy.newPassword)),
      ],
    ]);
  }
}
