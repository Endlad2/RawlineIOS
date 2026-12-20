import SwiftUI

/// The profile screens of RawlineMobile as data (ProtocolForms.generated.swift) and the rules of their
/// activities for what each type and setting shows.
enum ProtocolForms {
    enum Kind { case text, secret, number, toggle, choice, list }

    struct Field {
        let key: String
        let path: String
        let title: String
        let kind: Kind
        var options: [(String, String)] = []
        var fallback: String?
    }

    struct Section {
        let title: String
        let fields: [Field]
    }

    /// The screen of an editor JSON (ProfileSettingsRouter): Xray VLESS by its "protocol", the rest by "type".
    static func screen(for object: [String: Any]) -> String? {
        if object["protocol"] as? String == "vless" { return "xray_vless" }
        switch object["type"] as? String ?? "" {
        case "vless", "vmess", "trojan": return "standard_v2ray"
        case "hysteria", "hysteria2": return "hysteria"
        case "wireguard", "amneziawg", "awg": return "wireguard"
        case "dnstt", "vaydns": return "dnstt"
        case let type where screens[type] != nil: return type
        default: return nil
        }
    }

    /// Where a field lives for this profile when the type moves it (Hysteria 2's obfuscation password).
    static func path(_ field: Field, in object: [String: Any], screen: String) -> String {
        let type = object["type"] as? String
        if screen == "hysteria", field.key == "obfs", type == "hysteria2" { return "obfs.password" }
        // sing-box's Hysteria (v1) takes the text password as auth_str; auth is base64 bytes.
        if screen == "hysteria", field.key == "auth", type == "hysteria" { return "auth_str" }
        // Xray keeps the REALITY key our links write under publicKey ("password" is its alias).
        if field.path == "streamSettings.realitySettings.password" { return "streamSettings.realitySettings.publicKey" }
        // sing-box's TrustTunnel: quic_congestion_control.
        if screen == "trusttunnel", field.key == "congestion_control" { return "quic_congestion_control" }
        // WebSocket has no host option: the Host header.
        if field.key == "transport.host", ProfileFormFields.value(object, "transport.type") as? String == "ws" { return "transport.headers.Host" }
        return field.path
    }

    /// Android's "Default / On / Off (/ Custom)" menus over a boolean.
    static func isTriState(_ options: [(String, String)]) -> Bool {
        let values = options.map(\.1)
        return values == ["0", "1", "2"] || values == ["0", "1", "2", "3"]
    }

    static func listText(_ value: Any?) -> String {
        if let array = value as? [Any] { return array.map { "\($0)" }.joined(separator: ", ") }
        return value.map { "\($0)" } ?? ""
    }

    /// A comma- or line-separated list back into the JSON array (numbers stay numbers, as "reserved").
    static func list(_ text: String, like current: Any?) -> Any? {
        let items = text.split(whereSeparator: { $0 == "," || $0 == "\n" })
            .map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        if items.isEmpty { return nil }
        if let array = current as? [Any], JSONKind.isNumber(array.first), items.allSatisfy({ Int($0) != nil }) {
            return items.compactMap { Int($0) }
        }
        return items
    }

    /// The setVisible rules of RawlineMobile's activities and preference blocks.
    static func visible(_ field: Field, in object: [String: Any], screen: String) -> Bool {
        let key = field.key
        func value(_ path: String) -> Any? { ProfileFormFields.value(object, path) }
        func on(_ path: String) -> Bool { value(path) as? Bool == true }
        func string(_ path: String) -> String { value(path).map { "\($0)" } ?? "" }
        let type = object["type"] as? String ?? ""

        switch screen {
        case "standard_v2ray":
            switch key {
            case "uuid", "packet_encoding": if type == "trojan" { return false }
            case "password": if type != "trojan" { return false }
            case "alter_id", "security", "global_padding", "authenticated_length": if type != "vmess" { return false }
            case "flow": if type != "vless" { return false }
            default: break
            }
        case "hysteria":
            let v2 = type == "hysteria2"
            if ["auth_type", "auth", "recv_window_conn", "recv_window", "disable_mtu_discovery"].contains(key), v2 { return false }
            if ["password", "obfs_type", "hop_interval_max", "bbr_profile", "disable_chrome_parrot"].contains(key), !v2 { return false }
            if ["min_packet_size", "max_packet_size"].contains(key) { return v2 && string("obfs.type") == "gecko" }
        case "socks":
            if key == "password", string("version") == "4" { return false }
        case "shadowtls":
            if key == "password", string("version") == "1" { return false }
        case "wireguard":
            let obfs = string("obfs.type")
            if key == "obfs_key" { return obfs == "wg-obfuscator" || obfs == "wgobfs" }
            if ["obfs_masking", "obfs_obfuscate_bytes", "obfs_media_ssrc"].contains(key) { return obfs == "wg-obfuscator" }
        case "xray_vless":
            // Xray's older names of the same networks.
            let network = ["tcp": "raw", "splithttp": "xhttp"][string("streamSettings.network")] ?? string("streamSettings.network")
            let security = string("streamSettings.security")
            let parts = field.path.split(separator: ".")
            if parts.count > 2, parts[0] == "streamSettings" {
                let block = String(parts[1])
                if block == "tlsSettings" { return security == "tls" }
                if block == "realitySettings" { return security == "reality" }
                if block.hasSuffix("Settings") {
                    let net = String(block.dropLast("Settings".count))
                    return net == network || (net == "kcp" && network == "mkcp")
                }
            }
        default: break
        }

        // TlsBlock: TLS off hides the rest of it; Reality and ECH show their fields when on.
        if key.hasPrefix("tls.") {
            let hasSwitch = screens[screen]?.contains { $0.fields.contains { $0.key == "tls.enabled" } } ?? false
            if key != "tls.enabled", hasSwitch, !on("tls.enabled") { return false }
            if key == "tls.reality.public_key" || key == "tls.reality.short_id" { return on("tls.reality.enabled") }
            if key == "tls.ech.config" || key == "tls.ech.queryTarget" { return on("tls.ech.enabled") }
        }
        // TransportBlock: each transport type shows its own settings.
        if key.hasPrefix("transport."), key != "transport.type" {
            let t = string("transport.type")
            switch key {
            case "transport.host", "transport.path": return ["ws", "http", "httpupgrade"].contains(t)
            case "transport.method": return t == "http"
            case "transport.idle_timeout", "transport.ping_timeout": return t == "http" || t == "grpc"
            case "transport.max_early_data", "transport.early_data_header_name": return t == "ws"
            case "transport.service_name": return t == "grpc"
            default: return !t.isEmpty
            }
        }
        // MuxBlock: the multiplexer's settings while it is on; Brutal's speeds while Brutal is.
        if key.hasPrefix("multiplex."), key != "multiplex.enabled" {
            // Xray's own form keeps it under mux.
            let base = field.path.hasPrefix("mux.") ? "mux" : "multiplex"
            if !on(base + ".enabled") { return false }
            if key == "multiplex.brutal.up_mbps" || key == "multiplex.brutal.down_mbps" { return on("multiplex.brutal.enabled") }
        }
        return true
    }
}
