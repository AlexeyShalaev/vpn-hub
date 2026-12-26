import Core
import Network
import NetworkExtension

/// The VPN. iOS runs it as a program of its own, also when the app is closed, and ends it at about 50 MB of memory.
final class PacketTunnelProvider: NEPacketTunnelProvider {
    private let work = DispatchQueue(label: "vpn") // starts, stops and changes of the network, one after another
    private let questions = DispatchQueue(label: "questions", attributes: .concurrent)
    private let network = NWPathMonitor()
    private var phone: IphonePhone?
    private var card = ""
    private var begin: (() -> Void)?

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        // the first word about the network comes at once, also when there is none
        begin = { [self] in
            start { error in
                if error != nil { self.network.cancel() }
                completionHandler(error)
            }
        }
        network.pathUpdateHandler = { [weak self] in self?.moved($0) }
        network.start(queue: work)
    }

    private func start(_ done: @escaping (Error?) -> Void) {
        do {
            let phone = try Shared.open()
            self.phone = phone
            try phone.prepare(card) // also reads the DNS servers of the network: later the VPN stands in their place
            setTunnelNetworkSettings(Self.settings()) { [self] error in
                work.async {
                    if let error { return done(error) }
                    do {
                        try phone.start()
                        done(nil)
                    } catch {
                        done(error)
                    }
                }
            }
        } catch {
            done(error)
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        network.cancel()
        work.async { [self] in
            phone?.stop()
            completionHandler()
        }
    }

    override func handleAppMessage(_ message: Data, completionHandler: ((Data?) -> Void)?) {
        questions.async { [self] in
            guard let question = (try? Shared.value(message)) as? [String: Any], let method = question["method"] as? String,
                  let phone else { return completionHandler?(nil) ?? () }
            do {
                let result = try phone.ask(method, question["args"])
                completionHandler?(Shared.json(["result": result ?? NSNull()]))
            } catch {
                completionHandler?(Shared.json(["error": error.localizedDescription]))
            }
        }
    }

    private func moved(_ path: Network.NWPath) {
        let now = Self.card(of: path)
        if let begin {
            card = now
            self.begin = nil
            return begin()
        }
        guard now != card else { return } // also called when nothing that matters has changed
        card = now
        phone?.networkChanged(now)
    }

    /// The network card under the VPN, empty without a network.
    private static func card(of path: Network.NWPath) -> String {
        guard path.status == .satisfied else { return "" }
        return path.availableInterfaces.first { $0.type != .other && $0.type != .loopback }?.name ?? ""
    }

    private static func settings() -> NEPacketTunnelNetworkSettings {
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1") // iOS wants something here
        let v4 = NEIPv4Settings(addresses: [IphoneAddress()], subnetMasks: ["255.255.255.252"])
        v4.includedRoutes = [.default()]
        settings.ipv4Settings = v4
        // the servers carry no IPv6: it enters the VPN and is refused there, or it would go past the VPN
        let v6 = NEIPv6Settings(addresses: [IphoneAddress6()], networkPrefixLengths: [NSNumber(value: IphoneShift6)])
        v6.includedRoutes = [.default()]
        settings.ipv6Settings = v6
        let dns = NEDNSSettings(servers: [IphoneDNS()])
        dns.matchDomains = [""] // every name, not only the ones of some zone
        settings.dnsSettings = dns
        settings.mtu = NSNumber(value: IphoneMTU)
        return settings
    }
}
