import Cocoa

/// Updates replace only the app in /Applications. A copy of it that a person made somewhere else would stay old, so it
/// passes everything on to the installed one and quits. The copy itself is never touched.
class Copy: NSObject, NSApplicationDelegate {
  private static let installed = URL(fileURLWithPath: "/Applications/VPN Hub.app")
  private static let stay = "--stay"  // for an app that was opened from here: it must not begin again

  private var links: [URL] = []
  private var ready = false
  private var waits = 0

  /// Nil when this one is to work itself: it is the installed one, there is none, or it is a build of a developer.
  static func here() -> Copy? {
    #if DEBUG
      return nil
    #else
      let me = Bundle.main.bundleURL.resolvingSymlinksInPath().path
      guard me != installed.path, !me.contains("/build/macos/"), !CommandLine.arguments.contains(stay),
        Bundle(url: installed)?.bundleIdentifier == Bundle.main.bundleIdentifier
      else { return nil }
      return Copy()
    #endif
  }

  /// When a copy is deleted, macOS forgets the buttons of the widget for every app with this identifier, the installed
  /// one too, and only a forced registration brings them back. The copy may also have gone while this one did not run.
  static func watch() {
    #if !DEBUG
      guard Bundle.main.bundleURL.resolvingSymlinksInPath().path == installed.path else { return }
      DistributedNotificationCenter.default().addObserver(
        forName: Notification.Name("com.apple.LaunchServices.applicationUnregistered"), object: nil, queue: .main
      ) {
        let gone = $0.userInfo?["bundleIDs"] as? [String] ?? []
        if gone.contains(Bundle.main.bundleIdentifier ?? "") { register(after: 3) }
      }
      register(after: 0)
    #endif
  }

  private static var last = 0

  /// Several messages come for one copy, and the system needs a moment to forget: the last of them counts.
  private static func register(after seconds: Double) {
    last += 1
    let this = last
    DispatchQueue.main.asyncAfter(deadline: .now() + seconds) {
      guard this == last else { return }
      DispatchQueue.global().async { LSRegisterURL(installed as CFURL, true) }
    }
  }

  func application(_ application: NSApplication, open urls: [URL]) {
    links += urls
    if ready { pass() }
  }

  func applicationDidFinishLaunching(_ notification: Notification) {
    ready = true  // the links that started it have come before
    pass()
  }

  private func pass() {
    let links = self.links
    self.links = []
    waits += 1
    open(Copy.installed, links) { [self] in
      if $0 { return finish() }
      open(Bundle.main.bundleURL, links) { _ in self.finish() }  // then this one works, better than nothing
    }
  }

  private func open(_ app: URL, _ links: [URL], _ done: @escaping (Bool) -> Void) {
    let how = NSWorkspace.OpenConfiguration()
    let me = NSRunningApplication.current
    // the names of both are the same, and macOS could take this one for the other
    how.createsNewApplicationInstance = !NSRunningApplication.runningApplications(
      withBundleIdentifier: Bundle.main.bundleIdentifier ?? ""
    ).contains { $0 != me && $0.bundleURL?.path == app.path }
    how.arguments = CommandLine.arguments.dropFirst() + [Copy.stay]
    how.promptsUserIfNeeded = false  // when it does not open, there is another way
    how.activates = !CommandLine.arguments.contains("--tray")
    let end = { (_: NSRunningApplication?, error: Error?) in DispatchQueue.main.async { done(error == nil) } }
    if links.isEmpty {
      NSWorkspace.shared.openApplication(at: app, configuration: how, completionHandler: end)
    } else {
      NSWorkspace.shared.open(links, withApplicationAt: app, configuration: how, completionHandler: end)
    }
  }

  private func finish() {
    waits -= 1
    if waits == 0, links.isEmpty { NSApp.terminate(nil) }
  }
}
