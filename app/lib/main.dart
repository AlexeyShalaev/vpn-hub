import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import 'browser.dart';
import 'i18n.dart';
import 'model.dart';
import 'native.dart';
import 'pairing.dart';
import 'screens/connect.dart';
import 'screens/home.dart';
import 'screens/servers.dart';
import 'screens/sites.dart';
import 'ui.dart';
import 'update.dart';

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
    Native.listen(onLink: _openLink, onToggle: model.toggle, onOpen: _openScreen, onCity: _chooseCity);
    model.onProblem = (text) {
      final context = navigator.currentContext;
      if (context != null && context.mounted) say(context, text);
    };
    if (onComputer) {
      model.addListener(_updateTray);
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
  }

  String _tray = '', _trouble = '';
  late final _screens = _Screens(onComputer ? _updateTray : () {});

  void _updateTray() {
    final view = SwitchView.of(model), on = !model.status.off;
    final look = switch (view.look) {
      Look.on || Look.wait => 'on',
      Look.off => 'off',
      Look.trouble => 'trouble',
    };
    final toggle = model.hubs.isEmpty
        ? ''
        : (on ? tr('Выключить VPN', 'Turn the VPN off') : tr('Включить VPN', 'Turn the VPN on'));
    final home = model.hubs.isNotEmpty && _screens.open < 2;
    final now = '$look ${view.title} $toggle $home';
    if (now == _tray) return;
    _tray = now;
    Native.tray(look: look, tip: 'VPN Hub: ${view.title}', toggle: toggle, home: home);

    final trouble = look == 'trouble' || model.status.error.isNotEmpty ? view.title : '';
    if (trouble.isNotEmpty && trouble != _trouble) Native.notify(view.title, view.text);
    _trouble = trouble;
  }

  void _tick() {
    model.poll();
    _ticks++;
    if (looksForUpdates && _ticks % 3600 == 0) model.checkUpdate();
    for (final hub in [...model.hubs]) {
      final preparing = model.profile(hub)?.preparing ?? true;
      // new keys take seconds on the server, everything else can wait
      if (preparing ? _ticks % 5 == 0 : _ticks % 300 == 0) model.refresh(hub);
    }
  }

  void _openLink(String link) {
    if (BrowserSignIn.isAnswer(link)) {
      if (!BrowserSignIn.answer(link)) {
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
    final invitation = parseInvitation(link);
    if (invitation == null) return;
    _soon((navigator) => navigator.push(MaterialPageRoute(builder: (_) => ConfirmScreen(invitation))));
  }

  void _soon(void Function(NavigatorState navigator) go) => WidgetsBinding.instance
    ..addPostFrameCallback((_) {
      if (navigator.currentState case final state?) go(state);
    })
    ..ensureVisualUpdate(); // an idle window draws nothing by itself

  /// Other apps can ask for this too, so it shows a screen and changes nothing.
  void _openScreen(String name) {
    if (model.hubs.isEmpty) return; // the screen for connecting is already there
    final screen = switch (name) {
      'cities' => const ServersScreen(),
      'direct' => const SitesScreen(),
      _ => null,
    };
    if (screen == null) return;
    _soon(
      (navigator) => navigator
        ..popUntil((route) => route.isFirst)
        ..push(MaterialPageRoute<void>(builder: (_) => screen)),
    );
  }

  /// A tap on a city in the widget. The app is behind other apps then and has not looked at the VPN for a while.
  Future<bool> _chooseCity(String hubId, String server) async {
    final hub = model.hubs.where((h) => h.id == hubId).firstOrNull;
    if (hub == null) return false;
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
          _ => ThemeMode.system,
        },
        supportedLocales: const [Locale('en'), Locale('ru')],
        localizationsDelegates: GlobalMaterialLocalizations.delegates,
        // the screens are made for a phone, in a wide window they stay readable in the middle
        builder: (context, child) => !onComputer
            ? child!
            : ColoredBox(
                color: context.c.bg,
                child: Center(
                  child: ConstrainedBox(constraints: const BoxConstraints(maxWidth: 480), child: child),
                ),
              ),
        home: model.hubs.isEmpty ? const ConnectScreen() : const HomeScreen(),
      ),
    ),
  );
}

/// Counts the open screens, with dialogs and sheets.
class _Screens extends NavigatorObserver {
  _Screens(this.changed);
  final VoidCallback changed;
  int open = 0;

  void _add(int n) {
    open += n;
    changed();
  }

  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) => _add(1);
  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) => _add(-1);
  @override
  void didRemove(Route<dynamic> route, Route<dynamic>? previousRoute) => _add(-1);
}
