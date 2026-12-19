import Foundation
import Security
import SwiftUI
import WebKit

/// A bound VK account in one of the account lab's nine slots (RawlineMobile's AccountLab): the VK web
/// session lives in the slot's web data store, the calls token and this install's device id in the
/// Keychain. MRTT and FreeTurn profiles that run on an account get a fresh token when the app connects.
@MainActor
final class VKAccountStore: ObservableObject {
    static let slots = 9
    static let shared = VKAccountStore(slot: 1)
    private static var stores: [Int: VKAccountStore] = [1: shared]

    static func slot(_ n: Int) -> VKAccountStore {
        if let store = stores[n] { return store }
        let store = VKAccountStore(slot: n)
        stores[n] = store
        return store
    }

    /// Slots past the first need a web data store of their own (iOS 17), so two VK sessions stay apart.
    static var available: [Int] {
        if #available(iOS 17.0, *) { return Array(1...slots) }
        return [1]
    }

    static var linked: [VKAccountStore] { available.map(slot).filter { $0.session != nil } }

    let slot: Int
    private let account: String

    init(slot: Int) {
        self.slot = slot
        account = slot == 1 ? "vk-account" : "vk-account-\(slot)"
        session = Self.read(account)
    }

    var title: String {
        guard let session else { return "Слот \(slot)" }
        return session.user.isEmpty ? "VK, слот \(slot)" : "VK ID \(session.user)"
    }

    /// The slot's web data store: the default one for the first slot, a persistent one of its own for the rest.
    var dataStore: WKWebsiteDataStore {
        if slot > 1, #available(iOS 17.0, *) {
            let key = "vk-store-\(slot)"
            let id = UserDefaults.standard.string(forKey: key).flatMap(UUID.init(uuidString:)) ?? {
                let id = UUID()
                UserDefaults.standard.set(id.uuidString, forKey: key)
                return id
            }()
            return WKWebsiteDataStore(forIdentifier: id)
        }
        return .default()
    }

    struct Session: Codable {
        var token: String
        var expires: Date
        var user: String
        var deviceID: String
    }

    @Published private(set) var session: Session?

    /// VkRelayAccount.authorizeUrl: the OAuth window of VK's own client, token in the redirect fragment.
    nonisolated static func authorizeURL(state: String) -> URL {
        URL(string: "https://oauth.vk.com/authorize?client_id=6287487&display=mobile&redirect_uri=https%3A%2F%2Foauth.vk.com%2Fblank.html&response_type=token&scope=messages&state=\(state)&v=5.199")!
    }

    /// VkRelayOAuth.tokenFields: access_token, expires_in and user_id of oauth.vk.*/blank.html with our state.
    nonisolated static func tokenFields(_ url: URL, state: String) -> (token: String, expiresIn: Int, user: String)? {
        guard url.scheme == "https", ["oauth.vk.com", "oauth.vk.ru"].contains(url.host ?? ""), url.path == "/blank.html" else { return nil }
        var fields: [String: String] = [:]
        for part in [url.query, url.fragment].compactMap({ $0 }).flatMap({ $0.split(separator: "&") }) {
            let pair = part.split(separator: "=", maxSplits: 1).map { String($0).removingPercentEncoding ?? String($0) }
            guard pair.count == 2, fields[pair[0]] == nil else { return nil }
            fields[pair[0]] = pair[1]
        }
        guard fields["state"] == state, let token = fields["access_token"], !token.isEmpty, token.count <= 4096,
              !token.contains(where: { $0.isWhitespace }) else { return nil }
        return (token, Int(fields["expires_in"] ?? "") ?? 0, fields["user_id"] ?? "")
    }

    func bind(token: String, expiresIn: Int, user: String) {
        let lifetime = expiresIn > 0 ? TimeInterval(expiresIn) : 86400
        let device = session?.deviceID ?? UUID().uuidString.lowercased()
        let next = Session(token: token, expires: Date().addingTimeInterval(lifetime), user: user, deviceID: device)
        Self.write(next, account)
        session = next
    }

    func unlink() async {
        Self.write(nil, account)
        session = nil
        let store = dataStore
        let records = await store.dataRecords(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes())
        await store.removeData(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes(),
                               for: records.filter { $0.displayName.contains("vk") })
    }

    /// The token for a launch: the saved one while it lasts another 10 minutes, otherwise a new one from the
    /// saved web session (the OAuth chain without a window, as VkRelayAccount.refreshToken does it).
    func freshAccount() async throws -> [String: String] {
        guard var current = session else { throw VKError("Привяжите аккаунт VK: Настройки → Аккаунт VK") }
        if current.expires < Date().addingTimeInterval(600) {
            guard let refreshed = await refresh() else {
                throw VKError("Вход VK устарел: откройте Настройки → Аккаунты VK и войдите снова")
            }
            bind(token: refreshed.token, expiresIn: refreshed.expiresIn, user: refreshed.user.isEmpty ? current.user : refreshed.user)
            current = session!
        }
        return ["token": current.token, "device_id": current.deviceID]
    }

    private func refresh() async -> (token: String, expiresIn: Int, user: String)? {
        let cookies = await dataStore.httpCookieStore.allCookies()
        let config = URLSessionConfiguration.ephemeral
        cookies.filter { $0.domain.contains("vk.") }.forEach { config.httpCookieStorage?.setCookie($0) }
        let state = UUID().uuidString
        let catcher = RedirectCatcher(state: state)
        let urlSession = URLSession(configuration: config, delegate: catcher, delegateQueue: nil)
        defer { urlSession.invalidateAndCancel() }
        var url = Self.authorizeURL(state: state)
        for _ in 0..<6 {
            guard let (data, response) = try? await urlSession.data(from: url) else { return catcher.found }
            if let found = catcher.found { return found }
            if let final = response.url, let found = Self.tokenFields(final, state: state) { return found }
            // A grant page: VkRelayOAuth.nextAuthorizeUrl.
            let body = String(decoding: data, as: UTF8.self)
            guard let next = Self.nextAuthorizeURL(body), next.host?.hasSuffix("vk.com") == true || next.host?.hasSuffix("vk.ru") == true else { return nil }
            url = next
        }
        return nil
    }

    nonisolated static func nextAuthorizeURL(_ body: String) -> URL? {
        for pattern in [#"location\.href\s*=\s*["']([^"']+)["']"#, #"(https://login\.vk\.(?:com|ru)/\?act=grant_access[^"'\s<]+)"#] {
            if let range = body.range(of: pattern, options: .regularExpression),
               let inner = body[range].range(of: #"https://[^"'\s<]+"#, options: .regularExpression) {
                return URL(string: body[inner].replacingOccurrences(of: "&amp;", with: "&"))
            }
        }
        return nil
    }

    private static func read(_ account: String) -> Session? {
        let query: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrAccount as String: account,
                                    kSecReturnData as String: true]
        var item: CFTypeRef?
        guard SecItemCopyMatching(query as CFDictionary, &item) == errSecSuccess, let data = item as? Data else { return nil }
        return try? JSONDecoder().decode(Session.self, from: data)
    }

    private static func write(_ session: Session?, _ account: String) {
        let query: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrAccount as String: account]
        SecItemDelete(query as CFDictionary)
        guard let session, let data = try? JSONEncoder().encode(session) else { return }
        var add = query
        add[kSecValueData as String] = data
        add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        SecItemAdd(add as CFDictionary, nil)
    }
}

