import 'check.dart';
import 'i18n.dart';
import 'model.dart';
import 'native.dart';
import 'others.dart';
import 'own.dart';
import 'words.dart';

/// "Help me": the app looks for the reason itself, and what it has found goes to the owner of the hub when the person
/// sends it.

/// The hub knows the same names, see services/help.py.
enum Trouble {
  service('service'), // the service of a computer does not answer
  revoked('revoked'), // never sent: this device has no hub any more
  access('access'), // the hub has no server ready for this device
  paused('paused'),
  limit('limit'),
  otherVpn('other_vpn'),
  listed('listed'), // the operator lets through only permitted sites
  entry('entry'), // the server before the city is silent
  city('city'), // the chosen city is silent, another one answers
  way('way'), // the chosen protocol is silent, another one answers
  offline('offline'), // neither a server nor the hub answers
  frozen('frozen'), // connections start and then stand still
  silent('silent'), // no server answers, the hub does
  stuck('stuck'), // servers answer, the VPN that is on does not work
  closed('closed'), // the VPN is off and the internet is closed without it
  off('off'),
  update('update'),
  fine('fine');

  const Trouble(this.code);
  final String code;
}

/// What the one button does.
enum Repair { none, again, turnOn, reconnect, auto, city, way, straight, update, cities, hubs, others, own }

/// With [server] when the button leads to a city.
typedef Finding = ({Trouble trouble, String title, String text, Repair repair, String button, String server});

/// Something that is known without trying the servers. Null when they have to be tried.
Finding? knownTrouble(AppModel model) {
  final status = model.status, hub = model.active, profile = model.profile(hub);
  Finding found(Trouble trouble, String title, String text, [Repair repair = Repair.none, String button = '']) =>
      (trouble: trouble, title: title, text: text, repair: repair, button: button, server: '');
  if (status.error == 'no_service') {
    return found(
      Trouble.service,
      tr('Служба VPN Hub не отвечает', 'The VPN Hub service does not answer'),
      tr(
        'Перезагрузите компьютер. Если не поможет, установите приложение заново.',
        'Restart the computer. If that does not help, install the app again.',
      ),
    );
  }
  if (hub == null && model.hubs.isEmpty) {
    return found(
      Trouble.access,
      tr('VPN пока не к чему подключаться', 'The VPN has nothing to connect to yet'),
      nothingYet(model),
      Repair.own,
      tr('Открыть свои подключения', 'Open your own connections'),
    );
  }
  if (profile?.revoked == true || status.error == 'no_hub') {
    return found(
      Trouble.revoked,
      trDevice('Телефон отключён от хаба', 'This phone was disconnected from the hub'),
      tr('Попросите у владельца новый код и подключитесь заново.', 'Ask the owner for a new code and connect again.'),
      Repair.hubs,
      tr('Открыть хабы', 'Open the hubs'),
    );
  }
  if (const ['both', 'theirs', 'names'].contains(status.beside) || (status.off && status.error == 'permission')) {
    final title = tr('Мешает другой VPN', 'Another VPN gets in the way');
    // what the person sees may have a name, what goes to the hub never has, see [helpFacts]
    if (status.others.where((o) => o.clashes).firstOrNull case final other?) {
      return found(
        Trouble.otherVpn,
        title,
        tr(
          'На этом компьютере включён ${other.name ?? 'ещё один VPN'}. Вместе с VPN Hub он работать не может.',
          '${other.name ?? 'One more VPN'} is on on this computer. It cannot work together with VPN Hub.',
        ),
        Repair.others,
        rivalText(other),
      );
    }
    return found(
      Trouble.otherVpn,
      title,
      onAndroid
          ? trDevice(
              'На телефоне включён ещё один VPN. Выключите его и «Постоянную VPN» в его настройках, потом попробуйте снова.',
              'One more VPN is on on this phone. Turn it off, and "Always-on VPN" in its settings too, then try again.',
            )
          : trDevice(
              'На телефоне включён ещё один VPN. Выключите его и попробуйте снова.',
              'One more VPN is on on this phone. Turn it off and try again.',
            ),
      status.off ? Repair.turnOn : Repair.again,
      status.off ? _turnOn : _again,
    );
  }
  if (status.listed) {
    return found(
      Trouble.listed,
      tr('Открываются только разрешённые сайты', 'Only permitted sites open'),
      tr(
        'Так сейчас сделал мобильный оператор, VPN тут ни при чём. Подключитесь к Wi-Fi.',
        'Your mobile operator does this now, it is not the VPN. Use Wi-Fi.',
      ),
      Repair.again,
      _again,
    );
  }
  if (hub == null || profile == null || model.ownFile(hub.server) != null) return null;
  final chosen = profile.servers.where((s) => s.id == hub.server).firstOrNull;
  final mine = chosen == null ? profile.servers : [chosen];
  if (mine.any((s) => s.ready)) return null;
  // nothing the person has chosen can be used; another city may be
  final other = chosen != null && hub.automatic(profile).any((s) => s.ready);
  final first = mine.where((s) => s.state == 'suspended').firstOrNull ?? mine.firstOrNull;
  final (trouble, title, text) = switch (first?.state) {
    'suspended' => (
      Trouble.limit,
      tr('Трафик на этот месяц закончился', 'No traffic left for this month'),
      '${first!.name}: ${usageText(first)}.',
    ),
    'paused' => (
      Trouble.paused,
      tr('Доступ на паузе', 'Your access is paused'),
      tr('Включить его может только владелец хаба.', 'Only the owner of the hub can turn it on again.'),
    ),
    null => (
      Trouble.access,
      tr('Для вас пока нет ни одного города', 'There is no city for you yet'),
      tr('Дать доступ может владелец хаба.', 'The owner of the hub can give you access.'),
    ),
    _ => (
      Trouble.access,
      tr('Город ещё не готов', 'The city is not ready'),
      '${first!.name}: ${stateText(first.state, first.reason)}.',
    ),
  };
  return found(
    trouble,
    title,
    other ? '$text ${tr('Другие города работают.', 'Other cities work.')}' : text,
    other ? Repair.auto : Repair.none,
    other ? _auto : '',
  );
}

