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
    var json: String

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
}

struct ProfileDatabase: Codable {
    var profiles: [StoredProfile] = []
    var subscriptions: [Subscription] = []
    var selected: UUID?

    static func load() -> ProfileDatabase {
        guard let data = try? Data(contentsOf: AppGroup.profilesFile),
              let db = try? JSONDecoder().decode(ProfileDatabase.self, from: data) else { return ProfileDatabase() }
        return db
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
    var stack = "gvisor"
    /// 0 = automatic: sing-box uses 4064 in a Network Extension.
    var mtu = 0
    var ipv6 = true
    var bypassLAN = true
    var sniff = true
    var strictRoute = false
    var directDomains: [String] = []
    var directCIDRs: [String] = []

    enum CodingKeys: String, CodingKey {
        case logLevel = "log_level", remoteDNS = "remote_dns", directDNS = "direct_dns", stack, mtu, ipv6
        case bypassLAN = "bypass_lan", sniff, strictRoute = "strict_route"
        case directDomains = "direct_domains", directCIDRs = "direct_cidrs"
    }

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let d = VPNSettings()
        logLevel = try c.decodeIfPresent(String.self, forKey: .logLevel) ?? d.logLevel
        remoteDNS = try c.decodeIfPresent(String.self, forKey: .remoteDNS) ?? d.remoteDNS
        directDNS = try c.decodeIfPresent(String.self, forKey: .directDNS) ?? d.directDNS
        stack = try c.decodeIfPresent(String.self, forKey: .stack) ?? d.stack
        mtu = try c.decodeIfPresent(Int.self, forKey: .mtu) ?? d.mtu
        ipv6 = try c.decodeIfPresent(Bool.self, forKey: .ipv6) ?? d.ipv6
        bypassLAN = try c.decodeIfPresent(Bool.self, forKey: .bypassLAN) ?? d.bypassLAN
        sniff = try c.decodeIfPresent(Bool.self, forKey: .sniff) ?? d.sniff
        strictRoute = try c.decodeIfPresent(Bool.self, forKey: .strictRoute) ?? d.strictRoute
        directDomains = try c.decodeIfPresent([String].self, forKey: .directDomains) ?? []
        directCIDRs = try c.decodeIfPresent([String].self, forKey: .directCIDRs) ?? []
    }

    static func load() -> VPNSettings {
        guard let data = try? Data(contentsOf: AppGroup.settingsFile),
              let s = try? JSONDecoder().decode(VPNSettings.self, from: data) else { return VPNSettings() }
        return s
    }

    func save() throws {
        try JSONEncoder().encode(self).write(to: AppGroup.settingsFile, options: .atomic)
    }

    var json: String {
        guard let data = try? JSONEncoder().encode(self) else { return "" }
        return String(decoding: data, as: UTF8.self)
    }
}
