import 'dart:convert';
import 'dart:io';

import 'model.dart';
import 'native.dart';
import 'ways.dart';

const _lists = ['banks', 'gov', 'ru'];

/// The settings for another phone or computer. Hubs are not in it: their keys belong to one device.
String settingsFile(AppModel model, {String? system}) {
  final all = model.toJson()
    ..remove('hubs')
    ..remove('alone') // the city among those of this device
    ..remove('own') // WireGuard files have keys
    ..remove('subs') // and these links lead to keys
    ..remove('proxy') // it has a password
    ..remove('guests') // this too
    ..remove('news')
    ..remove('advice') // it tells how much this device has loaded
    ..remove('usage')
    ..remove('shared') // it is about this device and its hub
    ..remove('leftVpns') // VPNs of this computer
    ..remove('lock') // on another computer it would leave a person without the internet and without a reason
    ..remove('active');
  return const JsonEncoder.withIndent('  ').convert({
    'vpnHubSettings': 1,
    'system': system ?? Platform.operatingSystem, // the names of apps mean something only there
    ...all,
  });
}

/// Replaces the settings with those of a file. False when it is not such a file. What this version does not
/// understand is left out, because one bad line must not stop the VPN.
Future<bool> takeSettings(AppModel model, String text, {String? system}) async {
  final Map<String, dynamic> file;
  try {
    file = jsonDecode(text) as Map<String, dynamic>;
  } catch (_) {
    return false;
  }
  if (file['vpnHubSettings'] is! int) return false;
  List<String> strings(String key) => [...?(file[key] is List ? file[key] as List : null)?.whereType<String>()];
  Future<List<String>> sites(String key) async =>
      {for (final site in strings(key).take(5000)) ?await Native.site(site)}.toList();
  T among<T>(String key, List<T> known) => known.contains(file[key]) ? file[key] as T : known.first;

  final past = await sites('sites'), only = await sites('vpnSites'), inside = await sites('inside');
  final allowed = await sites('allowed');
  final dns = file['dns'] is String && file['dns'] != '' ? await Native.dns(file['dns'] as String) : null;
  final sameSystem = file['system'] == (system ?? Platform.operatingSystem);
  final ways = <Map<String, dynamic>>[];
  for (final w in (file['ways'] is List ? file['ways'] as List : const []).whereType<Map<String, dynamic>>().take(
    200,
  )) {
    final Way way;
    try {
      way = Way.fromJson(w);
    } on TypeError {
      continue;
    }
    way.sites = {for (final site in way.sites) ?await Native.site(site)}.toList();
    final known = way.app.isEmpty ? readySets.contains(way.set) || way.sites.isNotEmpty : sameSystem;
    if (known && way.server.isNotEmpty) ways.add(_here(model, way).toJson());
  }
  await model.change(() {
    final before = {...model.needs};
    model.restore({
      ...model.toJson(),
      'ways': ways,
      'onlySites': file['onlySites'] == true,
      'sites': past,
      'vpnSites': only,
      'inside': inside,
      'lists': [..._lists.where(strings('lists').contains)],
      if (sameSystem) ...{
        'onlyApps': file['onlyApps'] == true,
        'apps': strings('apps'),
        'vpnApps': strings('vpnApps'),
        'ruApps': file['ruApps'] == true,
        'appsInside': strings('appsInside'),
        'autoStart': file['autoStart'] != false,
        'hotkey': file['hotkey'],
      },
      'autoUpdate': file['autoUpdate'] != false,
      'reports': file['reports'] is bool ? file['reports'] : model.reports,
      'lan': file['lan'] != false,
      'noAds': file['noAds'] == true,
      'fraud': file['fraud'] != false,
      'usage': model.usage,
      'quiet': strings('quiet'),
      'services': file['services'] is Map ? file['services'] : const <String, dynamic>{},
      'allowed': allowed,
      'dns': dns ?? '',
      ...Tuning.fromJson(file).toJson(),
      'theme': among('theme', ['system', 'light', 'dark']),
      'language': among('language', ['system', 'ru', 'en']),
    });
    for (final id in {...before.keys, ...model.needs.keys}) {
      if (before[id] != model.needs[id]) model.shared.touch(id); // the other devices follow
    }
  });
  return true;
}

/// Another hub has the same city under another id, and so has a file of the person on another device.
Way _here(AppModel model, Way way) {
  final servers = model.profile(model.active)?.servers ?? const [], name = way.name.toLowerCase();
  if (servers.any((s) => s.id == way.server) || model.own.any((o) => o.id == way.server)) return way;
  final same = way.isOwn
      ? model.wholeFiles.where((o) => o.name.toLowerCase() == name).firstOrNull?.id
      : servers.where((s) => s.name.toLowerCase() == name).firstOrNull?.id;
  return way..server = same ?? way.server;
}

/// Everything as in a new app, but the hubs and the WireGuard files stay, and so does what the hub may hear. The common choice
/// belongs to all devices, so it comes back from the hub.
Future<void> resetSettings(AppModel model) => model.change(() {
  final all = model.toJson();
  model.restore({
    for (final key in const ['hubs', 'alone', 'active', 'own', 'subs', 'reports', 'usage']) key: all[key],
  });
});
