import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import 'i18n.dart';
import 'native.dart';
import 'wide.dart';

/// White with grey rows. Green is the way through the VPN, orange the way past it, and nothing else has these colours.
class Palette extends ThemeExtension<Palette> {
  const Palette({
    required this.bg,
    required this.surface,
    required this.surface2,
    required this.border,
    required this.text,
    required this.text2,
    required this.accent,
    required this.onAccent,
    required this.ok,
    required this.warn,
    required this.danger,
    required this.track,
    required this.direct,
    required this.directBg,
    required this.onDirectBg,
  });

  final Color bg, surface, surface2, border, text, text2, accent, onAccent, ok, warn, danger, track;
  final Color direct, directBg, onDirectBg;

  static const light = Palette(
    bg: Color(0xffffffff),
    surface: Color(0xfff4f5f6),
    surface2: Color(0xffe9ebed),
    border: Color(0xffe2e4e7), //
    text: Color(0xff17181b),
    text2: Color(0xff5d626b),
    accent: Color(0xff17181b),
    onAccent: Color(0xffffffff),
    ok: Color(0xff0f7a53),
    warn: Color(0xff8a6110),
    danger: Color(0xffb8372c),
    track: Color(0xffc3c6cc),
    direct: Color(0xffc26a12),
    directBg: Color(0xfffbeedd),
    onDirectBg: Color(0xff8f4a06),
  );
  static const dark = Palette(
    bg: Color(0xff121315),
    surface: Color(0xff1c1e21),
    surface2: Color(0xff282b2f),
    border: Color(0xff2b2e33), //
    text: Color(0xfff1f2f4),
    text2: Color(0xffa0a6af),
    accent: Color(0xfff1f2f4),
    onAccent: Color(0xff17181b),
    ok: Color(0xff3ecb93),
    warn: Color(0xffe0b050),
    danger: Color(0xfff08074),
    track: Color(0xff43474e),
    direct: Color(0xffeaa14f),
    directBg: Color(0xff3a2913),
    onDirectBg: Color(0xfff0b066),
  );

  @override
  Palette copyWith() => this;
  @override
  Palette lerp(Palette? other, double t) => t < 0.5 ? this : other ?? this;
}

extension Colors2 on BuildContext {
  Palette get c => Theme.of(this).extension<Palette>()!;
}

ThemeData appTheme(Brightness brightness) {
  final c = brightness == Brightness.light ? Palette.light : Palette.dark;
  final focused = onTv ? c.text.withValues(alpha: 0.14) : null;
  final base = ThemeData(
    brightness: brightness,
    useMaterial3: true,
    fontFamily: 'Golos',
    colorScheme: ColorScheme.fromSeed(seedColor: c.accent, brightness: brightness).copyWith(
      primary: c.accent,
      onPrimary: c.onAccent,
      surface: c.surface,
      onSurface: c.text,
      error: c.danger, //
      onSurfaceVariant: c.text2,
      outline: c.border,
      outlineVariant: c.border,
      surfaceContainerHighest: c.surface2,
    ),
  );
  OutlineInputBorder line(Color color, [double width = 1]) => OutlineInputBorder(
    borderRadius: BorderRadius.circular(14),
    borderSide: BorderSide(color: color, width: width),
  );
  return base.copyWith(
    extensions: [c],
    focusColor: focused,
    scaffoldBackgroundColor: c.bg,
    // a picture of the page for the animation once crashed the graphics of Android 17, and the VPN with it
    pageTransitionsTheme: PageTransitionsTheme(
      builders: {
        ...const PageTransitionsTheme().builders,
        TargetPlatform.android: const PredictiveBackPageTransitionsBuilder(allowSnapshotting: false),
      },
    ),
    textTheme: base.textTheme.apply(bodyColor: c.text, displayColor: c.text),
    inputDecorationTheme: InputDecorationThemeData(
      filled: true,
      fillColor: c.surface,
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 16),
      border: line(c.border),
      enabledBorder: line(c.border),
      focusedBorder: line(c.accent, 2),
      hintStyle: TextStyle(color: c.text2),
    ),
    snackBarTheme: SnackBarThemeData(
      behavior: SnackBarBehavior.floating,
      backgroundColor: c.accent,
      contentTextStyle: TextStyle(color: c.onAccent, fontFamily: 'Golos', fontSize: 15),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
    ),
    bottomSheetTheme: BottomSheetThemeData(backgroundColor: c.bg, surfaceTintColor: Colors.transparent),
    dialogTheme: DialogThemeData(backgroundColor: c.bg, surfaceTintColor: Colors.transparent),
    switchTheme: SwitchThemeData(
      thumbColor: WidgetStatePropertyAll(brightness == Brightness.light ? c.bg : c.text),
      trackColor: WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? c.ok : c.track),
      trackOutlineColor: const WidgetStatePropertyAll(Colors.transparent),
    ),
  );
}

