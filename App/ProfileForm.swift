import SwiftUI

/// Form fields over the editor's JSON, as RawlineMobile's per-type profile screens (`ui/profile/*`): the
/// common settings of each type as fields, everything else stays in the JSON below. A field writes straight
/// into the JSON text; an empty field removes its key.
struct ProfileFormFields: View {
    @Binding var text: String

    var body: some View {
        if let object = Self.object(text), let type = object["type"] as? String, let fields = Self.fields[type] {
            Section("Основное") {
                ForEach(fields.main) { field in row(field, object) }
            }
            if Self.tlsTypes.contains(type) {
                Section("TLS") {
                    ForEach(Self.tlsFields) { field in row(field, object) }
                }
            }
            if Self.transportTypes.contains(type) {
                Section("Транспорт") {
                    ForEach(Self.transportFields) { field in row(field, object) }
                }
            }
        }
    }

    @ViewBuilder
    private func row(_ field: FormField, _ object: [String: Any]) -> some View {
        switch field.kind {
        case .toggle:
            Toggle(field.label, isOn: Binding(
                get: { (Self.value(object, field.path) as? Bool) ?? false },
                set: { (on: Bool) in write(field, on ? true : nil) }))
        case .choice(let options):
            Picker(field.label, selection: Binding(
                get: { Self.value(object, field.path).map { "\($0)" } ?? "" },
                set: { (value: String) in write(field, value.isEmpty ? nil : value) })) {
                    Text("—").tag("")
                    ForEach(options, id: \.self) { Text($0).tag($0) }
                }
        case .number:
            TextField(field.label, text: Binding(
                get: { Self.value(object, field.path).map { "\($0)" } ?? "" },
                set: { write(field, Int($0.trimmingCharacters(in: .whitespaces))) }))
                .keyboardType(.numberPad)
        case .secret:
            SecureField(field.label, text: Binding(
                get: { (Self.value(object, field.path) as? String) ?? "" },
                set: { (value: String) in write(field, value.isEmpty ? nil : value) }))
        case .text:
            TextField(field.label, text: Binding(
                get: { (Self.value(object, field.path) as? String) ?? "" },
                set: { (value: String) in write(field, value.isEmpty ? nil : value) }))
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
        }
    }

    private func write(_ field: FormField, _ newValue: String?) { write(field, newValue.map { $0 as Any }) }

    private func write(_ field: FormField, _ newValue: Bool?) { write(field, newValue.map { $0 as Any }) }

    private func write(_ field: FormField, _ newValue: Any?) {
        guard var object = Self.object(text) else { return }
        Self.set(&object, Array(field.path.split(separator: ".").map(String.init)), newValue)
        if let data = try? JSONSerialization.data(withJSONObject: object, options: [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]),
           let json = String(data: data, encoding: .utf8) {
            text = json
        }
    }

    // MARK: JSON access

    static func object(_ text: String) -> [String: Any]? {
        guard let data = text.data(using: .utf8) else { return nil }
        return (try? JSONSerialization.jsonObject(with: data)) as? [String: Any]
    }

    static func value(_ object: [String: Any], _ path: String) -> Any? {
        var current: Any? = object
        for key in path.split(separator: ".") {
            current = (current as? [String: Any])?[String(key)]
        }
        return current
    }

    static func set(_ object: inout [String: Any], _ path: [String], _ value: Any?) {
        guard let first = path.first else { return }
        if path.count == 1 {
            object[first] = value
            return
        }
        var child = object[first] as? [String: Any] ?? [:]
        set(&child, Array(path.dropFirst()), value)
        object[first] = child.isEmpty ? nil : child
    }

    // MARK: Fields per type

    struct FormField: Identifiable {
        enum Kind { case text, secret, number, toggle, choice([String]) }
        let path: String
        let label: String
        let kind: Kind
        var id: String { path }
        init(_ path: String, _ label: String, _ kind: Kind = .text) {
            self.path = path
            self.label = label
            self.kind = kind
        }
    }

