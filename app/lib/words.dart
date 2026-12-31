import 'i18n.dart';
import 'model.dart';
import 'native.dart';
import 'own.dart';
import 'ways.dart';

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
      'wireguard': 'WireGuard',
      'vless': 'VLESS',
      'trojan': 'Trojan',
      'vmess': 'VMess',
      'ss': 'Shadowsocks',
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

/// The hub takes the server for blocked in the networks of the family, see [Server.blocked]. Null when not.
String? blockedText(Server server) => switch (server.blocked) {
  'mobile' => tr('похоже, заблокирован на мобильном интернете', 'seems blocked on mobile internet'),
  null => null,
  _ => tr('похоже, заблокирован', 'seems blocked'),
};

String takenLastText(Server server) => server.blocked == 'mobile'
    ? tr(
        'Похоже, заблокирован на мобильном интернете. Там берётся последним',
        'Seems blocked on mobile internet. Taken last there',
      )
    : tr('Похоже, заблокирован, поэтому берётся последним', 'Seems blocked, so it is taken last');

String usageText(Server server) => server.limit == null
    ? tr('${bytes(server.used)} за месяц', '${bytes(server.used)} this month')
    : tr(
        '${bytes(server.used)} из ${bytes(server.limit!)} за месяц',
        '${bytes(server.used)} of ${bytes(server.limit!)} this month',
      );

/// "Амстердам, Варшава и ещё 3".
String namesOf(List<Server> servers) {
  final names = servers.take(servers.length == 3 ? 3 : 2).map((s) => s.name).join(', ');
  final more = servers.length > 3 ? servers.length - 2 : 0;
  return more == 0 ? names : tr('$names и ещё\u00a0$more', '$names and $more more');
}

String get pickingText => tr('Подбираем настройки для этой сети', 'Finding settings for this network');

/// What the app has found by itself for a network, see core/variants.go.
String pickedText(String id) => switch (id) {
  'firefox' || 'safari' || 'chrome' => tr('похож на ${_capital(id)}', 'looks like ${_capital(id)}'),
  'small' => tr('маленькие пакеты', 'small packets'),
  'quic' => tr('первый пакет похож на QUIC', 'the first packet looks like QUIC'),
  'noise' => tr('больше случайных пакетов в начале', 'more random packets at the start'),
  'plain' => tr('без особого первого пакета', 'without the special first packet'),
  _ => id,
};

String get throughText => tr('Через другой сервер', 'Through another server');
String get withoutSecondText => tr('Без второго сервера', 'Without the second server');

/// The person can help with that: the other server is silent, or nothing answers behind it.
bool throughFails(AppModel model) {
  final status = model.status;
  return (model.active?.entry ?? '').isNotEmpty &&
      (status.off || status.hub == model.active?.id) &&
      (status.error == 'no_server' || (status.state == 'on' && status.health == 'down' && !status.listed)) &&
      !const ['both', 'theirs', 'names'].contains(status.beside);
}

/// Why there is nothing to connect to yet, when no hub is there. The same as nothingYet in core/cli.
String nothingYet(AppModel model) => model.wholeFiles.isNotEmpty
    ? tr(
        'Свой сервер выключен. Включите его в «Своих подключениях».',
        'Your own server is off. Turn it on among your own connections.',
      )
    : model.own.isNotEmpty
    ? tr(
        'Ваш файл ведёт только в свои сети, а VPN нужен сервер для всего интернета. Добавьте ключ или подписку либо подключите хаб.',
        'Your file leads only to its own networks, and the VPN needs a server for the whole internet. Add a key or a subscription, or connect a hub.',
      )
    : tr('Добавьте ключ или подписку либо подключите хаб.', 'Add a key or a subscription, or connect a hub.');