/// A screen with a way back, a title and a list; [bottom] stays in place above the keyboard.
class Page2 extends StatelessWidget {
  const Page2({
    super.key,
    required this.title,
    required this.children,
    this.bottom,
    this.intro,
    this.onRefresh,
    this.columns = false,
  });
  final String title;
  final String? intro;
  final List<Widget> children;
  final Widget? bottom;
  final Future<void> Function()? onRefresh;
  final bool columns; // the cards at its end stand side by side in a wide window

  @override
  Widget build(BuildContext context) {
    if (onTv) return _television(context);
    if (context.wide) return _wide(context);
    final list = ListView(
      padding: const EdgeInsets.fromLTRB(20, 4, 20, 24),
      children: [
        Semantics(header: true, child: Text(title, style: Styles.title)),
        if (intro != null) ...[const SizedBox(height: 8), Text(intro!, style: Styles.body(context))],
        const SizedBox(height: 16),
        ...children,
      ],
    );
    return Scaffold(
      appBar: AppBar(
        backgroundColor: context.c.bg,
        surfaceTintColor: Colors.transparent,
        scrolledUnderElevation: 0,
        toolbarHeight: 52,
      ),
      body: SafeArea(
        top: false,
        child: Column(
          children: [
            Expanded(
              child: onRefresh == null ? list : RefreshIndicator(onRefresh: onRefresh!, child: list),
            ),
            if (bottom != null) Padding(padding: const EdgeInsets.fromLTRB(20, 8, 20, 16), child: bottom),
          ],
        ),
      ),
    );
  }

  /// Everything begins at one line on the left, on every page. A field or a card never gets as long as the window.
  Widget _wide(BuildContext context) {
    final back = Navigator.canPop(context) && !(Wide.screensOf(context)?.isSection(ModalRoute.of(context)) ?? false);
    return Scaffold(
      body: LayoutBuilder(
        builder: (context, room) {
          final side = math.max(40.0, (room.maxWidth - _page) / 2), width = room.maxWidth - side * 2;
          Widget line(Widget child, [double most = _line]) => Align(
            alignment: Alignment.topLeft,
            child: SizedBox(width: math.min(width, most), child: child),
          );
          final (above, left, right) = columns && width >= 720
              ? _split()
              : (children, const <Widget>[], const <Widget>[]);
          final list = ListView(
            padding: EdgeInsets.fromLTRB(side, back ? 14 : 40, side, 40),
            children: [
              if (back) ...[
                Align(
                  alignment: Alignment.topLeft,
                  child: Transform.translate(offset: const Offset(-10, 0), child: const BackButton()),
                ),
                const SizedBox(height: 4),
              ],
              line(Semantics(header: true, child: Text(title, style: Styles.title.copyWith(fontSize: 27)))),
              if (intro != null) ...[const SizedBox(height: 8), line(Text(intro!, style: Styles.body(context)))],
              const SizedBox(height: 22),
              for (final child in above) line(child),
              if (left.isNotEmpty)
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Expanded(
                      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: left),
                    ),
                    const SizedBox(width: 24),
                    Expanded(
                      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: right),
                    ),
                  ],
                ),
              if (bottom != null) Padding(padding: const EdgeInsets.only(top: 18), child: line(bottom!, 320)),
            ],
          );
          return onRefresh == null ? list : RefreshIndicator(onRefresh: onRefresh!, child: list);
        },
      ),
    );
  }

  static const _page = 980.0, _line = 620.0;

  /// The cards after everything else, in two columns of about the same height. They are read down the left one first.
  (List<Widget>, List<Widget>, List<Widget>) _split() {
    final from = children.lastIndexWhere((one) => one is! Rows) + 1, cards = children.skip(from).toList();
    if (cards.length < 2) return (children, const [], const []);
    final high = [for (final one in cards) (one as Rows)._height];
    final all = high.fold(0.0, (sum, one) => sum + one);
    var cut = 1, least = double.infinity, left = 0.0;
    for (var i = 1; i < cards.length; i++) {
      left += high[i - 1];
      final gap = (all - left * 2).abs();
      if (gap < least) (least, cut) = (gap, i);
    }
    return (children.sublist(0, from), cards.sublist(0, cut), cards.sublist(cut));
  }

  /// What the page is about on the left, everything for the remote in one list on the right. The remote has "back".
  Widget _television(BuildContext context) => Scaffold(
    body: Row(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SizedBox(
          width: 340,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(48, 44, 28, 27),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Semantics(header: true, child: Text(title, style: Styles.title)),
                if (intro != null) ...[
                  const SizedBox(height: 12),
                  Flexible(
                    child: Text(intro!, overflow: TextOverflow.fade, style: Styles.body(context)),
                  ),
                ],
              ],
            ),
          ),
        ),
        Expanded(
          child: ListView(
            padding: const EdgeInsets.fromLTRB(20, 44, 48, 36),
            children: [
              ...children,
              if (bottom != null) Padding(padding: const EdgeInsets.only(top: 8), child: bottom),
            ],
          ),
        ),
      ],
    ),
  );
}

