import 'dart:io';

import 'package:flutter/services.dart';

import 'model.dart';
import 'native.dart';
import 'own.dart';
import 'ways.dart';
import 'words.dart';

String _first(Map<String, String> names, Hub? hub) => switch (hub?.entry ?? '') {
  '' => 'nothing',
  Hub.anyServer => 'automatic',
  final id => names[id] ?? 'a server that is gone',
};

/// Explains to the owner of a hub why the VPN does not work here. Without keys, addresses and names of sites and apps.
Future<String> report(AppModel model, Map<String, Map<String, dynamic>> checks, {bool? hubAnswers}) async {
  final hub = model.active, profile = model.profile(hub), status = model.status;
  final servers = profile?.servers ?? const <Server>[];
  String events;
  try {
    events = await Native.journal();
  } on PlatformException catch (e) {
    events = 'no journal: ${e.message}';
  }
  final names = {
    for (final s in servers) ...{
      for (final c in s.connections) '${s.id}/${c.proto}': '${s.name}, ${protocolName(c.proto)}',
    },
    for (final s in servers) s.id: s.name,
  };
  // the names of what the person has added are private, without a hub these are the servers
  for (final (i, o) in model.own.indexed) {
    names['${o.id}/${o.proto}'] = names[o.id] = 'own connection ${i + 1}';
  }
  names.forEach((id, name) => events = events.replaceAll(id, name));
  final now = DateTime.now();
  return [
    'VPN Hub ${model.device['version']}, ${Platform.operatingSystem}, ${model.device['os']}',
    '$now, UTC${now.timeZoneOffset.isNegative ? '-' : '+'}${now.timeZoneOffset.abs().toString().substring(0, 4)}',
    'VPN: ${status.state}, ${status.health}, ${status.entry.isEmpty ? '' : '${names[status.entry]}${status.entryDown ? ' (no answer)' : ''} → '}${names[status.connection] ?? 'no connection'}, error: ${status.error}${status.beside.isEmpty ? '' : ', another VPN: ${status.beside}'}${status.listed ? ', only permitted sites open' : ''}${status.picking ? ', looking for other settings' : ''}${status.picked.isEmpty ? '' : ', settings found for this network: ${status.picked}'}',
    model.hubs.isEmpty
        ? 'Without a hub'
        : 'Hub answers: ${hubAnswers ?? 'unknown'}, profile of ${profile?.fetchedAt}, revoked: ${profile?.revoked}, hubs: ${model.hubs.length}',
    'Server: ${names[hub?.server] ?? model.server(hub, hub?.server ?? '')?.name ?? 'automatic'}, through: ${_first(names, hub)}, chosen protocols: ${hub?.protocols.length ?? 0}, turned off: ${hub?.protocolSkipped.values.fold<int>(0, (n, off) => n + off.length) ?? 0}',
    'Sites: ${model.onlySites ? 'only ${model.vpnSites.length} in the VPN' : '${model.sites.length} past the VPN'}, '
        'lists: ${model.lists.join(' ')}, taken back: ${model.inside.length}, list of the hub: ${hub?.hubSites}',
    'Apps: ${model.onlyApps ? 'only ${model.vpnApps.length} in the VPN' : '${model.apps.length} past the VPN'}'
        '${onAndroid ? ', Russian ones past it: ${model.russianAppsPast}, taken back: ${model.appsInside.length}' : ''}',
    'DNS: ${model.dns.isEmpty ? 'default' : 'own'}, home network: ${model.lan}, starts with the computer: ${model.autoStart}, '
        'no internet without the VPN: ${model.lock}${status.lock.isEmpty ? '' : ', now ${status.lock}'}',
    // which sites were closed or allowed is private
    'Ads: ${model.noAds}, closed ${status.closed('ads')} times. Fraud: ${model.fraud}, closed ${status.closed('fraud')} times. '
        'Lists of the hub: ${[for (final MapEntry(:key, :value) in (profile?.lists ?? const {}).entries) '$key ${value.count} of ${value.at}'].join(', ')}, '
        'allowed: ${model.allowed.length}',
    'Counting: ${model.usage}, chosen for services: ${[for (final n in Need.values) '${model.needs.values.where((v) => v == n).length} ${n.id}'].join(', ')}',
    if (model.own.isNotEmpty)
      'Own connections: ${model.own.length}, on: ${model.own.where((o) => o.on).length}, '
          'for the whole internet: ${model.own.where((o) => o.whole).length}, silent: ${model.own.where(model.ownSilent).length}, '
          'subscriptions: ${model.subs.length}',
    for (final w in model.ways) // what the person visits is private, a ready set is not
      'Own way: ${w.set.isNotEmpty
              ? w.set
              : w.app.isNotEmpty
              ? 'an app'
              : '${w.sites.length} sites'} → '
          '${names[w.server] ?? 'a server that is gone'}, ${w.proto.isEmpty ? 'automatic' : protocolName(w.proto)}, '
          '${switch (model.wayState(w)) {
            WayState.fine => 'fine',
            WayState.usual => 'silent, goes the usual way',
            WayState.closed => 'silent, closed',
          }}',
    'Tuning: packet ${model.tuning.mtu}, browser ${model.tuning.browser}, speed ${model.tuning.down}/${model.tuning.up}, finds others by itself: ${model.tuning.pick}, '
        'proxy: ${model.proxy.on}${status.proxyBusy ? ', its port is busy' : ''}, '
        'guests: ${model.guests.on}${status.guests == null ? '' : ', ${status.guests!.state}'}',
    for (final s in servers) ...[
      '',
      '${names[s.id]}: ${s.state}${s.reason == null ? '' : ', ${s.reason}'}',
      for (final c in s.connections)
        '  ${protocolName(c.proto)}: ${c.state}${c.reason == null ? '' : ', ${c.reason}'}'
            '${switch (checks['${s.id}/${c.proto}']) {
              null => '',
              {'ms': final Object ms} => ', works, $ms ms',
              final failed => ', does not work: ${failed['error']}',
            }}',
    ],
    '',
    'Events:',
    events,
    '',
  ].join('\n');
}
