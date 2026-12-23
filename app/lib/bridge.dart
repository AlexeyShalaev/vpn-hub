import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';

/// Talks to the VPN service of a computer through the helper next to this program, one JSON object per line
/// (core/desktop/bridge.go).
class Bridge {
  Process? _helper;
  Future<Process>? _starting;
  int _last = 0;
  final _waiting = <int, Completer<Object?>>{};

  static String get _path {
    final folder = File(Platform.resolvedExecutable).parent.path;
    return Platform.isWindows ? '$folder\\vpnhub-service.exe' : '$folder/vpnhub-service';
  }

  Future<Object?> call(String method, Object? args) async {
    final Process helper;
    try {
      helper = _helper ?? await (_starting ??= _start());
    } on ProcessException catch (e) {
      _starting = null;
      throw PlatformException(code: 'no helper', message: e.message);
    }
    final id = ++_last, answer = _waiting[id] = Completer<Object?>();
    helper.stdin.writeln(jsonEncode({'id': id, 'method': method, 'args': args}));
    return answer.future;
  }

  Future<Process> _start() async {
    final helper = await Process.start(_path, ['bridge']);
    helper.stdin.encoding = utf8;
    unawaited(helper.stdin.done.catchError((_) {})); // the end of the helper is noticed below
    unawaited(helper.stderr.drain<void>());
    helper.stdout.transform(utf8.decoder).transform(const LineSplitter()).listen(_answered, onDone: _ended);
    _starting = null;
    return _helper = helper;
  }

  void _answered(String line) {
    final j = jsonDecode(line) as Map<String, dynamic>;
    final waiting = _waiting.remove(j['id']);
    final error = j['error'];
    error == null
        ? waiting?.complete(j['result'])
        : waiting?.completeError(PlatformException(code: 'failed', message: '$error'));
  }

  void _ended() {
    _helper = null;
    final left = [..._waiting.values];
    _waiting.clear();
    for (final one in left) {
      one.completeError(PlatformException(code: 'helper ended'));
    }
  }
}