/// The reason after every connection was tried.
Finding findTrouble(AppModel model, ConnectionCheck check) {
  if (knownTrouble(model) case final known?) return known;
  final status = model.status, hub = model.active!;
  Finding found(Trouble trouble, String title, String text, Repair repair, String button) =>
      (trouble: trouble, title: title, text: text, repair: repair, button: button, server: '');

  if (check.worked(model) == 0) {
    final newer = model.update != null;
    final (repair, button) = newer ? (Repair.update, _update) : (Repair.again, _again);
    if (check.frozen(model)) {
      return found(
        Trouble.frozen,
        tr('Эта сеть останавливает VPN', 'This network stops the VPN'),
        tr(
          'Подключение начинается, а данные не идут. ${otherNetwork()}',
          'Connections start, but no data comes. ${otherNetwork()}',
        ),
        repair,
        button,
      );
    }
    if (hub.isAlone) {
      return found(
        Trouble.silent,
        tr('Ни один ваш сервер не отвечает', 'None of your servers answers'),
        tr(
          'Проверьте, открываются ли сайты без VPN. Если да, ключ мог закончиться: попросите новый у того, кто его дал. ${otherNetwork()}',
          'Check whether sites open without the VPN. If they do, the key may have expired: ask for a new one where you got it. ${otherNetwork()}',
        ),
        repair,
        button,
      );
    }
    if (check.hub != true) {
      return found(
        Trouble.offline,
        tr('Похоже, нет интернета', 'There seems to be no internet'),
        tr(
          'Не отвечает ничего: ни серверы, ни сам хаб. ${onTv ? 'Проверьте Wi-Fi или кабель' : 'Проверьте Wi-Fi или включите мобильный интернет'}.',
          'Nothing answers, neither the servers nor the hub. Check the Wi-Fi or ${onTv ? 'the cable' : 'turn on mobile data'}.',
        ),
        Repair.again,
        _again,
      );
    }
    return found(
      Trouble.silent,
      tr('Ни один город не отвечает', 'No city answers'),
      tr(
        'Интернет есть, но до серверов отсюда не достучаться. ${otherNetwork()}',
        'There is internet, but the servers cannot be reached from here. ${otherNetwork()}',
      ),
      repair,
      button,
    );
  }
  if (!check.usable(model)) {
    final chosen = hub.server.isEmpty ? null : model.server(hub, hub.server);
    final other = chosen != null && check.answers(chosen) ? chosen : _another(model, check);
    if (other == chosen || (chosen == null && hub.server.isEmpty && !hub.skipped.contains(other.id))) {
      return found(
        Trouble.way,
        tr('Выбранный способ подключения не работает', 'The chosen way of connecting does not work'),
        tr('${other.name} отвечает, если подключаться иначе.', '${other.name} answers when connected another way.'),
        Repair.way,
        tr('Подключаться иначе', 'Connect another way'),
      );
    }
    return (
      trouble: Trouble.city,
      title: chosen == null
          ? tr('Выбранный город не отвечает', 'The chosen city does not answer')
          : tr('${chosen.name} не отвечает', '${chosen.name} does not answer'),
      text: tr('${other.name} работает, можно перейти туда.', '${other.name} works, you can go there.'),
      repair: Repair.city,
      button: _city(other),
      server: other.id,
    );
  }
  if (throughFails(model)) {
    return found(
      Trouble.entry,
      tr('Не отвечает первый из двух серверов', 'The first of the two servers does not answer'),
      tr('Город работает, если подключаться к нему прямо.', 'The city works when connected straight.'),
      Repair.straight,
      withoutSecondText,
    );
  }
  if (status.off) {
    return found(
      status.shut ? Trouble.closed : Trouble.off,
      tr('VPN выключен', 'The VPN is off'),
      status.shut
          ? tr(
              'Интернет без него закрыт: так выбрано в настройках. Серверы отвечают, VPN можно включить.',
              'The internet is closed without it: the settings say so. The servers answer, you can turn the VPN on.',
            )
          : tr('Серверы отвечают, его можно включить.', 'The servers answer, you can turn it on.'),
      Repair.turnOn,
      _turnOn,
    );
  }
  if (status.health == 'down' || status.error.isNotEmpty) {
    return found(
      Trouble.stuck,
      tr('VPN потерял связь', 'The VPN has lost its connection'),
      tr('Серверы отвечают, нужно подключиться заново.', 'The servers answer, it has to connect again.'),
      Repair.reconnect,
      tr('Подключиться заново', 'Connect again'),
    );
  }
  if (model.update != null) {
    return found(
      Trouble.update,
      tr('VPN работает, но приложение старое', 'The VPN works, but the app is old'),
      tr('В новой версии это могло быть уже исправлено.', 'The new version may have this repaired.'),
      Repair.update,
      _update,
    );
  }
  return found(
    Trouble.fine,
    tr('VPN работает', 'The VPN works'),
    tr(
      'Если что-то всё равно не открывается, попробуйте другой город.',
      'If something still does not open, try another city.',
    ),
    Repair.cities,
    tr('Сменить город', 'Change the city'),
  );
}

