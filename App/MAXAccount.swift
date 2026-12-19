import Foundation
import Security
import SwiftUI
import UIKit
import WebKit

/// The bound MAX account (RawlineMobile's MaxAccount and MaxLoginActivity): the user signs in to web.max.ru and
/// opens the group the calls are made in; only the web client's token, that group, the session's device and the
/// browser's user agent are kept, in the Keychain. MRTT profiles that run on MAX get it when the app connects.
@MainActor
final class MAXAccountStore: ObservableObject {
    static let shared = MAXAccountStore()

    struct Binding: Codable, Equatable {
        var token: String
        var group: String
        var device: String
        var userAgent: [String: String]
    }

    /// Nine slots as RawlineMobile's AccountLab.maxSlots ("max", "max-2".."max-9"); slot 1 keeps the old item.
    static let slots = Array(1...9)
    @Published private(set) var bindings: [Int: Binding] = [:]

    /// The first bound account (what a profile without its own choice runs on).
    var binding: Binding? { Self.slots.lazy.compactMap { self.bindings[$0] }.first }
    var linkedSlots: [Int] { Self.slots.filter { bindings[$0] != nil } }
    var freeSlot: Int? { Self.slots.first { bindings[$0] == nil } }

    init() {
        for slot in Self.slots { bindings[slot] = Self.read(Self.account(slot)) }
    }

    private static func account(_ slot: Int) -> String { slot == 1 ? "max-account" : "max-account-max-\(slot)" }

    func save(_ binding: Binding, slot: Int) {
        Self.write(binding, Self.account(slot))
        bindings[slot] = binding
    }

    func unlink(slot: Int) {
        Self.write(nil, Self.account(slot))
        bindings[slot] = nil
        guard linkedSlots.isEmpty else { return }
        WKWebsiteDataStore.default().fetchDataRecords(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes()) { records in
            let max = records.filter { $0.displayName.hasSuffix("max.ru") }
            WKWebsiteDataStore.default().removeData(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes(), for: max) {}
        }
    }

    /// The settings' "max_account" (rlios.MAXAccount) of a slot, or of the first bound one.
    func settingsValue(slot: Int? = nil) throws -> [String: Any] {
        let chosen: Binding?
        if let slot {
            guard let b = bindings[slot] else { throw VKError("Аккаунт MAX профиля отвязан: выберите другой в меню профиля") }
            chosen = b
        } else {
            chosen = binding
        }
        guard let chosen else { throw VKError("Привяжите аккаунт MAX: Настройки → Аккаунты MAX") }
        return ["token": chosen.token, "group": chosen.group, "device_id": chosen.device, "user_agent": chosen.userAgent]
    }

    static func validGroup(_ v: String) -> Bool { v.range(of: #"^-?[0-9]{1,64}$"#, options: .regularExpression) != nil }
    static func validToken(_ v: String) -> Bool { (32...4096).contains(v.count) && !v.contains(where: \.isWhitespace) }
    static func validDevice(_ v: String) -> Bool {
        (4...128).contains(v.count) && !v.contains(where: { $0.isWhitespace || $0 == "|" })
    }

    static func isMaxURL(_ url: URL?) -> Bool {
        guard let url, url.scheme?.lowercased() == "https", url.user == nil, url.port == nil || url.port == 443,
              let host = url.host?.lowercased() else { return false }
        return host == "max.ru" || host.hasSuffix(".max.ru")
    }

    /// The group in the page's address: /<id>, /chat/<id> or ?chat_id=<id>.
    static func groupID(_ url: URL?) -> String? {
        guard isMaxURL(url), let url else { return nil }
        let segments = url.path.split(separator: "/").map(String.init)
        let candidate = ["chat", "chats", "c"].contains(segments.first ?? "") ? segments.dropFirst().first : segments.first
        if let candidate, validGroup(candidate) { return candidate }
        let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
        return items.first { ["chat_id", "chatId", "chat", "chat_id_str"].contains($0.name) && validGroup($0.value ?? "") }?.value
    }

    private static func read(_ account: String) -> Binding? {
        let query: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrAccount as String: account,
                                    kSecReturnData as String: true]
        var item: CFTypeRef?
        guard SecItemCopyMatching(query as CFDictionary, &item) == errSecSuccess, let data = item as? Data else { return nil }
        return try? JSONDecoder().decode(Binding.self, from: data)
    }

    private static func write(_ binding: Binding?, _ account: String) {
        let query: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrAccount as String: account]
        SecItemDelete(query as CFDictionary)
        guard let binding, let data = try? JSONEncoder().encode(binding) else { return }
        var add = query
        add[kSecValueData as String] = data
        add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        SecItemAdd(add as CFDictionary, nil)
    }
}

