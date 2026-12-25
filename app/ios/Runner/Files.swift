import UIKit
import UniformTypeIdentifiers

/// Saves a text where the person wants it, and reads one that they choose.
@MainActor
final class Files: NSObject, UIDocumentPickerDelegate {
    private var waiting: CheckedContinuation<URL?, Never>?

    nonisolated override init() { super.init() }

    func save(_ text: String, as name: String) async throws -> Bool {
        let file = FileManager.default.temporaryDirectory.appendingPathComponent(name)
        try text.write(to: file, atomically: true, encoding: .utf8)
        defer { try? FileManager.default.removeItem(at: file) }
        return await ask(UIDocumentPickerViewController(forExporting: [file], asCopy: true)) != nil
    }

    func open() async throws -> String? {
        guard let file = await ask(UIDocumentPickerViewController(forOpeningContentTypes: [.item], asCopy: true)) else { return nil }
        defer { try? FileManager.default.removeItem(at: file) } // a copy that iOS has made for the app
        let size = try file.resourceValues(forKeys: [.fileSizeKey]).fileSize ?? 0
        guard size <= 1 << 20 else { return "" } // too long for settings, the interface says that it is another file
        return String(decoding: try Data(contentsOf: file), as: UTF8.self)
    }

    /// Hands the text to another app that the person chooses.
    func share(_ text: String) -> Bool {
        guard let top else { return false }
        let sheet = UIActivityViewController(activityItems: [text], applicationActivities: nil)
        sheet.popoverPresentationController?.sourceView = top.view // an iPad shows it beside something
        sheet.popoverPresentationController?.sourceRect = CGRect(x: top.view.bounds.midX, y: top.view.bounds.maxY - 1, width: 1, height: 1)
        top.present(sheet, animated: true)
        return true
    }

    /// The screen above all others.
    private var top: UIViewController? {
        let windows = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.flatMap(\.windows)
        var top = windows.first(where: \.isKeyWindow)?.rootViewController
        while let above = top?.presentedViewController { top = above }
        return top
    }

    private func ask(_ picker: UIDocumentPickerViewController) async -> URL? {
        guard let top else { return nil }
        picker.delegate = self
        waiting?.resume(returning: nil)
        return await withCheckedContinuation {
            waiting = $0
            top.present(picker, animated: true)
        }
    }

    private func answer(_ url: URL?) {
        waiting?.resume(returning: url)
        waiting = nil
    }

    func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) { answer(urls.first) }
    func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) { answer(nil) }
}