String get helpText => tr('Помогите мне', 'Help me');
String get _again => tr('Проверить ещё раз', 'Check again');
String get _turnOn => tr('Включить VPN', 'Turn the VPN on');
String get _update => tr('Обновить приложение', 'Update the app');
String get _auto => tr('Выбирать город автоматически', 'Choose the city automatically');
String _city(Server s) => tr('Перейти: ${s.name}', 'Go to ${s.name}');

/// A city that answers: the first one of the automatic choice, or any.
Server _another(AppModel model, ConnectionCheck check) {
  final hub = model.active!;
  return [...hub.automatic(model.profile(hub)), ...ConnectionCheck.servers(model)].firstWhere(check.answers);
}

/// Does what the button of [finding] says, except for opening another screen.
Future<void> repair(AppModel model, Finding finding, ConnectionCheck check) async {
  final hub = model.active;
  if (hub == null) return;
  switch (finding.repair) {
    case Repair.turnOn:
      if (model.status.off) await model.toggle();
    case Repair.reconnect:
      await model.change(() {});
    case Repair.auto:
      await model.choose(hub, '');
    case Repair.city:
      await model.change(() {
        hub.server = finding.server;
        _unpin(model, hub, check);
      });
    case Repair.way:
      await model.change(() => _unpin(model, hub, check));
    case Repair.straight:
      await model.goStraight();
    case Repair.none || Repair.again || Repair.update || Repair.cities || Repair.hubs || Repair.others || Repair.own:
      break;
  }
}

