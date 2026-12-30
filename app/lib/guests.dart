import 'dart:math';

/// A device at home that comes in without the password. [card] is the number of its network card.
typedef KnownDevice = ({String card, String name});

/// Devices at home that cannot have the app come into the VPN through this computer, see core/guests.go.
class Guests {
  bool on = false;
  int port = usualPort;
  String password = '';
  final devices = <KnownDevice>[];

  static const usualPort = 11090;
  static const user = 'vpnhub';

  bool get isUsual => !on && password.isEmpty && devices.isEmpty && port == usualPort;

  void become(Object? json) {
    final j = json is Map ? json : const <String, dynamic>{};
    on = j['on'] == true;
    port = switch (j['port']) {
      final int n when n >= 1024 && n <= 65535 => n,
      _ => usualPort,
    };
    password = j['password'] is String ? j['password'] as String : '';
    devices
      ..clear()
      ..addAll([
        for (final d in (j['devices'] is List ? j['devices'] as List : const []))
          if (d case {'card': final String card, 'name': final String name}) (card: card, name: name),
      ]);
  }

  Map<String, dynamic> toJson() => {
    'on': on,
    'port': port,
    'password': password,
    'devices': [
      for (final d in devices) {'card': d.card, 'name': d.name},
    ],
  };

  /// It is typed with the buttons of a console, so it has only signs that nobody takes for others.
  void newPassword() {
    const signs = 'abcdefghjkmnpqrstuvwxyz23456789';
    final random = Random.secure();
    password = [for (var i = 0; i < 10; i++) signs[random.nextInt(signs.length)]].join();
  }

  void let(String card, String name) => devices
    ..removeWhere((d) => d.card == card)
    ..add((card: card, name: name));

  String? nameOf(String card) => devices.where((d) => d.card == card).firstOrNull?.name;
}

/// What the door for them looks like now.
class GuestsNow {
  GuestsNow(Map<String, dynamic> j)
    : state = j['state'] as String? ?? '',
      at = j['at'] as String? ?? '',
      came = [
        for (final g in ((j['came'] as List?) ?? const []).cast<Map<String, dynamic>>())
          (card: g['card'] as String? ?? '', at: g['at'] as String, inside: g['in'] == true),
      ];

  /// "open", "busy" when another program holds the port, "elsewhere" in a network where the person has not allowed it,
  /// "alone" without a home network.
  final String state;

  /// The address of this computer at home.
  final String at;

  /// Who has come lately. [inside] is false for those without the right password.
  final List<({String card, String at, bool inside})> came;
}
