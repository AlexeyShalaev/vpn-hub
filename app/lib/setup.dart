import 'dart:async';
import 'dart:math';

import 'package:flutter/services.dart';

import 'api.dart';
import 'i18n.dart';
import 'model.dart';
import 'native.dart';

/// The core of an iPhone has no such part, and a remote is no keyboard.
bool get canSetup => !onIPhone && !onTv;

/// The core gives every text in both languages.
String _words(Object? both) => both is Map ? '${both[language] ?? ''}' : '';
List<Map<String, dynamic>> _maps(Object? list) => list is List ? list.whereType<Map<String, dynamic>>().toList() : [];

/// One line of the check, see core/setup/look.go. [level] is ok, fix, ask or stop.
class Finding {
  Finding(Map<String, dynamic> j) : id = j['id'], level = j['level'], _title = j['title'], _text = j['text'];
  final String id, level;
  final Object? _title, _text;
  String get title => _words(_title);
  String get text => _words(_text);
}

/// One line of the installation, see core/setup/state.go. [state] is wait, run, ok or fail.
class SetupStep {
  SetupStep(Map<String, dynamic> j) : id = j['id'], state = j['state'], _title = j['title'], _text = j['text'];
  final String id, state;
  final Object? _title, _text;
  String get title => _words(_title);
  String get text => _words(_text);
}

/// Why something did not work, and what the person does about it.
class SetupTrouble {
  SetupTrouble(Map<String, dynamic> j)
    : id = j['id'],
      said = j['said'] ?? '',
      _title = j['title'],
      _text = j['text'],
      _steps = _maps(j['steps']);
  final String id, said;
  final Object? _title, _text;
  final List<Object?> _steps;
  String get title => _words(_title);
  String get text => _words(_text);
  List<String> get steps => _steps.map(_words).toList();
}

/// A company that rents out servers, see core/setup/hosters.go.
class Hoster {
  Hoster(Map<String, dynamic> j)
    : name = j['name'],
      url = j['url'],
      countries = (j['countries'] as List).cast<String>(),
      payments = (j['payments'] as List).cast<String>();
  final String name, url;
  final List<String> countries, payments;
}

class Hosters {
  Hosters(Map<String, dynamic> j)
    : all = _maps(j['hosters']).map(Hoster.new).toList(),
      _countries = j['countries'] as Map<String, dynamic>,
      _payments = {for (final one in _maps(j['payments'])) one['id'] as String: one['title']};
  final List<Hoster> all;
  final Map<String, dynamic> _countries;
  final Map<String, Object?> _payments;

  static Future<Hosters> load() async => Hosters(await Native.setup({'do': 'hosters'}));

  /// The names by the codes, first those with the most companies.
  Map<String, String> get countries {
    final amount = <String, int>{};
    for (final code in all.expand((one) => one.countries)) {
      amount[code] = (amount[code] ?? 0) + 1;
    }
    final codes = amount.keys.toList()..sort((a, b) => amount[b]!.compareTo(amount[a]!));
    return {for (final code in codes) code: _words(_countries[code])};
  }

  /// How the company is paid, in words.
  String paid(Hoster one) => [
    for (final MapEntry(:key, :value) in _payments.entries)
      if (one.payments.contains(key)) _words(value),
  ].join(', ');

  List<Hoster> find(String country, Set<String> payments) => [
    for (final one in all)
      if (one.countries.contains(country) && (payments.isEmpty || one.payments.any(payments.contains))) one,
  ];
}

/// "root@203.0.113.7:2222" is a whole access.
({String user, String host, int port}) parseServer(String typed) {
  var host = typed.trim().replaceFirst(RegExp('^ssh(://| )'), '').trim(), user = '', port = 0;
  if (host.lastIndexOf('@') case final at when at >= 0) {
    user = host.substring(0, at);
    host = host.substring(at + 1);
  }
  final parts = RegExp(r'^(?:\[([^\]]+)\]|([^:]+)):(\d{1,5})/?$').firstMatch(host);
  if (parts != null) {
    host = parts[1] ?? parts[2]!;
    port = int.parse(parts[3]!);
  }
  return (user: user, host: host.replaceAll('/', ''), port: port);
}