/// Forgets the chosen protocol of the servers that answer only another way, and turns that way on when it was off.
void _unpin(AppModel model, Hub hub, ConnectionCheck check) {
  for (final s in ConnectionCheck.servers(model)) {
    final working = [...s.connections.where((c) => check.works(s, c))];
    bool blocked() => working.isNotEmpty && !working.any((c) => hub.uses(s.id, c.proto));
    if (blocked()) hub.protocols.remove(s.id);
    if (blocked()) hub.protocolSkipped[s.id]?.removeAll(working.map((c) => c.proto));
  }
}

// --- what is sent ---

/// Ready answers; the hub knows the names.
Map<String, String> get helpKinds => {
  'nothing': tr('Ничего не открывается', 'Nothing opens'),
  'site': tr('Не открывается один сайт', 'One site does not open'),
  'slow': tr('Медленно', 'It is slow'),
  'breaks': tr('Обрывается', 'It keeps breaking'),
};

/// Everything the app adds to the words of the person. Only names of states and the servers of this very hub: no
/// sites, addresses, networks, places, keys or events. [helpLines] shows all of it.
Map<String, Object> helpFacts(AppModel model, ConnectionCheck check) {
  final hub = model.active!, status = model.status, known = {...?model.profile(hub)?.servers.map((s) => s.id)};
  final finding = check.done ? findTrouble(model, check) : knownTrouble(model);
  return {
    if (finding != null) 'found': finding.trouble.code,
    'vpn': status.off ? 'off' : 'on',
    'city': known.contains(hub.server) || hub.server.isEmpty ? hub.server : 'own',
    if (const ['both', 'theirs', 'names'].contains(status.beside)) 'other': true,
    if (status.listed) 'listed': true,
    if (model.update case final offer?) 'update': offer.version,
    'servers': {
      for (final s in model.profile(hub)?.servers ?? const <Server>[])
        if (s.connections.any((c) => check.results.containsKey('${s.id}/${c.proto}')))
          s.id: {
            for (final c in s.connections)
              if (check.results['${s.id}/${c.proto}'] case final result?)
                c.proto: result.containsKey('ms')
                    ? 'ok'
                    : result['error'] == 'frozen'
                    ? 'frozen'
                    : 'silent',
          },
    },
  };
}

/// [facts] in words, one line each, for the person to read before it is sent. The hub knows the first line already.
List<String> helpLines(AppModel model, Map<String, Object> facts) {
  final hub = model.active!, device = model.device, name = model.profile(hub)?.device ?? '';
  String place(String id) => model.server(hub, id)?.name ?? id;
  return [
    tr(
      '${name.isEmpty ? '' : '$name, '}${device['os']}, приложение ${device['version']}',
      '${name.isEmpty ? '' : '$name, '}${device['os']}, app ${device['version']}',
    ),
    if (facts['update'] case final version?) tr('Есть новая версия $version', 'Version $version is out'),
    [
      facts['vpn'] == 'on' ? tr('VPN включён', 'The VPN is on') : tr('VPN выключен', 'The VPN is off'),
      switch (facts['city']) {
        '' => tr('город выбирается сам', 'the city is chosen automatically'),
        'own' => tr('город из своего файла', 'the city comes from an own file'),
        final id => tr('выбран город ${place('$id')}', 'the chosen city is ${place('$id')}'),
      },
    ].join(', '),
    if (_foundText(facts['found']) case final text?) tr('Приложение думает: $text', 'The app thinks: $text'),
    if (facts['other'] == true) tr('Включён другой VPN', 'Another VPN is on'),
    if (facts['listed'] == true) tr('Открываются только разрешённые сайты', 'Only permitted sites open'),
    for (final MapEntry(key: id, value: ways) in (facts['servers']! as Map<String, Map<String, String>>).entries)
      '${place(id)}: ${[for (final MapEntry(key: proto, value: word) in ways.entries) '${protocolName(proto)} ${switch (word) {
          'ok' => tr('отвечает', 'answers'),
          'frozen' => tr('замирает', 'stands still'),
          _ => tr('не отвечает', 'does not answer'),
        }}'].join(', ')}',
  ];
}

