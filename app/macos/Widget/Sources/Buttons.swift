import AppIntents

/// A button of the widget. It is for the widget alone: Shortcuts and Siri do not see it.
struct Order: AppIntent {
  static let title: LocalizedStringResource = "VPN Hub"
  static let isDiscoverable = false

  @Parameter(title: "What") var what: String
  @Parameter(title: "Hub") var hub: String
  @Parameter(title: "City") var city: String

  init() {}
  init(_ what: String, hub: String = "", city: String = "") {
    (self.what, self.hub, self.city) = (what, hub, city)
  }

  /// macOS draws the widget again when this ends, so it waits for what comes out. The app shows the way there.
  func perform() async throws -> some IntentResult {
    Service.ask(what, ["hub": hub, "city": city])
    for _ in 0..<25 {
      try await Task.sleep(for: .milliseconds(300))
      guard let now = Service.look() else { break }
      if now.look != .wait, now.off || what != "off" && what != "pause" { break }
    }
    return .result()
  }
}