abstract final class Styles {
  // a window at the clock is looked at from closer than a page, and a mouse needs less room than a finger; a television
  // is looked at from the sofa
  static double get _less => onComputer
      ? 1.5
      : onTv
      ? -2
      : 0;
  static TextStyle get title =>
      TextStyle(fontSize: 26 - _less * 2, fontWeight: FontWeight.w600, letterSpacing: -0.5, height: 1.2);
  static TextStyle get sheet => TextStyle(fontSize: 20 - _less, fontWeight: FontWeight.w600);
  static TextStyle get row => TextStyle(fontSize: 16 - _less, fontWeight: FontWeight.w500, height: 1.3);
  static TextStyle body(BuildContext context) => TextStyle(fontSize: 15.5 - _less, height: 1.4, color: context.c.text2);
  static TextStyle small(BuildContext context) => TextStyle(fontSize: 14 - _less, height: 1.35, color: context.c.text2);
  static double get rowHeight => onComputer ? 46 : 56;
}

/// Rows on one card, with lines between them.
class Rows extends StatelessWidget {
  const Rows(this.children, {super.key, this.title, this.note});
  final List<Widget> children;
  final String? title, note;

  /// In rows, roughly.
  double get _height => children.length + (title == null ? 0 : 0.7) + (note == null ? 0 : 0.8) + 0.4;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 18),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (title != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 0, 4, 8),
            child: Semantics(
              container: true,
              header: true,
              child: Text(title!, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600)),
            ),
          ),
        Material(
          color: context.c.surface,
          clipBehavior: Clip.antiAlias,
          borderRadius: BorderRadius.circular(16),
          child: Column(
            children: [
              for (final (i, child) in children.indexed) ...[
                if (i > 0) Divider(height: 1, thickness: 1, indent: 16, color: context.c.border),
                Semantics(container: true, child: child), // or a single row is read together with the texts around
              ],
            ],
          ),
        ),
        if (note != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 8, 4, 0),
            child: Semantics(container: true, child: Text(note!, style: Styles.small(context))),
          ),
      ],
    ),
  );
}

/// [about] is what most people need not read: a button next to the title opens it.
class RowTile extends StatefulWidget {
  const RowTile(
    this.title, {
    super.key,
    this.subtitle,
    this.about,
    this.value,
    this.leading,
    this.trailing,
    this.onTap,
    this.color,
    this.subtitleColor,
  });
  final String title;
  final String? subtitle, about, value;
  final Widget? leading, trailing;
  final VoidCallback? onTap;
  final Color? color, subtitleColor;

  @override
  State<RowTile> createState() => _RowTileState();
}

class _RowTileState extends State<RowTile> {
  bool _open = false;

  @override
  void didUpdateWidget(RowTile old) {
    super.didUpdateWidget(old);
    if (old.title != widget.title) _open = false; // the search puts another row here
  }

  @override
  Widget build(BuildContext context) {
    // a remote does not reach a button inside a row, and a screen reader says it all anyway
    final about = widget.about, told = about != null && (_open || onTv);
    final row = _row(context, [?widget.subtitle, if (told) about].join('\n'), button: about != null && !onTv);
    return Semantics(hint: told ? null : about, child: row);
  }

