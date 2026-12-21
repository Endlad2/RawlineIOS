import RawlineCore
import SwiftUI

/// One rule of a route profile: rlios.RouteRule (RawlineMobile's RouteRule, the fields sing-box can do on iOS).
struct RouteRuleModel: Codable, Identifiable, Hashable {
    var id = UUID()
    var name = ""
    /// "proxy", "direct" or "block".
    var action = "direct"
    var disabled = false
    var domain: [String] = []
    var domainSuffix: [String] = []
    var domainKeyword: [String] = []
    var domainRegex: [String] = []
    var ipCIDR: [String] = []
    var ipIsPrivate = false
    var ruleSet: [String] = []
    var port: [String] = []
    var network = ""
    var proto: [String] = []
    var invert = false

    enum CodingKeys: String, CodingKey {
        case id, name, action, disabled, domain, invert, network, port
        case domainSuffix = "domain_suffix", domainKeyword = "domain_keyword", domainRegex = "domain_regex"
        case ipCIDR = "ip_cidr", ipIsPrivate = "ip_is_private", ruleSet = "rule_set", proto = "protocol"
    }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = (try? c.decode(UUID.self, forKey: .id)) ?? UUID()
        name = (try? c.decode(String.self, forKey: .name)) ?? ""
        action = (try? c.decode(String.self, forKey: .action)) ?? "direct"
        disabled = (try? c.decode(Bool.self, forKey: .disabled)) ?? false
        domain = (try? c.decode([String].self, forKey: .domain)) ?? []
        domainSuffix = (try? c.decode([String].self, forKey: .domainSuffix)) ?? []
        domainKeyword = (try? c.decode([String].self, forKey: .domainKeyword)) ?? []
        domainRegex = (try? c.decode([String].self, forKey: .domainRegex)) ?? []
        ipCIDR = (try? c.decode([String].self, forKey: .ipCIDR)) ?? []
        ipIsPrivate = (try? c.decode(Bool.self, forKey: .ipIsPrivate)) ?? false
        ruleSet = (try? c.decode([String].self, forKey: .ruleSet)) ?? []
        port = (try? c.decode([String].self, forKey: .port)) ?? []
        network = (try? c.decode(String.self, forKey: .network)) ?? ""
        proto = (try? c.decode([String].self, forKey: .proto)) ?? []
        invert = (try? c.decode(Bool.self, forKey: .invert)) ?? false
    }

    /// What the rule matches, for its row.
    var summary: String {
        var parts: [String] = []
        let lists: [(String, [String])] = [("", domain), ("*.", domainSuffix), ("~", domainKeyword), ("re:", domainRegex),
                                           ("", ipCIDR), ("", ruleSet), ("port ", port), ("", proto)]
        for (prefix, values) in lists where !values.isEmpty {
            parts.append(values.prefix(3).map { prefix + $0 }.joined(separator: ", ") + (values.count > 3 ? " +\(values.count - 3)" : ""))
        }
        if ipIsPrivate { parts.append(String(localized: "частные адреса")) }
        if !network.isEmpty { parts.append(network.uppercased()) }
        if parts.isEmpty { return String(localized: "без условий") }
        return (invert ? "НЕ " : "") + parts.joined(separator: " · ")
    }
}

/// A route profile (RawlineMobile's RouteProfile): ordered rules and where the rest goes.
struct RouteProfileModel: Codable, Identifiable, Hashable {
    var id = UUID()
    var name = ""
    /// The route's final: through the server (true) or direct.
    var proxyByDefault = true
    var rules: [RouteRuleModel] = []

    enum CodingKeys: String, CodingKey { case id, name, rules, proxyByDefault = "global_proxy" }

    /// rlios.ProviderRoute, what VPNSettings.route_profile takes.
    var coreObject: Any? {
        guard let data = try? JSONEncoder().encode(self) else { return nil }
        return try? JSONSerialization.jsonObject(with: data)
    }
}

/// The route profiles and which one is current; nil current is the Default profile (only the shared rules).
@MainActor
final class RouteProfileStore: ObservableObject {
    static let shared = RouteProfileStore()

