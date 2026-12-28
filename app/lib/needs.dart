import 'i18n.dart';
import 'native.dart';

/// What needs the VPN and what does not: the texts and the advice. The core counts, checks and leads, see core/usage.go,
/// core/past.go and core/needs.go.

/// The app has found a service that takes much of the VPN. The person has the last word.
class Advice {
  Advice({
    required this.id,
    required this.name,
    required this.vpn,
    required this.all,
    required this.at,
    this.answered = false,
  });

  /// Null when there is none.
  static Advice? fromJson(Object? j) => switch (j) {
    {
      'id': final String id,
      'name': final String name,
      'vpn': final int vpn,
      'all': final int all,
      'at': final int at,
    } =>
      Advice(
        id: id,
        name: name,
        vpn: vpn,
        all: all,
        at: DateTime.fromMillisecondsSinceEpoch(at),
        answered: j['answered'] == true,
      ),
    _ => null,
  };

  final String id, name;
  final int vpn, all; // bytes in 30 days: of the service and of everything
  final DateTime at;
  bool answered;

  Map<String, dynamic> toJson() => {
    'id': id, 'name': name, 'vpn': vpn, 'all': all, 'at': at.millisecondsSinceEpoch, 'answered': answered, //
  };

  Duration get age => DateTime.now().difference(at).abs(); // the clock may have been wrong

  static const apart = Duration(days: 7), stays = Duration(days: 3), looks = Duration(minutes: 30);
  static const least = 2 << 30, share = 0.2; // a small one is not worth a question
}

/// Networks that carry sites of everybody, programs and nameless addresses cannot be sent another way.
bool canChoose(String kind) => !const ['cdn', 'program', 'noname', 'rest'].contains(kind);

String needText(Need need) => switch (need) {
  Need.vpn => tr('Через VPN', 'In the VPN'),
  Need.direct => tr('Напрямую', 'Direct'),
  Need.auto => tr('Само', 'By itself'),
};

/// What the check without the VPN has found, and a line about it.
(String, String) pastText(Past past) {
  final when = tr('Проверено ${ago(past.at)} в этой сети', 'Checked ${ago(past.at)} in this network');
  return switch ((past.result, past.why)) {
    ('opens', _) => (tr('Открывается', 'It opens'), when),
    ('refuses', _) => (
      tr('Открывается, но не пускает', 'It opens, but does not let you in'),
      tr('Сервис сам закрыт для вашего обычного адреса', 'The service itself is closed for your usual address'),
    ),
    (_, 'frozen' || 'slow') => (
      tr('Открывается, но замирает', 'It opens, but stands still'),
      tr('Видео и большие страницы не догружаются', 'Videos and large pages do not load to the end'),
    ),
    ('closed', _) => (tr('Не открывается', 'It does not open'), when),
    (_, 'network') => (
      tr('Не получилось проверить', 'The check did not work'),
      tr('Сеть сейчас не отвечает. Попробуйте позже', 'The network does not answer now. Try later'),
    ),
    _ => (
      tr('Точно не понять', 'Hard to tell'),
      tr('Сайт ответил не так, как обычно', 'The site did not answer as usual'),
    ),
  };
}
