import 'dart:convert';
import 'dart:io';

import 'package:file_selector_platform_interface/file_selector_platform_interface.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

import 'bridge.dart';
import 'i18n.dart';
import 'own.dart';
import 'ways.dart';
import 'tray.dart';

/// A name in a list of ads or fraud that somebody wanted to open.
typedef Closed = ({String site, bool fraud, int count, DateTime at});

/// Which way a person sends a whole service.
enum Need {
  vpn('vpn'),
  direct('direct'),
  auto('auto'); // past the VPN in the networks where it opens without it

  const Need(this.id);
  final String id;

  /// Null for what a newer app has: the service goes the usual way then.
  static Need? of(Object? id) => values.where((n) => n.id == id).firstOrNull;
}

/// What took the traffic in some days: a service of the catalogue, or a "site", a "program", "noname" and "rest". A
/// service of the kind "cdn" carries sites of everybody and must never be offered to go another way.
typedef Used = ({String id, String kind, String name, int vpn, int direct});

/// A service of the catalogue with all its names, or one site of the kind "site".
typedef Service = ({String id, String kind, String name, List<String> sites});

/// Whether something opens in this network without the VPN: "opens", "closed", "refuses" people from here, or "unsure".
typedef Past = ({String result, String why, DateTime at});

/// A computer has a service for the VPN, a phone has it inside the app.
bool onComputer = Platform.isWindows || Platform.isMacOS || Platform.isLinux;

/// Apps for an iPhone come only from Apple or from the owner of the hub, and iOS does not tell one app from another.
bool onIPhone = Platform.isIOS;

bool get onAndroid => !onComputer && !onIPhone;

/// Android on a television: a remote instead of a finger, and some screens of the system are missing. See [AppModel.load].
bool onTv = false;
bool get hasCamera => !onComputer && !onTv;

/// What this television does not have: 'vpn' (the settings of VPNs), 'files' (a choice of files) or 'browser'. Empty on a
/// phone, see MainActivity.kt.
Set<String> lacks = const {};

/// Everything that only the operating system can do. The other side is MainActivity.kt on Android, Bridge.swift on an
/// iPhone and core/desktop on a computer.
class Native {
  static const _channel = MethodChannel('vpnhub');
  static Future<Object?> Function(String method, Object? args) service = Bridge().call;

  static Future<T?> _call<T>(String method, [Object? args]) async =>
      onComputer ? await service(method, args) as T? : await _channel.invokeMethod<T>(method, args);

  /// [onOpen] and [onCity] come from the home screen of Android: a long press on the icon, a widget, the notification.
  /// [onDo] comes from a computer: the menu next to the clock, a button of a notification, the hotkey.
  static void listen({
    required void Function(String link) onLink,
    required void Function(String what) onDo,
    required void Function(String screen) onOpen,
    required Future<bool> Function(String hub, String city) onCity,
  }) {
    _channel.setMethodCallHandler((call) async {
      if (call.method == 'open') onOpen(call.arguments as String);
      if (call.method == 'city') return onCity(call.arguments['hub'] as String, call.arguments['city'] as String);
      if (call.method == 'link') onLink(call.arguments as String);
      if (call.method == 'do') onDo(call.arguments as String);
    });
  }

  /// The icon next to the clock of a computer. [look] is 'on', 'off' or 'trouble'. A window that was opened by the icon
  /// closes with a click elsewhere while it is at [home].
  static Future<void> tray({
    required String look,
    required String tip,
    required bool home,
    required List<MenuLine> menu,
  }) => _channel.invokeMethod('tray', {
    'look': look, 'tip': tip, 'home': home ? 'yes' : '', //
    'menu': [
      for (final line in menu) {'title': line.title, 'hint': line.hint, 'do': line.does, 'tick': line.tick},
    ],
  });

  /// A message next to the clock, unless the window is in front. A [brief] one does not stay in the list of messages.
  static Future<void> notify(
    String title,
    String text, {
    List<({String title, String does})> buttons = const [],
    bool brief = false,
  }) => _channel.invokeMethod('notify', {
    'title': title, 'text': text, 'brief': brief ? 'yes' : '', //
    'buttons': [
      for (final button in buttons) {'title': button.title, 'do': button.does},
    ],
  });

  /// Something on the widget of a Mac has changed.
  static Future<void> drawWidget() => _channel.invokeMethod('widget');

  /// Brings the window to the front.
  static Future<void> show() => _channel.invokeMethod('show');

  /// Takes the keys for this app in all programs and gives the former ones back, see [AppModel.hotkeyState].
  static Future<String> hotkey(String keys) async => await _channel.invokeMethod<String>('hotkey', keys) ?? 'yes';