    private struct File: Codable {
        var profiles: [RouteProfileModel] = []
        var current: UUID?
    }

    @Published var profiles: [RouteProfileModel] = [] { didSet { save() } }
    @Published var currentID: UUID? { didSet { save() } }

    private static var url: URL { AppGroup.container.appendingPathComponent("route-profiles.json") }

    private init() {
        if let data = try? Data(contentsOf: Self.url), let file = try? JSONDecoder().decode(File.self, from: data) {
            profiles = file.profiles
            currentID = file.profiles.contains { $0.id == file.current } ? file.current : nil
        }
    }

    var current: RouteProfileModel? { profiles.first { $0.id == currentID } }
    var currentName: String { current?.name ?? String(localized: "По умолчанию") }

    private func save() {
        guard let data = try? JSONEncoder().encode(File(profiles: profiles, current: currentID)) else { return }
        try? data.write(to: Self.url, options: .atomic)
    }

    func upsert(_ profile: RouteProfileModel) {
        if let i = profiles.firstIndex(where: { $0.id == profile.id }) { profiles[i] = profile } else { profiles.append(profile) }
    }

    func delete(_ profile: RouteProfileModel) {
        profiles.removeAll { $0.id == profile.id }
        if currentID == profile.id { currentID = nil }
    }

    /// The profile as JSON text to share (the same object the core takes).
    static func export(_ profile: RouteProfileModel) -> String {
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]
        return (try? encoder.encode(profile)).map { String(decoding: $0, as: UTF8.self) } ?? ""
    }

    /// A shared profile, or a sing-box "route" object / rules array: the rules sing-box can express here.
    static func parse(_ text: String) -> RouteProfileModel? {
        let data = Data(text.trimmingCharacters(in: .whitespacesAndNewlines).utf8)
        if var profile = try? JSONDecoder().decode(RouteProfileModel.self, from: data), !profile.rules.isEmpty || !profile.name.isEmpty {
            profile.id = UUID()
            return profile
        }
        guard let object = try? JSONSerialization.jsonObject(with: data) else { return nil }
        var rules: [[String: Any]] = []
        var final = "proxy"
        if let array = object as? [[String: Any]] { rules = array }
        if let dict = object as? [String: Any] {
            let route = dict["route"] as? [String: Any] ?? dict
            rules = route["rules"] as? [[String: Any]] ?? []
            final = route["final"] as? String ?? "proxy"
            guard ["direct", "proxy"].contains(final) else { return nil }
        }
        var profile = RouteProfileModel(name: String(localized: "Импорт"), proxyByDefault: final != "direct")
        let keys: Set<String> = ["type", "name", "action", "outbound", "domain", "domain_suffix", "domain_keyword",
                                 "domain_regex", "ip_cidr", "rule_set", "port", "port_range",
                                 "protocol", "network", "ip_is_private", "invert"]
        // Do not turn an unsupported predicate (for example source_ip_cidr or
        // a logical rule) into a broader rule with the same action.
        for raw in rules {
            guard raw.keys.allSatisfy(keys.contains),
                  (raw["type"] as? String ?? "default") == "default" else { return nil }
            var rule = RouteRuleModel()
            rule.name = raw["name"] as? String ?? ""
            func list(_ key: String) -> [String] {
                if let s = raw[key] as? String { return [s] }
                return (raw[key] as? [Any])?.map { "\($0)" } ?? []
            }
            rule.domain = list("domain")
            rule.domainSuffix = list("domain_suffix")
            rule.domainKeyword = list("domain_keyword")
            rule.domainRegex = list("domain_regex")
            rule.ipCIDR = list("ip_cidr")
            rule.ruleSet = list("rule_set")
            rule.port = list("port") + list("port_range")
            rule.proto = list("protocol")
            let networks = Set(list("network"))
            guard networks.isSubset(of: ["tcp", "udp"]) else { return nil }
            rule.network = networks.count == 1 ? networks.first ?? "" : ""
            rule.ipIsPrivate = raw["ip_is_private"] as? Bool ?? false
            rule.invert = raw["invert"] as? Bool ?? false
            let action = raw["action"] as? String ?? "route"
            let outbound = (raw["outbound"] as? String ?? "").lowercased()
            if action == "reject" || (action == "route" && outbound == "block") { rule.action = "block" }
            else if action == "route", ["direct", "bypass", "proxy"].contains(outbound) {
                rule.action = outbound == "direct" || outbound == "bypass" ? "direct" : "proxy"
            } else { return nil }
            guard rule.summary != String(localized: "без условий") else { return nil }
            profile.rules.append(rule)
        }
        return profile.rules.isEmpty ? nil : profile
    }
}

