import Cocoa
import FlutterMacOS
import UserNotifications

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
    channel = FlutterMethodChannel(name: "vpnhub", binaryMessenger: messenger)
    channel?.setMethodCallHandler { [weak self] call, result in
      let args = call.arguments as? [String: String] ?? [:]
      switch call.method {
      case "tray": self?.show(args)
      case "notify": self?.notify(title: args["title"] ?? "", text: args["text"] ?? "")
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

  private func show(_ args: [String: String]) {
    let item = self.item ?? NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
    self.item = item
    item.button?.image = Tray.image(args["look"] ?? "off")
    item.button?.toolTip = args["tip"]
    item.button?.setAccessibilityLabel(args["tip"])
    item.button?.target = self
    item.button?.action = #selector(clicked)
    item.button?.sendAction(on: [.leftMouseUp, .rightMouseUp])
    home = args["home"] == "yes"

    menu = NSMenu()
    func add(_ title: String?, _ action: Selector) {
      guard let title, !title.isEmpty else { return }
      menu.addItem(withTitle: title, action: action, keyEquivalent: "").target = self
    }
    let state = NSMenuItem(title: args["tip"] ?? "", action: nil, keyEquivalent: "")
    menu.addItem(state)
    menu.addItem(.separator())
    add(args["toggle"], #selector(toggle))
    add(args["open"], #selector(openFromMenu))
    menu.addItem(.separator())
    add(args["exit"], #selector(exit))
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

  @objc private func toggle() { channel?.invokeMethod("toggle", arguments: nil) }
  @objc private func openFromMenu() { openWindow() }
  @objc private func exit() { NSApp.terminate(nil) }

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

  private func notify(title: String, text: String) {
    if NSApp.isActive, window?.isVisible == true { return }  // it is in the window
    let center = UNUserNotificationCenter.current()
    center.delegate = self
    center.requestAuthorization(options: [.alert]) { allowed, _ in
      guard allowed else { return }
      let content = UNMutableNotificationContent()
      content.title = title
      content.body = text
      center.add(UNNotificationRequest(identifier: "state", content: content, trigger: nil))
    }
  }

  func userNotificationCenter(
    _ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
    withCompletionHandler completionHandler: @escaping () -> Void
  ) {
    DispatchQueue.main.async { self.openWindow() }
    completionHandler()
  }
}