  /// Whether somebody looks at the window: resumed when it is in front, inactive behind another one, or hidden.
  static Future<AppLifecycleState?> look() async => Platform.isWindows
      ? AppLifecycleState.values.byName((await _channel.invokeMethod<String>('look'))!)
      : WidgetsBinding.instance.lifecycleState;

  /// The link that opened the app. Windows and Linux pass it in the command line, see main().
  static String? startLink;
  static Future<String?> firstLink() async =>
      Platform.isWindows || Platform.isLinux ? startLink : await _channel.invokeMethod('link');

  /// The screen that the app was opened for: 'cities', 'direct', 'closed' or null.
  static Future<String?> firstScreen() async => onAndroid ? await _channel.invokeMethod('open') : null;

  /// Puts a widget on the home screen: 'small', 'wide' or 'large'. False when the home screen cannot do it by itself.
  static Future<bool> addWidget(String kind) async => await _call<bool>('addWidget', kind) ?? false;

  static Future<Map<String, String>> device() async => (await _call<Map>('device'))!.cast<String, String>();

  static Future<String?> read(String name) => _call('read', name);

  /// On a computer the terminal changes the choices too. False when they are not those with the revision [after] any
  /// more, and then nothing is saved.
  static Future<bool> save(String state, String after) async {
    if (onComputer) return await _call<bool>('save', {'state': state, 'after': after}) ?? true;
    await _call<Object>('save', state);
    return true;
  }

  static Future<void> forget(String hubId) => _call('forget', hubId);

  /// 'updated', 'same', 'revoked' or 'offline'.
  static Future<String> refresh(String hubId) async => (await _call<String>('refresh', hubId))!;

  /// False when the person did not allow the VPN.
  static Future<bool> start() async => await _call<bool>('start') ?? false;
  static Future<void> stop() => _call('stop');

  /// Turns the VPN off, and the one who counts the time turns it on again: core/desktop/pause.go or Pause.kt.
  static Future<void> pause(Duration length) => _call('pause', length.inSeconds);

  /// Opens the internet without the service, which does not answer. Asks for the password.
  static Future<void> openInternet() => _call('open');
  static Future<void> restart() => _call('restart');
  static Future<Map<String, dynamic>> status() async =>
      jsonDecode((await _call<String>('status'))!) as Map<String, dynamic>;

  /// What is open right now: "way" is DIRECT, REJECT or "server id/protocol id".
  static Future<List<({String id, String site, String way, num bytes})>> connections() async => [
    for (final c in (jsonDecode(await _call<String>('connections') ?? '[]') as List).cast<Map<String, dynamic>>())
      (id: c['id'] as String, site: c['site'] as String, way: c['way'] as String, bytes: c['bytes'] as num),
  ];

  /// What took the traffic in the last [days], the largest first, and the first day that is known.
  static Future<({DateTime? from, List<Used> items})> used(int days) async {
    final j = jsonDecode((await _call<String>('used', days))!) as Map<String, dynamic>;
    return (
      from: DateTime.tryParse(j['from'] as String),
      items: [
        for (final i in (j['items'] as List).cast<Map<String, dynamic>>())
          (
            id: i['id'] as String,
            kind: i['kind'] as String,
            name: i['name'] as String,
            vpn: i['vpn'] as int,
            direct: i['direct'] as int,
          ),
      ],
    );
  }

  /// What a site belongs to, or the service with this id. Null for what is not a name.
  static Future<Service?> aboutService(String what) async {
    final text = await _call<String>('service', what) ?? '';
    if (text.isEmpty) return null;
    final j = jsonDecode(text) as Map<String, dynamic>;
    return (
      id: j['id'] as String,
      kind: j['kind'] as String,
      name: j['name'] as String,
      sites: (j['sites'] as List).cast<String>(),
    );
  }

  /// The services whose name begins like that, the closest first.
  static Future<List<({String id, String name})>> findServices(String text) async => [
    for (final s in (jsonDecode(await _call<String>('services', text) ?? '[]') as List).cast<Map<String, dynamic>>())
      (id: s['id'] as String, name: s['name'] as String),
  ];

  /// Clears what was counted, and what [opensPast] has found.
  static Future<void> forgetUsed() => _call('forgetUsed');

  /// Opens a service or a site without the VPN, so the provider sees its name. It may take half a minute: one at a time.
  static Future<Past> opensPast(String what) async => _past(jsonDecode((await _call<String>('opensPast', what))!));

  /// What is known about this network, nobody is asked.
  static Future<Map<String, Past>> openedPast() async => {
    for (final MapEntry(:key, :value)
        in (jsonDecode((await _call<String>('openedPast'))!) as Map<String, dynamic>).entries)
      key: _past(value),
  };