struct MAXAccountView: View {
    @ObservedObject private var account = MAXAccountStore.shared
    @State private var signingInSlot: Int?
    @AppStorage("max-risk-accepted") private var riskAccepted = false
    @State private var pendingSlot: Int?

    var body: some View {
        Form {
            Section {
                ForEach(account.linkedSlots, id: \.self) { slot in
                    if let binding = account.bindings[slot] {
                        VStack(alignment: .leading) {
                            Text("MAX \(slot): группа \(binding.group)")
                            HStack {
                                Button("Привязать заново") { signingInSlot = slot }.buttonStyle(.borderless)
                                Spacer()
                                Button("Отвязать", role: .destructive) { account.unlink(slot: slot) }.buttonStyle(.borderless)
                            }
                        }
                    }
                }
                if let free = account.freeSlot {
                    Button(account.linkedSlots.isEmpty ? "Войти в MAX" : "Добавить аккаунт MAX") {
                        if riskAccepted { signingInSlot = free } else { pendingSlot = free }
                    }
                }
            } footer: {
                Text("До девяти аккаунтов. Войдите в web.max.ru и откройте группу, в которой туннель будет создавать звонок. Сохраняются только токен веб-клиента, номер группы и устройство сессии — в связке ключей этого iPhone. Профиль MRTT работает на первом аккаунте, если в его меню не выбран другой.")
            }
        }
        .mobileForm()
        .navigationTitle("Аккаунты MAX")
        .alert("Риск блокировки аккаунта", isPresented: Binding(get: { pendingSlot != nil }, set: { if !$0 { pendingSlot = nil } })) {
            Button("Продолжить", role: .destructive) { riskAccepted = true; signingInSlot = pendingSlot; pendingSlot = nil }
            Button("Отмена", role: .cancel) { pendingSlot = nil }
        } message: {
            Text("Транспорт MAX работает через ваш личный аккаунт MAX: туннель создаёт звонок в группе и держит его открытым неофициальными методами веб-клиента. Это нарушает правила сервиса и может привести к ограничению или блокировке аккаунта. Используйте отдельный, второстепенный аккаунт.")
        }
        .sheet(isPresented: Binding(get: { signingInSlot != nil }, set: { if !$0 { signingInSlot = nil } })) {
            NavigationStack {
                MAXLoginView { binding in
                    if let slot = signingInSlot { account.save(binding, slot: slot) }
                    signingInSlot = nil
                }
                .navigationTitle("Привязка MAX")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Закрыть") { signingInSlot = nil } } }
            }
        }
    }
}

/// The MAX account a profile runs on: a slot chosen in its menu, else the first bound one (AccountLab).
enum MAXAccountChoice {
    private static let key = "max-account-choice"

    static func slot(for profile: StoredProfile) -> Int? {
        UserDefaults.standard.dictionary(forKey: key)?[profile.link ?? profile.id.uuidString] as? Int
    }

    static func set(_ slot: Int?, for profile: StoredProfile) {
        var all = UserDefaults.standard.dictionary(forKey: key) ?? [:]
        all[profile.link ?? profile.id.uuidString] = slot
        UserDefaults.standard.set(all, forKey: key)
    }
}

/// web.max.ru in a web view that may only go to MAX and VK ID; every 1.5 s the page is read for the token, the
/// group in its address and the device of the session.
struct MAXLoginView: View {
    let finished: (MAXAccountStore.Binding) -> Void
    @State private var status = "Войдите в свой аккаунт MAX, затем откройте группу для звонков."

    var body: some View {
        VStack(spacing: 0) {
            Text(status).font(.footnote).foregroundStyle(.secondary).padding(8)
            MAXWebView(status: $status, finished: finished)
        }
    }
}

