import 'dart:async';

import 'package:flutter/services.dart';

import 'api.dart';
import 'i18n.dart';
import 'model.dart';
import 'native.dart';
import 'setup.dart';

/// A server of the hub on this computer.
class HomeServer {
  HomeServer(Map<String, dynamic> j)
    : id = j['id'],
      name = j['name'],
      silent = j['status'] == 'offline',
      protocols = [
        for (final one in j['protocols'] as List? ?? const [])
          if (one['installed'] == true) one['proto'] as String,
      ];
  final String id, name;
  final bool silent;
  final List<String> protocols; // their ids
}

/// A key that somebody has got. [way] is the name of the protocol, as the hub calls it.
typedef HomeKey = ({String server, String serverName, String type, String way, bool old});

class HomeDevice {
  HomeDevice(Map<String, dynamic> j)
    : id = j['id'],
      name = j['name'],
      platform = j['platform'] ?? '',
      app = j['app'] != null,
      online = j['via'] != null,
      keys = [
        for (final one in j['configs'] as List? ?? const [])
          if (one['proto'] != null && one['status'] != 'revoked')
            (
              server: one['serverId'] as String,
              serverName: one['serverName'] as String? ?? '',
              type: one['type'] as String,
              way: one['proto'] as String,
              old: one['outdated'] == true,
            ),
      ];
  final String id, name, platform;
  final bool app; // it takes its keys by itself, as this computer does
  final bool online;
  final List<HomeKey> keys;
}

/// The hub that lives on this computer and that only this computer sees, see core/athome. The helper of the app looks after
/// it, or "vpnhub home run" in a terminal does; here is only what the person sees.
class HomeHub {
  HomeHub(this._model);
  final AppModel _model;

  /// none, loading, starting, ready, trouble or off, and how far it is, see State in core/athome/home.go.
  String stage = 'none', step = '', version = '', newer = '';
  int percent = 0;
  SetupTrouble? trouble;
  String _url = '';

  var servers = <HomeServer>[];
  var devices = <HomeDevice>[];
  bool listed = false; // the two are known

  /// The person has asked for a start, and nobody has begun with it yet. So many more times it is looked for.
  int _asked = 0;

  bool get there => stage != 'none' || _asked > 0;
  bool get ready => stage == 'ready' && _asked == 0;
  bool get starting => stage == 'loading' || stage == 'starting' || _asked > 0;

  /// In seconds, 0 for never.
  int get pause => starting
      ? 1
      : !there
      ? 0
      : stage == 'off'
      ? 5
      : 30;

  /// This device is connected to it.
  Hub? get hub => _model.hubs.where((h) => h.atHome).firstOrNull;

  Future<void> look() async {
    try {
      final said = await Native.home({'do': 'state'});
      _read(said);
    } catch (_) {
      return; // the helper of the window has just ended
    }
    if (stage != 'ready') return;
    // another program may have taken the port, then the hub has got a new one
    if (hub case final own? when own.url != _url && _url.isNotEmpty) {
      await _model.change(() => own.moveTo(_url), reconnect: false);
    }
  }

  void _read(Map<String, dynamic> said) {
    final before = (stage, step, percent, newer, version, trouble?.id, _asked);
    stage = said['stage'] as String? ?? 'none';
    step = said['step'] as String? ?? '';
    percent = said['percent'] as int? ?? 0;
    version = said['version'] as String? ?? '';
    newer = said['newer'] as String? ?? '';
    _url = said['url'] as String? ?? '';
    trouble = switch (said['trouble']) {
      final Map<String, dynamic> one => SetupTrouble(one),
      _ => null,
    };
    if (_asked > 0) _asked = stage == 'loading' || stage == 'starting' ? 0 : _asked - 1;
    if (before != (stage, step, percent, newer, version, trouble?.id, _asked)) _model.setupChanged();
  }

  Future<Map<String, dynamic>> _do(Map<String, Object?> what) async {
    final Map<String, dynamic> said;
    try {
      said = await Native.home(what);
    } on PlatformException {
      throw ApiError(tr('Не получилось. Попробуйте ещё раз.', 'It did not work. Try again.'));
    }
    if (said['trouble'] case final Map<String, dynamic> told) {
      final trouble = SetupTrouble(told);
      throw ApiError('${trouble.title}. ${trouble.text}');
    }
    return said;
  }

  /// "start" or "update".
  Future<void> run([String what = 'start']) async {
    await _do({'do': what});
    _asked = 12;
    _model.setupChanged();
    await look();
  }