// MARK: screens

/// The route profile list on the routing screen: Default plus the user's, the current one checked.
struct RouteProfilesSection: View {
    @ObservedObject var routes = RouteProfileStore.shared
    @EnvironmentObject private var store: ProfileStore
    @State private var editing: RouteProfileModel?

    var body: some View {
        Section {
            Button { routes.currentID = nil } label: {
                HStack {
                    VStack(alignment: .leading) {
                        Text("По умолчанию")
                        Text("Только общие правила ниже").font(.caption).foregroundStyle(.secondary)
                    }
                    Spacer()
                    if routes.currentID == nil { Image(systemName: "checkmark") }
                }
            }
            ForEach(routes.profiles) { profile in
                Button { routes.currentID = profile.id } label: {
                    HStack {
                        VStack(alignment: .leading) {
                            Text(profile.name.isEmpty ? String(localized: "Без названия") : profile.name)
                            Text("Правил: \(profile.rules.count) · остальное \(profile.proxyByDefault ? String(localized: "через сервер") : String(localized: "напрямую"))")
                                .font(.caption).foregroundStyle(.secondary)
                        }
                        Spacer()
                        if routes.currentID == profile.id { Image(systemName: "checkmark") }
                    }
                }
                .swipeActions {
                    Button(role: .destructive) { routes.delete(profile) } label: { Label("Удалить", systemImage: "trash") }
                    Button { editing = profile } label: { Label("Изменить", systemImage: "pencil") }
                }
                .contextMenu {
                    Button { editing = profile } label: { Label("Изменить", systemImage: "pencil") }
                    Button {
                        var copy = profile
                        copy.id = UUID()
                        copy.name += String(localized: " (копия)")
                        routes.upsert(copy)
                    } label: { Label("Дублировать", systemImage: "plus.square.on.square") }
                    Button { UIPasteboard.general.string = RouteProfileStore.export(profile) } label: { Label("Копировать JSON", systemImage: "doc.on.doc") }
                    Button(role: .destructive) { routes.delete(profile) } label: { Label("Удалить", systemImage: "trash") }
                }
            }
            Button { editing = RouteProfileModel(name: String(localized: "Новый профиль")) } label: { Label("Новый профиль", systemImage: "plus") }
            Button {
                if let profile = RouteProfileStore.parse(UIPasteboard.general.string ?? "") {
                    routes.upsert(profile)
                    store.message = String(localized: "Профиль «\(profile.name)» добавлен: правил \(profile.rules.count)")
                } else {
                    store.message = String(localized: "В буфере нет поддерживаемого профиля маршрутизации")
                }
            } label: { Label("Импорт из буфера (JSON)", systemImage: "doc.on.clipboard") }
            NavigationLink { RouteTesterView() } label: { Label("Проверка маршрута", systemImage: "point.topleft.down.to.point.bottomright.curvepath") }
        } header: {
            Text("Профиль маршрутизации")
        } footer: {
            Text("Правила профиля идут после общих. Маршрутизация, которую задаёт провайдер подписки, заменяет профиль, пока работает её сервер (её можно выключить в настройках подписки). Новый профиль применяется при следующем подключении.")
        }
        .mobileRow()
        .sheet(item: $editing) { profile in
            NavigationStack { RouteProfileEditor(profile: profile) }.mobileThemed()
        }
    }
}

struct RouteProfileEditor: View {
    @Environment(\.dismiss) private var dismiss
    @State var profile: RouteProfileModel
    @State private var editingRule: RouteRuleModel?

