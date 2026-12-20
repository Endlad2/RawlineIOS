import Foundation

/// One server. `json` is the rlios.Profile produced by the Go link parser (outbound included);
/// the other fields are copies for the UI.
struct StoredProfile: Codable, Identifiable, Hashable {
    var id = UUID()
    var name: String
    var type: String
    var supported: Bool
    var native: Bool
    var note: String?
    var group: String?
    var link: String?
    var json: String

    var isGroup: Bool { type == "chain" || type == "urltest" }

    /// Builds profiles from the JSON array RliosParseLinks returns.
    static func fromParserOutput(_ output: String, group: String?) -> [StoredProfile] {
        guard let data = output.data(using: .utf8),
              let items = try? JSONSerialization.jsonObject(with: data) as? [[String: Any]] else { return [] }
        return items.compactMap { item in
            guard let raw = try? JSONSerialization.data(withJSONObject: item),
                  let json = String(data: raw, encoding: .utf8) else { return nil }
            return StoredProfile(
                name: item["name"] as? String ?? "?",
                type: item["type"] as? String ?? "?",
                supported: item["supported"] as? Bool ?? false,
                native: item["native"] as? Bool ?? false,
                note: item["note"] as? String,
                group: group,
                link: (item["link"] as? String).flatMap { $0.isEmpty ? nil : $0 },
                json: json
            )
        }
    }
}

struct Subscription: Codable, Identifiable, Hashable {
    var id = UUID()
    var name: String
    var url: String
    var updated: Date?
    /// What the provider says about it (rlios.SubscriptionInfo).
    var info: SubscriptionInfo?
    /// Name filters, case-insensitive regular expressions (RawlineMobile's SubscriptionNameFilter).
    var include: String?
    var exclude: String?
    /// Off: only updated by hand.
    var autoUpdate: Bool?
    /// The provider's routing (rlios.ProviderRoute JSON), applied while one of its servers runs.
    var route: String?
    var useRoute: Bool?
    /// The link it came from was encrypted: its URL is not shown.
    var hidden: Bool?
    var lastError: String?
    /// RawlineMobile's group settings: the servers' order (0 as listed, 1 by ping, 2 by name), what an update
    /// drops, the request it makes, how often it runs and whether the info card shows.
    var sortRule: Int?
    var removeDuplicates: Bool?
    var removeInvalid: Bool?
    var ignoreFilters: Bool?
    var timeoutSeconds: Int?
    var userAgent: String?
    var updateMinutes: Int?
    var showInfoCard: Bool?

    /// Seconds between automatic updates: the period set here, else the provider's interval, else 12 hours.
    var interval: TimeInterval {
        if let minutes = updateMinutes, minutes > 0 { return TimeInterval(max(15, minutes) * 60) }
        return TimeInterval(intervalHours * 3600)
    }

    /// Hours between automatic updates: the provider's interval, else 12.
    var intervalHours: Int { max(1, info?.intervalHours ?? 12) }
}

/// Mirrors rlios.SubscriptionInfo.
struct SubscriptionInfo: Codable, Hashable {
    var upload: Int64?
    var download: Int64?
    var total: Int64?
    var expire: Int64?
    var hasQuota: Bool?
    var intervalHours: Int?
    var title: String?
    var webURL: String?
    var supportURL: String?
    var announce: String?

    enum CodingKeys: String, CodingKey {
        case upload, download, total, expire, hasQuota = "has_quota", intervalHours = "interval_hours", title
        case webURL = "web_url", supportURL = "support_url", announce
    }
}

struct ProfileDatabase: Codable {
    var profiles: [StoredProfile] = []
    var subscriptions: [Subscription] = []
    var selected: UUID?

    /// The file exists but could not be read (the device not unlocked since boot): saving an empty list
    /// over it would wipe every server, so saves are refused until a load succeeds.
    private(set) static var unreadable = false

    static func load() -> ProfileDatabase {
        let file = AppGroup.profilesFile
        guard FileManager.default.fileExists(atPath: file.path) else {
            unreadable = false
            return ProfileDatabase()
        }
        guard let data = try? Data(contentsOf: file) else {
            unreadable = true
            return ProfileDatabase()
        }
        unreadable = false
        do {
            return try JSONDecoder().decode(ProfileDatabase.self, from: data)
        } catch {
            // A damaged file is kept aside before the empty list replaces it.
            let aside = file.deletingLastPathComponent()
                .appendingPathComponent("profiles.damaged-\(Int(Date().timeIntervalSince1970)).json")
            try? FileManager.default.copyItem(at: file, to: aside)
            return ProfileDatabase()
        }
    }

