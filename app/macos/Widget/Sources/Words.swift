import Foundation

/// Texts in the language that the person has chosen in the app, or in the one of the Mac.
struct Words {
  var language = ""

  func tr(_ ru: String, _ en: String) -> String {
    let isRussian = language == "ru" || language != "en" && Locale.preferredLanguages.first?.hasPrefix("ru") == true
    return isRussian ? ru : en
  }

  /// The window says the same with more words, see SwitchView in lib/screens/home.dart.
  func state(_ now: Now) -> String {
    switch now.text {
    case "on": tr("VPN включён", "VPN is on")
    case "off": tr("VPN выключен", "VPN is off")
    case "connecting": tr("Подключаемся…", "Connecting…")
    case "paused": tr("Пауза до \(clock(now.end))", "Paused until \(clock(now.end))")
    case "closed": tr("Интернет закрыт", "The internet is closed")
    case "no_hub": tr("Ещё не настроен", "Not set up yet")
    case "disconnected": tr("Отключён от хаба", "Disconnected from the hub")
    case "no_server": tr("Город недоступен", "City not available")
    case "no_internet": tr("Интернета нет", "No internet")
    case "failed": tr("Не включился", "Did not turn on")
    case "other_vpn": tr("Мешает другой VPN", "Another VPN is in the way")
    case "picking": tr("Подбираем настройки", "Finding settings")
    case "listed": tr("Только разрешённые сайты", "Only permitted sites open")
    case "no_answer": tr("Нет ответа", "No answer")
    case "no_service": tr("Служба не отвечает", "The service does not answer")
    default: now.off ? tr("VPN выключен", "VPN is off") : tr("VPN включён", "VPN is on")
    }
  }

  func pause(_ length: Int) -> String {
    if length == 15 { return tr("Пауза 15 минут", "Pause 15 minutes") }
    let hours = length / 60, minutes = length % 60
    let parts = [hours > 0 ? tr("\(hours) ч", "\(hours) h") : "", minutes > 0 ? tr("\(minutes) мин", "\(minutes) min") : ""]
    return tr("Пауза ", "Pause ") + parts.filter { !$0.isEmpty }.joined(separator: " ")
  }

  private func clock(_ time: Date?) -> String {
    guard let time else { return "" }
    let text = time.formatted(date: .omitted, time: .shortened)
    return Calendar.current.isDateInToday(time) ? text : tr("\(text) завтра", "\(text) tomorrow")
  }

  static func `protocol`(_ id: String) -> String {
    [
      "xray": "Xray Reality", "xray_xhttp": "Xray XHTTP", "hysteria2": "Hysteria2", "awg": "AmneziaWG",
      "awg_legacy": "AmneziaWG Legacy", "outline": "Outline", "openvpn": "OpenVPN", "wireguard": "WireGuard",
    ][id] ?? id
  }
}
