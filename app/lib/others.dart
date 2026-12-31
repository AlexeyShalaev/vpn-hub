import 'i18n.dart';
import 'model.dart';
import 'own.dart';

/// Another VPN that is on on this computer, see core/beside_name.go. Nothing about it leaves the computer.
class OtherVpn {
  OtherVpn.fromJson(Map<String, dynamic> j)
    : id = j['id'] as String? ?? '',
      card = j['card'] as String? ?? '',
      _name = j['name'] as String? ?? '',
      _tunnel = j['tunnel'] as String? ?? '',
      system = j['system'] == true,
      clashes = j['clashes'] == true,
      stops = j['stops'] == true,
      open = j['open'] as String? ?? '',
      work = j['work'] == true,
      moves = j['moves'] == true;

  final String id, card, _name, _tunnel;

  /// It belongs to the system, without a program.
  final bool system;

  /// It takes what this VPN needs. Otherwise the two work side by side.
  final bool clashes;

  /// The service of this app can turn it off. If not, [open] is its program, or empty.
  final bool stops;
  final String open;

  /// A company gives such programs.
  final bool work;

  /// Its keys may work in this app.
  final bool moves;

  bool get known => _name.isNotEmpty || system;

  /// The name of the program alone, and what the person calls the VPN in it.
  String get program => _name;
  String get tunnel => _tunnel;

  /// "WireGuard «office»", "VPN «office»", or null when the computer does not tell.
  String? get name => !known
      ? null
      : [if (_name.isEmpty) 'VPN' else _name, if (_tunnel.isNotEmpty) tr('«$_tunnel»', _tunnel)].join(' ');

  String get title => name ?? tr('Другой VPN', 'Another VPN');
}

/// "Что сделать с AmneziaVPN": the way to the choice.
String rivalText(OtherVpn o) => o.known
    ? tr('Что сделать с ${o.name}', 'What to do about ${o.name}')
    : tr('Что сделать с другим VPN', 'What to do about the other VPN');

extension OthersNow on Status {
  /// The name of the one that is in the way, or of the only one that is not. Null when the computer does not tell.
  String? get besideName =>
      (others.where((o) => o.clashes).firstOrNull ?? (others.length == 1 ? others.single : null))?.name;
}

extension OtherVpns on AppModel {
  bool leaves(OtherVpn o) => leftVpns.contains(o.id);

  Future<void> leave(OtherVpn o, bool leave) => change(reconnect: false, () {
    leftVpns.remove(o.id);
    if (leave) leftVpns.add(o.id);
  });

  /// The one that is in the way and about which the person has decided nothing yet.
  OtherVpn? get rival => status.others.where((o) => o.clashes && !leaves(o)).firstOrNull;

  /// The server of a hub that stands at the same address as this file for the whole internet. The person has it already.
  ({Hub hub, Server server})? twin(Own own) {
    final host = '${own.core['server']}'.toLowerCase();
    if (!own.whole || hubs.isEmpty) return null; // two keys of one's own may lead to the same server
    for (final hub in [?active, ...hubs]) {
      final server = this.server(hub, profile(hub)?.hosts[host] ?? '');
      if (server != null && server.ready) return (hub: hub, server: server);
    }
    return null;
  }
}
