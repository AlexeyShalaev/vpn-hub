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
  Finding(Map<String, dynamic> j)
    : id = j['id'],
      level = j['level'],
      agree = j['agree'] ?? '',
      _title = j['title'],
      _text = j['text'];
  final String id, level;

  /// Goes back with the wish when the person says yes. It names the very program, so it holds for no other one.
  final String agree;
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

/// The server and the network are nobody's business, also not in a text for an AI.
String withoutAddresses(String text, List<String> known) {
  for (final one in known) {
    if (one.isNotEmpty) text = text.replaceAll(one, '<server>');
  }
  return text.replaceAll(RegExp(r'\b\d{1,3}(\.\d{1,3}){3}\b'), '<server>');
}

/// The person has gone elsewhere, nobody waits for this answer any more.
class _Left implements Exception {}

/// What is put on the server: a new hub, only a VPN for the hub on this computer, that hub itself, or one from a copy.
enum Purpose { hub, vpn, move, copy }

enum SetupStage { access, renew, found, login, works, help, done }

/// Puts a hub on a server of the person, see core/setup/do.go. The work goes on there by itself, so this lives longer than
/// its screen. The passwords stay in the memory.
class Setup {
  Setup(this._model);
  final AppModel _model;

  Purpose purpose = Purpose.hub;

  /// The hub is on this computer, and the server gets only a VPN. Then the last steps are done here and not there.
  bool get home => purpose == Purpose.vpn;

  /// The hub is there already with everything in it, and only its place is new.
  bool get moving => purpose == Purpose.move || purpose == Purpose.copy;

  /// The file of a copy, the key that opens it and what a server calls it, see [Purpose.copy].
  Map<String, String> copy = const {};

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

