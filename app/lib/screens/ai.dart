import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n.dart';
import '../main.dart';
import '../native.dart';
import '../ui.dart';

String get aiTitle => tr('Помощник с ИИ', 'AI assistant');

String get _phrase => tr('Выполни vpnhub ai и помоги мне с VPN', 'Run vpnhub ai and help me with the VPN');

/// A program with AI on this computer, see core/cli/assistants.go.
typedef _Program = ({String id, String name, bool connected, bool restart});

/// Three ways to let an AI look after the VPN: one that runs commands, a program that is connected once, and any chat. All
/// of them do what the command line does, core/cli. Only on a computer.
class AiScreen extends StatefulWidget {
  const AiScreen({super.key});

  @override
  State<AiScreen> createState() => _AiScreenState();
}

class _AiScreenState extends State<AiScreen> {
  List<_Program>? _programs;
  bool _planned = false, _busy = false;

  @override
  void initState() {
    super.initState();
    _look();
  }

  Future<void> _look() async {
    var programs = const <_Program>[];
    var planned = false;
    try {
      final found = await Native.terminal(['assistants']);
      programs = [
        for (final p in (found['programs'] as List).cast<Map<String, dynamic>>())
          (
            id: p['id'] as String,
            name: p['name'] as String,
            connected: p['connected'] as bool,
            restart: p['needsRestart'] as bool,
          ),
      ];
      planned = (await Native.read('last-plan') ?? '').isNotEmpty;
    } on PlatformException {
      // the rest of the page works without them
    }
    if (mounted) {
      setState(() {
        _programs = programs;
        _planned = planned;
      });
    }
  }

  /// One at a time, and what went wrong is told in the words of the command line.
  Future<void> _do(Future<String?> Function() what) async {
    if (_busy) return;
    setState(() => _busy = true);
    String? told;
    try {
      told = await what();
    } on PlatformException catch (e) {
      told = commandTrouble(e);
    }
    await _look();
    if (!mounted) return;
    setState(() => _busy = false);
    if (told != null) say(context, told);
  }

  Future<String?> _connect(_Program one, bool on) async {
    await Native.terminal(['assistants', on ? 'connect' : 'disconnect', one.id]);
    if (!one.restart) return on ? tr('${one.name} подключён', '${one.name} is connected') : null;
    return tr(
      'Готово. Закройте ${one.name} совсем и откройте снова',
      'Done. Close ${one.name} completely and open it again',
    );
  }

  Future<String?> _copyForChat() async {
    final text = (await Native.terminal(['ai', '--chat']))['guide'] as String;
    await Clipboard.setData(ClipboardData(text: text));
    return tr(
      'Скопировано. Вставьте в чат и допишите, что нужно',
      'Copied. Paste it into the chat and add what you need',
    );
  }

  Future<void> _paste() async {
    final copied = (await Clipboard.getData(Clipboard.kTextPlain))?.text ?? '';
    if (!mounted) return;
    Map<String, dynamic>? plan;
    final answer = await askText(
      context,
      title: tr('Ответ чата', 'The answer of the chat'),
      action: tr('Показать, что изменится', 'Show what changes'),
      // the question itself is what was copied last when nobody has copied an answer yet
      value: copied.contains('```json\n{') ? '' : copied,
      help: tr(
        'Вставьте ответ целиком или только команды из него',
        'Paste the whole answer or only the commands in it',
      ),
      lines: 8,
      check: (text) async {
        try {
          plan = await Native.terminal(['plan', '-'], input: text);
          return null;
        } on PlatformException catch (e) {
          return commandTrouble(e);
        }
      },
    );
    if (answer == null || plan == null || !mounted) return;
    await Navigator.push(context, MaterialPageRoute<void>(builder: (_) => PlanScreen(answer, plan!)));
    await _look();
  }

