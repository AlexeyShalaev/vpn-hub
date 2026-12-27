import Foundation

/// What core/desktop/widget_darwin.go tells.
struct Now: Decodable {
  struct City: Decodable, Hashable {
    var id = "", name = ""
  }
  enum Look: String, Decodable { case off, wait, on, trouble }

  var look = Look.off
  var off = true
  var text = "no_service"
  var until: Double?  // the end of a pause, in milliseconds
  var pause: Int?  // the length that the button offers, in minutes
  var hub = "", city = "", `protocol` = "", chosen = ""
  var cities: [City] = []
  var language = "", theme = ""

  var end: Date? { until.map { Date(timeIntervalSince1970: $0 / 1000) } }
}

/// The service of the VPN. The sandbox of the widget is open for this one address, see Widget.entitlements.
enum Service {
  private static let path = "/var/run/vpnhub-widget.sock"
  private struct Answer<Result: Decodable>: Decodable { var result: Result? }

  /// Nil when nobody answers.
  static func look() -> Now? {
    guard let line = ask("look") else { return nil }
    return try? JSONDecoder().decode(Answer<Now>.self, from: line).result
  }

  @discardableResult
  static func ask(_ method: String, _ args: [String: String] = [:]) -> Data? {
    let place = socket(AF_UNIX, SOCK_STREAM, 0)
    guard place >= 0 else { return nil }
    defer { close(place) }
    var limit = timeval(tv_sec: 10, tv_usec: 0), on: Int32 = 1
    setsockopt(place, SOL_SOCKET, SO_RCVTIMEO, &limit, socklen_t(MemoryLayout<timeval>.size))
    setsockopt(place, SOL_SOCKET, SO_NOSIGPIPE, &on, socklen_t(MemoryLayout<Int32>.size))
    var address = sockaddr_un()
    address.sun_family = sa_family_t(AF_UNIX)
    withUnsafeMutableBytes(of: &address.sun_path) { path.utf8CString.withUnsafeBytes($0.copyMemory) }
    let open = withUnsafePointer(to: &address) {
      $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
        connect(place, $0, socklen_t(MemoryLayout<sockaddr_un>.size))
      }
    }
    guard open == 0, var line = try? JSONSerialization.data(withJSONObject: ["id": 1, "method": method, "args": args])
    else { return nil }
    line.append(10)
    guard line.withUnsafeBytes({ write(place, $0.baseAddress, $0.count) }) == line.count else { return nil }
    var answer = Data(), part = [UInt8](repeating: 0, count: 16 << 10)
    while answer.last != 10 {
      let count = read(place, &part, part.count)
      guard count > 0 else { return nil }
      answer.append(contentsOf: part[..<count])
    }
    return answer
  }
}
