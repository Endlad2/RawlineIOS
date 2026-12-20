import SwiftUI

/// RawlineMobile's per-protocol profile screens (`ui/profile/*SettingsActivity`, `res/xml/*_preferences.xml`) over
/// the editor's JSON: the same sections, fields, Russian titles and choices, generated into
/// ProtocolForms.generated.swift by tools/gen_protocol_forms.py, and the same rules for what shows when (TLS off
/// hides its fields, the transport type picks its own, and so on). A field writes straight into the JSON text;
/// an empty one removes its key. Whatever has no field stays editable in the JSON below.
struct ProfileFormFields: View {
    @Binding var text: String

    var body: some View {
        if let object = Self.object(text), let screen = ProtocolForms.screen(for: object),
           let sections = ProtocolForms.screens[screen] {
            ForEach(Array(sections.enumerated()), id: \.offset) { _, section in
                let fields = section.fields.filter { ProtocolForms.visible($0, in: object, screen: screen) }
                if !fields.isEmpty {
                    Section(section.title.isEmpty ? "Основное" : section.title) {
                        ForEach(fields, id: \.key) { field in row(field, object, screen) }
                    }
                }
            }
        }
    }

    @ViewBuilder
    private func row(_ field: ProtocolForms.Field, _ object: [String: Any], _ screen: String) -> some View {
        let path = ProtocolForms.path(field, in: object, screen: screen)
        let current = Self.value(object, path)
        switch field.kind {
        case .toggle:
            Toggle(field.title, isOn: Binding(
                get: { (current as? Bool) ?? (field.fallback == "true") },
                set: { (on: Bool) in write(path, on ? true : (field.fallback == "true" ? false : nil)) }))
        case .choice:
            let options = field.options
            let tri = ProtocolForms.isTriState(options)
            Picker(field.title, selection: Binding(
                get: { () -> String in
                    if tri { return (current as? Bool).map { $0 ? "1" : "2" } ?? "0" }
                    return current.map { "\($0)" } ?? (field.fallback ?? "")
                },
                set: { (value: String) in
                    if tri { write(path, value == "0" ? nil : value != "2") }
                    else if value.isEmpty { write(path, nil) }
                    else if current is NSNumber, !(current is Bool), let n = Int(value) { write(path, n) }
                    else { write(path, value) }
                })) {
                    if !options.contains(where: { $0.1 == "" }) && !tri { Text("—").tag("") }
                    ForEach(options, id: \.1) { Text($0.0).tag($0.1) }
                }
        case .number:
            TextField(field.title, text: Binding(
                get: { current.map { "\($0)" } ?? "" },
                set: { (value: String) in
                    let t = value.trimmingCharacters(in: .whitespaces)
                    write(path, t.isEmpty ? nil : (Int(t).map { $0 as Any } ?? t))
                }), prompt: Text(field.fallback ?? field.title))
                .keyboardType(.numbersAndPunctuation)
                .labeled(field.title)
        case .list:
            TextField(field.title, text: Binding(
                get: { ProtocolForms.listText(current) },
                set: { (value: String) in write(path, ProtocolForms.list(value, like: current)) }), axis: .vertical)
                .textInputAutocapitalization(.never).autocorrectionDisabled()
                .labeled(field.title)
        case .secret:
            SecureField(field.title, text: Binding(
                get: { current.map { "\($0)" } ?? "" },
                set: { (value: String) in write(path, value.isEmpty ? nil : value) }))
                .labeled(field.title)
        case .text:
            TextField(field.title, text: Binding(
                get: { current.map { "\($0)" } ?? "" },
                set: { (value: String) in
                    if value.isEmpty { write(path, nil) }
                    else if current is NSNumber, !(current is Bool), let n = Int(value) { write(path, n) }
                    else { write(path, value) }
                }), prompt: field.fallback.map { Text($0) })
                .textInputAutocapitalization(.never).autocorrectionDisabled()
                .labeled(field.title)
        }
    }

    private func write(_ path: String, _ newValue: Any?) {
        guard var object = Self.object(text) else { return }
        Self.set(&object, path.split(separator: ".").map(String.init), newValue)
        if let data = try? JSONSerialization.data(withJSONObject: object, options: [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]),
           let json = String(data: data, encoding: .utf8) {
            text = json
        }
    }

    // MARK: JSON access (a number in a path is an index: "peers.0.address")

    static func object(_ text: String) -> [String: Any]? {
        guard let data = text.data(using: .utf8) else { return nil }
        return (try? JSONSerialization.jsonObject(with: data)) as? [String: Any]
    }

    static func value(_ object: [String: Any], _ path: String) -> Any? {
        var current: Any? = object
        for key in path.split(separator: ".") {
            if let index = Int(key) {
                guard let array = current as? [Any], array.indices.contains(index) else { return nil }
                current = array[index]
            } else {
                current = (current as? [String: Any])?[String(key)]
            }
        }
        return current
    }

    static func set(_ object: inout [String: Any], _ path: [String], _ value: Any?) {
        guard let first = path.first else { return }
        if path.count == 1 {
            object[first] = value
            return
        }
        if let index = Int(path[1]) {
            var array = object[first] as? [Any] ?? []
            while array.count <= index { array.append([String: Any]()) }
            if path.count == 2 {
                if let value { array[index] = value }
            } else {
                var child = array[index] as? [String: Any] ?? [:]
                set(&child, Array(path.dropFirst(2)), value)
                array[index] = child
            }
            object[first] = array
            return
        }
        var child = object[first] as? [String: Any] ?? [:]
        set(&child, Array(path.dropFirst()), value)
        object[first] = child.isEmpty ? nil : child
    }

    /// Starting points for a new profile, as RawlineMobile's "new profile" type list.
    static let templates: [(String, String)] = [
        ("VLESS", #"{"type":"vless","server":"","server_port":443,"uuid":"","tls":{"enabled":true}}"#),
        ("VMess", #"{"type":"vmess","server":"","server_port":443,"uuid":"","security":"auto"}"#),
        ("Trojan", #"{"type":"trojan","server":"","server_port":443,"password":"","tls":{"enabled":true}}"#),
        ("Shadowsocks", #"{"type":"shadowsocks","server":"","server_port":8388,"method":"2022-blake3-aes-128-gcm","password":""}"#),
        ("Hysteria2", #"{"type":"hysteria2","server":"","server_port":443,"password":"","tls":{"enabled":true}}"#),
        ("TUIC", #"{"type":"tuic","server":"","server_port":443,"uuid":"","password":"","tls":{"enabled":true,"alpn":["h3"]}}"#),
        ("AnyTLS", #"{"type":"anytls","server":"","server_port":443,"password":"","tls":{"enabled":true}}"#),
        ("SOCKS5", #"{"type":"socks","server":"","server_port":1080}"#),
        ("HTTP", #"{"type":"http","server":"","server_port":8080}"#),
        ("SSH", #"{"type":"ssh","server":"","server_port":22,"user":"root"}"#),
        ("TrustTunnel", #"{"type":"trusttunnel","server":"","server_port":443,"username":"","password":"","tls":{"enabled":true}}"#),
        ("IKEv2", #"{"type":"ikev2","server":"","server_port":500,"username":"","password":""}"#),
        ("L2TP/IPsec", #"{"type":"l2tp","server":"","server_port":500,"username":"","password":"","psk":""}"#),
    ]

    static func pretty(_ json: String) -> String {
        guard let object = object(json),
              let data = try? JSONSerialization.data(withJSONObject: object, options: [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]),
              let text = String(data: data, encoding: .utf8) else { return json }
        return text
    }
}
