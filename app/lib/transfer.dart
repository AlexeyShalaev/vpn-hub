import 'dart:convert';
import 'dart:io';

import 'model.dart';
import 'native.dart';

const _lists = ['banks', 'gov', 'ru'];

/// The settings for another phone or computer. Hubs are not in it: their keys belong to one device.
String settingsFile(AppModel model, {String? system}) {
  final all = model.toJson()
    ..remove('hubs')
    ..remove('own') // WireGuard files have keys
    ..remove('proxy') // it has a password
    ..remove('news')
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
  final dns = file['dns'] is String && file['dns'] != '' ? await Native.dns(file['dns'] as String) : null;
  final sameSystem = file['system'] == (system ?? Platform.operatingSystem);
  await model.change(() {
    model.restore({
      ...model.toJson(),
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
      'lan': file['lan'] != false,
      'noAds': file['noAds'] == true,
      'dns': dns ?? '',
      ...Tuning.fromJson(file).toJson(),
      'theme': among('theme', ['system', 'light', 'dark']),
      'language': among('language', ['system', 'ru', 'en']),
    });
  });
  return true;
}

/// Everything as in a new app, but the hubs and the WireGuard files stay.
Future<void> resetSettings(AppModel model) => model.change(() {
  final all = model.toJson();
  model.restore({'hubs': all['hubs'], 'active': all['active'], 'own': all['own']});
});
