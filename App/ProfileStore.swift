import Foundation
import RawlineCore

@MainActor
final class ProfileStore: ObservableObject {
    @Published private(set) var db = ProfileDatabase.load()
    @Published var settings = VPNSettings.load()
    @Published var message: String?

    var selected: StoredProfile? {
        db.profiles.first { $0.id == db.selected } ?? db.profiles.first { $0.supported }
    }

    func select(_ profile: StoredProfile) {
        db.selected = profile.id
        persist()
    }

    func delete(at offsets: IndexSet, in list: [StoredProfile]) {
        let ids = Set(offsets.map { list[$0].id })
        db.profiles.removeAll { ids.contains($0.id) }
        persist()
    }

    /// Clipboard, QR or typed text: links, base64 subscription bodies or sing-box JSON. An http(s)
    /// subscription URL is added as a subscription and fetched.
    func importText(_ text: String) async {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if let url = URL(string: trimmed), ["http", "https"].contains(url.scheme?.lowercased() ?? ""), !trimmed.contains("\n"),
           url.path.count > 1 || url.query != nil {
            await addSubscription(url: trimmed)
            return
        }
        var error: NSError?
        let output = RliosParseLinks(text, &error)
        if let error {
            message = error.localizedDescription
            return
        }
        let added = StoredProfile.fromParserOutput(output, group: nil)
        db.profiles.append(contentsOf: added)
        if db.selected == nil { db.selected = added.first(where: \.supported)?.id }
        persist()
        message = String(localized: "Добавлено профилей: \(added.count)")
    }

    func addSubscription(url: String) async {
        let sub = Subscription(name: URL(string: url)?.host ?? url, url: url)
        db.subscriptions.append(sub)
        await update(sub)
    }

    func updateAll() async {
        for sub in db.subscriptions { await update(sub) }
    }

    /// Fetches directly (not through the tunnel's proxy unless the VPN is on): stage 2 adds the
    /// "update through proxy" option RawlineMobile has.
    func update(_ sub: Subscription) async {
        guard let url = URL(string: sub.url) else { return }
        do {
            var request = URLRequest(url: url, timeoutInterval: 30)
            request.setValue("Rawline-iOS", forHTTPHeaderField: "User-Agent")
            let (data, _) = try await URLSession.shared.data(for: request)
            var error: NSError?
            let output = RliosParseLinks(String(decoding: data, as: UTF8.self), &error)
            if let error { throw error }
            let fresh = StoredProfile.fromParserOutput(output, group: sub.id.uuidString)
            db.profiles.removeAll { $0.group == sub.id.uuidString }
            db.profiles.append(contentsOf: fresh)
            if let i = db.subscriptions.firstIndex(where: { $0.id == sub.id }) {
                db.subscriptions[i].updated = Date()
            }
            persist()
            message = String(localized: "\(sub.name): \(fresh.count) серверов")
        } catch {
            message = "\(sub.name): \(error.localizedDescription)"
        }
    }

    func removeSubscription(_ sub: Subscription) {
        db.subscriptions.removeAll { $0.id == sub.id }
        db.profiles.removeAll { $0.group == sub.id.uuidString }
        persist()
    }

    func saveSettings() {
        do { try settings.save() } catch { message = error.localizedDescription }
    }

    private func persist() {
        do { try db.save() } catch { message = error.localizedDescription }
        objectWillChange.send()
    }
}