    var body: some View {
        Form {
            Section {
                TextField("Название", text: $profile.name)
                Picker("Остальной трафик", selection: $profile.proxyByDefault) {
                    Text("Через сервер").tag(true)
                    Text("Напрямую").tag(false)
                }
            }.mobileRow()
            Section {
                ForEach(profile.rules) { rule in
                    Button { editingRule = rule } label: {
                        HStack {
                            Circle().fill(Self.color(rule.action)).frame(width: 10, height: 10)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(rule.name.isEmpty ? Self.actionTitle(rule.action) : rule.name)
                                Text(rule.summary).font(.caption).foregroundStyle(.secondary).lineLimit(2)
                            }
                            .opacity(rule.disabled ? 0.45 : 1)
                        }
                    }
                }
                .onDelete { profile.rules.remove(atOffsets: $0) }
                .onMove { profile.rules.move(fromOffsets: $0, toOffset: $1) }
                Button { editingRule = RouteRuleModel() } label: { Label("Добавить правило", systemImage: "plus") }
            } header: {
                Text("Правила (сверху вниз)")
            } footer: {
                Text("Срабатывает первое подходящее правило. Списки правил — теги sing-geosite/sing-geoip (geosite-youtube, geoip-ru); они скачиваются напрямую при подключении.")
            }.mobileRow()
        }
        .mobileForm()
        .navigationTitle(profile.name.isEmpty ? String(localized: "Профиль") : profile.name)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button("Отмена") { dismiss() } }
            ToolbarItem(placement: .confirmationAction) {
                Button("Сохранить") { RouteProfileStore.shared.upsert(profile); dismiss() }
            }
            ToolbarItem(placement: .primaryAction) { EditButton() }
        }
        .sheet(item: $editingRule) { rule in
            NavigationStack {
                RouteRuleEditor(rule: rule) { saved in
                    if let i = profile.rules.firstIndex(where: { $0.id == saved.id }) { profile.rules[i] = saved } else { profile.rules.append(saved) }
                }
            }
            .mobileThemed()
        }
    }

    static func actionTitle(_ action: String) -> String {
        switch action {
        case "proxy": return String(localized: "Через сервер")
        case "block": return String(localized: "Блокировать")
        default: return String(localized: "Напрямую")
        }
    }

    static func color(_ action: String) -> Color {
        switch action {
        case "proxy": return Color(red: 60 / 255, green: 132 / 255, blue: 190 / 255)
        case "block": return Color(red: 220 / 255, green: 66 / 255, blue: 61 / 255)
        default: return Color(red: 36 / 255, green: 171 / 255, blue: 85 / 255)
        }
    }
}

/// One rule: each list is one value per line, as RawlineMobile's rule editor takes them.
struct RouteRuleEditor: View {
    @Environment(\.dismiss) private var dismiss
    @State var rule: RouteRuleModel
    let save: (RouteRuleModel) -> Void