struct VKError: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

/// Sees every redirect of the OAuth chain: the token is in the Location fragment of blank.html.
private final class RedirectCatcher: NSObject, URLSessionTaskDelegate {
    let state: String
    var found: (token: String, expiresIn: Int, user: String)?
    init(state: String) { self.state = state }

    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest, completionHandler: @escaping (URLRequest?) -> Void) {
        guard let url = request.url, url.scheme == "https",
              let host = url.host, host == "vk.com" || host.hasSuffix(".vk.com") || host == "vk.ru" || host.hasSuffix(".vk.ru") else {
            completionHandler(nil)
            return
        }
        if let fields = VKAccountStore.tokenFields(url, state: state) {
            found = fields
            completionHandler(nil)
            return
        }
        completionHandler(request)
    }
}


/// Sign-in: VK's mobile site in the app's web store, then the OAuth window in the same session, whose
/// redirect carries the calls token (MRTT's VkOwnerDialog, RawlineMobile's VkRelayActivity).
struct VKLoginView: View {
    @Environment(\.dismiss) private var dismiss
    @ObservedObject var account: VKAccountStore

    var body: some View {
        NavigationStack {
            VKLoginWebView(store: account.dataStore) { token, expiresIn, user in
                account.bind(token: token, expiresIn: expiresIn, user: user)
                dismiss()
            }
            .ignoresSafeArea(edges: .bottom)
            .navigationTitle("Вход VK")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Отмена") { dismiss() } }
            }
        }
    }
}

