import CoreGraphics
import Foundation

let args = CommandLine.arguments
let x = Double(args[1])!, y = Double(args[2])!, step = args[3], w = Double(args[4])!, h = Double(args[5])!
func post(_ event: CGEvent?) {
  event?.post(tap: .cghidEventTap)
  usleep(60_000)
}
func mouse(_ type: CGEventType, _ point: CGPoint) {
  post(CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: point, mouseButton: .left))
}
if step.hasPrefix("wheel:") {
  mouse(.mouseMoved, CGPoint(x: x + w / 2, y: y + h / 2))
  for _ in 0..<10 {
    post(CGEvent(scrollWheelEvent2Source: nil, units: .pixel, wheelCount: 1, wheel1: Int32(step.dropFirst(6))! / 10, wheel2: 0, wheel3: 0))
  }
} else {
  let to = step.split(separator: ",").map { Double($0)! }
  let point = CGPoint(x: x + to[0], y: y + to[1])
  mouse(.mouseMoved, point)
  mouse(.leftMouseDown, point)
  mouse(.leftMouseUp, point)
}
