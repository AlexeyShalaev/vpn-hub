import Core
import Foundation

/// What the app and its VPN extension have in common: one folder with the hubs, the choices and the last answers.
enum Shared {
    static let group = "group.io.github.alexeyshalaev.vpnhub"

    static var version: String { Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "" }

    static var system: String {
        let v = ProcessInfo.processInfo.operatingSystemVersion
        return "iOS \(v.majorVersion).\(v.minorVersion)"
    }

    static func open() throws -> IphonePhone {
        guard var folder = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: group) else {
            throw Failure.noFolder
        }
        folder.appendPathComponent("vpn", isDirectory: true)
        // the VPN comes back after a restart, as soon as the phone was unlocked once
        try FileManager.default.createDirectory(
            at: folder, withIntermediateDirectories: true,
            attributes: [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication])
        var values = URLResourceValues()
        values.isExcludedFromBackup = true // the keys belong to this phone
        try folder.setResourceValues(values)
        var error: NSError?
        guard let phone = IphoneOpen(folder.path, version, system, &error) else { throw error ?? Failure.noFolder }
        return phone
    }

    enum Failure: Error { case noFolder, noAnswer }
}

extension IphonePhone {
    /// The arguments and the answer are the ones of lib/native.dart.
    func ask(_ method: String, _ arguments: Any?) throws -> Any? {
        try ask(method, json: Shared.json(arguments))
    }

    func ask(_ method: String, json: Data) throws -> Any? {
        var error: NSError?
        let answer = call(method, args: String(decoding: json, as: UTF8.self), error: &error)
        if let error { throw error }
        return try Shared.value(Data(answer.utf8))
    }
}

extension Shared {
    static func json(_ value: Any?) -> Data {
        (try? JSONSerialization.data(withJSONObject: value ?? NSNull(), options: .fragmentsAllowed)) ?? Data("null".utf8)
    }

    static func value(_ json: Data) throws -> Any? {
        let value = try JSONSerialization.jsonObject(with: json, options: .fragmentsAllowed)
        return value is NSNull ? nil : value
    }
}
