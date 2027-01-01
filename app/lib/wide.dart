import 'dart:async';

import 'package:material_ui/material_ui.dart';

/// What is open now, the first screen first. The menu of a wide window shows by it where the person is.
class OpenScreens extends NavigatorObserver with ChangeNotifier {
  final _routes = <Route<dynamic>>[];

  /// With dialogs and sheets.
  int get open => _routes.length;

  /// A dialog is open, and nothing around it answers.
  bool get asks => _routes.lastOrNull is PopupRoute;

  /// Which page of the menu is open, also when the person has gone deeper from it or has come to it from another one.
  /// Null on the first screen.
  Object? get section => _routes.skip(1).map((route) => route.settings.arguments).nonNulls.lastOrNull;

  /// The pages of the menu need no way back: the menu is always there.
  bool isSection(Route<dynamic>? route) =>
      route != null && route.settings.arguments != null && _routes.length > 1 && _routes[1] == route;

  // a route can change while the screens are being built, and nothing may ask for another build then
  void _tell() => scheduleMicrotask(() {
    if (hasListeners) notifyListeners();
  });

  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) {
    _routes.add(route);
    _tell();
  }

  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) => didRemove(route, previousRoute);

  @override
  void didRemove(Route<dynamic> route, Route<dynamic>? previousRoute) {
    _routes.remove(route);
    _tell();
  }

  @override
  void didReplace({Route<dynamic>? newRoute, Route<dynamic>? oldRoute}) {
    final at = oldRoute == null ? -1 : _routes.indexOf(oldRoute);
    if (at >= 0 && newRoute != null) _routes[at] = newRoute;
    _tell();
  }
}

/// A window that is wide enough has the menu on the left and pages for a computer. A narrow one, at the clock, looks like
/// a phone. The same window becomes one or the other while the person drags its edge.
class Wide extends InheritedNotifier<OpenScreens> {
  const Wide({super.key, required this.wide, required OpenScreens screens, required super.child})
    : super(notifier: screens);
  final bool wide;

  static const from = 860.0, menu = 248.0;

  static OpenScreens? screensOf(BuildContext context) => context.dependOnInheritedWidgetOfExactType<Wide>()?.notifier;

  @override
  bool updateShouldNotify(Wide oldWidget) => wide != oldWidget.wide || super.updateShouldNotify(oldWidget);
}

extension WideContext on BuildContext {
  bool get wide => dependOnInheritedWidgetOfExactType<Wide>()?.wide ?? false;
}

/// What stands at the bottom of a phone, and in the middle of a wide window.
Future<T?> showSheet<T>(BuildContext context, WidgetBuilder builder) =>
    context.getInheritedWidgetOfExactType<Wide>()?.wide ?? false
    ? showDialog<T>(
        context: context,
        builder: (context) => Dialog(
          clipBehavior: Clip.antiAlias,
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20)),
          child: ConstrainedBox(constraints: const BoxConstraints(maxWidth: 460), child: builder(context)),
        ),
      )
    : showModalBottomSheet<T>(context: context, isScrollControlled: true, useSafeArea: true, builder: builder);
