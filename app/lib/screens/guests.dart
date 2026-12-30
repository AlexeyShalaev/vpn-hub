import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../guests.dart';
import '../i18n.dart';
import '../main.dart';
import '../native.dart';
import '../ui.dart';

String get _guide => tr(
  'https://alexeyshalaev.github.io/vpn-hub/member/guests/',
  'https://alexeyshalaev.github.io/vpn-hub/en/member/guests/',
);

/// The VPN of this computer for a console, a television or the phone of a visitor.
class GuestsScreen extends StatelessWidget {
  const GuestsScreen({super.key});

  Future<void> _copy(BuildContext context, String text) async {
    await Clipboard.setData(ClipboardData(text: text));
    if (context.mounted) say(context, tr('Скопировано', 'Copied'));
  }

  Future<void> _askPort(BuildContext context) async {
    final model = context.model;
    final text = await askText(
      context,
      title: tr('Порт', 'Port'),
      action: tr('Сохранить', 'Save'),
      value: '${model.guests.port}',
      hint: '${Guests.usualPort}',
      check: (text) async => switch (int.tryParse(text)) {
        final int n when n >= 1024 && n <= 65535 => null,
        _ => tr('Нужно число от 1024 до 65535', 'A number from 1024 to 65535 is needed'),
      },
    );
    if (text != null) await model.guard(() => model.guests.port = int.parse(text));
  }

  Future<void> _let(BuildContext context, String card, String at) async {
    final model = context.model;
    if (card.isEmpty) {
      say(
        context,
        tr(
          'Система не говорит, что это за устройство. Нужен пароль',
          'The system does not tell which device this is. It needs the password',
        ),
      );
      return;
    }
    final name = await askText(
      context,
      title: tr('Как назвать это устройство?', 'What is this device called?'),
      action: tr('Пустить', 'Let it in'),
      value: tr('Приставка', 'Console'),
      help: tr(
        'Оно будет заходить без пароля. Пускайте только своё: сейчас у него адрес $at',
        'It will come in without a password. Only let your own in: its address is $at now',
      ),
      check: (text) async => text.isEmpty ? tr('Нужно название', 'A name is needed') : null,
    );
    if (name != null) await model.guard(() => model.guests.let(card, name));
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, guests = model.guests, now = model.status.guests;
    final strangers = [
      for (final g in now?.came ?? const <({String card, String at, bool inside})>[])
        if (!g.inside && guests.nameOf(g.card) == null) g,
    ];
    final byPassword = [
      for (final g in now?.came ?? const <({String card, String at, bool inside})>[])
        if (g.inside && guests.nameOf(g.card) == null) g,
    ];
    bool isHere(String card) => now != null && now.came.any((g) => g.card == card);
    return Page2(
      title: tr('Раздать VPN', 'Share the VPN'),
      intro: tr(
        'Приставке, телевизору или телефону гостя, где приложения нет. Они выходят в интернет через этот компьютер, пока на нём включён VPN.',
        'With a console, a television or the phone of a guest that has no app. They go online through this computer while its VPN is on.',
      ),
      children: [
        Rows([
          SwitchTile(
            tr('Раздавать по домашней сети', 'Share in the home network'),
            on: guests.on,
            onChanged: (on) => model.guard(() {
              if (guests.password.isEmpty) guests.newPassword();
              guests.on = on;
            }),
          ),
          if (guests.on && now?.state == 'elsewhere')
            RowTile(
              tr('Разрешить и в этой сети', 'Allow in this network too'),
              subtitle: tr(
                'Компьютер в другой сети, и здесь раздача закрыта',
                'The computer is in another network, and sharing is closed here',
              ),
              subtitleColor: context.c.danger,
              onTap: Native.guestsHere,
            ),
        ]),
        if (guests.on) ...[
          Rows(
            title: tr('Прокси на другом устройстве', 'The proxy on the other device'),
            note: switch (now?.state) {
              'alone' => tr('Компьютер не подключён к домашней сети.', 'The computer is not in a home network.'),
              null || '' => tr('Заработает, когда включится VPN.', 'It works when the VPN is on.'),
              _ => tr(
                'Устройство должно быть в той же домашней сети. Игры по сети идут мимо прокси, через него работают магазин, видео и сайты.',
                'The device has to be in the same home network. Online games do not use a proxy; the store, videos and sites do.',
              ),
            },
            [
              if (now != null && now.at.isNotEmpty)
                RowTile(tr('Адрес', 'Address'), value: now.at, onTap: () => _copy(context, now.at)),
              RowTile(
                tr('Порт', 'Port'),
                value: '${guests.port}',
                subtitle: now?.state == 'busy'
                    ? tr('Занят другой программой, выберите другой', 'Another program uses it, choose another one')
                    : null,
                subtitleColor: context.c.danger,
                onTap: () => _askPort(context),
              ),
              RowTile(tr('Логин', 'Login'), value: Guests.user, onTap: () => _copy(context, Guests.user)),
              RowTile(tr('Пароль', 'Password'), value: guests.password, onTap: () => _copy(context, guests.password)),
              RowTile(tr('Сменить пароль', 'Change the password'), onTap: () => model.guard(guests.newPassword)),
              RowTile(tr('Где это ввести', 'Where to enter it'), onTap: () => Native.openUrl(_guide)),
            ],
          ),
          Rows(
            title: tr('Без пароля', 'Without a password'),
            note: tr(
              'Для пароля нет места, как на PlayStation? Укажите там адрес и порт и проверьте соединение. Устройство появится здесь, и вы его пустите.',
              'No place for a password, as on a PlayStation? Enter the address and the port there and test the connection. The device appears here, and you let it in.',
            ),
            [
              for (final g in strangers)
                RowTile(
                  g.at,
                  subtitle: tr('Просится сейчас', 'Asks to come in'),
                  value: tr('Пустить', 'Let it in'),
                  onTap: () => _let(context, g.card, g.at),
                ),
              for (final d in guests.devices)
                RemoveTile(
                  d.name,
                  subtitle: isHere(d.card) ? tr('Сейчас пользуется', 'Uses it now') : null,
                  onRemove: () => model.guard(() => guests.devices.remove(d)),
                ),
              if (strangers.isEmpty && guests.devices.isEmpty) RowTile(tr('Пока никого', 'Nobody yet')),
            ],
          ),
          if (byPassword.isNotEmpty)
            Rows(title: tr('Вошли по паролю', 'Came in with the password'), [
              for (final g in byPassword) RowTile(g.at),
            ]),
        ],
      ],
    );
  }
}
