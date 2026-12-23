import Cocoa
import FlutterMacOS

class MainFlutterWindow: NSWindow, NSWindowDelegate {
  // A start together with the computer shows only the icon in the menu bar.
  private var hiddenStart = CommandLine.arguments.contains("--tray")

  override func awakeFromNib() {
    let controller = FlutterViewController()
    contentViewController = controller
    // the size of a large phone
    let screen = NSScreen.main?.visibleFrame.height ?? 900
    setContentSize(NSSize(width: 440, height: min(820, screen - 60)))
    contentMinSize = NSSize(width: 360, height: 560)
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
    NSApp.setActivationPolicy(.regular)
    makeKeyAndOrderFront(nil)
    NSApp.activate(ignoringOtherApps: true)
  }

  func windowShouldClose(_ sender: NSWindow) -> Bool {
    guard Tray.shared.isShown else { return true }
    orderOut(nil)  // it stays in the menu bar
    NSApp.setActivationPolicy(.accessory)
    return false
  }
}
