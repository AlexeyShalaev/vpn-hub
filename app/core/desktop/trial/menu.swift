// For menu.sh: "left X Y", "right X Y", "move X Y" with the mouse, "press" and "hold" of Control+Option+V, and
// "button TEXT PICTURE" of a message.
import AppKit
import Carbon.HIToolbox

let args = CommandLine.arguments
func post(_ event: CGEvent?) {
  event?.post(tap: .cghidEventTap)
  usleep(80_000)
}
func mouse(_ type: CGEventType, _ button: CGMouseButton = .left, at place: CGPoint? = nil) {
  let place = place ?? CGPoint(x: Double(args[2])!, y: Double(args[3])!)
  post(CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: place, mouseButton: button))
}
func value(_ element: AXUIElement, _ name: String) -> CFTypeRef? {
  var found: CFTypeRef?
  AXUIElementCopyAttributeValue(element, name as CFString, &found)
  return found
}
var seen = ""
/// The part of the messages on the screen that does what the text says.
func find(_ text: String, in element: AXUIElement, depth: Int = 0) -> (AXUIElement, String)? {
  let names = [kAXTitleAttribute, kAXDescriptionAttribute, kAXValueAttribute]
    .compactMap { value(element, $0) as? String }
  var actions: CFArray?
  AXUIElementCopyActionNames(element, &actions)
  let kind = value(element, kAXRoleAttribute) as? String ?? "?"
  seen += String(repeating: " ", count: depth) + "\(kind) \(names) \(actions as? [String] ?? [])\n"
  for action in actions as? [String] ?? [] {
    var about: CFString?
    AXUIElementCopyActionDescription(element, action as CFString, &about)
    let does = about as String? == text || action.contains("Name:\(text)\n")
    if does || names.contains(text) && action == kAXPressAction {
      return (element, action)
    }
  }
  for child in value(element, kAXChildrenAttribute) as? [AXUIElement] ?? [] {
    if let found = find(text, in: child, depth: depth + 1) { return found }
  }
  return nil
}
func button(_ text: String) -> Bool {
  let center = NSRunningApplication.runningApplications(withBundleIdentifier: "com.apple.notificationcenterui")
  seen = ""
  guard let id = center.first?.processIdentifier,
    let (element, action) = find(text, in: AXUIElementCreateApplication(id))
  else { return false }
  var place = CGPoint.zero, size = CGSize.zero
  if let at = value(element, kAXPositionAttribute), let big = value(element, kAXSizeAttribute) {
    AXValueGetValue(at as! AXValue, .cgPoint, &place)
    AXValueGetValue(big as! AXValue, .cgSize, &size)
  }
  mouse(.mouseMoved, at: CGPoint(x: place.x + size.width / 2, y: place.y + size.height / 2))  // it shows its buttons
  sleep(1)
  try? Process.run(URL(fileURLWithPath: "/usr/sbin/screencapture"), arguments: ["-x", args[3]]).waitUntilExit()
  let result = AXUIElementPerformAction(element, action as CFString)
  print("\(text): \(action) at \(place) \(size), \(result.rawValue)")
  return result != .invalidUIElement  // the message was drawn anew meanwhile
}

switch args[1] {
case "button":
  for again in 0..<24 {
    if button(args[2]) { exit(0) }
    if args[2] == "Allow", button("Options") { sleep(1) }
    if again > 8, button("Clear All") || button("Close") { sleep(1) }  // the tips of macOS lie over our message
    usleep(500_000)
  }
  try? Process.run(URL(fileURLWithPath: "/usr/sbin/screencapture"), arguments: ["-x", args[3]]).waitUntilExit()
  print("no button \(args[2])\n\(seen)")
  exit(1)
case "left": [.mouseMoved, .leftMouseDown, .leftMouseUp].forEach { mouse($0) }
case "right": [.mouseMoved, .rightMouseDown, .rightMouseUp].forEach { mouse($0, .right) }
case "move": mouse(.mouseMoved)
case "press":
  let source = CGEventSource(stateID: .hidSystemState)
  for (key, down, flags) in [
    (kVK_Control, true, CGEventFlags.maskControl), (kVK_Option, true, [.maskControl, .maskAlternate]),
    (kVK_ANSI_V, true, [.maskControl, .maskAlternate]), (kVK_ANSI_V, false, [.maskControl, .maskAlternate]),
    (kVK_Option, false, .maskControl), (kVK_Control, false, []),
  ] {
    let event = CGEvent(keyboardEventSource: source, virtualKey: CGKeyCode(key), keyDown: down)
    event?.flags = flags
    post(event)
  }
case "hold":
  var held: EventHotKeyRef?
  let code = RegisterEventHotKey(
    UInt32(kVK_ANSI_V), UInt32(controlKey | optionKey), EventHotKeyID(signature: 1, id: 1), GetEventDispatcherTarget(),
    OptionBits(kEventHotKeyExclusive), &held)
  print(code == noErr ? "held" : "somebody has these keys already: \(code)")
  fflush(stdout)
  RunLoop.main.run()
default: exit(2)
}