/// "Кластер и ещё 2" for the files that work now. Empty when there are none.
String ownText(AppModel model) {
  final files = [...model.ownNetworks], silent = files.where(model.ownSilent).firstOrNull;
  if (files.isEmpty) return '';
  if (silent != null) return tr('${silent.name}: сервер не отвечает', '${silent.name}: the server does not answer');
  if (files.length == 1) {
    return tr('${files.single.name}: через свой файл', '${files.single.name}: through your own file');
  }
  final more = files.length - 1;
  return tr(
    '${files.first.name} и ещё\u00a0$more: через свои файлы',
    '${files.first.name} and $more more: through your own files',
  );
}

/// "YouTube: через Хельсинки, и ещё 2". A way with a silent server comes first. Empty when there are none.
String waysText(AppModel model) {
  final way = model.ways.where((w) => model.wayState(w) != WayState.fine).firstOrNull ?? model.ways.firstOrNull;
  if (way == null) return '';
  final place = model.placeOf(way), more = model.ways.length - 1;
  final text = switch (model.wayState(way)) {
    WayState.fine => tr('${way.what}: через $place', '${way.what}: through $place'),
    WayState.usual => tr(
      '${way.what}: $place не отвечает, идёт обычным путём',
      '${way.what}: $place does not answer, goes the usual way',
    ),
    WayState.closed => tr('${way.what}: $place не отвечает, закрыто', '${way.what}: $place does not answer, closed'),
  };
  return more == 0 ? text : tr('$text, и ещё\u00a0$more', '$text, and $more more');
}

/// "Своим путём: YouTube, Кластер", when there are ways of both kinds and all of them work. Empty otherwise: then each
/// kind has a line of its own.
String bothText(AppModel model) {
  final ways = model.ways, files = [...model.ownNetworks];
  if (onIPhone || ways.isEmpty || files.isEmpty) return '';
  if (files.any(model.ownSilent) || ways.any((w) => model.wayState(w) != WayState.fine)) return '';
  final more = ways.length + files.length - 2, names = '${ways.first.what}, ${files.first.name}';
  return more == 0
      ? tr('Своим путём: $names', 'Own way: $names')
      : tr('Своим путём: $names и ещё\u00a0$more', 'Own way: $names and $more more');
}

/// "1 час 30 минут".
String pauseLength(Duration length) {
  final hours = length.inHours, minutes = length.inMinutes % 60;
  return [
    if (hours > 0) count(hours, ('час', 'часа', 'часов'), ('hour', 'hours')),
    if (minutes > 0) count(minutes, ('минута', 'минуты', 'минут'), ('minute', 'minutes')),
  ].join(' ');
}

String get ownPauseText => tr('Своё время…', 'Another time…');

/// "15:40", or "9:15 завтра" when it is not today.
String momentText(DateTime time) =>
    time.day == DateTime.now().day ? clock(time) : tr('${clock(time)} завтра', '${clock(time)} tomorrow');

/// "сегодня в 9:10", "вчера в 9:10" or "28.12 в 9:10".
String whenText(DateTime time) {
  final now = DateTime.now(),
      days = DateTime(now.year, now.month, now.day).difference(DateTime(time.year, time.month, time.day));
  final day = switch ((days.inHours / 24).round()) {
    // a day of a change of the clock has 23 or 25 hours
    0 => tr('сегодня', 'today'),
    1 => tr('вчера', 'yesterday'),
    _ => '${'${time.day}'.padLeft(2, '0')}.${'${time.month}'.padLeft(2, '0')}',
  };
  return tr('$day в ${clock(time)}', '$day at ${clock(time)}');
}

String untilText(DateTime time) => tr('до ${momentText(time)}', 'until ${momentText(time)}');

String get turnOnNowText => tr('Включить сейчас', 'Turn on now');
String get keepOffText => tr('Не включать', 'Keep it off');

/// True when only the chosen sites or apps use the VPN.
bool usesOnlyChosen(AppModel model) => model.onlySites || (model.onlyApps && model.vpnApps.isNotEmpty);

