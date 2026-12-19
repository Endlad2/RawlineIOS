import Foundation
import RawlineCore

@MainActor
final class ProfileStore: ObservableObject {
    @Published private(set) var db = ProfileDatabase.load()
    @Published var settings = VPNSettings.load()
    @Published var message: String?
    /// Last URL-test result per profile: milliseconds, or -1 for a failure.
    @Published private(set) var latency: [UUID: Int] = [:]
    @Published private(set) var testing = false
    private var testCallback: URLTestCallback?
    /// Exit IP and country per profile ("203.0.113.5 · DE"), or the error.
    @Published private(set) var exitInfo: [UUID: String] = [:]
    private var ipCallbacks: [UUID: IPTestCallback] = [:]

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

    /// Saves the editor's result: a new profile (`replacing` nil) or an edited one, which keeps its id
    /// and drops out of its subscription so the next update does not overwrite it.
    func saveEdited(profileJSON: String, replacing old: StoredProfile?) throws {
        var error: NSError?
        let config = RliosBuildConfigJSON(profileJSON, settings.json, &error)
        if let error { throw error }
        if !RliosCheckRunConfig(config, &error), let error { throw error }
        guard var profile = StoredProfile.fromParserOutput("[" + profileJSON + "]", group: nil).first else {
            throw CocoaError(.coderReadCorrupt)
        }
        if let old, let i = db.profiles.firstIndex(where: { $0.id == old.id }) {
            profile.id = old.id
            db.profiles[i] = profile
        } else {
            db.profiles.append(profile)
            if db.selected == nil { db.selected = profile.id }
        }
        persist()
    }

    @Published private(set) var registeringWarp = false

    /// Registers a free Cloudflare WARP device ("wireguard" or "masque") and adds it as a profile.
    func addWarp(mode: String) async {
        registeringWarp = true
        defer { registeringWarp = false }
        let result: Result<String, Error> = await Task.detached {
            var error: NSError?
            let json = RliosRegisterWarp(mode, &error)
            if let error { return .failure(error) }
            return .success(json)
        }.value
        do {
            try saveEdited(profileJSON: try result.get(), replacing: nil)
            message = String(localized: "WARP добавлен")
        } catch {
            message = "WARP: \(error.localizedDescription)"
        }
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

    /// Pings every server in the app process (the tunnel's memory stays untouched).
    func testAll() {
        guard !testing, !db.profiles.isEmpty else { return }
        let list = db.profiles
        latency = [:]
        testing = true
        let callback = URLTestCallback(
            onResult: { [weak self] index, ms in
                guard let self, list.indices.contains(index) else { return }
                self.latency[list[index].id] = ms
            },
            onDone: { [weak self] in
                self?.testing = false
                self?.testCallback = nil
            })
        testCallback = callback
        var error: NSError?
        let json = "[" + list.map(\.json).joined(separator: ",") + "]"
        if !RliosURLTest(json, settings.json, "", 5000, callback, &error) {
            testing = false
            testCallback = nil
            message = error?.localizedDescription
        }
    }

    /// Exit IP and country of one server, measured in the app process.
    func ipTest(_ profile: StoredProfile) {
        guard ipCallbacks[profile.id] == nil else { return }
        exitInfo[profile.id] = "…"
        let id = profile.id
        let callback = IPTestCallback(
            onResult: { [weak self] ip, country, err in
                guard let self else { return }
                if !err.isEmpty {
                    self.exitInfo[id] = "✕ \(err)"
                } else {
                    self.exitInfo[id] = [ip, Self.flag(country)].filter { !$0.isEmpty }.joined(separator: " · ")
                }
            },
            onDone: { [weak self] in
                self?.ipCallbacks[id] = nil
                if self?.exitInfo[id] == "…" { self?.exitInfo[id] = nil }
            })
        ipCallbacks[id] = callback
        var error: NSError?
        if !RliosIPTest("[" + profile.json + "]", settings.json, callback, &error) {
            ipCallbacks[id] = nil
            exitInfo[id] = error.map { "✕ \($0.localizedDescription)" }
        }
    }

    private static func flag(_ country: String) -> String {
        let code = country.uppercased()
        guard code.count == 2 else { return code }
        let flag = code.unicodeScalars.compactMap { UnicodeScalar(127_397 + $0.value) }.map(String.init).joined()
        return "\(flag) \(code)"
    }

    /// Subscriptions older than `maxAge` are refreshed when the app comes to the foreground.
    func autoUpdateSubscriptions(maxAge: TimeInterval = 12 * 3600) async {
        for sub in db.subscriptions where (sub.updated.map { Date().timeIntervalSince($0) > maxAge } ?? true) {
            await update(sub)
        }
    }

    func stopTests() {
        RliosStopURLTests()
    }

    func saveSettings() {
        do { try settings.save() } catch { message = error.localizedDescription }
    }

    /// Replaces everything at once (restoring a backup).
    func replaceAll(database: ProfileDatabase, settings newSettings: VPNSettings) {
        db = database
        settings = newSettings
        saveSettings()
        persist()
    }

    private func persist() {
        do { try db.save() } catch { message = error.localizedDescription }
        objectWillChange.send()
    }
}

/// rlios.URLTestCallback; Go calls it from its own threads.
final class URLTestCallback: NSObject, RliosURLTestCallbackProtocol {
    private let result: @MainActor (Int, Int) -> Void
    private let done: @MainActor () -> Void

    init(onResult: @escaping @MainActor (Int, Int) -> Void, onDone: @escaping @MainActor () -> Void) {
        result = onResult
        done = onDone
    }

    func onResult(_ index: Int32, latencyMs: Int32, err: String?) {
        let i = Int(index), ms = Int(latencyMs)
        Task { @MainActor in result(i, ms) }
    }

    func onDone() {
        Task { @MainActor in done() }
    }
}

/// rlios.IPTestCallback for one profile.
final class IPTestCallback: NSObject, RliosIPTestCallbackProtocol {
    private let result: @MainActor (String, String, String) -> Void
    private let done: @MainActor () -> Void

    init(onResult: @escaping @MainActor (String, String, String) -> Void, onDone: @escaping @MainActor () -> Void) {
        result = onResult
        done = onDone
    }

    func onResult(_ index: Int32, ip: String?, countryCode: String?, err: String?) {
        let values = (ip ?? "", countryCode ?? "", err ?? "")
        Task { @MainActor in result(values.0, values.1, values.2) }
    }

    func onDone() {
        Task { @MainActor in done() }
    }
}