String? _foundText(Object? code) => switch (Trouble.values.where((t) => t.code == code).firstOrNull) {
  null => null,
  Trouble.service => tr('служба VPN не отвечает', 'the VPN service does not answer'),
  Trouble.revoked => tr('устройство отключено от хаба', 'the device is disconnected from the hub'),
  Trouble.access => tr('нет готового города', 'there is no city ready'),
  Trouble.paused => tr('доступ на паузе', 'access is paused'),
  Trouble.limit => tr('закончился трафик', 'the traffic is used up'),
  Trouble.otherVpn => tr('мешает другой VPN', 'another VPN gets in the way'),
  Trouble.listed => tr(
    'оператор пускает только на разрешённые сайты',
    'the operator lets only permitted sites through',
  ),
  Trouble.entry => tr('не отвечает первый из двух серверов', 'the first of two servers does not answer'),
  Trouble.city => tr('выбранный город не отвечает', 'the chosen city does not answer'),
  Trouble.way => tr('выбранный способ подключения не работает', 'the chosen way of connecting does not work'),
  Trouble.offline => tr('нет интернета', 'there is no internet'),
  Trouble.frozen => tr('сеть останавливает VPN', 'the network stops the VPN'),
  Trouble.silent => tr('не отвечает ни один город', 'no city answers'),
  Trouble.stuck => tr('VPN потерял связь', 'the VPN has lost its connection'),
  Trouble.closed => tr('VPN выключен, интернет без него закрыт', 'the VPN is off, the internet is closed without it'),
  Trouble.off => tr('VPN выключен', 'the VPN is off'),
  Trouble.update => tr('приложение старое', 'the app is old'),
  Trouble.fine => tr('всё работает', 'everything works'),
};

/// The words of the person as one text.
String helpWords(String kind, String text) =>
    [if (helpKinds[kind] case final ready?) '$ready.', if (text.isNotEmpty) text].join(' ');

/// The same request for sending by hand, when the hub cannot be reached or is an old one.
String helpLetter(AppModel model, Map<String, Object> facts, String kind, String text) => [
  tr('Помогите мне с VPN Hub', 'Help me with VPN Hub'),
  if (helpWords(kind, text) case final words when words.isNotEmpty) words,
  '',
  ...helpLines(model, facts),
].join('\n');

/// The last request to the hub and the answer to it.
class HelpRequest {
  HelpRequest._(Map<String, dynamic> j)
    : at = _time(j['at'])!,
      kind = j['kind'] as String? ?? '',
      text = j['text'] as String? ?? '',
      closed = j['closed'] == true,
      answeredAt = _time((j['answer'] as Map?)?['at']),
      answer = (j['answer'] as Map?)?['text'] as String? ?? '',
      offer = ((j['answer'] as Map?)?['do'] as Map?)?.cast<String, dynamic>() ?? const {};

  static DateTime? _time(Object? seconds) =>
      seconds is num ? DateTime.fromMillisecondsSinceEpoch((seconds * 1000).round()) : null;

  /// Null when there is none, or when a newer hub says it in a way that this version does not know.
  static HelpRequest? read(Object? j) {
    try {
      return j == null ? null : HelpRequest._(j as Map<String, dynamic>);
    } on TypeError {
      return null;
    }
  }

  final DateTime at;
  final DateTime? answeredAt;
  final String kind, text, answer;

  /// The owner has marked it as solved.
  final bool closed;
  final Map<String, dynamic> offer;
  bool get waits => answeredAt == null && !closed;
}

/// The button that the owner offers, null when this device cannot do it.
String? offerText(AppModel model, Hub hub, HelpRequest request) {
  final server = model.profile(hub)?.servers.where((s) => s.id == request.offer['server'] && s.ready).firstOrNull;
  final proto = request.offer['proto'];
  return switch (request.offer['do']) {
    'auto' => _auto,
    'city' when server != null => _city(server),
    'way' when server != null && server.connections.any((c) => c.ready && c.proto == proto) => tr(
      '${server.name} через ${protocolName('$proto')}',
      '${server.name} with ${protocolName('$proto')}',
    ),
    'update' when !onIPhone => _update,
    _ => null,
  };
}

/// Does it, and turns the VPN on.
Future<void> takeOffer(AppModel model, Hub hub, HelpRequest request) async {
  final server = '${request.offer['server'] ?? ''}';
  await model.change(() {
    model.activate(hub);
    hub.server = server;
    if (request.offer['do'] == 'way') hub.protocols[server] = '${request.offer['proto']}';
  });
  if (model.status.off) await model.toggle();
}
