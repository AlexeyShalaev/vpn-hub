import Core
import Flutter
import UIKit

/// Everything the interface asks from iOS goes through one channel, see lib/native.dart.
final class Bridge: NSObject, FlutterPlugin, FlutterSceneLifeCycleDelegate {
    private let channel: FlutterMethodChannel
    private let phone: Result<IphonePhone, Error>
    private let vpn: Vpn?
    private let files = Files()
    private var link: String? // the one that has opened the app, until the interface asks for it
    private var listening = false

    static func register(with registrar: FlutterPluginRegistrar) {
        let channel = FlutterMethodChannel(name: "vpnhub", binaryMessenger: registrar.messenger())
        let bridge = Bridge(channel)
        registrar.addMethodCallDelegate(bridge, channel: channel)
        registrar.addSceneDelegate(bridge)
    }

    private init(_ channel: FlutterMethodChannel) {
        self.channel = channel
        phone = Result { try Shared.open() }
        vpn = (try? phone.get()).map(Vpn.init)
    }

    func handle(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
        Task { @MainActor in
            do {
                result(try await answer(call.method, call.arguments))
            } catch {
                result(FlutterError(code: "failed", message: (error as NSError).domain, details: nil))
            }
        }
    }

    @MainActor
    private func answer(_ method: String, _ arguments: Any?) async throws -> Any? {
        switch method {
        case "link":
            listening = true
            defer { link = nil }
            return link
        case "device":
            return ["name": UIDevice.current.name, "os": Shared.system, "version": Shared.version]
        case "url":
            guard let url = (arguments as? String).flatMap(URL.init) else { return nil }
            await UIApplication.shared.open(url)
            return nil
        case "signIn": return FlutterMethodNotImplemented // Safari opens the page, and its answer comes as a link
        case "exportFile":
            guard let file = arguments as? [String: String], let name = file["name"], let text = file["text"] else { return false }
            return try await files.save(text, as: name)
        case "importFile": return try await files.open()
        case "share": return files.share(arguments as? String ?? "")
        default: break
        }
        guard let vpn else {
            _ = try phone.get()
            return nil
        }
        switch method {
        case "start": return try await vpn.start()
        case "stop":
            try await vpn.stop()
            return nil
        case "status": return try await vpn.status()
        default: return try await vpn.ask(method, arguments)
        }
    }

    // --- links: vpnhub://pair?url=…&code=… ---

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions?) -> Bool {
        take(options?.urlContexts ?? [])
    }

    func scene(_ scene: UIScene, openURLContexts contexts: Set<UIOpenURLContext>) -> Bool { take(contexts) }

    private func take(_ contexts: Set<UIOpenURLContext>) -> Bool {
        guard let url = contexts.map(\.url).first(where: { $0.scheme == "vpnhub" }) else { return false }
        if listening { channel.invokeMethod("link", arguments: url.absoluteString) } else { link = url.absoluteString }
        return true
    }
}