  static Past _past(Object? j) {
    final one = j as Map<String, dynamic>;
    return (result: one['result'] as String, why: one['why'] as String? ?? '', at: DateTime.parse(one['at'] as String));
  }

  /// Gives new choices about ads, fraud, allowed names, counting, whole services and guests to a running VPN, without a new
  /// connection.
  static Future<void> guard() => _call('guard');

  /// Devices at home may come in here too, see core/guests.go.
  static Future<void> guestsHere() => _call('guestsHere');

  /// What was closed since the VPN is on, the last first.
  static Future<List<Closed>> closed() async => [
    for (final c in (jsonDecode(await _call<String>('closed') ?? '[]') as List).cast<Map<String, dynamic>>())
      (
        site: c['site'] as String,
        fraud: c['list'] == 'fraud',
        count: c['count'] as int,
        at: DateTime.fromMillisecondsSinceEpoch(c['at'] as int),
      ),
  ];

  /// Loads 64 KB through one connection: {"ms": 120} or {"error": "connect" | "frozen"}.
  static Future<Map<String, dynamic>> probe(String hubId, String name) async {
    try {
      final text = await _call<String>('probe', {'hub': hubId, 'name': name});
      return jsonDecode(text!) as Map<String, dynamic>;
    } on PlatformException {
      return const {'error': 'connect'};
    }
  }

  /// The clean form of what was typed, or null when it is not a site.
  static Future<String?> site(String text) => _call('site', text);
  static Future<String?> dns(String text) => _call('dns', text);

  /// WireGuard files of the person, see core/own.go. The first one reads the text of a file, the second gives the clean
  /// form of a name inside, the third tells whether the server answers.
  static Future<OwnAnswer> own(String text) async => OwnAnswer((await _call<String>('own', text))!);
  static Future<String?> ownName(String text) => _call('ownName', text);
  static Future<Map<String, dynamic>> ownProbe(Own own) async {
    try {
      return jsonDecode((await _call<String>('ownProbe', jsonEncode(own.toJson())))!) as Map<String, dynamic>;
    } on PlatformException {
      return const {'error': 'connect'};
    }
  }

  /// Loads the list of servers behind the link of a subscription, see core/own_list.go. [files] came from it before.
  static Future<OwnList> ownLoad(String url, [List<Own> files = const []]) async {
    try {
      final ask = {
        'url': url,
        'own': [for (final o in files) o.toJson()],
      };
      return OwnList(jsonDecode((await _call<String>('ownLoad', jsonEncode(ask)))!) as Map<String, dynamic>);
    } on PlatformException catch (e) {
      debugPrint('subscription: ${e.message}');
      return OwnList(const {
        'error': {'ru': 'Список не загрузился. Попробуйте ещё раз', 'en': 'The list did not load. Try once more'},
      });
    }
  }

  /// See [OwnFiles.obstacles].
  static Future<Map<String, dynamic>> ownLook(Map<String, Object> ask) async =>
      jsonDecode((await _call<String>('ownLook', jsonEncode(ask)))!) as Map<String, dynamic>;

  /// Puts connections of another device to those of this one, see core/own_merge.go.
  static Future<Map<String, dynamic>> ownMerge(Map<String, Object?> ask) async =>
      jsonDecode((await _call<String>('ownMerge', jsonEncode(ask)))!) as Map<String, dynamic>;

  /// The meeting with another device at home, see core/move/do.go. Some answers wait for a person.
  static Future<Map<String, dynamic>> move(Map<String, Object?> ask) async =>
      jsonDecode((await _call<String>('move', jsonEncode(ask)))!) as Map<String, dynamic>;

  /// Puts a hub on a server, see core/setup/do.go. The check takes up to half a minute.
  static Future<Map<String, dynamic>> setup(Map<String, Object?> ask) async =>
      jsonDecode((await _call<String>('setup', jsonEncode(ask)))!) as Map<String, dynamic>;

  /// The hub on this computer, see core/athome/do.go. Only on a computer.
  static Future<Map<String, dynamic>> home(Map<String, Object?> ask) async =>
      jsonDecode((await _call<String>('home', jsonEncode(ask)))!) as Map<String, dynamic>;

  /// Turns off another VPN of this computer by its card, see core/beside_name.go. Throws when only its program can.
  static Future<void> otherOff(String card) => _call('otherOff', card);

  /// Opens a program of this computer in the name of the person.
  static Future<void> openProgram(String file) => _call('program', file);

  /// Whether the VPN of another app is on. Android does not tell whose it is, an iPhone tells nothing.
  static Future<bool> otherVpn() async => onAndroid && (await _call<bool>('otherVpn') ?? false);