  Future<String?> _undo() async {
    final sure = await confirm(
      context,
      title: tr('Вернуть как было?', 'Go back?'),
      text: tr(
        'Отменится последний план помощника. То, что вы поменяли после него, останется.',
        'The last plan of the assistant is taken back. What you have changed since then stays.',
      ),
      action: tr('Вернуть', 'Go back'),
      danger: false,
    );
    if (!sure) return null;
    await Native.terminal(['undo']);
    return tr('Всё как было', 'Everything is as before');
  }

  @override
  Widget build(BuildContext context) {
    final model = context.model, programs = _programs;
    return Page2(
      title: aiTitle,
      intro: tr(
        'ИИ посмотрит, что занимает VPN и почему сайт не открывается, и предложит правила. Вы увидите, что изменится, и сможете всё вернуть.',
        'An AI looks at what uses the VPN and why a site does not open, and proposes rules. You see what changes and can take it back.',
      ),
      children: [
        Rows(title: tr('В терминале или редакторе', 'In a terminal or an editor'), [
          RowTile(
            tr('Скопировать просьбу', 'Copy what to say'),
            subtitle: tr(
              '«$_phrase». Для Claude Code, Codex, opencode и расширений VS Code',
              '"$_phrase". For Claude Code, Codex, opencode and extensions of VS Code',
            ),
            trailing: const Icon(Icons.copy_rounded, size: 19),
            onTap: () async {
              await Clipboard.setData(ClipboardData(text: _phrase));
              if (context.mounted) say(context, tr('Скопировано', 'Copied'));
            },
          ),
        ]),
        if (programs != null)
          Rows(
            title: tr('Программа на компьютере', 'A program on this computer'),
            note: programs.isEmpty
                ? null
                : tr(
                    'Подключите один раз и просите в самой программе. Модель должна уметь пользоваться инструментами.',
                    'Connect it once and ask in the program itself. The model has to be able to use tools.',
                  ),
            [
              for (final one in programs)
                SwitchTile(one.name, on: one.connected, onChanged: (on) => _do(() => _connect(one, on))),
              if (programs.isEmpty)
                RowTile(
                  tr('Пока ни одной', 'None yet'),
                  subtitle: tr(
                    'Здесь появятся Claude Desktop, LM Studio, Cursor и Jan, если их установить',
                    'Claude Desktop, LM Studio, Cursor and Jan appear here when they are installed',
                  ),
                ),
            ],
          ),
        Rows(title: tr('Любой чат', 'Any chat'), [
          RowTile(
            tr('1. Скопировать вопрос', '1. Copy the question'),
            subtitle: tr(
              'Инструкция и всё о вашем VPN одним текстом',
              'Instructions and all about your VPN in one text',
            ),
            trailing: const Icon(Icons.copy_rounded, size: 19),
            onTap: _busy ? null : () => _do(_copyForChat),
          ),
          RowTile(
            tr('2. Вставить ответ', '2. Paste the answer'),
            subtitle: tr('Сначала покажем, что изменится', 'First you see what changes'),
            onTap: _busy ? null : _paste,
          ),
        ]),
        if (_planned)
          Rows([
            RowTile(
              tr('Вернуть как было', 'Go back'),
              subtitle: tr('Отменить последний план помощника', 'Take back the last plan of the assistant'),
              onTap: _busy ? null : () => _do(_undo),
            ),
          ]),
        if (!model.usage)
          Rows([
            SwitchTile(
              tr('Считать трафик по сервисам', 'Count the traffic of services'),
              subtitle: tr('Иначе ИИ не узнает, что занимает VPN', 'Or the AI does not know what uses the VPN'),
              on: false,
              onChanged: (on) => model.count(on: on),
            ),
          ]),
        Text(
          tr(
            'ИИ увидит названия сайтов, которые вы открывали. Если он работает через интернет, их увидит и его разработчик; модель на вашем компьютере никуда их не отправляет. Ключей, паролей и адресов серверов в ответах нет.',
            'The AI sees the names of sites that you have opened. When it works over the internet, its developer sees them too; a model on your computer sends them nowhere. Keys, passwords and addresses of servers are never told.',
          ),
          style: Styles.small(context),
        ),
      ],
    );
  }
}

