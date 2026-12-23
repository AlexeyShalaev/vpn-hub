import 'i18n.dart';
import 'model.dart';
import 'native.dart';

/// Texts that several screens share.

String protocolName(String id) =>
    const {
      'xray': 'Xray Reality',
      'xray_xhttp': 'Xray XHTTP',
      'hysteria2': 'Hysteria2',
      'awg': 'AmneziaWG',
      'awg_legacy': 'AmneziaWG Legacy',
      'outline': 'Outline',
      'openvpn': 'OpenVPN',
    }[id] ??
    id;

/// Why a server or a connection cannot be used now; codes come from app_profile.py of the hub.
String stateText(String state, String? reason) => switch ((state, reason)) {
  ('ready', _) => tr('Готов', 'Ready'),
  ('preparing', 'updating') => tr('Обновляется на сервере', 'Being updated on the server'),
  ('preparing', 'retrying') => tr(
    'Сервер пока не отвечает хабу, пробуем снова',
    'The server does not answer the hub yet, trying again',
  ),
  ('preparing', _) => tr('Создаём ключи', 'Creating keys'),
  ('paused', _) => tr('На паузе, включает владелец хаба', 'Paused by the owner of the hub'),
  ('suspended', _) => tr('Трафик на этот месяц закончился', 'No traffic left for this month'),
  (_, 'config_limit') => tr('На сервере нет свободных мест', 'No free places on the server'),
  (_, 'protected') => tr('Владелец закрыл сервер для новых устройств', 'Closed for new devices by the owner'),
  (_, 'iphone') => tr('На iPhone пока не работает', 'Does not work on an iPhone yet'),
  (_, 'unsupported') => tr('Сервер не поддерживает этот способ', 'Not supported by the server'),
  _ => tr('Не работает на сервере', 'Not working on the server'),
};

String usageText(Server server) => server.limit == null
    ? tr('${bytes(server.used)} за месяц', '${bytes(server.used)} this month')
    : tr(
        '${bytes(server.used)} из ${bytes(server.limit!)} за месяц',
        '${bytes(server.used)} of ${bytes(server.limit!)} this month',
      );

String bypassText(AppModel model) {
  final apps = onIPhone ? 0 : (model.onlyApps ? model.vpnApps.length : model.apps.length);
  final appsText = count(apps, ('приложение', 'приложения', 'приложений'), ('app', 'apps'));
  if (model.onlySites) {
    final sites = count(model.vpnSites.length, ('сайт', 'сайта', 'сайтов'), ('site', 'sites'));
    return tr('Через VPN только $sites', 'Only $sites in the VPN');
  }
  if (model.onlyApps && apps > 0) return tr('Через VPN только $appsText', 'Only $appsText in the VPN');
  final lists =
      model.lists.length +
      (model.active?.hubSites == true && model.profile(model.active)?.sites.isNotEmpty == true ? 1 : 0);
  final parts = [
    if (lists > 0) count(lists, ('список', 'списка', 'списков'), ('list', 'lists')),
    if (model.sites.isNotEmpty) count(model.sites.length, ('сайт', 'сайта', 'сайтов'), ('site', 'sites')),
    if (apps > 0) appsText,
  ];
  return parts.isEmpty ? tr('Всё идёт через VPN', 'Everything uses the VPN') : parts.join(', ');
}