    func save() throws {
        let data = try JSONEncoder().encode(self)
        try data.write(to: AppGroup.profilesFile, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    }
}

/// Mirrors rlios.Settings (go/rlios/config.go); keys must match its JSON tags.
struct VPNSettings: Codable, Equatable {
    var logLevel = "info"
    var remoteDNS = "https://1.1.1.1/dns-query"
    var directDNS = "local"
    /// 0 = automatic: sing-box uses 4064 in a Network Extension.
    var mtu = 0
    var ipv6 = true
    var bypassLAN = true
    var sniff = true
    var strictRoute = false
    var directDomains: [String] = []
    var directCIDRs: [String] = []
    var directRU = false
    var ruleSets: [RuleSet] = []
    /// The clash API on loopback for the traffic and connections screens (rlios.Settings.Stats).
    var stats = true
    /// The sing-box dashboard served by the tunnel (costs some of the extension's memory).
    var dashboard = false
    /// Guards the loopback APIs; made once per install.
    var apiSecret = UUID().uuidString
    /// Set only in the copy the app builds a config from: where the dashboard was unpacked.
    var dashboardPath: String?
    /// Subscription requests send this device's HWID headers (x-hwid, x-device-os, …) like Happ.
    var subscriptionHWID = false
    /// A SOCKS5/HTTP proxy for the local network (rlios.Settings.LANShare).
    var lanShare = false
    var lanPort = 2080
    var lanUser = ""
    var lanPass = ""

    enum CodingKeys: String, CodingKey {
        case logLevel = "log_level", remoteDNS = "remote_dns", directDNS = "direct_dns", mtu, ipv6
        case bypassLAN = "bypass_lan", sniff, strictRoute = "strict_route"
        case directDomains = "direct_domains", directCIDRs = "direct_cidrs"
        case directRU = "direct_ru", ruleSets = "rule_sets"
        case stats, dashboard, apiSecret = "api_secret", dashboardPath = "dashboard_path"
        case subscriptionHWID = "subscription_hwid"
        case lanShare = "lan_share", lanPort = "lan_port", lanUser = "lan_user", lanPass = "lan_pass"
    }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let d = VPNSettings()
        logLevel = try c.decodeIfPresent(String.self, forKey: .logLevel) ?? d.logLevel
        remoteDNS = try c.decodeIfPresent(String.self, forKey: .remoteDNS) ?? d.remoteDNS
        directDNS = try c.decodeIfPresent(String.self, forKey: .directDNS) ?? d.directDNS
        mtu = try c.decodeIfPresent(Int.self, forKey: .mtu) ?? d.mtu
        ipv6 = try c.decodeIfPresent(Bool.self, forKey: .ipv6) ?? d.ipv6
        bypassLAN = try c.decodeIfPresent(Bool.self, forKey: .bypassLAN) ?? d.bypassLAN
        sniff = try c.decodeIfPresent(Bool.self, forKey: .sniff) ?? d.sniff
        strictRoute = try c.decodeIfPresent(Bool.self, forKey: .strictRoute) ?? d.strictRoute
        directDomains = try c.decodeIfPresent([String].self, forKey: .directDomains) ?? []
        directCIDRs = try c.decodeIfPresent([String].self, forKey: .directCIDRs) ?? []
        directRU = try c.decodeIfPresent(Bool.self, forKey: .directRU) ?? false
        ruleSets = try c.decodeIfPresent([RuleSet].self, forKey: .ruleSets) ?? []
        stats = try c.decodeIfPresent(Bool.self, forKey: .stats) ?? d.stats
        dashboard = try c.decodeIfPresent(Bool.self, forKey: .dashboard) ?? false
        apiSecret = try c.decodeIfPresent(String.self, forKey: .apiSecret) ?? d.apiSecret
        subscriptionHWID = try c.decodeIfPresent(Bool.self, forKey: .subscriptionHWID) ?? false
        lanShare = try c.decodeIfPresent(Bool.self, forKey: .lanShare) ?? false
        lanPort = try c.decodeIfPresent(Int.self, forKey: .lanPort) ?? d.lanPort
        lanUser = try c.decodeIfPresent(String.self, forKey: .lanUser) ?? ""
        lanPass = try c.decodeIfPresent(String.self, forKey: .lanPass) ?? ""
    }

    /// As ProfileDatabase.unreadable: the settings file exists but could not be read (before the first unlock).
    private(set) static var unreadable = false

    static func load() -> VPNSettings {
        let file = AppGroup.settingsFile
        guard FileManager.default.fileExists(atPath: file.path) else {
            unreadable = false
            return VPNSettings()
        }
        guard let data = try? Data(contentsOf: file) else {
            unreadable = true
            return VPNSettings()
        }
        unreadable = false
        return (try? JSONDecoder().decode(VPNSettings.self, from: data)) ?? VPNSettings()
    }

    func save() throws {
        try JSONEncoder().encode(self).write(to: AppGroup.settingsFile, options: .atomic)
    }

    var json: String {
        guard let data = try? JSONEncoder().encode(self) else { return "" }
        return String(decoding: data, as: UTF8.self)
    }
}

/// Mirrors rlios.RuleSet: a remote sing-box rule-set sent direct, through the proxy or blocked.
struct RuleSet: Codable, Equatable, Identifiable, Hashable {
    var id = UUID()
    var name: String
    var url: String
    var action: String

    enum CodingKeys: String, CodingKey { case name, url, action }

    init(name: String, url: String, action: String) {
        self.name = name
        self.url = url
        self.action = action
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        url = try c.decode(String.self, forKey: .url)
        action = try c.decodeIfPresent(String.self, forKey: .action) ?? "proxy"
    }
}