  /// See [OwnWays.led].
  static Future<Map<String, String>> led(Map<String, Object> ask) async =>
      (jsonDecode(await _call<String>('led', jsonEncode(ask)) ?? '{}') as Map).cast<String, String>();

  /// Russian ones are known only on Android, see core/lists/apps.txt.
  static Future<List<({String id, String name, bool russian})>> apps() async => [
    for (final app in ((await _call<List>('apps')) ?? const []).cast<Map>())
      (id: app['id'] as String, name: app['name'] as String, russian: app['russian'] == true),
  ];
  static Future<Uint8List?> icon(String id) async => switch (await _call<Object>('icon', id)) {
    final String text => base64Decode(text),
    final Uint8List bytes => bytes,
    _ => null,
  };

  /// Only on a computer, see lib/web.dart.
  static Future<Map<String, dynamic>> web(Map<String, Object> request) async =>
      (await _call<Map<String, dynamic>>('web', request))!;

  /// Asks for the password and removes the app. A Mac has no other place for this, Windows has its own.
  static final canUninstall = Platform.isMacOS;
  static Future<void> uninstall() => _call('uninstall');

  /// Carries out a command of the command line and gives what it says with --json, see core/desktop/bridge.go. Only on a
  /// computer. A mistake comes as the code 'command' with a text for the person.
  static Future<Map<String, dynamic>> terminal(List<String> args, {String input = ''}) async {
    final answer = (await _call<Map<String, dynamic>>('terminal', {'args': args, 'in': input, 'language': language}))!;
    if (answer['error'] case final Map<String, dynamic> error) {
      throw PlatformException(code: 'command', message: error['message'] as String);
    }
    return answer;
  }

  /// A newer signed version, empty when there is none. Only on a computer: its service looks for it.
  static Future<String?> offer() => _call('offer');

  /// Loads the new version, see [Status.loading]. A phone gets the addresses to try, a computer knows them.
  static Future<void> update(List<String> addresses) => _call('update', onComputer ? null : addresses);

  /// Installs what was loaded, which ends this program. False when the person said no to the question of Android.
  static Future<bool> install() async => await _call<bool>('install') ?? true;

  static Future<void> openVpnSettings() => _call('alwaysOn');
  static Future<void> openUrl(String url) => _call('url', url);

  /// Opens the page of the hub for signing in, in a browser that has the passkeys of the person. The answer comes
  /// as a link to [listen], or right here when the system gives it to the one who asked: that is what
  /// ASWebAuthenticationSession on an iPhone does, with the scheme "vpnhub". Null when the page was only opened.
  static Future<String?> signIn(String url) async {
    if (!onComputer) {
      try {
        return await _call<String>('signIn', url);
      } on MissingPluginException {
        // this system has no window of its own for signing in
      }
    }
    await openUrl(url);
    return null;
  }

  /// Gives the answer of a browser to the service. True when "vpnhub connect" waits for it in a terminal.
  static Future<bool> signInElsewhere(String link) async => onComputer && await _call<bool>('signIn', link) == true;

  /// The last events of the VPN, without sites and addresses.
  static Future<String> journal() async => await _call<String>('journal') ?? '';

  static Future<bool> exportFile(String name, String text) async {
    if (!onComputer) return await _call<bool>('exportFile', {'name': name, 'text': text}) ?? false;
    final place = await FileSelectorPlatform.instance.getSaveLocation(options: SaveDialogOptions(suggestedName: name));
    if (place == null) return false;
    await File(place.path).writeAsString(text);
    return true;
  }

  /// Hands the text to another app that the person chooses. False when it was copied instead, as on a computer.
  static Future<bool> share(String text) async {
    if (!onComputer) {
      try {
        if (await _call<bool>('share', text) == true) return true;
      } on MissingPluginException {
        // below
      }
    }
    await Clipboard.setData(ClipboardData(text: text));
    return false;
  }

  static Future<String?> importFile() async => (await openFile())?.text;

  /// Where the file is that the person has chosen, on a computer.
  static Future<String?> chooseFile() async => (await FileSelectorPlatform.instance.openFile())?.path;

  /// A file that the person has chosen. The name is empty when the system does not tell it.
  static Future<({String name, String text})?> openFile() async {
    if (!onComputer) {
      return switch (await _call<Object>('importFile')) {
        final String text => (name: '', text: text),
        {'name': final String name, 'text': final String text} => (name: name, text: text),
        _ => null,
      };
    }
    final file = await FileSelectorPlatform.instance.openFile();
    if (file == null || await file.length() > 4 << 20) return null;
    return (name: file.name, text: utf8.decode(await file.readAsBytes(), allowMalformed: true));
  }
}