  Future<void> stop() async {
    await _do({'do': 'stop'});
    for (var left = 30; left > 0 && stage != 'off'; left--) {
      await look();
      if (stage != 'off') await Future<void>.delayed(const Duration(seconds: 1));
    }
  }

  /// The hub with everything in it. The servers go on working.
  Future<void> remove() async {
    if (hub case final own?) await _model.remove(own);
    await _do({'do': 'remove'});
    servers = [];
    devices = [];
    listed = false;
    await look();
  }

  /// Opens a page of the panel in the browser of the person.
  Future<void> open([String page = '/']) async =>
      Native.openUrl((await _do({'do': 'open', 'to': page}))['url'] as String);

  Future<String> key() async => (await _do({'do': 'key'}))['key'] as String;

  /// A request to the hub in the name of its owner.
  Future<dynamic> ask(String method, String path, [Map<String, Object?>? body]) async {
    final said = await _do({'do': 'ask', 'method': method, 'path': path, 'language': language, 'body': ?body});
    final answer = said['body'];
    if (said['code'] as int < 400) return answer;
    throw ApiError(switch (answer) {
      {'message': final String text} when text.isNotEmpty => text,
      _ => tr('Хаб отказал. Попробуйте ещё раз.', 'The hub refused. Try again.'),
    });
  }

  Future<void> list() async {
    final [there, given] = await Future.wait([ask('GET', '/servers'), ask('GET', '/me/devices')]);
    servers = [
      for (final one in (there as List).cast<Map<String, dynamic>>())
        if (one['archivedAt'] == null) HomeServer(one),
    ];
    devices = [for (final one in (given as List).cast<Map<String, dynamic>>()) HomeDevice(one)];
    listed = true;
    _model.setupChanged();
  }

  /// Connects this computer to its own hub, or takes the new servers when it is connected already.
  Future<Hub> join() async {
    if (hub case final own?) {
      await _model.refresh(own);
      unawaited(list().catchError((_) {}));
      return own;
    }
    final device = _model.device, made = await ask('POST', '/client/pairings', {'name': device['name'] ?? ''});
    final own = await Api.pair((url: _url, code: made['code'] as String), device);
    own.name = tr('На этом компьютере', 'On this computer');
    await _model.add(own, keepSites: true);
    unawaited(list().catchError((_) {}));
    return own;
  }

  /// A device for somebody who is not at this computer. Gives its id.
  Future<String> addDevice(String name, String platform) async {
    final made = await ask('POST', '/me/devices', {'name': name, 'platform': platform});
    unawaited(list().catchError((_) {}));
    return made['id'] as String;
  }

  /// Its keys stop working.
  Future<void> removeDevice(String id) async {
    await ask('DELETE', '/me/devices/$id');
    await list();
  }

  /// The ways to connect that [server] has, with the vendor of each: the hub wants to know both.
  Future<Map<String, String>> ways(String server, String device) async {
    final all = (await ask('GET', '/me/available') as List).cast<Map<String, dynamic>>();
    final types = [...?all.where((one) => one['id'] == server).firstOrNull?['vpns'] as List?];
    final out = <String, String>{};
    for (final type in types.cast<String>()) {
      final said = await ask('POST', '/configs', {'serverId': server, 'vpn': type, 'deviceId': device, 'peek': true});
      for (final way in said['protos'] as List) {
        out[way as String] = type;
      }
    }
    return out;
  }

  /// The key itself. The first time the hub puts it on the server, that takes some seconds.
  Future<HomeKeyText> keyFor(String device, String server, String type, String way) async => HomeKeyText(
    await ask('POST', '/configs', {
      'serverId': server, 'vpn': type, 'deviceId': device, 'proto': way, 'bundle': false, //
    }) as Map<String, dynamic>,
  );
}

/// One key in all forms the hub knows, and the apps of others that take it.
class HomeKeyText {
  HomeKeyText(Map<String, dynamic> j)
    : forms = [
        for (final one in j['formats'] as List)
          (
            id: one['id'] as String,
            name: one['label'] as String,
            text: one['text'] as String,
            file: one['filename'] as String,
          ),
      ],
      apps = [
        for (final one in j['clients'] as List? ?? const [])
          (
            name: one['name'] as String,
            about: (one['note'] ?? one['store'] ?? '') as String,
            url: one['url'] as String,
          ),
      ];
  final List<({String id, String name, String text, String file})> forms;
  final List<({String name, String about, String url})> apps;
}
