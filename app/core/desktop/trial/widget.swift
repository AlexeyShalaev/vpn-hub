// For widget.sh: "left X Y", "right X Y", "drag X Y X Y", "type TEXT" and "key CODE" of a person, "find PROGRAM TEXT" gives
// the middle of what is called so, "press PROGRAM TEXT" clicks it, "dump PROGRAM" shows everything that can be found.
import AppKit

let args = CommandLine.arguments
func post(_ event: CGEvent?) {
  event?.post(tap: .cghidEventTap)
  usleep(80_000)
}
func mouse(_ type: CGEventType, _ at: CGPoint, _ button: CGMouseButton = .left) {
  post(CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: at, mouseButton: button))
}
func value(_ element: AXUIElement, _ name: String) -> CFTypeRef? {
  var found: CFTypeRef?
  AXUIElementCopyAttributeValue(element, name as CFString, &found)
  return found
}
func frame(_ element: AXUIElement) -> CGRect {
  var place = CGPoint.zero, size = CGSize.zero
  if let at = value(element, kAXPositionAttribute), let big = value(element, kAXSizeAttribute) {
    AXValueGetValue(at as! AXValue, .cgPoint, &place)
    AXValueGetValue(big as! AXValue, .cgSize, &size)
  }
  return CGRect(origin: place, size: size)
}
func walk(_ element: AXUIElement, _ depth: Int = 0, _ see: (AXUIElement, [String], Int) -> Bool) -> Bool {
  let names = [kAXTitleAttribute, kAXDescriptionAttribute, kAXValueAttribute, kAXIdentifierAttribute, "AXPlaceholderValue"]
    .compactMap { value(element, $0) as? String }.filter { !$0.isEmpty }
  if see(element, names, depth) { return true }
  if depth > 40 { return false }
  for child in value(element, kAXChildrenAttribute) as? [AXUIElement] ?? [] where walk(child, depth + 1, see) { return true }
  return false
}
/// A program by its name, or widgets: they are parts of the Notification Center called "widget-local:program:...".
func places(_ name: String) -> [AXUIElement] {
  let widgets = name.hasPrefix("widget-local:")
  let programs = NSRunningApplication.runningApplications(
    withBundleIdentifier: widgets ? "com.apple.notificationcenterui" : name
  ).map { AXUIElementCreateApplication($0.processIdentifier) }
  guard widgets else { return programs }
  var found: [AXUIElement] = []
  for program in programs {
    _ = walk(program) { element, names, _ in
      if names.contains(where: { $0.hasPrefix(name) }) { found.append(element) }
      return false
    }
  }
  return found
}

switch args[1] {
case "left", "right", "move":
  let at = CGPoint(x: Double(args[2])!, y: Double(args[3])!)
  mouse(.mouseMoved, at)
  if args[1] == "left" { mouse(.leftMouseDown, at); mouse(.leftMouseUp, at) }
  if args[1] == "right" { mouse(.rightMouseDown, at, .right); mouse(.rightMouseUp, at, .right) }
case "drag":
  let n = args[2...5].map { Double($0)! }, steps = 30.0
  mouse(.mouseMoved, CGPoint(x: n[0], y: n[1]))
  mouse(.leftMouseDown, CGPoint(x: n[0], y: n[1]))
  for i in 1...Int(steps) {
    let part = Double(i) / steps
    mouse(.leftMouseDragged, CGPoint(x: n[0] + (n[2] - n[0]) * part, y: n[1] + (n[3] - n[1]) * part))
  }
  usleep(500_000)
  mouse(.leftMouseUp, CGPoint(x: n[2], y: n[3]))
case "type":
  for letter in args[2].utf16 {
    for down in [true, false] {
      let event = CGEvent(keyboardEventSource: nil, virtualKey: 0, keyDown: down)
      event?.keyboardSetUnicodeString(stringLength: 1, unicodeString: [letter])
      post(event)
    }
  }
case "key":
  for down in [true, false] { post(CGEvent(keyboardEventSource: nil, virtualKey: CGKeyCode(args[2])!, keyDown: down)) }
case "dump":
  for place in places(args[2]) {
    _ = walk(place) { element, names, depth in
      let role = value(element, kAXRoleAttribute) as? String ?? "?"
      var actions: CFArray?
      AXUIElementCopyActionNames(element, &actions)
      let short = (actions as? [String] ?? []).map { $0.prefix { $0 != "\n" } }
      print(String(repeating: " ", count: depth) + role, names, frame(element), short)
      return false
    }
  }
case "find", "press":
  let wanted = args[3], number = args.count > 4 ? Int(args[4])! : 1
  for _ in 0..<30 {
    var found: [CGRect] = []
    for place in places(args[2]) {
      _ = walk(place) { element, names, _ in
        let at = frame(element)
        if at.width > 0, names.contains(where: { $0.hasPrefix(wanted) }), !found.contains(at) { found.append(at) }
        return false
      }
    }
    if found.count >= number {
      let at = found[number - 1], middle = CGPoint(x: at.midX, y: at.midY)
      print("\(Int(at.midX)) \(Int(at.midY))")
      if args[1] == "press" {
        // macOS 15 loses a click where the button has changed under a mouse that stands still
        mouse(.mouseMoved, CGPoint(x: middle.x + 3, y: middle.y + 40))
        usleep(300_000)
        mouse(.mouseMoved, middle)
        usleep(300_000)
        mouse(.leftMouseDown, middle)
        mouse(.leftMouseUp, middle)
      }
      exit(0)
    }
    usleep(500_000)
  }
  print("nothing named \(wanted) in \(args[2])")
  exit(1)
default: exit(2)
}