    var body: some View {
        Form {
            Section {
                TextField("Название (необязательно)", text: $rule.name)
                Picker("Действие", selection: $rule.action) {
                    Text("Через сервер").tag("proxy")
                    Text("Напрямую").tag("direct")
                    Text("Блокировать").tag("block")
                }
                Toggle("Выключено", isOn: $rule.disabled)
                Toggle("Инвертировать", isOn: $rule.invert)
            }.mobileRow()
            lines("Домены целиком", "example.com", $rule.domain)
            lines("Суффиксы доменов", "example.com (и все поддомены)", $rule.domainSuffix)
            lines("Ключевые слова", "google", $rule.domainKeyword)
            lines("Регулярные выражения", "^ads\\.", $rule.domainRegex)
            lines("IP и подсети", "1.2.3.0/24", $rule.ipCIDR)
            Section { Toggle("Частные адреса (LAN)", isOn: $rule.ipIsPrivate) }.mobileRow()
            appsSection
            lines("Списки правил", "geosite-youtube, geoip-ru", $rule.ruleSet)
            lines("Порты", "443 или 1000:2000", $rule.port)
            Section("Сеть и протокол") {
                Picker("Сеть", selection: $rule.network) {
                    Text("Любая").tag("")
                    Text("TCP").tag("tcp")
                    Text("UDP").tag("udp")
                }
                ForEach(["tls", "http", "quic", "dns", "stun", "bittorrent", "dtls", "ssh", "rdp", "ntp"], id: \.self) { p in
                    Toggle(p.uppercased(), isOn: Binding(get: { rule.proto.contains(p) }, set: { on in
                        rule.proto.removeAll { $0 == p }
                        if on { rule.proto.append(p) }
                    }))
                }
            }.mobileRow()
        }
        .mobileForm()
        .navigationTitle("Правило")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button("Отмена") { dismiss() } }
            ToolbarItem(placement: .confirmationAction) { Button("Готово") { save(rule); dismiss() } }
        }
    }

    /// Apps by their sites: iOS gives a VPN no way to tell which app opened a connection (per-app VPN needs
    /// MDM-managed apps), so an app is matched by the SagerNet geosite/geoip lists of its services, as
    /// Shadowrocket and Stash users do.
    private var appsSection: some View {
        Section {
            ForEach(AppSites.all, id: \.name) { app in
                Toggle(app.name, isOn: Binding(get: { app.tags.allSatisfy(rule.ruleSet.contains) }, set: { on in
                    rule.ruleSet.removeAll { app.tags.contains($0) }
                    rule.ipCIDR.removeAll { app.cidrs.contains($0) }
                    if on {
                        rule.ruleSet += app.tags
                        rule.ipCIDR += app.cidrs
                    }
                }))
            }
        } header: {
            Text("Приложения")
        } footer: {
            Text("iOS не сообщает VPN, какое приложение открыло соединение (раздельный VPN по приложениям работает только на устройствах под управлением MDM). Поэтому приложение узнаётся по адресам его сервисов: списки скачиваются напрямую при подключении.")
        }
        .mobileRow()
    }

    private func lines(_ title: LocalizedStringKey, _ hint: String, _ values: Binding<[String]>) -> some View {
        Section(title) {
            TextField(hint, text: Binding(get: { values.wrappedValue.joined(separator: "\n") }, set: { text in
                values.wrappedValue = text.split(whereSeparator: { $0 == "\n" || $0 == "," }).map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
            }), axis: .vertical)
            .lineLimit(1...8)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .font(.system(.callout, design: .monospaced))
        }
        .mobileRow()
    }
}

/// RawlineMobile's route tester: which rule takes a made-up connection with the selected server's config.
struct RouteTesterView: View {
    @EnvironmentObject private var store: ProfileStore
    @State private var host = ""
    @State private var port = "443"
    @State private var network = "tcp"
    @State private var proto = "tls"
    @State private var verdict: Verdict?
    @State private var error: String?
    @State private var busy = false

    struct Verdict: Decodable {
        struct Step: Decodable, Identifiable {
            var index: Int
            var rule: String
            var matched: Bool
            var note: String?
            var id: Int { index }
        }
        var outbound: String
        var rule: Int
        var addresses: [String]?
        var steps: [Step]
    }

    var body: some View {
        Form {
            Section {
                TextField("Домен или IP", text: $host).textInputAutocapitalization(.never).autocorrectionDisabled().keyboardType(.URL)
                TextField("Порт", text: $port).keyboardType(.numberPad)
                Picker("Сеть", selection: $network) { Text("TCP").tag("tcp"); Text("UDP").tag("udp") }
                Picker("Протокол", selection: $proto) {
                    Text("Не определён").tag("")
                    ForEach(["tls", "http", "quic", "dns", "stun", "bittorrent"], id: \.self) { Text($0.uppercased()).tag($0) }
                }
                Button(busy ? "Проверяю…" : "Проверить") { Task { await run() } }.disabled(host.isEmpty || busy || store.selected == nil)
            } footer: {
                Text("Конфиг собирается для выбранного сервера «\(store.selected?.name ?? "—")» с текущими настройками и профилем «\(RouteProfileStore.shared.currentName)».")
            }.mobileRow()
            if let error { Section { Text(error).foregroundStyle(.red) }.mobileRow() }
            if let verdict {
                Section("Итог") {
                    LabeledContent("Куда", value: Self.title(verdict.outbound))
                    LabeledContent("Правило", value: verdict.rule < 0 ? String(localized: "никакое — по умолчанию") : "#\(verdict.rule + 1)")
                    if let addresses = verdict.addresses, !addresses.isEmpty { LabeledContent("Адреса", value: addresses.prefix(3).joined(separator: ", ")) }
                }.mobileRow()
                Section("Путь по правилам") {
                    ForEach(verdict.steps) { step in
                        HStack(alignment: .top) {
                            Image(systemName: step.matched ? "checkmark.circle.fill" : step.note?.contains("not judged") == true ? "questionmark.circle" : "circle")
                                .foregroundStyle(step.matched ? .green : .secondary)
                            VStack(alignment: .leading, spacing: 2) {
                                Text("#\(step.index + 1) \(step.rule)").font(.system(.caption, design: .monospaced))
                                if let note = step.note, !note.isEmpty {
                                    Text(note.contains("not judged") ? String(localized: "удалённый список: офлайн не проверяется") : note)
                                        .font(.caption2).foregroundStyle(.secondary)
                                }
                            }
                        }
                    }
                }.mobileRow()
            }
        }
        .mobileForm()
        .navigationTitle("Проверка маршрута")
    }

