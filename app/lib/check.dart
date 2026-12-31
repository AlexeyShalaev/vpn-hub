import 'package:flutter/foundation.dart';

import 'api.dart';
import 'model.dart';
import 'native.dart';
import 'own.dart';

/// Tries every connection of the active hub, or the person's own ones, by loading a little data through it.
class ConnectionCheck extends ChangeNotifier {
  /// "server id/protocol id" → {"ms": 120} or {"error": "connect" | "frozen"}
  final results = <String, Map<String, dynamic>>{};

  /// Whether the hub answers, null until it is known, and without a hub.
  bool? hub;
  bool running = false, done = false;
  int _run = 0;

  static List<Server> servers(AppModel model) => [
    ...?model.profile(model.active)?.servers,
    for (final o in model.besideCities) o.city,
  ];

  bool works(Server s, Connection c) => results['${s.id}/${c.proto}']?.containsKey('ms') == true;
  bool answers(Server s) => s.connections.any((c) => works(s, c));

  /// The results of what the hub still offers: the profile may have become newer since the check.
  List<Map<String, dynamic>> present(AppModel model) => [
    for (final s in servers(model))
      for (final c in s.connections) ?results['${s.id}/${c.proto}'],
  ];
  bool frozen(AppModel model) => present(model).any((r) => r['error'] == 'frozen');
  int worked(AppModel model) => present(model).where((r) => r.containsKey('ms')).length;

  /// Whether the VPN may use something of what answers, with the server and the protocols that the person has chosen.
  bool usable(AppModel model) {
    final chosen = model.active;
    if (chosen == null) return false;
    return servers(model).any(
      (s) =>
          (chosen.server.isEmpty
              ? (chosen.isAlone || model.ownFile(s.id) == null) && !chosen.skipped.contains(s.id)
              : chosen.server == s.id) &&
          s.connections.any((c) => chosen.uses(s.id, c.proto) && works(s, c)),
    );
  }

  @override
  void dispose() {
    _run++;
    super.dispose();
  }

  Future<void> run(AppModel model) async {
    final chosen = model.active, all = servers(model);
    if (chosen == null) return;
    final run = ++_run;
    bool gone() => run != _run;
    running = true;
    done = false;
    results.clear();
    hub = null;
    notifyListeners();
    final asked = chosen.isAlone
        ? null
        : Api.answers(chosen.at).then((ok) {
            if (gone()) return;
            hub = ok;
            notifyListeners();
          });
    // servers side by side, the ways of one server in turn: they compete for the same line
    await Future.wait([
      for (final s in all)
        () async {
          for (final c in s.connections.where((c) => c.ready)) {
            if (gone()) return;
            final own = model.ownFile(s.id);
            final result = await (own == null ? Native.probe(chosen.id, '${s.id}/${c.proto}') : Native.ownProbe(own));
            if (gone()) return;
            results['${s.id}/${c.proto}'] = result;
            notifyListeners();
          }
        }(),
    ]);
    await asked;
    if (gone()) return;
    running = false;
    done = true;
    notifyListeners();
  }
}