  Widget _row(BuildContext context, String subtitle, {required bool button}) => InkWell(
    onTap: widget.onTap,
    child: ConstrainedBox(
      constraints: BoxConstraints(minHeight: Styles.rowHeight),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 12, 8),
        child: Row(
          children: [
            if (widget.leading != null) ...[widget.leading!, const SizedBox(width: 14)],
            Expanded(
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(widget.title, style: Styles.row.copyWith(color: widget.color)),
                  if (subtitle.isNotEmpty) ...[
                    const SizedBox(height: 2),
                    Text(subtitle, style: Styles.small(context).copyWith(color: widget.subtitleColor)),
                  ],
                ],
              ),
            ),
            if (button)
              ExcludeSemantics(
                child: IconButton(
                  tooltip: tr('Что это', 'What it is'),
                  onPressed: () => setState(() => _open = !_open),
                  icon: Icon(Icons.info_outline_rounded, color: context.c.text2, size: 19),
                  padding: EdgeInsets.zero,
                  style: const ButtonStyle(tapTargetSize: MaterialTapTargetSize.shrinkWrap),
                  constraints: BoxConstraints.tightFor(width: onComputer ? 32 : 44, height: onComputer ? 32 : 44),
                ),
              ),
            if (widget.value != null)
              Padding(
                padding: const EdgeInsets.only(left: 12),
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 160),
                  child: Text(widget.value!, textAlign: TextAlign.end, style: Styles.small(context)),
                ),
              ),
            if (widget.trailing != null)
              Padding(
                padding: EdgeInsets.only(left: button ? 4 : 12),
                child: widget.trailing,
              )
            else if (widget.onTap != null)
              Padding(
                padding: const EdgeInsets.only(left: 6),
                child: Icon(Icons.chevron_right_rounded, color: context.c.text2, size: 22),
              ),
          ],
        ),
      ),
    ),
  );
}

/// A row that the person can take away. A remote does not reach a button inside a row, so on a television the row asks.
class RemoveTile extends StatelessWidget {
  const RemoveTile(this.title, {super.key, this.subtitle, required this.onRemove});
  final String title;
  final String? subtitle;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final what = tr('Убрать $title', 'Remove $title');
    final cross = Icon(Icons.close_rounded, color: context.c.text2, size: 22);
    return RowTile(
      title,
      subtitle: subtitle,
      trailing: onTv ? cross : IconButton(tooltip: what, onPressed: onRemove, icon: cross),
      onTap: !onTv
          ? null
          : () async {
              final sure = await confirm(context, title: '$what?', text: '', action: tr('Убрать', 'Remove'));
              if (sure) onRemove();
            },
    );
  }
}

class SwitchTile extends StatelessWidget {
  const SwitchTile(
    this.title, {
    super.key,
    this.subtitle,
    this.about,
    this.leading,
    this.color,
    required this.on,
    required this.onChanged,
  });
  final String title;
  final String? subtitle, about;
  final Widget? leading;
  final Color? color;
  final bool on;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) => MergeSemantics(
    child: RowTile(
      title,
      subtitle: subtitle,
      about: about,
      leading: leading,
      color: color,
      onTap: () => onChanged(!on),
      // for the remote the row is one thing
      trailing: ExcludeFocus(
        excluding: onTv,
        child: Switch(value: on, onChanged: onChanged),
      ),
    ),
  );
}

