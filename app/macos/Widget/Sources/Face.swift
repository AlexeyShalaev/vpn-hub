import AppIntents
import SwiftUI
import WidgetKit

/// The colours of Palette in lib/ui.dart. Where macOS draws widgets in one colour, only light and dark are left.
struct Colors {
  let card, text, text2, chip, strong, ring, on, trouble, over: Color

  init(dark: Bool, plain: Bool) {
    func rgb(_ light: UInt32, _ night: UInt32) -> Color {
      let c = dark ? night : light
      return Color(red: Double(c >> 16) / 255, green: Double(c >> 8 & 255) / 255, blue: Double(c & 255) / 255)
    }
    card = rgb(0xffffff, 0x1c1e21)
    text = plain ? .primary : rgb(0x17181b, 0xf1f2f4)
    text2 = plain ? .secondary : rgb(0x5d626b, 0xa0a6af)
    // macOS 26 and newer make a dark card lighter, so this has no colour of its own there
    chip = plain ? .primary.opacity(0.14) : dark ? .white.opacity(0.09) : rgb(0xe9ebed, 0)
    strong = plain ? .primary.opacity(0.34) : text
    ring = plain ? .primary.opacity(0.5) : rgb(0xa9aeb6, 0x6b717b)
    on = plain ? .primary : rgb(0x0f7a53, 0x3ecb93)
    trouble = plain ? .primary : rgb(0x8a6110, 0xe0b050)
    over = plain ? .primary : rgb(0xffffff, 0x101214)
  }
}

struct Face: View {
  let now: Now, wide: Bool
  @Environment(\.widgetRenderingMode) private var mode
  @Environment(\.colorScheme) private var scheme

  private var dark: Bool { now.theme == "system" || now.theme.isEmpty ? scheme == .dark : now.theme == "dark" }
  private var plain: Bool { mode != .fullColor }
  private var c: Colors { Colors(dark: dark, plain: plain) }
  private var words: Words { Words(language: now.language) }
  /// Without them the way goes through the window: a click on the widget opens it.
  private var usable: Bool { !["no_hub", "disconnected", "no_service"].contains(now.text) || !now.off }

  var body: some View {
    HStack(spacing: 14) {
      state
      if wide, usable, !lines.isEmpty {
        VStack(spacing: 6) { ForEach(Array(lines.enumerated()), id: \.offset) { button($0.element) } }
      }
    }
    .frame(maxWidth: .infinity, maxHeight: .infinity)
    .containerBackground(c.card, for: .widget)
    .widgetURL(URL(string: "vpnhub://open"))
    .environment(\.colorScheme, plain ? scheme : dark ? .dark : .light)
  }

  private var state: some View {
    VStack(alignment: .leading, spacing: 0) {
      HStack(alignment: .top) {
        Mark(look: now.look, colors: c).frame(width: 38, height: 38).widgetAccentable()
        Spacer(minLength: 6)
        if wide {
          Text(Words.protocol(now.protocol)).font(.system(size: 11)).foregroundStyle(c.text2)
        }
      }
      Spacer(minLength: 4)
      Text(city).font(.system(size: 17, weight: .semibold)).foregroundStyle(c.text)
      Text(words.state(now)).font(.system(size: 12)).foregroundStyle(c.text2)
      if usable {
        Spacer(minLength: 6)
        button(
          now.off
            ? Line(title: now.text == "paused" ? words.tr("Включить сейчас", "Turn on now") : words.tr("Включить", "Turn on"), order: Order("on"), strong: true)
            : Line(title: words.tr("Выключить", "Turn off"), order: Order("off")))
      }
    }
    .lineLimit(1)
    .minimumScaleFactor(0.7)
    .frame(maxWidth: .infinity, alignment: .leading)
  }

  private var city: String {
    now.hub.isEmpty && now.city.isEmpty ? "VPN Hub" : now.city.isEmpty ? words.tr("Авто", "Automatic") : now.city
  }

  struct Line {
    var title: String
    var order: Order
    var strong = false, chosen = false
  }

  /// Four lines on the right: the cities, and the pause under them when there is one.
  private var lines: [Line] {
    var pause: Line?
    if now.text == "paused" {
      pause = Line(title: words.tr("Не включать", "Keep it off"), order: Order("off"))
    } else if !now.off {
      pause = Line(title: words.tr("Пауза 15 минут", "Pause 15 minutes"), order: Order("pause"))
    }
    let room = pause == nil ? 3 : 2  // next to "Auto"
    var shown = Array(now.cities.prefix(room))
    if let chosen = now.cities.first(where: { $0.id == now.chosen }), !shown.contains(chosen) {
      shown[shown.count - 1] = chosen
    }
    let all = shown.isEmpty ? [] : [Now.City(name: words.tr("Авто", "Automatic"))] + shown
    return all.map {
      Line(title: $0.name, order: Order("city", hub: now.hub, city: $0.id), chosen: $0.id == now.chosen)
    } + (pause.map { [$0] } ?? [])
  }

  private func button(_ line: Line) -> some View {
    // green would say that the VPN works
    let chosen = plain ? c.strong : now.look == .on || now.look == .wait ? c.on : c.text2
    return Button(intent: line.order) {
      Text(line.title)
        .font(.system(size: 12, weight: .medium))
        .lineLimit(1)
        .minimumScaleFactor(0.7)
        .padding(.horizontal, 8)
        .frame(maxWidth: .infinity, minHeight: 28, maxHeight: 28)
        .foregroundStyle(line.strong || line.chosen ? c.over : c.text)
        .background(line.strong ? c.strong : line.chosen ? chosen : c.chip, in: RoundedRectangle(cornerRadius: 10))
    }
    .buttonStyle(.plain)
    .accessibilityAddTraits(line.chosen ? .isSelected : [])
  }
}

/// The circle of the widgets on Android: full when the VPN works, a ring when it does not.
struct Mark: View {
  let look: Now.Look, colors: Colors

  var body: some View {
    GeometryReader { space in
      let side = space.size.width, all = CGRect(x: 0, y: 0, width: side, height: side)
      let letter = letter(side).strokedPath(StrokeStyle(lineWidth: side * 0.09, lineCap: .round, lineJoin: .round))
      switch look {
      case .on, .trouble:
        Path(ellipseIn: all).subtracting(letter).fill(look == .on ? colors.on : colors.trouble)
      case .off, .wait:
        let color = look == .off ? colors.ring : colors.on
        Path(ellipseIn: all.insetBy(dx: side * 0.035, dy: side * 0.035)).stroke(color, lineWidth: side * 0.07)
        letter.fill(color)
      }
    }
    .accessibilityHidden(true)
  }

  private func letter(_ side: CGFloat) -> Path {
    Path {
      $0.move(to: CGPoint(x: side * 0.34, y: side * 0.36))
      $0.addLine(to: CGPoint(x: side * 0.5, y: side * 0.67))
      $0.addLine(to: CGPoint(x: side * 0.66, y: side * 0.36))
    }
  }
}
