import Foundation
import SQLite3
import SwiftUI
import UIKit
import RawlineCore

/// Backups: this app's own JSON copy (profiles, subscriptions, settings) and restoring the profiles and
/// subscriptions of a Rawline desktop or RawlineMobile `.rwlbackup` (its SQLite database, read here with the
/// system SQLite; each profile's outbound JSON goes through the same Go parser as an imported link).
struct IOSBackup: Codable {
    var format = "rawline-ios-backup"
    var version = 1
    var created = Date()
    var database: ProfileDatabase
    var settings: VPNSettings
}

extension ProfileStore {
    /// Writes a backup file to the temporary folder for the share sheet.
    func exportBackup() -> URL? {
        let backup = IOSBackup(database: db, settings: settings)
        let stamp = ISO8601DateFormatter().string(from: Date()).prefix(10)
        let url = FileManager.default.temporaryDirectory.appendingPathComponent("rawline-ios-\(stamp).json")
        do {
            let encoder = JSONEncoder()
            encoder.dateEncodingStrategy = .iso8601
            try encoder.encode(backup).write(to: url, options: [.atomic, .completeFileProtection])
            return url
        } catch {
            message = error.localizedDescription
            return nil
        }
    }

    /// A file from the importer: a backup is restored, anything else is imported as text. Returns false
    /// when the file is no backup.
    func restoreIfBackup(_ url: URL) -> Bool {
        guard let handle = try? FileHandle(forReadingFrom: url) else { return false }
        let head = (try? handle.read(upToCount: 64)) ?? Data()
        try? handle.close()
        if head.starts(with: Data("THRN".utf8)) {
            restoreRwl(url)
            return true
        }
        guard String(decoding: head, as: UTF8.self).contains("rawline-ios-backup"),
              let data = try? Data(contentsOf: url) else { return false }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        guard let backup = try? decoder.decode(IOSBackup.self, from: data), backup.format == "rawline-ios-backup" else {
            message = String(localized: "Резервная копия повреждена")
            return true
        }
        replaceAll(database: backup.database, settings: backup.settings)
        message = String(localized: "Восстановлено серверов: \(backup.database.profiles.count)")
        return true
    }

    private func restoreRwl(_ url: URL) {
        let dbURL = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString + ".db")
        defer { try? FileManager.default.removeItem(at: dbURL) }
        var error: NSError?
        _ = RliosExtractBackupDatabase(url.path, dbURL.path, &error)
        if let error {
            message = error.localizedDescription
            return
        }
        var sqlite: OpaquePointer?
        guard sqlite3_open_v2(dbURL.path, &sqlite, SQLITE_OPEN_READONLY, nil) == SQLITE_OK else {
            message = String(localized: "Не удалось открыть базу резервной копии")
            sqlite3_close(sqlite)
            return
        }
        defer { sqlite3_close(sqlite) }
        func rows(_ sql: String, _ each: (OpaquePointer) -> Void) {
            var stmt: OpaquePointer?
            guard sqlite3_prepare_v2(sqlite, sql, -1, &stmt, nil) == SQLITE_OK, let stmt else { return }
            defer { sqlite3_finalize(stmt) }
            while sqlite3_step(stmt) == SQLITE_ROW { each(stmt) }
        }
        func text(_ stmt: OpaquePointer, _ i: Int32) -> String {
            sqlite3_column_text(stmt, i).map { String(cString: $0) } ?? ""
        }
        // Groups with a URL are subscriptions; their profiles stay with them until the next update.
        var subscriptions: [Int64: Subscription] = [:]
        rows("SELECT id, name, url FROM groups") { stmt in
            let url = text(stmt, 2).trimmingCharacters(in: .whitespaces)
            guard let u = URL(string: url), ["http", "https"].contains(u.scheme?.lowercased() ?? "") else { return }
            let name = text(stmt, 1)
            subscriptions[sqlite3_column_int64(stmt, 0)] = Subscription(name: name.isEmpty ? (u.host ?? url) : name, url: url)
        }
        var added: [StoredProfile] = []
        var skipped = 0
        rows("SELECT name, outbound_json, gid FROM profiles ORDER BY gid, id") { stmt in
            let name = text(stmt, 0)
            guard var outbound = (try? JSONSerialization.jsonObject(with: Data(text(stmt, 1).utf8))) as? [String: Any] else {
                skipped += 1
                return
            }
            if !name.isEmpty { outbound["tag"] = name }
            guard let raw = try? JSONSerialization.data(withJSONObject: outbound) else { skipped += 1; return }
            var parseError: NSError?
            let output = RliosParseLinks(String(decoding: raw, as: UTF8.self), &parseError)
            let group = subscriptions[sqlite3_column_int64(stmt, 2)]?.id.uuidString
            let parsed = parseError == nil ? StoredProfile.fromParserOutput(output, group: group) : []
            if parsed.isEmpty { skipped += 1 }
            added.append(contentsOf: parsed)
        }
        let existing = Set(db.subscriptions.map(\.url))
        var next = db
        next.subscriptions.append(contentsOf: subscriptions.values.filter { !existing.contains($0.url) })
        next.profiles.append(contentsOf: added)
        if next.selected == nil { next.selected = added.first(where: \.supported)?.id }
        replaceAll(database: next, settings: settings)
        message = String(localized: "Из резервной копии: серверов \(added.count), подписок \(subscriptions.count), пропущено \(skipped)")
    }
}

/// The system share sheet for a file.
struct ShareSheet: UIViewControllerRepresentable {
    let url: URL
    func makeUIViewController(context: Context) -> UIActivityViewController {
        UIActivityViewController(activityItems: [url], applicationActivities: nil)
    }
    func updateUIViewController(_ controller: UIActivityViewController, context: Context) {}
}

struct ShareTarget: Identifiable {
    let url: URL
    var id: String { url.path }
}