/// One line under the picture of the main screen.
class QuietLine extends StatelessWidget {
  const QuietLine(this.icon, this.text, {super.key, required this.warn, required this.onTap});
  final IconData icon;
  final String text;
  final bool warn;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final color = warn ? context.c.warn : context.c.text2;
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(12),
      child: ConstrainedBox(
        constraints: BoxConstraints(minHeight: onComputer ? 32 : 44),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(icon, size: 17, color: color),
            const SizedBox(width: 8),
            Flexible(
              child: Text(
                text,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: Styles.small(context).copyWith(color: color),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// One of several: a mark on the right, the way phones show it.
class ChoiceTile extends StatelessWidget {
  const ChoiceTile(
    this.title, {
    super.key,
    this.subtitle,
    this.leading,
    required this.selected,
    required this.onTap,
    this.enabled = true,
    this.trailing,
  });
  final String title;
  final String? subtitle;
  final Widget? leading, trailing;
  final bool selected, enabled;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    inMutuallyExclusiveGroup: true,
    checked: selected,
    enabled: enabled,
    child: RowTile(
      title,
      subtitle: subtitle,
      leading: leading,
      color: enabled ? null : context.c.text2,
      onTap: enabled ? onTap : null,
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          ?trailing,
          SizedBox(width: 24, child: selected ? Icon(Icons.check_rounded, color: context.c.ok, size: 24) : null),
        ],
      ),
    ),
  );
}

/// For a key and a log. Windows knows no font by the name of "monospace".
const monospace = TextStyle(fontFamily: 'Consolas', fontFamilyFallback: ['Menlo', 'DejaVu Sans Mono', 'monospace']);

/// One of two, and what is below depends on it.
class TwoWays extends StatelessWidget {
  const TwoWays(this.one, this.two, {super.key, required this.second, required this.onChanged});
  final String one, two;
  final bool second;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    Widget side(String title, bool value) => Expanded(
      child: Semantics(
        container: true,
        button: true,
        selected: second == value,
        child: Material(
          color: second == value ? context.c.bg : Colors.transparent,
          borderRadius: BorderRadius.circular(11),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: () => onChanged(value),
            child: Padding(
              padding: EdgeInsets.symmetric(vertical: onComputer ? 9 : 12),
              child: Text(
                title,
                textAlign: TextAlign.center,
                style: Styles.row.copyWith(color: second == value ? null : context.c.text2),
              ),
            ),
          ),
        ),
      ),
    );
    return Container(
      padding: const EdgeInsets.all(3),
      decoration: BoxDecoration(color: context.c.surface2, borderRadius: BorderRadius.circular(14)),
      child: Row(children: [side(one, false), side(two, true)]),
    );
  }
}

class BigButton extends StatelessWidget {
  const BigButton(
    this.text, {
    super.key,
    required this.onPressed,
    this.quiet = false,
    this.busy = false,
    this.first = false,
    this.color,
  });
  final String text;
  final VoidCallback? onPressed;
  final bool quiet, busy;
  final bool first; // the remote of a television starts here
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final child = busy
        ? SizedBox.square(
            dimension: 22,
            child: CircularProgressIndicator(strokeWidth: 2.5, color: quiet ? context.c.text : context.c.onAccent),
          )
        : Text(text, textAlign: TextAlign.center);
    final style = ButtonStyle(
      minimumSize: WidgetStatePropertyAll(Size.fromHeight(onComputer ? 46 : 54)),
      shape: WidgetStatePropertyAll(RoundedRectangleBorder(borderRadius: BorderRadius.circular(16))),
      textStyle: WidgetStatePropertyAll(
        TextStyle(fontFamily: 'Golos', fontSize: onComputer ? 15 : 16.5, fontWeight: FontWeight.w600),
      ),
    );
    final press = busy ? () {} : onPressed;
    if (!quiet) {
      return FilledButton(
        autofocus: first && onTv,
        onPressed: press,
        style: color == null
            ? style
            : style.copyWith(
                backgroundColor: WidgetStatePropertyAll(color),
                foregroundColor: WidgetStatePropertyAll(context.c.bg),
              ),
        child: child,
      );
    }
    return OutlinedButton(
      autofocus: first && onTv,
      onPressed: press,
      style: style.copyWith(
        foregroundColor: WidgetStateProperty.resolveWith(
          (s) => s.contains(WidgetState.disabled) ? context.c.track : color ?? context.c.text,
        ),
        backgroundColor: WidgetStatePropertyAll(context.c.surface),
        side: const WidgetStatePropertyAll(BorderSide.none),
      ),
      child: child,
    );
  }
}

/// The sign of the product: a V on a dark square.
class Logo extends StatelessWidget {
  const Logo({super.key, this.size = 30});
  final double size;

  @override
  Widget build(BuildContext context) => ExcludeSemantics(
    child: Container(
      width: size,
      height: size,
      decoration: BoxDecoration(color: context.c.accent, borderRadius: BorderRadius.circular(size * 0.28)),
      child: CustomPaint(painter: VMark(context.c.onAccent)),
    ),
  );
}