private struct MAXWebView: UIViewRepresentable {
    @Binding var status: String
    let finished: (MAXAccountStore.Binding) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(self) }

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .default()
        config.preferences.javaScriptCanOpenWindowsAutomatically = false
        let web = WKWebView(frame: .zero, configuration: config)
        web.navigationDelegate = context.coordinator
        web.uiDelegate = context.coordinator
        web.load(URLRequest(url: URL(string: "https://web.max.ru")!))
        context.coordinator.start(web)
        return web
    }

    func updateUIView(_ web: WKWebView, context: Context) {}

    static func dismantleUIView(_ web: WKWebView, coordinator: Coordinator) { coordinator.stop() }

    @MainActor
    final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate {
        let parent: MAXWebView
        private var timer: Timer?
        private var done = false
        private var tokenSeen = false

        init(_ parent: MAXWebView) { self.parent = parent }

        func start(_ web: WKWebView) {
            timer = Timer.scheduledTimer(withTimeInterval: 1.5, repeats: true) { [weak self, weak web] _ in
                Task { @MainActor in if let web { self?.read(web) } }
            }
        }

        func stop() {
            timer?.invalidate()
            timer = nil
        }

        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
            guard let url = action.request.url else { return .cancel }
            if url.absoluteString == "about:blank" || MAXAccountStore.isMaxURL(url) { return .allow }
            let host = url.host?.lowercased() ?? ""
            if url.scheme?.lowercased() == "https", host == "vk.com" || host.hasSuffix(".vk.com") || host == "vk.ru" || host.hasSuffix(".vk.ru") {
                return .allow
            }
            return .cancel
        }

        @available(iOS 15.0, *)
        func webView(_ webView: WKWebView, requestMediaCapturePermissionFor origin: WKSecurityOrigin,
                     initiatedByFrame frame: WKFrameInfo, type: WKMediaCaptureType) async -> WKPermissionDecision { .deny }

        private func read(_ web: WKWebView) {
            guard !done, MAXAccountStore.isMaxURL(web.url) else { return }
            web.evaluateJavaScript(Self.readPage) { [weak self] result, _ in
                Task { @MainActor in self?.handle(result as? [String: Any]) }
            }
        }

        private func handle(_ page: [String: Any]?) {
            guard !done, let page, let token = page["token"] as? String, MAXAccountStore.validToken(token),
                  let current = URL(string: page["url"] as? String ?? "") else { return }
            if !tokenSeen {
                tokenSeen = true
                parent.status = "Токен получен. Откройте группу для привязки."
            }
            guard let group = MAXAccountStore.groupID(current), let device = page["device"] as? String,
                  MAXAccountStore.validDevice(device) else { return }
            done = true
            stop()
            let agent: [String: String] = [
                "deviceType": "WEB", "pushDeviceType": "WEBPUSH", "appVersion": "26.10.3", "deviceName": "iOS WebView",
                "osVersion": UIDevice.current.systemVersion, "headerUserAgent": page["agent"] as? String ?? "",
                "locale": page["locale"] as? String ?? "", "deviceLocale": page["locale"] as? String ?? "",
                "screen": page["screen"] as? String ?? "", "timezone": page["zone"] as? String ?? "",
            ]
            parent.status = "Токен и группа привязаны. MAX готов к подключению."
            parent.finished(MAXAccountStore.Binding(token: token, group: group, device: device, userAgent: agent))
        }

        static let readPage = """
        (function() { try {
            var token = '';
            try { var raw = localStorage.getItem('__oneme_auth'); token = raw ? JSON.parse(raw).token : ''; } catch (e) {}
            var parse = function(value) { try { return JSON.parse(value); } catch (e) { return value; } };
            var fields = function(value) { return value ? [value.deviceId, value.device_id, value.deviceID, value.device && value.device.id] : []; };
            var candidates = [];
            try { candidates = candidates.concat(fields(parse(localStorage.getItem('__oneme_auth')))); } catch (e) {}
            ['__oneme_device_id', '__oneme_deviceId', 'oneme_device_id', 'deviceId', 'device_id', 'deviceID'].forEach(function(key) {
                var value = parse(localStorage.getItem(key)); candidates.push(value); candidates = candidates.concat(fields(value));
            });
            Object.keys(localStorage).forEach(function(key) { if (key.indexOf('__oneme_') === 0) candidates = candidates.concat(fields(parse(localStorage.getItem(key)))); });
            var device = candidates.find(function(value) { return typeof value === 'string' && /^[^\\s|]{4,128}$/.test(value); }) || '';
            return {url: location.href, token: typeof token === 'string' ? token : '', device: device,
                agent: navigator.userAgent, locale: navigator.language, screen: screen.width + 'x' + screen.height + ' ' + devicePixelRatio + 'x',
                zone: Intl.DateTimeFormat().resolvedOptions().timeZone};
        } catch (e) { return null; } })();
        """
    }
}
