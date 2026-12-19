import Foundation
import RawlineCore
import UIKit

/// The diagnostics report (RawlineMobile's CoreDiagnostics export): versions, the device, the settings without
/// secrets, which kinds of servers are saved and the tunnel log, with addresses, keys and links masked. Only shared
/// when the user sends it on.
enum Diagnostics {
    static func export() -> URL? {
        var lines: [String] = []
        let info = Bundle.main.infoDictionary ?? [:]
        lines.append("Rawline iOS \(info["CFBundleShortVersionString"] as? String ?? "?") (\(info["CFBundleVersion"] as? String ?? "?"))")
        lines.append("Core \(RliosCoreVersion()), \(RliosGoVersion())")
        lines.append("Native transports: \(RliosLinkedCarriers())")
        lines.append("Device: \(UIDevice.current.model), iOS \(UIDevice.current.systemVersion)")
        lines.append("Memory: \(ProcessInfo.processInfo.physicalMemory / 1_048_576) MB")
        var settings = VPNSettings.load()
        settings.apiSecret = "[hidden]"
        settings.ruleSets = settings.ruleSets.map { RuleSet(name: $0.name, url: "[url]", action: $0.action) }
        lines.append("Settings: " + settings.json)
        let db = ProfileDatabase.load()
        let kinds = Dictionary(grouping: db.profiles, by: \.type).map { "\($0.key)×\($0.value.count)" }.sorted()
        lines.append("Profiles: \(db.profiles.count) [\(kinds.joined(separator: ", "))], subscriptions: \(db.subscriptions.count)")
        if let selected = db.profiles.first(where: { $0.id == db.selected }) {
            lines.append("Selected: \(selected.type), supported \(selected.supported)" + (selected.note.map { ", \($0)" } ?? ""))
        }
        lines.append("")
        lines.append("--- tunnel log ---")
        let log = (try? String(contentsOf: AppGroup.tunnelLogFile, encoding: .utf8)) ?? ""
        lines.append(mask(String(log.suffix(400_000))))
        let url = FileManager.default.temporaryDirectory.appendingPathComponent("rawline-ios-diagnostics.txt")
        do {
            try lines.joined(separator: "\n").write(to: url, atomically: true, encoding: .utf8)
            return url
        } catch {
            return nil
        }
    }

    /// Hides IPv4 addresses (but keeps loopback), share links and long base64 or hex keys.
    static func mask(_ text: String) -> String {
        var out = text
        let rules: [(String, String)] = [
            (#"[a-zA-Z][a-zA-Z0-9+.-]{1,15}://[^\s"']+"#, "[link]"),
            (#"\b(?!127\.0\.0\.1\b)(?:\d{1,3}\.){3}\d{1,3}\b"#, "[ip]"),
            (#"\b[A-Za-z0-9+/_-]{32,}={0,2}"#, "[key]"),
        ]
        for (pattern, replacement) in rules {
            out = out.replacingOccurrences(of: pattern, with: replacement, options: .regularExpression)
        }
        return out
    }
}
