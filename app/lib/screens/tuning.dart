import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../model.dart';
import '../native.dart';
import '../ui.dart';
import '../words.dart';
import 'servers.dart';

String get _auto => tr('Автоматически', 'Automatic');

class TuningScreen extends StatelessWidget {
  const TuningScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model, tuning = model.tuning;
    final packets = {0: _auto, 1200: '1200', 1100: '1100', 1000: '1000'};
    final browsers = {
      '': _auto,
      'chrome': 'Chrome',
      'firefox': 'Firefox',
      'safari': 'Safari',
      'edge': 'Edge',
      'random': tr('Случайный', 'Random'),
    };

    Widget speed(String title, int now, void Function(int) set) => RowTile(
      title,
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
    );

    return Page2(
      title: tr('Тонкая настройка', 'Fine tuning'),
      intro: tr(
        'Обычно здесь ничего менять не нужно. Попробуйте, если VPN в этой сети работает плохо.',
        'Usually there is nothing to change here. Try it when the VPN works badly in this network.',
      ),
      children: [
        if (model.active case final hub? when model.profile(hub)?.servers.isNotEmpty ?? false)
          Rows(
            title: tr('Способ подключения', 'Way of connecting'),
            note: tr(
              'Приложение само находит способ, который работает. Можно задать порядок, выключить лишние или оставить один.',
              'The app finds a way that works by itself. You can set the order, turn some off or keep only one.',
            ),
            [
              for (final s in model.profile(hub)!.servers)
                RowTile(
                  s.name,
                  value: switch (hub.protocols[s.id]) {
                    final only? => protocolName(only),
                    null when hub.ownProtocols(s.id) => tr('Свой порядок', 'Own order'),
                    null => _auto,
                  },
                  onTap: () => chooseProtocol(context, hub, s.id),
                ),
            ],
          ),
        Rows(
          note: tr(
            'Если в этой сети не работает ни одно подключение, приложение само по одному пробует другие значения и запоминает для неё то, что помогло. Заданное здесь вами не меняется.',
            'When no connection works in a network, the app tries other values by itself, one at a time, and remembers for this network what has helped. What you set here stays.',
          ),
          [
            SwitchTile(
              tr('Подбирать настройки', 'Find settings automatically'),
              on: tuning.pick,
              onChanged: (on) => model.change(() => tuning.pick = on),
            ),
          ],
        ),
        Rows(
          title: tr('AmneziaWG и OpenVPN', 'AmneziaWG and OpenVPN'),
          note: tr(
            'Уменьшите, если VPN включён, но страницы открываются не до конца. Такое бывает в мобильных сетях.',
            'Make it smaller when the VPN is on but pages do not load to the end. It happens in mobile networks.',
          ),
          [
            RowTile(
              tr('Размер пакета', 'Packet size'),
              value: packets[tuning.mtu] ?? '${tuning.mtu}',
              onTap: () => chooseOne(
                context,
                tr('Размер пакета', 'Packet size'),
                packets,
                tuning.mtu,
                (v) => model.change(() => tuning.mtu = v),
              ),
            ),
          ],
        ),
        Rows(
          title: 'Xray',
          note: tr(
            'Провайдер видит подключение так, будто его открыл этот браузер. Смените, если Xray перестал подключаться.',
            'The provider sees the connection as if this browser made it. Change it when Xray stops connecting.',
          ),
          [
            RowTile(
              tr('Похож на браузер', 'Looks like the browser'),
              value: browsers[tuning.browser],
              onTap: () => chooseOne(
                context,
                tr('Похож на браузер', 'Looks like the browser'),
                browsers,
                tuning.browser,
                (v) => model.change(() => tuning.browser = v),
              ),
            ),
          ],
        ),
        Rows(
          title: tr('Скорость интернета для Hysteria2', 'Internet speed for Hysteria2'),
          note: tr(
            'Ускоряет Hysteria2 там, где связь теряет пакеты. Укажите настоящую скорость: если завысить, станет хуже.',
            'Makes Hysteria2 faster where packets get lost. Enter the real speed: a higher one makes it worse.',
          ),
          [
            speed(tr('Скачивание', 'Download'), tuning.down, (v) => tuning.down = v),
            speed(tr('Отправка', 'Upload'), tuning.up, (v) => tuning.up = v),
          ],
        ),
        if (onComputer) _proxy(context, model),
      ],
    );
  }

  static int? _number(String text, int low, int high) {
    final n = int.tryParse(text);
    return n != null && n >= low && n <= high ? n : null;
  }

  static Widget _proxy(BuildContext context, AppModel model) {
    final proxy = model.proxy;
    Future<void> copy(String text) async {
      await Clipboard.setData(ClipboardData(text: text));
      if (context.mounted) say(context, tr('Скопировано', 'Copied'));
    }

    return Rows(
      title: tr('Прокси для программ', 'Proxy for programs'),
      note: tr(
        'HTTP и SOCKS5 на этом компьютере. Программа с этим прокси всегда идёт через VPN, даже если сама она отмечена «мимо VPN». Без VPN прокси не отвечает.',
        'HTTP and SOCKS5 on this computer. A program with this proxy always uses the VPN, even when the program itself is marked to go past it. Without the VPN the proxy does not answer.',
      ),
      [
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
            subtitle: model.status.proxyBusy
                ? tr(
                    'Порт занят другой программой, выберите другой',
                    'Another program uses this port, choose another one',
                  )
                : tr('Нажмите, чтобы сменить порт', 'Press to change the port'),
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
          RowTile(
            tr('Скопировать адрес с паролем', 'Copy the address with the password'),
            onTap: () => copy(proxy.link),
          ),
          RowTile(tr('Сменить пароль', 'Change the password'), onTap: () => model.change(proxy.newPassword)),
        ],
      ],
    );
  }
}