    static func title(_ outbound: String) -> String {
        switch outbound {
        case "proxy": return String(localized: "через сервер")
        case "direct": return String(localized: "напрямую")
        case "reject": return String(localized: "блокировка")
        case "hijack-dns": return String(localized: "DNS туннеля")
        default: return outbound
        }
    }

    private func run() async {
        guard let profile = store.selected else { return }
        busy = true
        defer { busy = false }
        error = nil
        var err: NSError?
        let settings = VPNController.routedSettings(store.settings.json, profile: profile)
        let config = RliosBuildConfigJSON(profile.json, settings, &err)
        if let err { error = err.localizedDescription; return }
        let host = host, port = Int(port) ?? 443, network = network, proto = proto
        let result: Result<String, Error> = await Task.detached {
            var e: NSError?
            let out = RliosRouteTest(config, host, port, network, proto, &e)
            if let e { return .failure(e) }
            return .success(out)
        }.value
        switch result {
        case .success(let text):
            verdict = try? JSONDecoder().decode(Verdict.self, from: Data(text.utf8))
        case .failure(let e):
            error = e.localizedDescription
        }
    }
}

/// Popular apps and the SagerNet sing-geosite / sing-geoip lists that cover their services.
enum AppSites {
    struct App {
        let name: String
        let tags: [String]
        /// Address ranges for apps that connect by IP (Telegram's published cidr.txt).
        var cidrs: [String] = []
    }

    static let all: [App] = [
        App(name: "Telegram", tags: ["geosite-telegram"], cidrs: [
            "91.108.4.0/22", "91.108.8.0/22", "91.108.12.0/22", "91.108.16.0/22", "91.108.20.0/22", "91.108.56.0/22",
            "91.105.192.0/23", "149.154.160.0/20", "185.76.151.0/24",
            "2001:67c:4e8::/48", "2001:b28:f23c::/48", "2001:b28:f23d::/48", "2001:b28:f23f::/48", "2a0a:f280::/32",
        ]),
        App(name: "YouTube", tags: ["geosite-youtube"]),
        App(name: "Instagram", tags: ["geosite-instagram"]),
        App(name: "Facebook", tags: ["geosite-facebook"]),
        App(name: "WhatsApp", tags: ["geosite-whatsapp"]),
        App(name: "X (Twitter)", tags: ["geosite-twitter"]),
        App(name: "TikTok", tags: ["geosite-tiktok"]),
        App(name: "Discord", tags: ["geosite-discord"]),
        App(name: "ChatGPT", tags: ["geosite-openai"]),
        App(name: "Netflix", tags: ["geosite-netflix"]),
        App(name: "Spotify", tags: ["geosite-spotify"]),
        App(name: "Google", tags: ["geosite-google"]),
        App(name: "GitHub", tags: ["geosite-github"]),
        App(name: "Steam", tags: ["geosite-steam"]),
        App(name: "Apple", tags: ["geosite-apple"]),
        App(name: "Microsoft", tags: ["geosite-microsoft"]),
    ]
}
