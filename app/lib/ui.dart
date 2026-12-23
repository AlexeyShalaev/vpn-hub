import 'package:material_ui/material_ui.dart';

import 'i18n.dart';

/// Colours of the panel, frontend/src/styles.css.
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
  });

  final Color bg, surface, surface2, border, text, text2, accent, onAccent, ok, warn, danger, track;

  static const light = Palette(
    bg: Color(0xfff4f4f6),
    surface: Color(0xffffffff),
    surface2: Color(0xfff0f1f3),
    border: Color(0xffe7e8eb), //
    text: Color(0xff191a1e),
    text2: Color(0xff565a62),
    accent: Color(0xff202227),
    onAccent: Color(0xffffffff),
    ok: Color(0xff1f7d52),
    warn: Color(0xff8a6110),
    danger: Color(0xffb93c32),
    track: Color(0xffc3c6cc),
  );
  static const dark = Palette(
    bg: Color(0xff101116),
    surface: Color(0xff181a1f),
    surface2: Color(0xff22252b),
    border: Color(0x16ffffff), //
    text: Color(0xfff0f1f4),
    text2: Color(0xffa4a8b0),
    accent: Color(0xffeceef1),
    onAccent: Color(0xff16171b),
    ok: Color(0xff48bb8b),
    warn: Color(0xffd3a24e),
    danger: Color(0xffe36b60),
    track: Color(0xff3a3f48),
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
    scaffoldBackgroundColor: c.bg,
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
    dialogTheme: DialogThemeData(backgroundColor: c.surface, surfaceTintColor: Colors.transparent),
    switchTheme: SwitchThemeData(
      thumbColor: WidgetStatePropertyAll(brightness == Brightness.light ? c.surface : c.text),
      trackColor: WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? c.ok : c.track),
      trackOutlineColor: const WidgetStatePropertyAll(Colors.transparent),
    ),
  );
}

/// A screen with a way back, a title and a list; [bottom] stays in place above the keyboard.
class Page2 extends StatelessWidget {
  const Page2({super.key, required this.title, required this.children, this.bottom, this.intro, this.onRefresh});
  final String title;
  final String? intro;
  final List<Widget> children;
  final Widget? bottom;
  final Future<void> Function()? onRefresh;

