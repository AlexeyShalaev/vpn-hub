import Carbon.HIToolbox

/// The keys that work in every program. macOS asks for no permission for this.
enum Hotkey {
  private static var held: EventHotKeyRef?
  private static var pressed: (() -> Void)?

  private static let codes = Dictionary(
    uniqueKeysWithValues: zip(
      "abcdefghijklmnopqrstuvwxyz0123456789".map(String.init) + (1...12).map { "f\($0)" },
      [
        kVK_ANSI_A, kVK_ANSI_B, kVK_ANSI_C, kVK_ANSI_D, kVK_ANSI_E, kVK_ANSI_F, kVK_ANSI_G, kVK_ANSI_H, kVK_ANSI_I,
        kVK_ANSI_J, kVK_ANSI_K, kVK_ANSI_L, kVK_ANSI_M, kVK_ANSI_N, kVK_ANSI_O, kVK_ANSI_P, kVK_ANSI_Q, kVK_ANSI_R,
        kVK_ANSI_S, kVK_ANSI_T, kVK_ANSI_U, kVK_ANSI_V, kVK_ANSI_W, kVK_ANSI_X, kVK_ANSI_Y, kVK_ANSI_Z,
        kVK_ANSI_0, kVK_ANSI_1, kVK_ANSI_2, kVK_ANSI_3, kVK_ANSI_4, kVK_ANSI_5, kVK_ANSI_6, kVK_ANSI_7, kVK_ANSI_8,
        kVK_ANSI_9,
        kVK_F1, kVK_F2, kVK_F3, kVK_F4, kVK_F5, kVK_F6, kVK_F7, kVK_F8, kVK_F9, kVK_F10, kVK_F11, kVK_F12,
      ]))
  private static let helpers = ["ctrl": controlKey, "alt": optionKey, "shift": shiftKey, "meta": cmdKey]

  /// Takes the keys, like "ctrl+alt+v", and gives the former ones back. False when another program has them for itself.
  static func take(_ keys: String, pressed: @escaping () -> Void) -> Bool {
    if let held { UnregisterEventHotKey(held) }
    held = nil
    let parts = keys.split(separator: "+").map(String.init)
    guard let key = parts.last else { return true }
    guard let code = codes[key] else { return false }
    if self.pressed == nil {
      var event = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
      InstallEventHandler(
        GetEventDispatcherTarget(),
        { _, _, _ in
          Hotkey.pressed?()
          return noErr
        }, 1, &event, nil, nil)
    }
    self.pressed = pressed
    let mask = parts.dropLast().compactMap { helpers[$0] }.reduce(0, |)
    let id = EventHotKeyID(signature: 0x5650_4E48, id: 1)  // VPNH
    func register(_ options: Int) -> Bool {
      RegisterEventHotKey(
        UInt32(code), UInt32(mask), id, GetEventDispatcherTarget(), OptionBits(options), &held) == noErr
    }
    // Asking for the keys alone tells whether another program has them alone. They are shared after that: macOS says
    // nothing about programs that share, and those would silently lose the keys.
    guard register(kEventHotKeyExclusive) else { return false }
    UnregisterEventHotKey(held)
    return register(kEventHotKeyNoOptions)
  }
}
