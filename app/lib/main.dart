import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import 'browser.dart';
import 'i18n.dart';
import 'model.dart';
import 'moving.dart';
import 'native.dart';
import 'notice.dart';
import 'own.dart';
import 'pairing.dart';
import 'remote.dart';
import 'screens/blocked.dart';
import 'screens/connect.dart';
import 'screens/help.dart';
import 'screens/home.dart';
import 'screens/menu.dart';
import 'screens/move.dart';
import 'screens/others.dart';
import 'screens/pause.dart';
import 'screens/servers.dart';
import 'screens/routes.dart';
import 'screens/tv.dart';
import 'tray.dart';
import 'tv.dart';
import 'ui.dart';
import 'update.dart';
import 'wide.dart';

final navigator = GlobalKey<NavigatorState>();

Future<void> main(List<String> args) async {
  WidgetsFlutterBinding.ensureInitialized();
  LicenseRegistry.addLicense(() async* {
    yield LicenseEntryWithLineBreaks([
      'VPN Hub',
      'mihomo',
      'sing-tun',
      'meta-rules-dat',
    ], await rootBundle.loadString('LICENSE'));
    yield LicenseEntryWithLineBreaks([
      'amneziawg-go',
    ], await rootBundle.loadString('core/third_party/amneziawg-go/LICENSE'));
    yield LicenseEntryWithLineBreaks(['Golos Text'], await rootBundle.loadString('assets/fonts/OFL.txt'));
  });
  Native.startLink = args.where((a) => a.startsWith('vpnhub://')).firstOrNull;
  final model = AppModel();
  while (true) {
    try {
      await model.load();
      break;
    } on PlatformException {
      if (!onComputer) rethrow;
      runApp(const NoService()); // it may still be starting together with the computer
      await Future<void>.delayed(const Duration(seconds: 2));
    }
  }
  runApp(VpnHubApp(model));
}

class NoService extends StatelessWidget {
  const NoService({super.key});

  @override
  Widget build(BuildContext context) => MaterialApp(
    debugShowCheckedModeBanner: false,
    theme: appTheme(Brightness.light),
    darkTheme: appTheme(Brightness.dark),
    home: Builder(
      builder: (context) => Scaffold(
        body: Center(
          child: Padding(
            padding: const EdgeInsets.all(32),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Logo(size: 84),
                const SizedBox(height: 28),
                Text(
                  defaultTargetPlatform == TargetPlatform.macOS
                      ? tr(
                          'Ждём службу VPN Hub. Если это надолго, откройте «Системные настройки» → «Основные» → «Объекты входа» и проверьте, что vpn-hub-service включён. Не помогло — установите приложение заново.',
                          'Waiting for the VPN Hub service. If this takes long, open System Settings → General → Login Items and check that vpn-hub-service is on. If that does not help, install the app again.',
                        )
                      : tr(
                          'Ждём службу VPN Hub. Если это надолго, перезагрузите компьютер или установите приложение заново.',
                          'Waiting for the VPN Hub service. If this takes long, restart the computer or install the app again.',
                        ),
                  textAlign: TextAlign.center,
                  style: Styles.body(context),
                ),
                const SizedBox(height: 28),
                Text(
                  tr('А если пока нет интернета, его можно открыть.', 'And if there is no internet, you can open it.'),
                  textAlign: TextAlign.center,
                  style: Styles.small(context),
                ),
                TextButton(
                  onPressed: () => Native.openInternet().catchError((Object _) {}, test: (e) => e is PlatformException),
                  child: Text(openInternetText),
                ),
              ],
            ),
          ),
        ),
      ),
    ),
  );
}

class ModelScope extends InheritedNotifier<AppModel> {
  const ModelScope({super.key, required AppModel model, required super.child}) : super(notifier: model);

  /// Without drawing the screen again after changes.
  static AppModel read(BuildContext context) => context.getInheritedWidgetOfExactType<ModelScope>()!.notifier!;
}

extension ModelContext on BuildContext {
  /// The screen is drawn again after every change of the model.
  AppModel get model => dependOnInheritedWidgetOfExactType<ModelScope>()!.notifier!;
}

