import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import 'ui.dart';

/// Everything a television needs around the screens: the arrows of the remote always lead somewhere, and a frame shows
/// where the person is.
class Remote extends StatefulWidget {
  const Remote({super.key, required this.child});
  final Widget child;

  @override
  State<Remote> createState() => _RemoteState();
}

class _RemoteState extends State<Remote> {
  final _frame = ValueNotifier(Rect.zero);
  bool _here = true;

  @override
  void initState() {
    super.initState();
    FocusManager.instance.highlightStrategy = FocusHighlightStrategy.alwaysTraditional;
    SchedulerBinding.instance.addPersistentFrameCallback((_) {
      if (_here) SchedulerBinding.instance.addPostFrameCallback((_) => _look());
    });
  }

  @override
  void dispose() {
    _here = false;
    _frame.dispose();
    super.dispose();
  }

  /// Whatever moves on the screen makes a new frame, so the place is right after each of them.
  void _look() {
    if (!mounted) return;
    var now = FocusManager.instance.primaryFocus;
    if (now is FocusScopeNode) {
      // a new screen, or what had the focus is gone
      final first = ReadingOrderTraversalPolicy().findFirstFocus(now);
      if (first != null && first != now && first is! FocusScopeNode) first.requestFocus();
      now = null;
    }
    final box = now?.context?.findRenderObject();
    final place = now != null && box is RenderBox && box.attached && box.hasSize ? now.rect : Rect.zero;
    _frame.value = place.isFinite ? place : Rect.zero; // far outside of a list there is no place
  }

  @override
  Widget build(BuildContext context) => Shortcuts(
    shortcuts: const {
      SingleActivator(LogicalKeyboardKey.arrowUp): _Move(TraversalDirection.up),
      SingleActivator(LogicalKeyboardKey.arrowDown): _Move(TraversalDirection.down),
      SingleActivator(LogicalKeyboardKey.select): _Press(),
    },
    child: Actions(
      actions: {
        _Move: _MoveAction(),
        _Press: CallbackAction<_Press>(onInvoke: (_) => _press()),
      },
      child: Stack(
        fit: StackFit.passthrough,
        children: [
          widget.child,
          Positioned.fill(
            child: IgnorePointer(child: CustomPaint(painter: _Frame(_frame, context.c.text))),
          ),
        ],
      ),
    ),
  );

  static Object? _press() {
    final context = FocusManager.instance.primaryFocus?.context;
    if (context == null) return null;
    // the keyboard was closed with "back", and the field still has the focus
    if (context.findAncestorWidgetOfExactType<EditableText>() != null || context.widget is EditableText) {
      return SystemChannels.textInput.invokeMethod<void>('TextInput.show');
    }
    return Actions.maybeInvoke(context, const ActivateIntent());
  }
}

class _Press extends Intent {
  const _Press();
}

class _Move extends Intent {
  const _Move(this.to);
  final TraversalDirection to;
}

/// Goes to the next thing in that direction. While that is further away than one step, the page moves instead: there may
/// be something to read in between.
class _MoveAction extends Action<_Move> {
  static const _step = 160.0;

  @override
  Object? invoke(_Move intent) {
    final from = FocusManager.instance.primaryFocus, context = from?.context;
    if (from == null || context == null) return null;
    final down = intent.to == TraversalDirection.down;
    final list = Scrollable.maybeOf(context)?.position ?? _pageOf(context);
    if (list != null && list.hasContentDimensions && (down ? list.extentAfter : list.extentBefore) > 0) {
      final box = list.context.notificationContext!.findRenderObject()! as RenderBox;
      final seen = box.localToGlobal(Offset.zero) & box.size;
      double beyond(Rect r) => down ? r.bottom - seen.bottom : seen.top - r.top;
      // on a new page the first thing may be below the screen itself
      final ahead = from is! FocusScopeNode && beyond(from.rect) > 1;
      final next = ahead ? from.rect : _next(from, down);
      if (ahead || next == null || beyond(next) > _step) {
        final step = next == null || beyond(next) > _step ? _step : beyond(next) + 12;
        return list.animateTo(
          (list.pixels + (down ? step : -step)).clamp(list.minScrollExtent, list.maxScrollExtent),
          duration: const Duration(milliseconds: 120),
          curve: Curves.easeOut,
        );
      }
    }
    from.focusInDirection(intent.to);
    return null;
  }

  static ScrollPosition? _pageOf(BuildContext context) {
    final page = PrimaryScrollController.maybeOf(context);
    return page != null && page.positions.length == 1 ? page.position : null;
  }

  /// The nearest thing in the same list.
  static Rect? _next(FocusNode from, bool down) {
    final list = Scrollable.maybeOf(from.context!), here = from.rect;
    Rect? best;
    for (final node in from.nearestScope?.traversalDescendants ?? const <FocusNode>[]) {
      final there = node.context;
      if (node == from || there == null || Scrollable.maybeOf(there) != list) continue;
      final rect = node.rect;
      if (down ? rect.top < here.bottom - 1 : rect.bottom > here.top + 1) continue;
      if (best == null || (down ? rect.top < best.top : rect.bottom > best.bottom)) best = rect;
    }
    return best;
  }
}

class _Frame extends CustomPainter {
  _Frame(this.place, this.color) : super(repaint: place);
  final ValueNotifier<Rect> place;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    if (place.value.isEmpty) return;
    canvas.drawRRect(
      RRect.fromRectAndRadius(place.value.inflate(4), const Radius.circular(18)),
      Paint()
        ..color = color
        ..style = PaintingStyle.stroke
        ..strokeWidth = 3,
    );
  }

  @override
  bool shouldRepaint(_Frame old) => old.color != color;
}
