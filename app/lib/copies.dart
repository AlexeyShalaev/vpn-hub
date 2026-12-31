import 'dart:async';

import 'package:flutter/services.dart';

import 'api.dart';
import 'home_hub.dart';
import 'i18n.dart';
import 'model.dart';
import 'native.dart';
import 'setup.dart';

/// A hub on a server whose copies this computer keeps.
class KeptHub {
  KeptHub(Map<String, dynamic> j)
    : at = switch (j['at']) {
        final int at when at > 0 => DateTime.fromMillisecondsSinceEpoch(at * 1000),
        _ => null,
      },
      trouble = switch (j['trouble']) {
        final Map<String, dynamic> one => SetupTrouble(one),
        _ => null,
      };
  final DateTime? at; // of the last copy
  final SetupTrouble? trouble;
}

/// [hub] is the address it is from, as the name of the folder.
typedef CopyFile = ({String path, String hub, DateTime at});

/// Copies of hubs on this computer, and moves of a hub to it and back, see core/athome/do.go. Putting a hub on a new server
/// is a [Setup].
class Moves {
  Moves(this._model);
  final AppModel _model;

  var kept = <String, KeptHub>{}; // by the id of the hub in this app
  var files = <CopyFile>[]; // the newest first
  String folder = '';

  /// How far a move to this computer is, or back to the server.
  var steps = <SetupStep>[];
  bool running = false;

  Future<void> list() async {
    final Map<String, dynamic> said;
    try {
      said = await Native.home({'do': 'copies'});
    } on PlatformException {
      return; // the helper of the window has just ended
    }
    folder = said['folder'] as String? ?? '';
    kept = {
      for (final MapEntry(:key, :value) in (said['hubs'] as Map? ?? const {}).entries)
        '$key': KeptHub(value as Map<String, dynamic>),
    };
    files = [
      for (final one in (said['files'] as List? ?? const []).cast<Map<String, dynamic>>())
        (
          path: one['path'] as String,
          hub: one['hub'] as String,
          at: DateTime.fromMillisecondsSinceEpoch((one['at'] as int) * 1000),
        ),
    ];
    _model.setupChanged();
  }

  static Map<String, String> _remote(Hub hub) => {'id': hub.id, 'name': hub.name, 'url': hub.url, 'token': hub.token};

  /// A copy every day from now on, the first one at once. Only an administrator may, so the hub wants to know the password.
  Future<void> allow(Hub hub, String password) => _of(hub, 'allow', {'password': password});

  /// The copies that are here stay.
  Future<void> forbid(Hub hub) => _of(hub, 'forbid');
  Future<void> take(Hub hub) => _of(hub, 'take');

  Future<void> _of(Hub hub, String what, [Map<String, Object> more = const {}]) async {
    try {
      await _model.home.carry({'do': what, 'hub': _remote(hub), 'language': language, ...more});
    } finally {
      await list();
    }
  }

  /// Whether [key] opens the copy, and what a server calls it.
  Future<String> open(String copy, String key) async =>
      (await _model.home.carry({'do': 'opens', 'copy': copy, 'key': key}))['sent'] as String? ?? '';

  /// Brings a hub to this computer, from its server or from a copy. It is done when this is.
  Future<void> here({Hub? hub, String password = '', String copy = '', required String key, bool sure = false}) =>
      _whole({
        'do': 'here', 'key': key, 'name': _model.device['name'] ?? '', 'sure': sure, //
        if (hub != null) ...{'hub': _remote(hub), 'password': password} else 'copy': copy,
      });

  /// Returns the hub of this computer to the server that it came from.
  Future<void> back(String password) async {
    final own = _model.home.hub;
    if (own == null) {
      throw ApiError(tr('Сначала подключите этот компьютер к хабу', 'Connect this computer to the hub first'));
    }
    await _whole({'do': 'back', 'hub': _remote(own), 'password': password});
  }

  Future<void> _whole(Map<String, Object> what) async {
    if (running) return;
    running = true;
    steps = [];
    try {
      await _model.home.carry({...what, 'language': language});
      while (true) {
        final said = await _model.home.carry({'do': 'moving'}, whole: true);
        steps = [for (final one in (said['steps'] as List? ?? const []).cast<Map<String, dynamic>>()) SetupStep(one)];
        _model.setupChanged();
        if (said['running'] == true) {
          await Future<void>.delayed(const Duration(seconds: 1));
          continue;
        }
        if (said['trouble'] case final Map<String, dynamic> told) throw Troubled(SetupTrouble(told));
        break;
      }
    } finally {
      running = false;
      await _model.home.look(); // it leads this computer to the new place
      _model.setupChanged();
    }
    if (_model.home.ready) {
      if (_model.home.hub == null) await adopt(_model.home.url);
      unawaited(_model.home.list().catchError((_) {}));
    }
    unawaited(list());
  }

  /// A hub from a copy may know one of the connections that this device has. Null when it does not.
  Future<Hub?> adopt(String url) async {
    for (final hub in [..._model.hubs]) {
      if (!await Api.knows(hub, url)) continue;
      await _model.home.lead(hub, url);
      return hub;
    }
    return null;
  }

  /// Calls off a move, also one that was cut off. [access] is of the server where the hub may be at work already. Nobody asks
  /// there when the person is [sure] that it is not.
  Future<void> stay({Map<String, Object>? access, bool sure = false}) async {
    final place = _model.home.place, from = _model.hubs.where((h) => h.url == place?.from).firstOrNull;
    final hub = place?.back == true ? _model.home.hub : from;
    await _model.home.carry({
      'do': 'stay', 'language': language, //
      'hub': ?(hub == null ? null : _remote(hub)),
      'access': ?access,
      if (sure) 'sure': true,
    });
    await _model.home.look();
  }
}
