import RawlineCore
import SwiftUI

/// RawlineMobile's RelayImportDefaults («Режимы по умолчанию»): per relay protocol, what a profile takes when its
/// link names nothing. Stored as {"kind": {"key": value}} and handed to the core, which applies it while links
/// are parsed (rlios.SetRelayImportDefaults); stored profiles are never changed.
enum RelayDefaults {
    struct Option: Hashable {
        let value: AnyHashable
        let label: String
    }

    struct Field: Identifiable {
        let key: String
        let title: String
        let options: [Option]
        let builtin: AnyHashable
        var hint = ""
        var id: String { key }
    }

    struct RelayKind: Identifiable {
        let kind: String
        let title: String
        let fields: [Field]
        var id: String { kind }
    }

    private static let captcha = [Option(value: "auto", label: "Автоматически, с окном браузера при неудаче"), Option(value: "wv", label: "Окно браузера"),
                                  Option(value: "rjs", label: "Автоматически")]
    private static let srtp = [Option(value: "auto", label: "Автоматически"), Option(value: "wrap", label: "WRAP-SRTP"), Option(value: "dtls", label: "DTLS-SRTP")]
    private static let teams = [Option(value: false, label: "Аккаунт «Первый мессенджер Пашки»"), Option(value: true, label: "«Первый мессенджер Пашки» Teams (без аккаунта)")]

    /// The protocols and settings, as on Android (those the iOS transports take).
    static let protocols: [RelayKind] = [
        RelayKind(kind: "qwdtt", title: "qWDTT", fields: [
            Field(key: "mode", title: "Режим туннеля", options: [Option(value: "wg", label: "WG"), Option(value: "raw", label: "RAW")], builtin: "wg"),
            Field(key: "turn_tcp", title: "Транспорт TURN", options: [Option(value: false, label: "UDP"), Option(value: true, label: "TCP")], builtin: true),
            Field(key: "captcha_mode", title: "Обработка капчи", options: captcha, builtin: "auto"),
            Field(key: "obfs", title: "Обфускация", options: [Option(value: "audio", label: "Аудио"), Option(value: "video", label: "Видео")], builtin: "audio"),
            Field(key: "go_dns", title: "DNS для «Первый мессенджер Пашки»", options: [
                Option(value: "yandex", label: "Яндекс"), Option(value: "cloudflare", label: "Cloudflare"), Option(value: "google", label: "Google"),
                Option(value: "doh-yandex", label: "DoH Яндекс"), Option(value: "doh-cloudflare", label: "DoH Cloudflare"),
                Option(value: "doh-google", label: "DoH Google"), Option(value: "operator", label: "DNS оператора"),
            ], builtin: "yandex"),
        ]),
        RelayKind(kind: "wdttplus", title: "TARVIS (WDTT Plus)", fields: [
            Field(key: "prefer_teams", title: "Вход", options: teams, builtin: false, hint: "Для ссылок без хешей звонков"),
            Field(key: "captcha_mode", title: "Обработка капчи", options: captcha, builtin: "auto"),
            Field(key: "tcp_only", title: "Транспорт", options: [Option(value: false, label: "UDP и TCP"), Option(value: true, label: "Только TURN/TLS, TCP и MASQUE HTTP/2")], builtin: false),
            Field(key: "vkcalls_preflight", title: "Проверка «Первый мессенджер Пашки» Calls", options: [Option(value: true, label: "Перед подключением"), Option(value: false, label: "Не проверять")], builtin: true),
            Field(key: "fingerprint", title: "Отпечаток TLS", options: [
                Option(value: "firefox", label: "Firefox"), Option(value: "chrome", label: "Chrome"), Option(value: "safari", label: "Safari"),
                Option(value: "ios", label: "iOS"), Option(value: "android", label: "Android"), Option(value: "random", label: "Случайный"),
            ], builtin: "firefox"),
            Field(key: "rt_masque", title: "Резерв WARP MASQUE", options: [Option(value: false, label: "Выключен"), Option(value: true, label: "Включён (принимаю условия Cloudflare)")], builtin: false),
        ]),
        RelayKind(kind: "mrtt", title: "MRTT", fields: [
            Field(key: "provider", title: "Вход", options: [Option(value: "vk", label: "Аккаунт «Первый мессенджер Пашки»"), Option(value: "max", label: "Аккаунт «Мессенджер, который ловит даже на парковке»"),
                                                         Option(value: "teams", label: "«Первый мессенджер Пашки» Teams (без аккаунта)")], builtin: "vk",
                  hint: "Если ссылка не называет сервис и не несёт привязку"),
            Field(key: "turn_transport", title: "Транспорт TURN", options: [Option(value: "udp", label: "UDP"), Option(value: "tcp", label: "TCP")], builtin: "udp"),
            Field(key: "srtp_mode", title: "Режим SRTP", options: srtp, builtin: "auto"),
        ]),
        RelayKind(kind: "csqtt", title: "CSQTT", fields: [
            Field(key: "turn_transport", title: "Транспорт TURN", options: [Option(value: "udp", label: "UDP"), Option(value: "tcp_tls", label: "TCP/TLS")], builtin: "udp"),
            Field(key: "srtp_mode", title: "Режим SRTP", options: srtp, builtin: "auto"),
            Field(key: "obfs", title: "Обфускация", options: [Option(value: "unified", label: "Универсальная"), Option(value: "audio", label: "Аудио"), Option(value: "video", label: "Видео")], builtin: "unified"),
            Field(key: "captcha_mode", title: "Обработка капчи", options: captcha, builtin: "auto"),
            Field(key: "fingerprint", title: "Отпечаток TLS", options: [
                Option(value: "firefox", label: "Firefox"), Option(value: "chrome", label: "Chrome"), Option(value: "safari", label: "Safari"),
                Option(value: "edge", label: "Edge"), Option(value: "opera", label: "Opera"),
            ], builtin: "firefox"),
            Field(key: "csqtt_version", title: "Версия", options: [Option(value: "2.5.0", label: "CSQTT 2.5.0"), Option(value: "2.5.3", label: "CSQTTR 2.5.3"),
                                                                 Option(value: "2.1.9", label: "CSQTT 2.1.9")], builtin: "2.5.0", hint: "Если ссылка не называет версию"),
        ]),
    ]