  Map<String, Object> get access => {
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

  static const _atHome = {'add', 'added', 'away', 'gone'};

  /// Null when it has not worked, and [trouble] or [wrong] says why.
  Future<Map<String, dynamic>?> _ask(Map<String, Object> what) async {
    final run = _run;
    Map<String, dynamic>? said;
    try {
      said = await (_atHome.contains(what['do']) ? Native.home(what) : Native.setup(what));
    } on PlatformException {
      if (run == _run) wrong = tr('Не получилось. Попробуйте ещё раз.', 'It did not work. Try again.');
    }
    if (run != _run) throw _Left();
    if (said?['trouble'] case final Map<String, dynamic> told when what['do'] != 'state' && what['do'] != 'added') {
      trouble = SetupTrouble(told);
      // a new password must go to the server that has asked for it
      if (told['fingerprint'] case final String shown) _fingerprint = shown;
      return null;
    }
    return said;
  }

  Future<void> _while(Future<void> Function() work) async {
    if (busy) return;
    final run = _run;
    busy = true;
    trouble = null;
    wrong = null;
    _changed();
    try {
      await work();
    } on _Left {
      return;
    } finally {
      if (run == _run) {
        busy = false;
        _changed();
      }
    }
  }

  void _found(Map<String, dynamic> look) {
    _fingerprint = look['fingerprint'] as String? ?? '';
    findings = _maps(look['findings']).map(Finding.new).toList();
    agreed.removeWhere((said) => !findings.any((one) => one.agree == said));
    ready = look['ready'] == true;
    country = _words(look['country']);
    hubThere = look['hub'] as String? ?? '';
  }

  /// Looks at the server and changes nothing there. [anew] is after the person has typed the access: it may be another
  /// server now.
  Future<void> check({bool anew = false}) => _while(() async {
    if (anew) {
      _fingerprint = '';
      agreed.clear();
    }
    await _check();
  });

  Future<void> _check() async {
    final look = await _ask({'do': 'look', 'access': access, if (home) 'home': true});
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
    final ours = !moving || _sent.isNotEmpty && look['sent'] == _sent;
    if (purpose == Purpose.move && hubThere.isNotEmpty && ours) {
      url = hubThere; // the app was closed right before the end
      return _done(look);
    }
    stage = SetupStage.found;
    if (look['begun'] == true && ours) await _look(); // this app may have been closed while the server was at work
  }

  /// What was sent to this server. Something else there is of a move that was called off, and has not what came later.
  String get _sent {
    if (purpose == Purpose.copy) return copy['sent'] ?? '';
    final place = _model.home.place;
    return place != null && place.host.toLowerCase() == host.toLowerCase() ? place.sent : '';
  }

  Future<void> renew(String fresh) => _while(() async {
    if (await _ask({'do': 'renew', 'access': access, 'fresh': fresh}) == null) {
      if (trouble?.id == 'password_unsure') {
        password = fresh;
        stage = SetupStage.access;
      }
      return;
    }
    password = fresh;
    await _check();
  });

  Future<void> start() => home ? _add() : _while(_start);

  Future<void> _add() => _while(() async {
    final wish = {'language': language, 'agreed': agreed.toList()};
    if (await _ask({'do': 'add', 'access': access, 'wish': wish}) == null) return;
    steps = [];
    log = '';
    _follow();
  });

  Future<void> _start() async {
    final look = await _ask({
      'do': moving ? 'away' : 'start', 'access': access, ...copy, //
      'wish': {
        'phone': phone, 'password': panelPassword, 'domain': domain, //
        'language': language, 'agreed': agreed.toList(),
      },
    });
    if (purpose == Purpose.move) await _model.home.look(); // the hub here is off now, or it is not
    if (look == null) {
      if (trouble?.id == 'running') {
        // somebody else has started it, with another login of the panel
        final told = trouble;
        trouble = null;
        phone = panelPassword = '';
        await _check();
        if (stage == SetupStage.found) trouble = told; // it is not what was to be put there
        return;
      }
      if (trouble?.id == 'login') {
        // the hub on this computer has never asked for one
        trouble = null;
        stage = SetupStage.login;
        return;
      }
      if (moving && !_typed.contains(trouble?.id)) return;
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
    _follow();
  }

  static const _typed = {'phone', 'password', 'domain', 'enter'};

  /// The way to the server is not what it was.
  static const _way = {'stranger', 'wrong_password', 'wrong_key', 'only_key', 'no_root', 'password_expired'};

  /// Goes on after the person has done something about [trouble].
  Future<void> again() async {
    final id = trouble?.id;
    if (_typed.contains(id)) return go(SetupStage.login);
    if (_way.contains(id)) return leave();
    if (const {'changed', 'other', 'leaving'}.contains(id)) return check(); // something else is on the server now
    if (home) return start();
    if (id == 'port_panel') return _while(_look); // the server has done everything
    // the certificate is all that is missing, or after a new start of the app nobody knows the login of the panel
    if (id == 'port80' || id == 'https' || phone.isEmpty) {
      return _while(() async {
        if (await _ask({'do': 'again', 'access': access}) != null) return _follow();
        if (trouble?.id == 'nothing') await _check();
      });
    }
    return start();
  }

  /// Back to the access. What has been started on the server goes on, and the check finds it again.
  void leave() {
    _run++;
    _timer?.cancel();
    busy = lost = false;
    go(SetupStage.access);
  }

  void _follow() {
    stage = SetupStage.works;
    lost = false;
    _later();
  }

  void _later() {
    _timer?.cancel();
    final run = _run;
    _timer = Timer(const Duration(seconds: 3), () async {
      try {
        await _look();
      } on _Left {
        return;
      }
      if (run == _run) _changed();
    });
  }

  void _read(Map<String, dynamic> state) {
    if (state['steps'] case final List<dynamic> told) steps = _maps(told).map(SetupStep.new).toList();
    if (state['log'] case final String told when told.isNotEmpty) log = told;
    if (state['url'] case final String told) url = told;
  }

  /// Asks how far the server is, and asks again while it works.
  Future<void> _look() async {
    final state = await _ask(home ? {'do': 'added'} : {'do': 'state', 'access': access});
    wrong = null;
    final told = switch (state?['trouble']) {
      final Map<String, dynamic> one => SetupTrouble(one),
      _ => null,
    };
    final nothing = told?.id == 'nothing';
    if (nothing && stage == SetupStage.found) return;
    if (state == null || !home && state['steps'] == null && !nothing && !_way.contains(told?.id)) {
      stage = SetupStage.works;
      lost = true; // it is the way there, the work does not need it
      return _later();
    }
    lost = false;
    _read(state);
    if (state['done'] == true) return _done(state);
    if (state['running'] == true) {
      stage = SetupStage.works;
      return _later();
    }
    trouble = told;
    if (told == null) {
      wrong = tr(
        'Приложение закрылось, и установка прервалась. Продолжите её отсюда.',
        'The app was closed, and that has interrupted the installation. Go on with it from here.',
      );
    }
    stage = SetupStage.help;
  }

  Future<void> _done(Map<String, dynamic> state) async {
    recoveryKey = state['key'] as String? ?? '';
    final run = _run;
    if (home) {
      try {
        final own = await _model.home.join();
        if (run == _run) hub = own;
      } on ApiError {
        // the same
      }
    } else if (purpose == Purpose.move) {
      if (await _ask({'do': 'gone', 'url': url, 'sent': state['sent'] as String? ?? ''}) == null) {
        stage = SetupStage.help;
        return;
      }
      await _model.home.look();
      hub = _model.hubs.where((h) => h.url == url).firstOrNull;
    } else if (purpose == Purpose.copy) {
      hub = await _model.moves.adopt(url);
    } else if (phone.isNotEmpty) {
      try {
        final found = await Api.login(url, phone, panelPassword, _model.device);
        await _model.add(found, keepSites: true);
        if (run == _run) hub = found;
        // The last screen tells of it.
        if (onComputer) unawaited(_model.moves.allow(found, panelPassword).catchError((_) {}));
      } on ApiError {
        // the screen offers to connect by hand
      }
    }
    if (run != _run) throw _Left();
    unawaited(Native.setup({'do': 'close'}).catchError((_) => const <String, dynamic>{}));
    password = key = panelPassword = '';
    stage = SetupStage.done;
  }

  /// Forgets everything. What has been started on the server goes on.
  void close() {
    _run++;
    _timer?.cancel();
    unawaited(Native.setup({'do': 'close'}).catchError((_) => const <String, dynamic>{}));
    _model.forgetSetup();
  }
}
