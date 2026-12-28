import Core
import Foundation
import NetworkExtension

/// The switch. The VPN itself lives in the extension, see Tunnel/PacketTunnelProvider.swift.
final class Vpn {
    private let phone: IphonePhone
    private var manager: NETunnelProviderManager?
    private var trouble = "" // why the VPN has not come on since the last tap, a word that lib/screens/home.dart knows
    private var started = Date.distantPast

    init(phone: IphonePhone) { self.phone = phone }

    private func load() async throws -> NETunnelProviderManager? {
        if manager == nil { manager = try await NETunnelProviderManager.loadAllFromPreferences().first }
        return manager
    }

    private var session: NETunnelProviderSession? { manager?.connection as? NETunnelProviderSession }

    private var isOn: Bool { session.map { $0.status == .connected || $0.status == .reasserting } ?? false }

    /// False when the person did not allow the VPN.
    func start() async throws -> Bool {
        trouble = "failed" // until it works
        started = .distantPast
        let manager = try await load() ?? NETunnelProviderManager()
        let settings = manager.protocolConfiguration as? NETunnelProviderProtocol ?? NETunnelProviderProtocol()
        settings.providerBundleIdentifier = "\(Bundle.main.bundleIdentifier ?? "").tunnel"
        settings.serverAddress = "VPN Hub" // only for the eyes, the servers are in the shared folder
        settings.disconnectOnSleep = false
        manager.protocolConfiguration = settings
        manager.localizedDescription = "VPN Hub"
        manager.isEnabled = true // another VPN app may have taken the place
        do {
            try await manager.saveToPreferences()
        } catch let error as NEVPNError where error.code == .configurationReadWriteFailed {
            trouble = "permission"
            return false
        }
        try await manager.loadFromPreferences() // a new one cannot start without it
        self.manager = manager
        _ = try? phone.ask("starting", nil)
        try manager.connection.startVPNTunnel()
        started = Date()
        return true
    }

    func stop() async throws {
        trouble = ""
        guard let manager = try await load() else { return }
        if manager.isOnDemandEnabled { // or iOS would switch it on again at once
            manager.isOnDemandEnabled = false
            try await manager.saveToPreferences()
        }
        manager.connection.stopVPNTunnel()
    }

    /// From now on iOS switches the VPN on by itself: after a restart, an update or a failure. Not before it has worked,
    /// or iOS would try again and again to start one that cannot work.
    private func stay() async {
        guard let manager, !manager.isOnDemandEnabled else { return }
        let always = NEOnDemandRuleConnect()
        always.interfaceTypeMatch = .any
        manager.onDemandRules = [always]
        manager.isOnDemandEnabled = true
        do { try await manager.saveToPreferences() } catch { self.manager = nil }
    }

    func status() async throws -> Any? {
        _ = try? await load()
        switch session?.status {
        case .connected, .reasserting:
            guard let status = try? await askExtension("status", nil, wait: 3) else { return state("connecting") }
            trouble = ""
            await stay()
            return status
        case .connecting: return state("connecting")
        default:
            if Date().timeIntervalSince(started) < 2 { return state("connecting") } // iOS begins a moment after the tap
            let status = try phone.ask("status", nil) as? String ?? "{}"
            // the extension leaves its reason, but iOS may have ended it, or not started it at all
            guard !trouble.isEmpty, var told = try Shared.value(Data(status.utf8)) as? [String: Any],
                  (told["error"] as? String ?? "").isEmpty else { return status }
            told["error"] = trouble
            return String(decoding: Shared.json(told), as: UTF8.self)
        }
    }

    private func state(_ name: String) -> String { #"{"state": "\#(name)"}"# }

    /// What needs the running core goes to the extension while the VPN is on: a second connection with the same keys would
    /// break the first one, and a hub whose address is blocked here is reached through the VPN.
    func ask(_ method: String, _ arguments: Any?) async throws -> Any? {
        let atWork = [
            "refresh", "probe", "journal", "connections", "closed", "guard", "restart", "used", "forgetUsed", "opensPast", "openedPast",
        ]
        if atWork.contains(method) {
            _ = try? await load()
            if isOn { return try await askExtension(method, arguments, wait: 60) }
        }
        let phone = phone
        return try await Task.detached { try phone.ask(method, arguments) }.value
    }

    private func askExtension(_ method: String, _ arguments: Any?, wait: TimeInterval) async throws -> Any? {
        guard let session else { throw Shared.Failure.noAnswer }
        let question = Shared.json(["method": method, "args": arguments ?? NSNull()])
        let answer: Data? = try await withCheckedThrowingContinuation { continuation in
            let once = Once(continuation)
            // iOS forgets a question when the extension ends
            DispatchQueue.global().asyncAfter(deadline: .now() + wait) { once.resume(.failure(Shared.Failure.noAnswer)) }
            do {
                try session.sendProviderMessage(question) { once.resume(.success($0)) }
            } catch {
                once.resume(.failure(error))
            }
        }
        guard let answer, let told = try Shared.value(answer) as? [String: Any] else { throw Shared.Failure.noAnswer }
        if let error = told["error"] as? String { throw NSError(domain: error, code: 1) }
        return told["result"].flatMap { $0 is NSNull ? nil : $0 }
    }
}

private final class Once: @unchecked Sendable {
    private let lock = NSLock()
    private var continuation: CheckedContinuation<Data?, Error>?

    init(_ continuation: CheckedContinuation<Data?, Error>) { self.continuation = continuation }

    func resume(_ result: Result<Data?, Error>) {
        lock.lock()
        let waiting = continuation
        continuation = nil
        lock.unlock()
        waiting?.resume(with: result)
    }
}