String _russian(AppModel model, String both) => switch ((model.russianSitesPast, model.russianAppsPast)) {
  (true, true) => both,
  (true, false) => tr('российские сайты', 'Russian sites'),
  (false, true) => tr('российские приложения', 'Russian apps'),
  _ => '',
};

String _capital(String text) => '${text[0].toUpperCase()}${text.substring(1)}';

/// How many services go past the VPN in this network because the person has chosen it, see screens/needs.dart.
int servicesPast(AppModel model) => model.needs.keys.where((id) => model.needNow(id) == Need.direct).length;

/// What goes past the VPN, short enough for the main screen. Empty when nothing does.
String directText(AppModel model) {
  final hubList = model.active?.hubSites == true && model.profile(model.active)?.sites.isNotEmpty == true;
  final apps = model.onlyApps ? 0 : model.apps.length;
  final russian = _russian(model, tr('российское', 'Russian services'));
  final parts = [
    if (russian.isNotEmpty) russian,
    if (!model.russianSitesPast && model.lists.contains('banks')) tr('банки', 'banks'),
    if (!model.russianSitesPast && model.lists.contains('gov')) tr('госуслуги', 'government sites'),
    if (hubList) tr('список хаба', 'the list of the hub'),
    if (model.sitesPast > 0) count(model.sitesPast, ('сайт', 'сайта', 'сайтов'), ('site', 'sites')),
    if (servicesPast(model) case final n when n > 0)
      count(n, ('сервис', 'сервиса', 'сервисов'), ('service', 'services')),
    if (apps > 0) count(apps, ('приложение', 'приложения', 'приложений'), ('app', 'apps')),
  ];
  if (parts.isEmpty) return '';
  final more = parts.length > (russian.isEmpty ? 2 : 1) ? parts.length - 1 : 0;
  final text = more > 0 ? tr('${parts.first} и ещё\u00a0$more', '${parts.first} and $more more') : parts.join(', ');
  return tr('${_capital(text)} напрямую', 'Direct: $text');
}

String bypassText(AppModel model) {
  final apps = onIPhone ? 0 : (model.onlyApps ? model.vpnApps.length : model.apps.length);
  final appsText = count(apps, ('приложение', 'приложения', 'приложений'), ('app', 'apps'));
  if (model.onlySites) {
    final chosen = model.vpnSites.length + model.needs.keys.where((id) => model.needNow(id) == Need.vpn).length;
    final sites = count(chosen, ('сайт', 'сайта', 'сайтов'), ('site', 'sites'));
    return tr('Через VPN только $sites', 'Only $sites in the VPN');
  }
  if (model.onlyApps && apps > 0) return tr('Через VPN только $appsText', 'Only $appsText in the VPN');
  final lists =
      (model.russianSitesPast ? 0 : model.lists.length) +
      (model.active?.hubSites == true && model.profile(model.active)?.sites.isNotEmpty == true ? 1 : 0);
  final parts = [
    if (_russian(model, tr('российские сайты и приложения', 'Russian sites and apps')) case final text
        when text.isNotEmpty)
      text,
    if (lists > 0) count(lists, ('список', 'списка', 'списков'), ('list', 'lists')),
    if (model.sitesPast > 0) count(model.sitesPast, ('сайт', 'сайта', 'сайтов'), ('site', 'sites')),
    if (servicesPast(model) case final n when n > 0)
      count(n, ('сервис', 'сервиса', 'сервисов'), ('service', 'services')),
    if (apps > 0) appsText,
  ];
  return parts.isEmpty ? tr('Всё идёт через VPN', 'Everything uses the VPN') : _capital(parts.join(', '));
}

/// What to do in a network that lets no VPN through.
String otherNetwork() => onTv
    ? tr(
        'Попробуйте другую сеть, например раздайте интернет с телефона.',
        'Try another network, for example share the internet of your phone.',
      )
    : tr(
        'Попробуйте другую сеть: мобильный интернет вместо Wi-Fi или наоборот.',
        'Try another network: mobile data instead of Wi-Fi, or the other way round.',
      );
