import Cocoa
import FlutterMacOS
import UserNotifications
import WidgetKit

/// The icon in the menu bar, and everything else that lib/native.dart asks the window for.
class Tray: NSObject, UNUserNotificationCenterDelegate {
  static let shared = Tray()

  private weak var window: MainFlutterWindow?
  private var channel: FlutterMethodChannel?
  private var item: NSStatusItem?
  private var menu = NSMenu()
  private(set) var home = false  // the window shows its main screen
  private var link: String?  // opened the app, or came before the Dart part was ready
  private var ready = false

  var isShown: Bool { item != nil }

  func connect(window: MainFlutterWindow, messenger: FlutterBinaryMessenger) {
    self.window = window
    Copy.watch()
    channel = FlutterMethodChannel(name: "vpnhub", binaryMessenger: messenger)
    channel?.setMethodCallHandler { [weak self] call, result in
      let args = call.arguments as? [String: Any] ?? [:]
      switch call.method {
      case "tray": self?.show(args)
      case "notify": self?.notify(args)
      case "show": self?.openWindow()
      case "widget": WidgetCenter.shared.reloadAllTimelines()
      case "hotkey":
        let taken = Hotkey.take(call.arguments as? String ?? "") { self?.act("hotkey") }
        result(taken ? "yes" : "taken")
        return
      case "link":
        self?.ready = true
        result(self?.link)
        self?.link = nil
        return
      default:
        result(FlutterMethodNotImplemented)
        return
      }
      result(nil)
    }
  }

  func openWindow() { window?.open() }

  func open(link: String) {
    openWindow()
    if ready {
      channel?.invokeMethod("link", arguments: link)
    } else {
      self.link = link
    }
  }

  private func show(_ args: [String: Any]) {
    let tip = args["tip"] as? String
    let item = self.item ?? NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
    self.item = item
    item.button?.image = Tray.image(args["look"] as? String ?? "off")
    item.button?.toolTip = tip
    item.button?.setAccessibilityLabel(tip)
    item.button?.target = self
    item.button?.action = #selector(clicked)
    item.button?.sendAction(on: [.leftMouseUp, .rightMouseUp])
    home = args["home"] as? String == "yes"

    menu = Tray.menu(args["menu"] as? [[String: Any]] ?? [])
    for line in menu.items where line.representedObject != nil {
      line.target = self
      line.action = #selector(chosen)
    }
  }

  /// The lines of lib/tray.dart, with the hints one under another on the right.
  private static func menu(_ lines: [[String: Any]]) -> NSMenu {
    let menu = NSMenu(), font = NSFont.menuFont(ofSize: 0)
    let texts = lines.map { ($0["title"] as? String ?? "", $0["hint"] as? String ?? "") }
    let width = texts.map { title, hint in
      (title as NSString).size(withAttributes: [.font: font]).width
        + (hint.isEmpty ? 0 : 28 + (hint as NSString).size(withAttributes: [.font: font]).width)
    }.max() ?? 0
    let places = NSMutableParagraphStyle()
    places.tabStops = [NSTextTab(textAlignment: .right, location: ceil(width))]
    for (line, (title, hint)) in zip(lines, texts) {
      guard !title.isEmpty else {
        menu.addItem(.separator())
        continue
      }
      let item = menu.addItem(withTitle: title, action: nil, keyEquivalent: "")
      if !hint.isEmpty {
        let text = NSMutableAttributedString(string: "\(title)\t", attributes: [.font: font, .paragraphStyle: places])
        text.append(
          NSAttributedString(
            string: hint,
            attributes: [.font: font, .paragraphStyle: places, .foregroundColor: NSColor.secondaryLabelColor]))
        item.attributedTitle = text
      }
      item.state = line["tick"] as? Bool == true ? .on : .off
      let does = line["do"] as? String ?? ""
      item.representedObject = does.isEmpty ? nil : does
    }
    return menu
  }