  @override
  Widget build(BuildContext context) {
    final list = ListView(
      padding: const EdgeInsets.fromLTRB(20, 4, 20, 24),
      children: [
        Semantics(header: true, child: Text(title, style: Styles.title)),
        if (intro != null) ...[const SizedBox(height: 8), Text(intro!, style: Styles.body(context))],
        const SizedBox(height: 20),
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
}

abstract final class Styles {
  static const title = TextStyle(fontSize: 28, fontWeight: FontWeight.w600, letterSpacing: -0.4, height: 1.2);
  static const row = TextStyle(fontSize: 17, fontWeight: FontWeight.w500, height: 1.3);
  static TextStyle body(BuildContext context) => TextStyle(fontSize: 16, height: 1.4, color: context.c.text2);
  static TextStyle small(BuildContext context) => TextStyle(fontSize: 14, height: 1.35, color: context.c.text2);
}

/// Rows on one white card, with lines between them.
class Rows extends StatelessWidget {
  const Rows(this.children, {super.key, this.title, this.note});
  final List<Widget> children;
  final String? title, note;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 20),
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
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(18),
            side: BorderSide(color: context.c.border),
          ),
          child: Column(
            children: [
              for (final (i, child) in children.indexed) ...[
                if (i > 0) Divider(height: 1, thickness: 1, indent: 18, color: context.c.border),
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

class RowTile extends StatelessWidget {
  const RowTile(
    this.title, {
    super.key,
    this.subtitle,
    this.value,
    this.leading,
    this.trailing,
    this.onTap,
    this.color,
    this.subtitleColor,
  });
  final String title;
  final String? subtitle, value;
  final Widget? leading, trailing;
  final VoidCallback? onTap;
  final Color? color, subtitleColor;

  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    child: ConstrainedBox(
      constraints: const BoxConstraints(minHeight: 60),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(18, 10, 14, 10),
        child: Row(
          children: [
            if (leading != null) ...[leading!, const SizedBox(width: 14)],
            Expanded(
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(title, style: Styles.row.copyWith(color: color)),
                  if (subtitle != null) ...[
                    const SizedBox(height: 2),
                    Text(subtitle!, style: Styles.small(context).copyWith(color: subtitleColor)),
                  ],
                ],
              ),
            ),
            if (value != null)
              Padding(
                padding: const EdgeInsets.only(left: 12),
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 160),
                  child: Text(value!, textAlign: TextAlign.end, style: Styles.small(context).copyWith(fontSize: 15)),
                ),
              ),
            if (trailing != null)
              Padding(padding: const EdgeInsets.only(left: 12), child: trailing)
            else if (onTap != null)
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

class SwitchTile extends StatelessWidget {
  const SwitchTile(this.title, {super.key, this.subtitle, this.leading, required this.on, required this.onChanged});
  final String title;
  final String? subtitle;
  final Widget? leading;
  final bool on;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) => MergeSemantics(
    child: RowTile(
      title,
      subtitle: subtitle,
      leading: leading,
      onTap: () => onChanged(!on),
      trailing: Switch(value: on, onChanged: onChanged),
    ),
  );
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

class BigButton extends StatelessWidget {
  const BigButton(this.text, {super.key, required this.onPressed, this.quiet = false, this.busy = false, this.color});
  final String text;
  final VoidCallback? onPressed;
  final bool quiet, busy;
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
      minimumSize: const WidgetStatePropertyAll(Size.fromHeight(54)),
      shape: WidgetStatePropertyAll(RoundedRectangleBorder(borderRadius: BorderRadius.circular(16))),
      textStyle: const WidgetStatePropertyAll(
        TextStyle(fontFamily: 'Golos', fontSize: 17, fontWeight: FontWeight.w600),
      ),
    );
    final press = busy ? () {} : onPressed;
    if (!quiet) return FilledButton(onPressed: press, style: style, child: child);
    return OutlinedButton(
      onPressed: press,
      style: style.copyWith(
        foregroundColor: WidgetStateProperty.resolveWith(
          (s) => s.contains(WidgetState.disabled) ? context.c.track : color ?? context.c.text,
        ),
        backgroundColor: WidgetStatePropertyAll(context.c.surface),
        side: WidgetStatePropertyAll(BorderSide(color: context.c.border)),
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
  ..showSnackBar(SnackBar(content: Text(text)));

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
        title: Text(title, style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w600)),
        content: Text(text, style: Styles.body(context)),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: Text(tr('Отмена', 'Cancel'))),
          TextButton(
            onPressed: () => Navigator.pop(context, true),
            child: Text(action, style: danger ? TextStyle(color: context.c.danger) : null),
          ),
        ],
      ),
    ) ??
    false;

void chooseOne<T>(BuildContext context, String title, Map<T, String> options, T now, ValueChanged<T> done) =>
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (context) => SingleChildScrollView(
        padding: EdgeInsets.fromLTRB(20, 24, 20, MediaQuery.viewPaddingOf(context).bottom),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(title, style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w600)),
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
  Future<String?> Function(String)? check,
}) => showModalBottomSheet<String>(
  context: context,
  isScrollControlled: true,
  builder: (_) =>
      _TextSheet(title: title, action: action, value: value, hint: hint, help: help, lines: lines, check: check),
);

class _TextSheet extends StatefulWidget {
  const _TextSheet({
    required this.title,
    required this.action,
    required this.value,
    this.hint,
    this.help,
    required this.lines,
    this.check,
  });
  final String title, action, value;
  final String? hint, help;
  final int lines;
  final Future<String?> Function(String)? check;

  @override
  State<_TextSheet> createState() => _TextSheetState();
}

class _TextSheetState extends State<_TextSheet> {
  late final _text = TextEditingController(text: widget.value);
  String? _error;

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  Future<void> _done() async {
    final text = _text.text.trim();
    final error = await widget.check?.call(text);
    if (!mounted) return;
    error == null ? Navigator.pop(context, text) : setState(() => _error = error);
  }

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.fromLTRB(
      20,
      24,
      20,
      20 + MediaQuery.viewInsetsOf(context).bottom + MediaQuery.viewPaddingOf(context).bottom,
    ),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(widget.title, style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w600)),
        const SizedBox(height: 14),
        TextField(
          controller: _text,
          autofocus: true,
          minLines: 1,
          maxLines: widget.lines,
          autocorrect: false,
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
        BigButton(widget.action, onPressed: _done),
      ],
    ),
  );
}
