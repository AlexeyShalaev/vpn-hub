import Cocoa
import FlutterMacOS

@main
class AppDelegate: FlutterAppDelegate {
  override func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
    return !Tray.shared.isShown
  }

  override func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
    Tray.shared.openWindow()
    return false
  }

  override func application(_ application: NSApplication, open urls: [URL]) {
    if let link = urls.first(where: { $0.scheme == "vpnhub" }) {
      Tray.shared.open(link: link.absoluteString)
    }
  }

  override func applicationSupportsSecureRestorableState(_ app: NSApplication) -> Bool {
    return true
  }
}