  /// Does what a line of the menu or a button of a message stands for. Most of it is in lib/main.dart.
  private func act(_ what: String) {
    switch what {
    case "open": openWindow()
    case "exit": NSApp.terminate(nil)
    default: channel?.invokeMethod("do", arguments: what)
    }
  }

  @objc private func clicked() {
    guard let item, let button = item.button else { return }
    let event = NSApp.currentEvent
    if event?.type == .rightMouseUp || event?.modifierFlags.contains(.control) == true {
      item.menu = menu  // only for this click, or the left one would open it too
      button.performClick(nil)
      item.menu = nil
    } else {
      window?.toggle(under: button.window?.frame)
    }
  }

  @objc private func chosen(_ line: NSMenuItem) { act(line.representedObject as? String ?? "") }

  /// The system colours it for a light or dark menu bar. On is a full square, off an empty one.
  private static func image(_ look: String) -> NSImage {
    let image = NSImage(size: NSSize(width: 18, height: 18), flipped: true) { _ in
      let square = NSBezierPath(roundedRect: NSRect(x: 1.75, y: 1.75, width: 14.5, height: 14.5), xRadius: 4, yRadius: 4)
      let mark = NSBezierPath()
      mark.move(to: NSPoint(x: 5.9, y: 6))
      mark.line(to: NSPoint(x: 9, y: 12.2))
      mark.line(to: NSPoint(x: 12.1, y: 6))
      mark.lineWidth = 1.9
      mark.lineCapStyle = .round
      mark.lineJoinStyle = .round
      NSColor.black.set()
      if look == "off" {
        square.lineWidth = 1.3
        square.stroke()
        mark.stroke()
        return true
      }
      square.fill()
      NSGraphicsContext.current?.compositingOperation = .clear
      mark.stroke()
      if look == "trouble" {
        NSBezierPath(ovalIn: NSRect(x: 9.5, y: 9.5, width: 9, height: 9)).fill()
        NSGraphicsContext.current?.compositingOperation = .sourceOver
        NSBezierPath(ovalIn: NSRect(x: 11, y: 11, width: 6, height: 6)).fill()
      }
      return true
    }
    image.isTemplate = true
    return image
  }

  private func notify(_ args: [String: Any]) {
    if NSApp.isActive, window?.isVisible == true { return }  // it is in the window
    let buttons = args["buttons"] as? [[String: String]] ?? []
    let brief = args["brief"] as? String == "yes"
    let content = UNMutableNotificationContent()
    content.title = args["title"] as? String ?? ""
    content.body = args["text"] as? String ?? ""
    content.categoryIdentifier = "state"
    let center = UNUserNotificationCenter.current()
    center.delegate = self
    center.requestAuthorization(options: [.alert]) { allowed, _ in
      guard allowed else { return }
      let actions = buttons.map { button in
        let what = button["do"] ?? ""
        return UNNotificationAction(
          identifier: what, title: button["title"] ?? "", options: what == "cities" ? .foreground : [])
      }
      center.setNotificationCategories([
        UNNotificationCategory(identifier: "state", actions: actions, intentIdentifiers: [])
      ])
      center.removeDeliveredNotifications(withIdentifiers: ["state", "brief"])
      center.add(UNNotificationRequest(identifier: brief ? "brief" : "state", content: content, trigger: nil))
      if brief {  // it does not stay in the list of messages
        DispatchQueue.main.asyncAfter(deadline: .now() + 6) {
          center.removeDeliveredNotifications(withIdentifiers: ["brief"])
        }
      }
    }
  }

  /// The program can be in front without a window, and macOS would then keep the message to itself.
  func userNotificationCenter(
    _ center: UNUserNotificationCenter, willPresent notification: UNNotification,
    withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
  ) {
    completionHandler([.banner, .list])
  }

  func userNotificationCenter(
    _ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
    withCompletionHandler completionHandler: @escaping () -> Void
  ) {
    let what = response.actionIdentifier
    DispatchQueue.main.async { self.act(what == UNNotificationDefaultActionIdentifier ? "open" : what) }
    completionHandler()
  }
}