/// For a server that wants a new password at once: nobody has to think of one.
String strongPassword() {
  const letters = 'abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'; // none that look alike
  final random = Random.secure();
  while (true) {
    final made = [for (var i = 0; i < 18; i++) letters[random.nextInt(letters.length)]].join();
    if (['[a-z]', '[A-Z]', '[0-9]'].every((kind) => made.contains(RegExp(kind)))) return made;
  }
}

enum SetupStage { access, renew, found, login, works, help, done }

/// Puts a hub on a server of the person, see core/setup/do.go. The work goes on there by itself, so this lives longer than
/// its screen. The passwords stay in the memory.
class Setup {
  Setup(this._model);
  final AppModel _model;

  var stage = SetupStage.access;
  bool busy = false;
  SetupTrouble? trouble;

  /// Something that has no words of the core.
  String? wrong;

  // what the letter of the hosting company tells
  String host = '', user = '', password = '', key = '', keyName = '';
  int port = 0;
  String _fingerprint = '';

  // what the check has found
  var findings = <Finding>[];
  final agreed = <String>{};
  bool ready = false;
  String country = '', hubThere = '';

  // what the person wants
  String phone = '', panelPassword = '', domain = '';

  var steps = <SetupStep>[];
  String log = '', url = '', recoveryKey = '';
  bool lost = false; // the server does not answer now, the work goes on
  Hub? hub; // this device is connected to it
  Timer? _timer;
  int _run = 0;

  /// There is something to come back to.
  bool get ongoing => stage == SetupStage.works || stage == SetupStage.help || stage == SetupStage.done;

  Map<String, Object> get _access => {
    'host': host, 'port': port, 'user': user, 'fingerprint': _fingerprint, //
    if (key.isEmpty) 'password': password else ...{'key': key, 'passphrase': password},
  };

  void _changed() => _model.setupChanged();

  void go(SetupStage to) {
    stage = to;
    trouble = null;
    wrong = null;
    _changed();
  }

  /// Fills in what the letter tells. False when it tells nothing.
  Future<bool> letter(String text) async {
    final said = await Native.setup({'do': 'letter', 'text': text});
    String told(String name) => said[name] is String ? said[name] as String : '';
    if (told('host').isEmpty && told('password').isEmpty) return false;
    if (told('host').isNotEmpty) host = told('host');
    if (told('user').isNotEmpty) user = told('user');
    if (told('password').isNotEmpty) password = told('password');
    if (said['port'] case final int given when given > 0) port = given;
    _changed();
    return true;
  }

  /// Null when it has not worked, and [trouble] or [wrong] says why.
  Future<Map<String, dynamic>?> _ask(Map<String, Object> what) async {
    final run = _run;
    try {
      final said = await Native.setup(what);
      if (run != _run) return null;
      if (said['trouble'] case final Map<String, dynamic> told when what['do'] != 'state') {
        trouble = SetupTrouble(told);
        return null;
      }
      return said;
    } on PlatformException {
      if (run == _run) wrong = tr('Не получилось. Попробуйте ещё раз.', 'It did not work. Try again.');
      return null;
    }
  }

  Future<void> _while(Future<void> Function() work) async {
    if (busy) return;
    busy = true;
    trouble = null;
    wrong = null;
    _changed();
    try {
      await work();
    } finally {
      busy = false;
      _changed();
    }
  }

  void _found(Map<String, dynamic> look) {
    _fingerprint = look['fingerprint'] as String? ?? '';
    findings = _maps(look['findings']).map(Finding.new).toList();
    agreed.removeWhere((id) => !findings.any((one) => one.id == id));
    ready = look['ready'] == true;
    country = _words(look['country']);
    hubThere = look['hub'] as String? ?? '';
  }