private struct VKLoginWebView: UIViewRepresentable {
    let store: WKWebsiteDataStore
    let done: (String, Int, String) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(done: done) }

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = store
        let web = WKWebView(frame: .zero, configuration: config)
        web.navigationDelegate = context.coordinator
        var request = URLRequest(url: URL(string: "https://m.vk.ru/login")!)
        request.setValue("ru-RU,ru;q=0.9,en-US;q=0.8,en;q=0.7", forHTTPHeaderField: "Accept-Language")
        web.load(request)
        return web
    }

    func updateUIView(_ web: WKWebView, context: Context) {}

    final class Coordinator: NSObject, WKNavigationDelegate {
        let done: (String, Int, String) -> Void
        let state = UUID().uuidString
        var authorizing = false
        init(done: @escaping (String, Int, String) -> Void) { self.done = done }

        func webView(_ web: WKWebView, decidePolicyFor action: WKNavigationAction,
                     decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
            guard let url = action.request.url else { return decisionHandler(.cancel) }
            if let fields = VKAccountStore.tokenFields(url, state: state) {
                decisionHandler(.cancel)
                done(fields.token, fields.expiresIn, fields.user)
                return
            }
            // Only VK's own pages open here (VkRelayOAuth.trustedHttps).
            let host = url.host?.lowercased() ?? ""
            let vk = host == "vk.com" || host.hasSuffix(".vk.com") || host == "vk.ru" || host.hasSuffix(".vk.ru")
            decisionHandler(url.scheme == "https" && vk ? .allow : .cancel)
        }

        /// Once VK has a signed-in user (remixmid), the OAuth window in the same session.
        func webView(_ web: WKWebView, didFinish navigation: WKNavigation!) {
            guard !authorizing else { return }
            web.configuration.websiteDataStore.httpCookieStore.getAllCookies { cookies in
                let signedIn = cookies.contains { $0.name == "remixmid" && !$0.value.isEmpty && $0.value != "0" }
                guard signedIn, !self.authorizing else { return }
                self.authorizing = true
                web.load(URLRequest(url: VKAccountStore.authorizeURL(state: self.state)))
            }
        }
    }
}

/// Settings → Аккаунт VK.
struct VKAccountView: View {
    @ObservedObject var account: VKAccountStore
    @State private var signingIn = false

    var body: some View {
        Form {
            if let session = account.session {
                Section {
                    LabeledContent("VK ID", value: session.user.isEmpty ? "—" : session.user)
                    LabeledContent("Токен до", value: session.expires.formatted(date: .abbreviated, time: .shortened))
                    Button("Войти заново") { signingIn = true }
                    Button("Отвязать", role: .destructive) { Task { await account.unlink() } }
                } footer: {
                    Text("Профили MRTT и FreeTurn (режим VK), которые работают на своём аккаунте, получают токен VK при подключении. Токен хранится в связке ключей этого устройства.")
                }
            } else {
                Section {
                    Button("Войти в VK") { signingIn = true }
                } footer: {
                    Text("Нужен для MRTT на своём аккаунте и FreeTurn в режиме VK. Вход идёт на страницах VK; Rawline хранит только токен звонков.")
                }
            }
        }
        .mobileForm()
        .navigationTitle(account.title)
        .sheet(isPresented: $signingIn) { VKLoginView(account: account) }
    }
}

/// Settings → Аккаунты VK: the account lab's slots.
struct VKAccountsView: View {
    @State private var refresh = 0

    var body: some View {
        Form {
            Section {
                ForEach(VKAccountStore.available, id: \.self) { n in
                    let store = VKAccountStore.slot(n)
                    if store.session != nil || n == VKAccountStore.available.first(where: { VKAccountStore.slot($0).session == nil }) {
                        NavigationLink {
                            VKAccountView(account: store)
                        } label: {
                            LabeledContent(store.session == nil ? "Добавить аккаунт" : store.title,
                                           value: store.session == nil ? "" : "привязан")
                        }
                    }
                }
            } footer: {
                Text("До девяти аккаунтов VK, как в лаборатории аккаунтов Rawline. Профиль работает на первом привязанном, если в его меню не выбран другой.")
            }
        }
        .mobileForm()
        .navigationTitle("Аккаунты VK")
        .onAppear { refresh += 1 }
        .id(refresh)
    }
}

/// The account a profile runs on: a slot chosen in the profile's menu, else the first bound one (AccountLab).
enum VKAccountChoice {
    private static let key = "vk-account-choice"

    static func slot(for profile: StoredProfile) -> Int? {
        (UserDefaults.standard.dictionary(forKey: key)?[choiceKey(profile)] as? Int)
    }

    static func set(_ slot: Int?, for profile: StoredProfile) {
        var all = UserDefaults.standard.dictionary(forKey: key) ?? [:]
        all[choiceKey(profile)] = slot
        UserDefaults.standard.set(all, forKey: key)
    }

    /// VK Teams guest calls instead of an account or hashes (slot 0); MRTT, qWDTT, WDTT Plus and FreeTurn.
    static func teams(for profile: StoredProfile) -> Bool { slot(for: profile) == 0 }

    static let teamsTypes: Set<String> = ["mrtt", "qwdtt", "wdttplus", "freeturn"]

    /// By link, so a subscription update keeps the choice.
    private static func choiceKey(_ profile: StoredProfile) -> String { profile.link ?? profile.id.uuidString }

    @MainActor
    static func account(for profile: StoredProfile) async throws -> [String: String] {
        if let n = slot(for: profile), n > 0 {
            let store = VKAccountStore.slot(n)
            guard store.session != nil else { throw VKError("Аккаунт VK профиля отвязан: выберите другой в меню профиля") }
            return try await store.freshAccount()
        }
        guard let first = VKAccountStore.linked.first else { throw VKError("Привяжите аккаунт VK: Настройки → Аккаунты VK") }
        return try await first.freshAccount()
    }
}
