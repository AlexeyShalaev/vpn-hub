import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vpnhub/i18n.dart';
import 'package:vpnhub/main.dart';
import 'package:vpnhub/model.dart';
import 'package:vpnhub/native.dart';
import 'package:vpnhub/screens/ai.dart';
import 'package:vpnhub/ui.dart';

import 'app_test.dart' show Phone, hub, profile, server;

typedef Json = Map<String, dynamic>;

/// The page that lets an AI look after the VPN. The command line itself is tested in core/desktop/terminal_ai_test.go.
void main() {
  WidgetController.hitTestWarningShouldBeFatal = true;
  final usual = Native.service;
  late Phone phone;
  late List<(String, String)> asked; // the command, and what it reads
  late Map<String, Json Function()> answers;
  String? copied;

  const plan = <String, dynamic>{
    'commands': [
      {'command': 'need youtube auto', 'changes': true},
      {'command': 'settings block-ads on', 'changes': false},
    ],
    'reconnects': true,
    'days': 30,
    'vpnBytesBefore': 12 << 30,
    'vpnBytesAfter': 4 << 30,
    'moves': [
      {
        'name': 'YouTube',
        'bytes': 8 << 30,
        'from': {'way': 'vpn', 'city': null, 'own': null},
        'to': {
          'way': 'city',
          'city': {'name': 'Варшава'},
          'own': null,
        },
      },
    ],
  };

  Json programs({bool on = false}) => {
    'programs': [
      {
        'id': 'lmstudio',
        'name': 'LM Studio',
        'connected': on,
        'readOnly': false,
        'needsRestart': false,
        'files': <String>[],
      },
      {'id': 'jan', 'name': 'Jan', 'connected': false, 'readOnly': false, 'needsRestart': true, 'files': <String>[]},
    ],
  };

  setUp(() {
    onComputer = true;
    onIPhone = false;
    asked = [];
    copied = null;
    answers = {'assistants': programs, 'plan -': () => plan};
    phone = Phone(
      {
        'hubs': [hub('a', 'Дом')],
        'active': 'a',
      },
      {
        'a': profile([server('s1', 'Амстердам')]),
      },
    );
    Native.service = (method, args) async {
      if (method != 'terminal') return phone.answer(MethodCall(method, args));
      final ask = args! as Map<String, Object>;
      final line = (ask['args']! as List<String>).join(' ');
      asked.add((line, ask['in']! as String));
      expect(ask['language'], 'ru');
      return answers[line]!();
    };
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.setData') copied = (call.arguments as Map)['text'] as String;
        return call.method == 'Clipboard.getData' && copied != null ? {'text': copied} : null;
      },
    );
  });
  tearDown(() {
    onComputer = false;
    Native.service = usual;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      null,
    );
  });

  Future<void> wait(WidgetTester tester) async {
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Future<void> tap(WidgetTester tester, Finder what) async {
    await tester.ensureVisible(what);
    await tester.pump();
    await tester.tap(what);
    await wait(tester);
  }

  Future<AppModel> open(WidgetTester tester) async {
    tester.view.physicalSize = const Size(340 * 2, 900 * 2);
    tester.view.devicePixelRatio = 2;
    addTearDown(tester.view.reset);
    final model = AppModel();
    await model.load();
    chosenLanguage = 'ru';
    await tester.pumpWidget(VpnHubApp(model));
    addTearDown(() => tester.pumpWidget(const SizedBox()));
    await wait(tester);
    await tap(tester, find.byTooltip('Настройки'));
    await tap(tester, find.text('Помощник с ИИ'));
    return model;
  }

  testWidgets('a program is connected with a switch', (tester) async {
    await open(tester);
    await tap(tester, find.text('Скопировать просьбу'));
    expect(copied, 'Выполни vpnhub ai и помоги мне с VPN');

    answers['assistants connect lmstudio'] = () {
      answers['assistants'] = () => programs(on: true);
      return programs(on: true);
    };
    await tap(tester, find.text('LM Studio'));
    expect(find.text('LM Studio подключён'), findsOneWidget);
    expect(tester.widgetList<SwitchTile>(find.byType(SwitchTile)).first.on, isTrue);

    answers['assistants connect jan'] = () => {
      'error': {'code': 'not_changed', 'message': 'в файле есть комментарии'},
    };
    await tap(tester, find.text('Jan'));
    expect(find.text('В файле есть комментарии'), findsOneWidget);
    answers['assistants connect jan'] = programs;
    await tap(tester, find.text('Jan'));
    expect(find.text('Готово. Закройте Jan совсем и откройте снова'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('a chat gets the question, and its answer becomes a plan', (tester) async {
    await open(tester);
    answers['ai --chat'] = () => {'guide': 'инструкция\n```json\n{"cities": []}\n```', 'version': '1'};
    await tap(tester, find.text('1. Скопировать вопрос'));
    expect(copied, startsWith('инструкция'));
    await tester.pump(const Duration(seconds: 5)); // the message covers the button of the next page
    await wait(tester);

    await tap(tester, find.text('2. Вставить ответ'));
    expect(tester.widget<TextField>(find.byType(TextField)).controller!.text, '', reason: 'it was the question');
    answers['plan -'] = () => {
      'error': {'code': 'bad_plan', 'message': 'команда 1, «привет»: в план входят только: need'},
    };
    await tester.enterText(find.byType(TextField), 'привет');
    await tap(tester, find.text('Показать, что изменится'));
    expect(find.textContaining('Команда 1, «привет»'), findsOneWidget);

    answers['plan -'] = () => plan;
    await tester.enterText(find.byType(TextField), '```\nneed youtube auto\n```');
    await tap(tester, find.text('Показать, что изменится'));
    expect(find.text('Что изменится'), findsOneWidget);
    expect(find.text('через VPN → Варшава'), findsOneWidget);
    expect(find.textContaining('12,0 ГБ. С этими правилами было бы 4,0 ГБ'), findsOneWidget);
    expect(find.text('Уже так'), findsOneWidget);
    expect(asked.map((a) => a.$1), isNot(contains('apply - --yes')), reason: 'nothing before the button');

    answers['apply - --yes'] = () => {
      'error': {'code': 'taken_back', 'message': 'с этими изменениями VPN не заработал'},
    };
    await tap(tester, find.text('Сделать так'));
    expect(find.text('С этими изменениями VPN не заработал'), findsOneWidget);
    answers['apply - --yes'] = () {
      phone.profiles['n'] = {'commands': <String>[]}; // the mock cuts "last-plan" like "profile-n"
      return {...plan, 'applied': true};
    };
    await tap(tester, find.text('Сделать так'));
    expect(asked.lastWhere((a) => a.$1 == 'apply - --yes').$2, '```\nneed youtube auto\n```');
    expect(find.byType(PlanScreen), findsNothing);

    answers['undo'] = () {
      phone.profiles.remove('n');
      return {'undone': <String>[]};
    };
    await tap(tester, find.text('Вернуть как было'));
    await tap(tester, find.text('Вернуть'));
    expect(asked.map((a) => a.$1), contains('undo'));
    expect(find.text('Вернуть как было'), findsNothing);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('the page works without the service, and a phone does not have it', (tester) async {
    answers['assistants'] = () => throw PlatformException(code: 'helper ended');
    await open(tester);
    expect(find.text('Пока ни одной'), findsOneWidget);
    answers['ai --chat'] = () => throw PlatformException(code: 'failed', message: 'EOF');
    await tap(tester, find.text('1. Скопировать вопрос'));
    expect(find.text('Не получилось. Попробуйте ещё раз'), findsOneWidget);
    expect(commandTrouble(PlatformException(code: 'command', message: 'нет')), 'Нет');
    await tester.pump(const Duration(seconds: 5));
  });
}