class VMark extends CustomPainter {
  const VMark(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final s = size.width / 64;
    canvas.drawPath(
      Path()
        ..moveTo(19 * s, 20 * s)
        ..lineTo(32 * s, 45 * s)
        ..lineTo(45 * s, 20 * s),
      Paint()
        ..color = color
        ..style = PaintingStyle.stroke
        ..strokeWidth = 8 * s
        ..strokeCap = StrokeCap.round
        ..strokeJoin = StrokeJoin.round,
    );
  }

  @override
  bool shouldRepaint(VMark old) => old.color != color;
}

void say(BuildContext context, String text) => ScaffoldMessenger.of(context)
  ..hideCurrentSnackBar()
  ..showSnackBar(
    SnackBar(content: Text(text), width: context.getInheritedWidgetOfExactType<Wide>()?.wide ?? false ? 460 : null),
  );

Future<bool> confirm(
  BuildContext context, {
  required String title,
  required String text,
  required String action,
  bool danger = true,
}) async =>
    await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(title, style: Styles.sheet),
        content: Text(text, style: Styles.body(context)),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: Text(tr('Отмена', 'Cancel'))),
          TextButton(
            autofocus: onTv && !danger,
            onPressed: () => Navigator.pop(context, true),
            child: Text(action, style: danger ? TextStyle(color: context.c.danger) : null),
          ),
        ],
      ),
    ) ??
    false;

void chooseOne<T>(BuildContext context, String title, Map<T, String> options, T now, ValueChanged<T> done) =>
    showSheet<void>(
      context,
      (context) => SingleChildScrollView(
        padding: EdgeInsets.fromLTRB(20, 24, 20, MediaQuery.viewPaddingOf(context).bottom),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(title, style: Styles.sheet),
            const SizedBox(height: 14),
            Rows([
              for (final option in options.entries)
                ChoiceTile(
                  option.value,
                  selected: option.key == now,
                  onTap: () {
                    Navigator.pop(context);
                    done(option.key);
                  },
                ),
            ]),
          ],
        ),
      ),
    );

/// Asks for one line of text; null when cancelled. [check] returns what is wrong, or null.
Future<String?> askText(
  BuildContext context, {
  required String title,
  required String action,
  String value = '',
  String? hint,
  String? help,
  int lines = 1,
  bool secret = false,
  Future<String?> Function(String)? check,
}) => showSheet<String>(
  context,
  (_) => _TextSheet(
    title: title,
    action: action,
    value: value,
    hint: hint,
    help: help,
    lines: lines,
    secret: secret,
    check: check,
  ),
);

class _TextSheet extends StatefulWidget {
  const _TextSheet({
    required this.title,
    required this.action,
    required this.value,
    this.hint,
    this.help,
    required this.lines,
    this.secret = false,
    this.check,
  });
  final String title, action, value;
  final String? hint, help;
  final int lines;
  final bool secret; // a password
  final Future<String?> Function(String)? check;

  @override
  State<_TextSheet> createState() => _TextSheetState();
}

class _TextSheetState extends State<_TextSheet> {
  late final _text = TextEditingController(text: widget.value);
  String? _error;
  bool _busy = false;

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  Future<void> _done() async {
    if (_busy) return;
    final text = widget.secret ? _text.text : _text.text.trim();
    setState(() => _busy = true);
    final error = await widget.check?.call(text);
    if (!mounted) return;
    setState(() => _busy = false);
    error == null ? Navigator.pop(context, text) : setState(() => _error = error);
  }

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.fromLTRB(
      20,
      24,
      20,
      // an iPhone says for a moment that a keyboard on its way out is less than nothing
      20 + math.max(0, MediaQuery.viewInsetsOf(context).bottom) + MediaQuery.viewPaddingOf(context).bottom,
    ),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(widget.title, style: Styles.sheet),
        const SizedBox(height: 14),
        TextField(
          controller: _text,
          autofocus: true,
          minLines: 1,
          maxLines: widget.lines,
          autocorrect: false,
          obscureText: widget.secret,
          enableSuggestions: !widget.secret,
          keyboardType: widget.lines > 1 ? TextInputType.multiline : TextInputType.text,
          onSubmitted: widget.lines > 1 ? null : (_) => _done(),
          decoration: InputDecoration(
            hintText: widget.hint,
            errorText: _error,
            errorMaxLines: 3,
            helperText: widget.help,
            helperMaxLines: 4,
          ),
        ),
        const SizedBox(height: 16),
        BigButton(widget.action, busy: _busy, onPressed: _done),
      ],
    ),
  );
}
