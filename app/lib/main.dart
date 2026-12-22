import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import 'model.dart';
import 'native.dart';
import 'pairing.dart';
import 'screens/connect.dart';
import 'screens/home.dart';
import 'ui.dart';

final navigator = GlobalKey<NavigatorState>();

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  LicenseRegistry.addLicense(() async* {
    yield LicenseEntryWithLineBreaks(['VPN Hub', 'mihomo', 'meta-rules-dat'], await rootBundle.loadString('LICENSE'));
    yield LicenseEntryWithLineBreaks(['Golos Text'], await rootBundle.loadString('assets/fonts/OFL.txt'));
  });
  final model = AppModel();
  await model.load();
  runApp(VpnHubApp(model));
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
    Native.onLink(_openLink);
    Native.firstLink().then((link) => link == null ? null : _openLink(link));
    _wake();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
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
  }

  void _tick() {
    model.poll();
    _ticks++;
    for (final hub in [...model.hubs]) {
      final preparing = model.profile(hub)?.servers.any((s) => s.state == 'preparing') ?? false;
      // new keys take seconds on the server, everything else can wait
      if (preparing ? _ticks % 5 == 0 : _ticks % 300 == 0) model.refresh(hub);
    }
  }

  void _openLink(String link) {
    final invitation = parseInvitation(link);
    if (invitation == null) return;
    WidgetsBinding.instance.addPostFrameCallback(
      (_) => navigator.currentState?.push(MaterialPageRoute(builder: (_) => ConfirmScreen(invitation))),
    );
  }

  @override
  Widget build(BuildContext context) => ModelScope(
    model: model,
    child: ListenableBuilder(
      listenable: model,
      builder: (context, _) => MaterialApp(
        navigatorKey: navigator,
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
        home: model.hubs.isEmpty ? const ConnectScreen() : const HomeScreen(),
      ),
    ),
  );
}
