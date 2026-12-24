import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

/// The keys that turn the VPN on and off from any program of a computer, written like "ctrl+alt+v". Empty when the
/// person does not want them.
///
/// Excel and Word on Windows paste in a special way with Ctrl+Alt+V, so Windows needs one more key.
String get usualHotkey => defaultTargetPlatform == TargetPlatform.windows ? 'ctrl+alt+shift+v' : 'ctrl+alt+v';

const _helpers = ['ctrl', 'alt', 'shift', 'meta'];

/// A letter needs two helpers: with one it already means something in most programs.
bool goodHotkey(String keys) {
  final parts = keys.split('+'), key = parts.removeLast();
  return RegExp(r'^([a-z0-9]|f[1-9]|f1[0-2])$').hasMatch(key) &&
      parts.toSet().length == parts.length &&
      parts.every(_helpers.contains) &&
      parts.length >= (key.length > 1 ? 1 : 2);
}

/// What is held down now together with [key], also when it is not complete yet. Null for keys that cannot be used.
String? pressedKeys(PhysicalKeyboardKey key) {
  final board = HardwareKeyboard.instance;
  final held = [
    if (board.isControlPressed) 'ctrl',
    if (board.isAltPressed) 'alt',
    if (board.isShiftPressed) 'shift',
    if (board.isMetaPressed) 'meta',
  ];
  // the place of the key and not its letter, which depends on the language
  final name = switch (key.usbHidUsage - 0x70000) {
    final n when n >= 4 && n <= 29 => String.fromCharCode(97 + n - 4),
    final n when n >= 30 && n <= 39 => '${(n - 29) % 10}',
    final n when n >= 58 && n <= 69 => 'f${n - 57}',
    _ => null,
  };
  final parts = [...held, ?name];
  return parts.isEmpty ? null : parts.join('+');
}

/// The names on the keys of this computer.
List<String> keyNames(String keys) {
  final mac = defaultTargetPlatform == TargetPlatform.macOS;
  return [
    if (keys.isNotEmpty)
      for (final key in keys.split('+'))
        switch (key) {
          'ctrl' => mac ? 'Control' : 'Ctrl',
          'alt' => mac ? 'Option' : 'Alt',
          'shift' => 'Shift',
          'meta' => mac ? 'Command' : (defaultTargetPlatform == TargetPlatform.linux ? 'Super' : 'Win'),
          _ => key.toUpperCase(),
        },
  ];
}

/// The same in one word, where a Mac shows signs.
String keySigns(String keys) => defaultTargetPlatform != TargetPlatform.macOS
    ? keyNames(keys).join('+')
    : [
        for (final key in keys.split('+'))
          const {'ctrl': '⌃', 'alt': '⌥', 'shift': '⇧', 'meta': '⌘'}[key] ?? key.toUpperCase(),
      ].join();
