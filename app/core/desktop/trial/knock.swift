// Programs of macOS itself, Safari among them, do not use the usual sockets: their packets may take a way of their own
// through the system. This one holds its connections for as long as it can and opens new ones all the time.
import Foundation
import Network

let queue = DispatchQueue(label: "knock")

func knock(_ port: NWEndpoint.Port, _ kind: NWParameters, every pause: Double, forever: Bool) {
    let connection = NWConnection(host: NWEndpoint.Host(CommandLine.arguments[1]), port: port, using: kind)
    var over = false
    func end() {
        if over { return }
        over = true
        connection.cancel()
        queue.asyncAfter(deadline: .now() + 0.2) { knock(port, kind.copy(), every: pause, forever: forever) }
    }
    func send() {
        if over { return }
        connection.send(content: Data("hello".utf8), completion: .contentProcessed { error in if error != nil { end() } })
        queue.asyncAfter(deadline: .now() + pause) { send() }
    }
    connection.stateUpdateHandler = { state in
        if case .ready = state { send() }
        if case .failed = state { end() }
    }
    connection.start(queue: queue)
    if !forever { queue.asyncAfter(deadline: .now() + 1) { end() } }
}

for forever in [true, false] {
    knock(9999, .udp, every: 0.05, forever: forever)
    knock(443, .tcp, every: 0.5, forever: forever)
}
dispatchMain()