    struct TypeFields { let main: [FormField] }

    static let server = [FormField("server", "Сервер"), FormField("server_port", "Порт", .number)]

    static let fields: [String: TypeFields] = [
        "vless": TypeFields(main: server + [FormField("uuid", "UUID"), FormField("flow", "Flow", .choice(["xtls-rprx-vision"]))]),
        "vmess": TypeFields(main: server + [FormField("uuid", "UUID"), FormField("alter_id", "Alter ID", .number),
                                            FormField("security", "Шифрование", .choice(["auto", "none", "zero", "aes-128-gcm", "chacha20-poly1305"]))]),
        "trojan": TypeFields(main: server + [FormField("password", "Пароль", .secret)]),
        "shadowsocks": TypeFields(main: server + [FormField("method", "Метод", .choice([
            "2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305",
            "aes-128-gcm", "aes-256-gcm", "chacha20-ietf-poly1305", "xchacha20-ietf-poly1305", "none"])),
                                                  FormField("password", "Пароль", .secret)]),
        "hysteria2": TypeFields(main: server + [FormField("password", "Пароль", .secret), FormField("up_mbps", "Отдача, Мбит/с", .number),
                                                FormField("down_mbps", "Загрузка, Мбит/с", .number),
                                                FormField("obfs.type", "Обфускация", .choice(["salamander"])),
                                                FormField("obfs.password", "Пароль обфускации", .secret)]),
        "tuic": TypeFields(main: server + [FormField("uuid", "UUID"), FormField("password", "Пароль", .secret),
                                           FormField("congestion_control", "Управление перегрузкой", .choice(["cubic", "new_reno", "bbr"]))]),
        "anytls": TypeFields(main: server + [FormField("password", "Пароль", .secret)]),
        "socks": TypeFields(main: server + [FormField("username", "Пользователь"), FormField("password", "Пароль", .secret)]),
        "http": TypeFields(main: server + [FormField("username", "Пользователь"), FormField("password", "Пароль", .secret)]),
        "ssh": TypeFields(main: server + [FormField("user", "Пользователь"), FormField("password", "Пароль", .secret),
                                          FormField("private_key", "Закрытый ключ", .secret)]),
        "trusttunnel": TypeFields(main: server + [FormField("username", "Пользователь"), FormField("password", "Пароль", .secret),
                                                  FormField("quic", "QUIC", .toggle), FormField("custom_sni", "Свой SNI")]),
        "ikev2": TypeFields(main: server + [FormField("username", "Пользователь"), FormField("password", "Пароль", .secret),
                                            FormField("psk", "Общий ключ (PSK)", .secret), FormField("local_id", "Локальный ID"),
                                            FormField("remote_id", "Удалённый ID"), FormField("ca", "Сертификат CA (PEM)")]),
        "l2tp": TypeFields(main: server + [FormField("username", "Пользователь"), FormField("password", "Пароль", .secret),
                                           FormField("psk", "Общий ключ (PSK)", .secret)]),
    ]

    static let tlsTypes: Set<String> = ["vless", "vmess", "trojan", "hysteria2", "tuic", "anytls", "http", "trusttunnel"]
    static let tlsFields = [
        FormField("tls.enabled", "TLS", .toggle), FormField("tls.server_name", "SNI"),
        FormField("tls.insecure", "Не проверять сертификат", .toggle),
        FormField("tls.utls.fingerprint", "Отпечаток uTLS", .choice(["chrome", "firefox", "safari", "ios", "edge", "random"])),
        FormField("tls.reality.public_key", "Reality: публичный ключ"), FormField("tls.reality.short_id", "Reality: short ID"),
    ]

    static let transportTypes: Set<String> = ["vless", "vmess", "trojan"]
    static let transportFields = [
        FormField("transport.type", "Тип", .choice(["ws", "grpc", "http", "httpupgrade", "quic"])),
        FormField("transport.path", "Путь"), FormField("transport.host", "Host"),
        FormField("transport.service_name", "gRPC service name"),
    ]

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