  /// Looks at the server and changes nothing there.
  Future<void> check() => _while(_check);

  Future<void> _check() async {
    _fingerprint = '';
    final look = await _ask({'do': 'look', 'access': _access});
    if (look == null) {
      if (trouble?.id == 'password_expired') {
        stage = SetupStage.renew;
        trouble = null;
      } else {
        stage = SetupStage.access;
      }
      return;
    }
    _found(look);
    stage = SetupStage.found;
    if (hubThere.isNotEmpty) return;
    // this app may have been closed while the server was at work
    final state = await _ask({'do': 'state', 'access': _access});
    if (state?['running'] == true) _follow(state!);
  }

  Future<void> renew(String fresh) => _while(() async {
    if (await _ask({'do': 'renew', 'access': _access, 'fresh': fresh}) == null) return;
    password = fresh;
    await _check();
  });

  Future<void> start() => _while(() async {
    final look = await _ask({
      'do': 'start', 'access': _access, //
      'wish': {
        'phone': phone, 'password': panelPassword, 'domain': domain, //
        'language': language, 'agreed': agreed.toList(),
      },
    });
    if (look == null) {
      // the words are about what the person has typed, or about the way to the server
      if (stage == SetupStage.help && !_typed.contains(trouble?.id)) return;
      stage = SetupStage.login;
      return;
    }
    _found(look);
    if (look['started'] != true) {
      stage = SetupStage.found; // something has changed there meanwhile
      return;
    }
    steps = [];
    log = '';
    _follow(const {});
  });

  static const _typed = {'phone', 'password', 'domain', 'enter'};

  /// Goes on after the person has done something about [trouble].
  Future<void> again() async {
    if (_typed.contains(trouble?.id)) {
      stage = SetupStage.login;
      return _changed();
    }
    return phone.isEmpty ? check() : start(); // after a new start of the app nobody knows the phone number
  }

  void _follow(Map<String, dynamic> state) {
    stage = SetupStage.works;
    lost = false;
    _read(state);
    _timer?.cancel();
    _timer = Timer(const Duration(seconds: 3), _look);
  }

  void _read(Map<String, dynamic> state) {
    if (state['steps'] case final List<dynamic> told) steps = _maps(told).map(SetupStep.new).toList();
    if (state['log'] case final String told when told.isNotEmpty) log = told;
  }

  Future<void> _look() async {
    final run = _run, state = await _ask({'do': 'state', 'access': _access});
    if (run != _run) return;
    wrong = null;
    final told = state?['trouble'];
    if (state == null || told != null && state['steps'] == null && (told as Map)['id'] != 'nothing') {
      lost = true; // it is the way there, the work does not need it
    } else {
      lost = false;
      _read(state);
      if (state['done'] == true) return _done(state);
      if (state['running'] != true) {
        trouble = told == null ? null : SetupTrouble(told as Map<String, dynamic>);
        stage = SetupStage.help;
        return _changed();
      }
    }
    _changed();
    _timer = Timer(const Duration(seconds: 3), _look);
  }

  Future<void> _done(Map<String, dynamic> state) async {
    url = state['url'] as String? ?? '';
    recoveryKey = state['key'] as String? ?? '';
    final run = _run;
    if (phone.isNotEmpty) {
      try {
        final found = await Api.login(url, phone, panelPassword, _model.device);
        await _model.add(found, keepSites: true);
        if (run == _run) hub = found;
      } on ApiError {
        // the screen offers to connect by hand
      }
    }
    if (run != _run) return;
    unawaited(Native.setup({'do': 'close'}).catchError((_) => const <String, dynamic>{}));
    password = key = panelPassword = '';
    stage = SetupStage.done;
    _changed();
  }

  /// Forgets everything. What has been started on the server goes on.
  void close() {
    _run++;
    _timer?.cancel();
    unawaited(Native.setup({'do': 'close'}).catchError((_) => const <String, dynamic>{}));
    _model.forgetSetup();
  }
}