    private static let key = "relayImportDefaults"

    static func stored() -> [String: [String: Any]] {
        guard let data = UserDefaults.standard.data(forKey: key),
              let object = try? JSONSerialization.jsonObject(with: data) as? [String: [String: Any]] else { return [:] }
        return object
    }

    static func value(_ kind: String, _ field: Field) -> AnyHashable {
        // JSON gives NSNumber for flags: read each value as the type the field holds before comparing.
        let raw = stored()[kind]?[field.key]
        let v: AnyHashable?
        if field.builtin.base is Bool { v = (raw as? Bool).map(AnyHashable.init) } else { v = (raw as? String).map(AnyHashable.init) }
        if let v, let hit = field.options.first(where: { $0.value == v }) { return hit.value }
        return field.builtin
    }

    static func set(_ kind: String, _ field: Field, _ value: AnyHashable) {
        var all = stored()
        var set = all[kind] ?? [:]
        set[field.key] = value == field.builtin ? nil : value.base
        all[kind] = set.isEmpty ? nil : set
        if let data = try? JSONSerialization.data(withJSONObject: all) { UserDefaults.standard.set(data, forKey: key) }
        apply()
    }

    /// Hands the choices to the core; called at launch and after each change.
    static func apply() {
        let data = (try? JSONSerialization.data(withJSONObject: stored())) ?? Data("{}".utf8)
        var error: NSError?
        _ = RliosSetRelayImportDefaults(String(decoding: data, as: UTF8.self), &error)
    }

    static func summary(_ protocol: RelayKind) -> String {
        let parts = `protocol`.fields.compactMap { field -> String? in
            let current = value(`protocol`.kind, field)
            guard current != field.builtin, let option = field.options.first(where: { $0.value == current }) else { return nil }
            return field.title + ": " + option.label
        }
        return parts.isEmpty ? String(localized: "Стандартные параметры") : parts.joined(separator: " · ")
    }
}

struct RelayDefaultsView: View {
    @State private var tick = 0

    var body: some View {
        Form {
            Section {
                ForEach(RelayDefaults.protocols) { proto in
                    NavigationLink {
                        RelayProtocolDefaultsView(proto: proto).onDisappear { tick += 1 }
                    } label: {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(proto.title)
                            Text(RelayDefaults.summary(proto)).font(.caption).foregroundStyle(.secondary).lineLimit(2)
                        }
                    }
                }
            } footer: {
                Text("Эти параметры получает профиль ретранслятора, если его ссылка или подписка их не называет. Уже сохранённые профили не меняются.")
            }.mobileRow()
        }
        .id(tick)
        .mobileForm()
        .navigationTitle("Режимы по умолчанию")
    }
}

struct RelayProtocolDefaultsView: View {
    let proto: RelayDefaults.RelayKind
    @State private var values: [String: AnyHashable] = [:]

    var body: some View {
        Form {
            ForEach(proto.fields) { field in
                section(field)
            }
        }
        .mobileForm()
        .navigationTitle(proto.title)
    }

    private func binding(_ field: RelayDefaults.Field) -> Binding<AnyHashable> {
        Binding(
            get: { values[field.key] ?? RelayDefaults.value(proto.kind, field) },
            set: { (new: AnyHashable) in
                values[field.key] = new
                RelayDefaults.set(proto.kind, field, new)
            })
    }

    private func section(_ field: RelayDefaults.Field) -> some View {
        Section {
            Picker(field.title, selection: binding(field)) {
                ForEach(field.options, id: \.self) { (option: RelayDefaults.Option) in
                    Text(option.label).tag(option.value)
                }
            }
        } footer: {
            Text(field.hint)
        }
        .mobileRow()
    }
}