class VpnHubApp extends StatefulWidget {
  const VpnHubApp(this.model, {super.key});
  final AppModel model;

  @override
  State<VpnHubApp> createState() => _VpnHubAppState();
}

class _VpnHubAppState extends State<VpnHubApp> with WidgetsBindingObserver {
  AppModel get model => widget.model;
  Timer? _timer;
  int _ticks = 0;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    Native.listen(onLink: _openLink, onDo: _do, onOpen: _openScreen, onCity: _chooseCity);
    model.onProblem = (text) {
      final context = navigator.currentContext;
      if (context != null && context.mounted) say(context, text);
    };
    if (onComputer) {
      model.addListener(_updateTray);
      _screens.addListener(_updateTray);
      _updateTray();
    }
    Native.firstLink().then((link) => link == null ? null : _openLink(link));
    Native.firstScreen().then((screen) => screen == null ? null : _openScreen(screen));
    _wake();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    model.removeListener(_updateTray);
    _timer?.cancel();
    _screens.dispose();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      _wake();
    } else if (state == AppLifecycleState.paused) {
      _timer?.cancel(); // nobody is looking
    }
  }

  void _wake() {
    _timer?.cancel();
    _timer = Timer.periodic(const Duration(seconds: 1), (_) => _tick());
    model.poll();
    model.refreshAll();
    if (looksForUpdates) model.checkUpdate();
    model.seekAdvice();
    model.shareChoice();
    model.refreshSubs();
  }

  String _tray = '', _widget = '', _trouble = '', _hotkey = '';
  final _answers = <String, DateTime?>{}; // when the owner of each hub has answered
  final _notices = <String, String?>{}; // the last announcement of each hub
  DateTime? _closed; // the last site of fraud that the person was told about
  bool? _asked; // the hotkey was pressed to turn the VPN on or off, and the person does not know yet what came out
  final _screens = OpenScreens();
  bool _wide = false;

  void _updateTray() {
    if (model.hotkey != _hotkey) {
      _hotkey = model.hotkey;
      model.takeHotkey();
    }
    final view = SwitchView.of(model), off = model.status.off;
    final look = switch (view.look) {
      Look.on || Look.wait => 'on',
      Look.off => 'off',
      Look.trouble => 'trouble',
    };
    final home = model.started && _screens.open < 2 && !_wide; // then a click elsewhere puts the window away
    final menu = trayMenu(model);
    final now = '$look $home $menu';
    if (now != _tray) {
      _tray = now;
      Native.tray(look: look, tip: 'VPN Hub: ${view.title}', home: home, menu: menu);
    }
    if (Platform.isMacOS) {
      final widget = [
        model.status.state,
        view.title,
        model.status.connection,
        model.theme,
        language, //
        for (final line in menu) '${line.title} ${line.does} ${line.tick}',
      ].join('\n');
      if (widget != _widget) Native.drawWidget();
      _widget = widget;
    }

    final picking = model.status.picking; // the same trouble under another title
    final trouble = picking && _trouble.isNotEmpty
        ? _trouble
        : look == 'trouble' || model.status.error.isNotEmpty
        ? view.title
        : '';
    if (trouble.isNotEmpty) {
      if (trouble != _trouble) {
        _asked = null;
        Native.notify(view.title, view.text, buttons: troubleButtons(model));
      }
    } else if (_asked == !off && view.look != Look.wait && !picking) {
      _asked = null;
      final text = off ? tr('Интернет идёт напрямую', 'Your internet goes direct') : model.serverInUse?.name;
      Native.notify(view.title, text ?? '', brief: true);
    }
    _trouble = trouble;

    final closed = model.status.fraud;
    if (closed != null && closed.at != _closed && DateTime.now().difference(closed.at).inMinutes < 1) {
      Native.notify(
        tr('Закрыт сайт ${closed.site}', 'Closed: ${closed.site}'),
        tr('Он есть в списке сайтов мошенников', 'It is in a list of fraud sites'),
        buttons: [(title: tr('Посмотреть', 'Look'), does: 'closed')],
      );
    }
    _closed = closed?.at;

    // an answer that was already there when this program started is on the main screen
    for (final hub in model.hubs) {
      final at = model.profile(hub)?.request?.answeredAt;
      if (at != null && _answers.containsKey(hub.id) && _answers[hub.id] != at) {
        final text = model.profile(hub)!.request!.answer;
        Native.notify(
          tr('Владелец ответил на вашу просьбу', 'The owner has answered your request'),
          text,
          buttons: [(title: tr('Посмотреть', 'Look'), does: 'help')],
        );
      }
      _answers[hub.id] = at;

      final said = model.notice(hub);
      if (said != null && _notices.containsKey(hub.id) && _notices[hub.id] != said.id) {
        Native.notify(hub.name, said.text);
      }
      if (model.profile(hub) != null) _notices[hub.id] = said?.id;
    }
  }

  /// What a person chose next to the clock or in a notification, or 'hotkey'.
  Future<void> _do(String what) async {
    final [command, ...about] = what.split(' ');
    switch (command) {
      case 'cities':
        await Native.show();
        _openScreen('cities');
      case 'closed' || 'help' || 'others':
        await Native.show();
        _openScreen(command);
      case 'city':
        _tray = ''; // a menu of Linux moves the tick by itself and has to be told again
        await _chooseCity(about[0], about[1]);
      case 'straight':
        await model.goStraight();
        _updateTray();
      case 'internet':
        await model.openInternet();
        _updateTray();
      case 'pause':
        await model.poll();
        if (model.canPause) await model.pause(Duration(minutes: int.parse(about[0])));
        _updateTray();
      case 'length':
        await model.poll();
        if (!model.canPause) return _updateTray(); // it has gone off since the menu was opened
        await Native.show();
        _soon((navigator) {
          navigator.popUntil((route) => route.isFirst);
          chooseOwnPause(navigator.context, model);
        });
      case 'stay':
        await model.poll();
        if (model.status.pause != null) await model.keepOff(); // or the VPN is back already
        _updateTray();
      case 'hotkey' when model.active == null: // there is nothing to turn on
        await Native.show();
      case 'on' || 'off' || 'hotkey':
        await model.poll();
        final on = command == 'hotkey' ? model.status.off : command == 'on';
        if (on != model.status.off) return; // it has changed since the person saw it
        if (command == 'hotkey') _asked = on;
        if (on) _trouble = ''; // the same trouble once more is news
        await model.toggle();
        _updateTray(); // also when it has failed in the same way as before
    }
  }

  void _tick() {
    model.poll();
    _ticks++;
    if (_ticks % 20 == 0 && model.needs.containsValue(Need.auto)) model.lookPast();
    if (looksForUpdates && _ticks % 5 == 0) model.checkUpdate(); // it knows itself when to ask
    if (_ticks % 60 == 0) model.seekAdvice(); // it does too
    if (model.home.pause case final pause when pause > 0 && _ticks % pause == 0) model.home.look();
    if (_ticks % 600 == 0) model.shareChoice(); // another device may have chosen something
    if (_ticks % 60 == 0) model.refreshSubs(); // it knows itself which one is old
    if (model.hotkeyState == 'taken' && _ticks % 60 == 0) model.takeHotkey(); // the other program may be gone
    for (final hub in [...model.hubs]) {
      final profile = model.profile(hub);
      // new keys take seconds on the server, an answer to a request for help some minutes, everything else can wait
      final pause = profile?.preparing ?? true
          ? 5
          : profile?.request?.waits ?? false
          ? 60
          : 300;
      if (_ticks % pause == 0) model.refresh(hub);
    }
  }

  Future<void> _openLink(String link) async {
    if (BrowserSignIn.isAnswer(link)) {
      if (BrowserSignIn.answer(link)) return;
      if (await Native.signInElsewhere(link).onError<PlatformException>((_, _) => false)) {
        model.onProblem?.call(
          tr('Вернитесь в терминал: он продолжит сам', 'Go back to the terminal: it goes on there'),
        );
      } else {
        // Android may have closed the app while the browser was open
        model.onProblem?.call(
          tr(
            'Этот вход уже не действует. Начните его в приложении ещё раз',
            'This sign-in is no longer valid. Start it in the app again',
          ),
        );
      }
      return;
    }
    final call = onComputer || onTv ? null : parseTv(link), move = onIPhone ? null : parseMove(link);
    final invitation = parseInvitation(link);
    if (call == null && move == null && invitation == null) return;
    final screen = call != null
        ? ConnectTvScreen(call)
        : move != null
        ? MoveScreen.met(move)
        : ConfirmScreen(invitation!);
    _soon((navigator) => navigator.push(MaterialPageRoute(builder: (_) => screen)));
  }

  void _soon(void Function(NavigatorState navigator) go) => WidgetsBinding.instance
    ..addPostFrameCallback((_) {
      if (navigator.currentState case final state?) go(state);
    })
    ..ensureVisualUpdate(); // an idle window draws nothing by itself

  /// Other apps can ask for this too, so it shows a screen and changes nothing.
  void _openScreen(String name) {
    if (!model.started) return; // the screen for connecting is already there
    final screen = switch (name) {
      'cities' => const ServersScreen(),
      'direct' => const RoutesScreen(),
      'closed' => const BlockedScreen(),
      'help' => const HelpScreen(),
      'others' => const OthersScreen(),
      _ => null,
    };
    if (screen == null) return;
    if (name == 'closed') model.looked();
    _soon(
      (navigator) => navigator
        ..popUntil((route) => route.isFirst)
        ..push(pageOf<void>(screen)),
    );
  }

  /// A tap on a city in the widget or next to the clock. The app may not have looked at the VPN for a while.
  Future<bool> _chooseCity(String hubId, String server) async {
    final hub = model.hub(hubId);
    if (hub == null || hub.isAlone && model.hubs.isNotEmpty) return false; // it has got a hub meanwhile
    await model.poll();
    await model.choose(hub, server);
    return true;
  }

  @override
  Widget build(BuildContext context) => ModelScope(
    model: model,
    child: ListenableBuilder(
      listenable: model,
      builder: (context, _) => MaterialApp(
        navigatorKey: navigator,
        navigatorObservers: [_screens],
        title: 'VPN Hub',
        debugShowCheckedModeBanner: false,
        theme: appTheme(Brightness.light),
        darkTheme: appTheme(Brightness.dark),
        themeMode: switch (model.theme) {
          'light' => ThemeMode.light,
          'dark' => ThemeMode.dark,
          _ => onTv ? ThemeMode.dark : ThemeMode.system, // most televisions have no theme of their own
        },
        supportedLocales: const [Locale('en'), Locale('ru')],
        localizationsDelegates: GlobalMaterialLocalizations.delegates,
        builder: (context, child) => onTv
            ? Remote(child: child!)
            : !onComputer
            ? child!
            : LayoutBuilder(builder: (context, room) => _window(context, room.maxWidth >= Wide.from, child!)),
        home: model.started ? const HomeScreen() : const StartScreen(),
      ),
    ),
  );

  /// The navigator keeps its place among the widgets, so nothing that is open gets lost when the window changes its width.
  Widget _window(BuildContext context, bool wide, Widget child) {
    if (wide != _wide) {
      _wide = wide;
      WidgetsBinding.instance.addPostFrameCallback((_) => mounted ? _updateTray() : null);
    }
    final size = MediaQuery.sizeOf(context);
    final menu = wide && (model.started || model.home.there);
    return Wide(
      wide: wide,
      screens: _screens,
      child: ColoredBox(
        color: context.c.bg,
        child: Row(
          children: [
            SizedBox(width: menu ? Wide.menu : 0, child: menu ? const SideMenu() : null),
            Expanded(
              child: Center(
                child: ConstrainedBox(
                  constraints: BoxConstraints(maxWidth: wide ? double.infinity : 480),
                  child: MediaQuery(
                    data: MediaQuery.of(context).copyWith(size: Size(size.width - (menu ? Wide.menu : 0), size.height)),
                    child: child,
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
