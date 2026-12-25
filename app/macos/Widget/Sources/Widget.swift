import SwiftUI
import WidgetKit

@main
struct HubWidget: Widget {
  var body: some WidgetConfiguration {
    StaticConfiguration(kind: "switch", provider: Moments()) { Face(now: $0.now, wide: $0.wide) }
      .configurationDisplayName("VPN Hub")
      .description(Words().tr("Включить и выключить VPN, выбрать город", "Turn the VPN on and off, choose a city"))
      .supportedFamilies([.systemSmall, .systemMedium])
  }
}

struct Moment: TimelineEntry {
  var date = Date()
  var now = Now()
  var wide = false
}

/// The app asks for a new picture after every change, see Tray.swift. The times here are for a Mac where it is closed.
struct Moments: TimelineProvider {
  /// For the gallery.
  private func sample(_ context: Context) -> Moment {
    let tr = Words().tr
    let names = [
      tr("Амстердам", "Amsterdam"), tr("Хельсинки", "Helsinki"), tr("Франкфурт", "Frankfurt"), tr("Варшава", "Warsaw"),
    ]
    return Moment(
      now: Now(
        look: .on, off: false, text: "on", city: names[0], protocol: "awg", cities: names.map { Now.City(id: $0, name: $0) }
      ), wide: context.family == .systemMedium)
  }

  func placeholder(in context: Context) -> Moment { sample(context) }

  private func look(_ context: Context) -> Moment {
    Moment(now: Service.look() ?? Now(), wide: context.family == .systemMedium)
  }

  func getSnapshot(in context: Context, completion: @escaping (Moment) -> Void) {
    completion(context.isPreview ? sample(context) : look(context))
  }

  func getTimeline(in context: Context, completion: @escaping (Timeline<Moment>) -> Void) {
    let moment = look(context), now = moment.now
    let next = now.look == .wait ? 5 : now.text == "no_service" ? 60 : 900.0
    let soon = Date(timeIntervalSinceNow: next)
    completion(Timeline(entries: [moment], policy: .after(min(soon, now.end?.addingTimeInterval(3) ?? soon))))
  }
}