/// What the command line has said about a mistake, in the language of the app.
String commandTrouble(PlatformException e) => e.code == 'command' && e.message != null
    ? e.message![0].toUpperCase() + e.message!.substring(1)
    : tr('Не получилось. Попробуйте ещё раз', 'It did not work. Try again');

/// What would change, before it does.
class PlanScreen extends StatefulWidget {
  const PlanScreen(this.answer, this.plan, {super.key});
  final String answer;
  final Map<String, dynamic> plan;

  @override
  State<PlanScreen> createState() => _PlanScreenState();
}

class _PlanScreenState extends State<PlanScreen> {
  bool _busy = false;
  String? _trouble;

  Future<void> _apply() async {
    setState(() {
      _busy = true;
      _trouble = null;
    });
    try {
      await Native.terminal(['apply', '-', '--yes'], input: widget.answer);
    } on PlatformException catch (e) {
      if (!mounted) return;
      return setState(() {
        _busy = false;
        _trouble = commandTrouble(e);
      });
    }
    if (!mounted) return;
    say(context, tr('Готово. Вернуть как было можно здесь же', 'Done. You can go back on this page'));
    Navigator.pop(context);
  }

  static String _where(Map<String, dynamic> way) => switch (way['way']) {
    'direct' => tr('напрямую', 'direct'),
    'blocked' => tr('закрыт', 'blocked'),
    'city' => switch ((way['city'] as Map?)?['name']) {
      final String name && != '' => name,
      _ => tr('свой город', 'its own city'),
    },
    'own' => way['own'] as String? ?? tr('свой файл', 'your own file'),
    _ => tr('через VPN', 'through the VPN'),
  };

  @override
  Widget build(BuildContext context) {
    final plan = widget.plan;
    final steps = (plan['commands'] as List).cast<Map<String, dynamic>>();
    final moves = (plan['moves'] as List).cast<Map<String, dynamic>>();
    final changes = steps.any((s) => s['changes'] as bool);
    final before = bytes(plan['vpnBytesBefore'] as num), after = bytes(plan['vpnBytesAfter'] as num);
    return Page2(
      title: tr('Что изменится', 'What changes'),
      intro: changes ? null : tr('Ничего: всё уже так и есть.', 'Nothing: it is all like that already.'),
      bottom: changes ? BigButton(tr('Сделать так', 'Do it'), busy: _busy, onPressed: _busy ? null : _apply) : null,
      children: [
        if (_trouble case final trouble?) ...[
          Text(trouble, style: Styles.body(context).copyWith(color: context.c.danger)),
          const SizedBox(height: 16),
        ],
        if (moves.isNotEmpty)
          Rows(
            title: tr('Пойдёт другим путём', 'Goes another way'),
            note: tr(
              'За ${plan['days']} дней через VPN прошло $before. С этими правилами было бы $after.',
              'In ${plan['days']} days $before went through the VPN. With these rules it would be $after.',
            ),
            [
              for (final move in moves.take(15))
                RowTile(
                  move['name'] as String,
                  subtitle:
                      '${_where(move['from'] as Map<String, dynamic>)} → ${_where(move['to'] as Map<String, dynamic>)}',
                  value: bytes(move['bytes'] as num),
                ),
              if (moves.length > 15) RowTile(tr('И ещё ${moves.length - 15}', 'And ${moves.length - 15} more')),
            ],
          ),
        Rows(
          title: tr('Команды помощника', 'Commands of the assistant'),
          note: plan['reconnects'] as bool
              ? tr('VPN переподключится, это несколько секунд.', 'The VPN connects again, which takes some seconds.')
              : null,
          [
            for (final step in steps)
              RowTile(
                step['command'] as String,
                subtitle: step['changes'] as bool ? null : tr('Уже так', 'It is like that already'),
              ),
          ],
        ),
      ],
    );
  }
}
