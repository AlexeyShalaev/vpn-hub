import Cocoa
import FlutterMacOS

class MainFlutterWindow: NSWindow, NSWindowDelegate {
  // A start together with the computer shows only the icon in the menu bar.
  private var hiddenStart = CommandLine.arguments.contains("--tray")
  // It was opened by a click on the icon: a click anywhere else puts it away again.
  private var fromIcon = false
  private var putAway = Date.distantPast

  override func awakeFromNib() {
    let controller = FlutterViewController()
    contentViewController = controller
    setContentSize(NSSize(width: 340, height: 560))
    contentMinSize = NSSize(width: 320, height: 440)
    title = "VPN Hub"
    center()
    delegate = self
    isReleasedWhenClosed = false

    RegisterGeneratedPlugins(registry: controller)
    Tray.shared.connect(window: self, messenger: controller.engine.binaryMessenger)
    if hiddenStart {
      NSApp.setActivationPolicy(.accessory)
    }
    super.awakeFromNib()
  }

  override func order(_ place: NSWindow.OrderingMode, relativeTo otherWin: Int) {
    super.order(place, relativeTo: otherWin)
    if hiddenStart {
      setIsVisible(false)
    }
  }

  func open() {
    hiddenStart = false
    fromIcon = false
    NSApp.setActivationPolicy(.regular)
    makeKeyAndOrderFront(nil)
    NSApp.activate(ignoringOtherApps: true)
  }

  /// A click on the icon, which stands at [icon] on the screen.
  func toggle(under icon: NSRect?) {
    if isVisible, isKeyWindow { return hide() }
    if Date().timeIntervalSince(putAway) < 0.5 { return }  // by this very click
    if isVisible { return open() }
    hiddenStart = false
    fromIcon = true
    if let icon, let screen = NSScreen.screens.first(where: { $0.frame.intersects(icon) })?.visibleFrame {
      let left = max(screen.minX + 8, min(icon.midX - frame.width / 2, screen.maxX - frame.width - 8))
      setFrameTopLeftPoint(NSPoint(x: left, y: min(icon.minY, screen.maxY) - 6))
    }
    makeKeyAndOrderFront(nil)
    NSApp.activate(ignoringOtherApps: true)
  }

  private func hide() {
    orderOut(nil)  // it stays in the menu bar
    NSApp.setActivationPolicy(.accessory)
  }

  func windowDidResignKey(_ notification: Notification) {
    // the other screens may wait for a file or a copied text
    guard fromIcon, isVisible, Tray.shared.isShown, Tray.shared.home else { return }
    putAway = Date()
    hide()
  }

  func windowShouldClose(_ sender: NSWindow) -> Bool {
    guard Tray.shared.isShown else { return true }
    hide()
    return false
  }
}
