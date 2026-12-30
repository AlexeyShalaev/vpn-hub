import 'package:material_ui/material_ui.dart';

import 'i18n.dart';
import 'main.dart';
import 'model.dart';
import 'native.dart';
import 'ui.dart';

/// What the owner of a hub says to everybody.
class Notice {
  Notice._(Map<String, dynamic> j)
    : id = j['id'] as String,
      text = j['text'] as String,
      at = _time(j['at'] as num),
      until = _time(j['until'] as num);

  static DateTime _time(num seconds) => DateTime.fromMillisecondsSinceEpoch((seconds * 1000).round());

  /// Null when there is none, or when a newer hub says it in a way that this version does not know.
  static Notice? read(Object? j) {
    try {
      return j == null ? null : Notice._(j as Map<String, dynamic>);
    } on TypeError {
      return null;
    }
  }

  final String id, text;
  final DateTime at, until;
}

extension Notices on AppModel {
  /// Null when there is none now, or when the person has closed it.
  Notice? notice(Hub hub) => switch (profile(hub)?.notice) {
    final said? when said.id != hub.heard && DateTime.now().isBefore(said.until) => said,
    _ => null,
  };

  Future<void> closeNotice(Hub hub, Notice notice) => change(() => hub.heard = notice.id, reconnect: false);
}

/// The announcements on the main screen, those of the chosen hub first.
class NoticeCards extends StatelessWidget {
  const NoticeCards({super.key});

  @override
  Widget build(BuildContext context) {
    final model = context.model, active = model.active;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final hub in [?active, ...model.hubs.where((h) => h != active)])
          if (model.notice(hub) case final notice?)
            Padding(
              padding: const EdgeInsets.only(top: 12),
              child: ToldCard(
                quiet: true,
                onClose: () => model.closeNotice(hub, notice),
                TextSpan(
                  text: '${model.hubs.length > 1 ? hub.name : tr('Владелец VPN', 'The owner of the VPN')}\n',
                  style: const TextStyle(fontWeight: FontWeight.w700),
                  children: [
                    TextSpan(
                      text: notice.text,
                      style: const TextStyle(fontWeight: FontWeight.w400),
                    ),
                    if (onTv) TextSpan(text: '\n${tr('Понятно', 'Got it')}'),
                  ],
                ),
              ),
            ),
      ],
    );
  }
}

/// Something to read once. A tap opens what it is about, when there is such a thing.
class ToldCard extends StatelessWidget {
  const ToldCard(this.text, {super.key, this.quiet = false, this.onTap, required this.onClose});
  final InlineSpan text;
  final VoidCallback? onTap;
  final VoidCallback onClose;

  /// Without the colour of the line past the VPN: it is about something else.
  final bool quiet;

  @override
  Widget build(BuildContext context) => Material(
    color: quiet ? context.c.surface : context.c.directBg,
    borderRadius: BorderRadius.circular(12),
    clipBehavior: Clip.antiAlias,
    child: InkWell(
      onTap: onTap == null && !onTv
          ? null
          : () {
              onClose();
              onTap?.call();
            },
      child: Row(
        children: [
          const SizedBox(width: 14),
          Expanded(
            child: Padding(
              padding: const EdgeInsets.symmetric(vertical: 10),
              child: Text.rich(text, style: Styles.small(context).copyWith(color: _ink(context), height: 1.3)),
            ),
          ),
          if (onTv) // a remote does not reach a button inside a line, and the line itself is enough
            const SizedBox(width: 14)
          else
            IconButton(
              tooltip: tr('Понятно', 'Got it'),
              onPressed: onClose,
              icon: Icon(Icons.close_rounded, size: 20, color: _ink(context)),
            ),
        ],
      ),
    ),
  );

  Color _ink(BuildContext context) => quiet ? context.c.text : context.c.onDirectBg;
}
