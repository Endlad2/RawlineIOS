import RawlineCore
import SwiftUI
import CoreImage
import PhotosUI
import UIKit
import UniformTypeIdentifiers

struct ProfileRow: View {
    let profile: StoredProfile
    let selected: Bool
    var latency: Int?
    var exitInfo: String?

    var body: some View {
        HStack {
            Image(systemName: selected ? "checkmark.circle.fill" : "circle")
                .foregroundStyle(selected ? Color.accentColor : Color.secondary)
            VStack(alignment: .leading, spacing: 2) {
                Text(profile.name).foregroundStyle(.primary)
                Text(profile.supported ? profile.type.uppercased() : "\(profile.type.uppercased()) · скоро")
                    .font(.caption)
                    .foregroundStyle(profile.supported ? Color.secondary : Color.orange)
                if let exitInfo {
                    Text(exitInfo).font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                }
            }
            Spacer()
            if let latency {
                Text(latency < 0 ? "✕" : "\(latency) мс")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(latency < 0 ? Color.red : latency < 300 ? Color.green : Color.orange)
            }
        }
    }
}

struct LogView: View {
    @State private var text = ""

    @Environment(\.palette) private var palette

    var body: some View {
        // Opened from the home screen's menu or settings, inside their navigation (RawlineMobile's LogcatFragment).
        ScrollView {
            Text(text.isEmpty ? "Журнал пуст" : text)
                .font(.system(.caption2, design: .monospaced))
                .foregroundStyle(palette.text)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding()
                .textSelection(.enabled)
        }
        .background(palette.background.ignoresSafeArea())
        .navigationTitle("Журнал")
        .toolbar(.visible, for: .navigationBar)
        .toolbar {
            Button { reload() } label: { Image(systemName: "arrow.clockwise") }
            Button { sharing = Diagnostics.export().map(ShareTarget.init) } label: { Image(systemName: "stethoscope") }
                .accessibilityLabel("Экспорт диагностики")
        }
        .sheet(item: $sharing) { ShareSheet(url: $0.url) }
        .onAppear(perform: reload)
    }

    @State private var sharing: ShareTarget?

    private func reload() {
        text = (try? String(contentsOf: AppGroup.tunnelLogFile, encoding: .utf8)) ?? ""
    }
}

struct EditorTarget: Identifiable {
    let id = UUID()
    let profile: StoredProfile?
}

/// Edits one profile as its sing-box outbound (or Xray outbound) JSON; also adds one by hand. The
/// result is checked by the core before it is saved.
struct ProfileEditorView: View {
    @EnvironmentObject private var store: ProfileStore
    @Environment(\.dismiss) private var dismiss
    let original: StoredProfile?
    @State private var name = ""
    @State private var text = ""
    @State private var error: String?

    var body: some View {
        NavigationStack {
            Form {
                Section("Название") {
                    TextField("Мой сервер", text: $name)
                    if original == nil {
                        Menu("Шаблон: тип сервера") {
                            ForEach(ProfileFormFields.templates, id: \.0) { template in
                                Button(template.0) { text = ProfileFormFields.pretty(template.1) }
                            }
                        }
                    }
                }
                ProfileFormFields(text: $text)
                Section {
                    TextEditor(text: $text)
                        .font(.system(.footnote, design: .monospaced))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .frame(minHeight: 320)
                } header: {
                    Text("Outbound sing-box или Xray, либо полный конфиг sing-box (JSON)")
                } footer: {
                    if let error {
                        Text(error).foregroundStyle(.red)
                    } else {
                        Text("Поддерживаются все типы ядра: vless, vmess, trojan, shadowsocks, hysteria2, tuic, wireguard, ssh, dnstt, masterdns, masque и другие. Объект с \"protocol\" — outbound Xray. Объект с \"outbounds\" и \"inbounds\"/\"route\" — полный конфиг: он запускается как есть, без портов и файлов, со своим TUN.")
                    }
                }
            }
            .mobileForm()
            .navigationTitle(original == nil ? "Новый профиль" : "Профиль")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Отмена") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) { Button("Сохранить") { save() } }
            }
            .onAppear(perform: load)
        }
    }

    private func load() {
        name = original?.name ?? ""
        var err: NSError?
        text = RliosEditableJSON(original?.json ?? "{}", &err)
    }

    private func save() {
        var err: NSError?
        let json = RliosProfileFromEditor(name.trimmingCharacters(in: .whitespaces), text, &err)
        if let err {
            error = err.localizedDescription
            return
        }
        do {
            try store.saveEdited(profileJSON: json, replacing: original)
            dismiss()
        } catch {
            self.error = error.localizedDescription
        }
    }
}

/// User rule-sets: remote sing-box rule-sets, each sent direct, through the proxy or blocked.
struct RuleSetsView: View {
    @EnvironmentObject private var store: ProfileStore
    @State private var name = ""
    @State private var url = ""
    @State private var action = "direct"

    private static let actions = [("direct", "Напрямую"), ("proxy", "Через прокси"), ("block", "Блокировать")]

    var body: some View {
        Form {
            Section("Списки") {
                if store.settings.ruleSets.isEmpty {
                    Text("Нет списков").foregroundStyle(.secondary)
                }
                ForEach(store.settings.ruleSets) { set in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(set.name.isEmpty ? set.url : set.name)
                        Text(Self.actions.first { $0.0 == set.action }?.1 ?? set.action)
                            .font(.caption).foregroundStyle(.secondary)
                    }
                }
                .onDelete { store.settings.ruleSets.remove(atOffsets: $0) }
                .onMove { store.settings.ruleSets.move(fromOffsets: $0, toOffset: $1) }
            }
            Section("Добавить") {
                TextField("Название", text: $name)
                TextField("https://…/geosite-xxx.srs", text: $url)
                    .textInputAutocapitalization(.never).autocorrectionDisabled().keyboardType(.URL)
                Picker("Действие", selection: $action) {
                    ForEach(Self.actions, id: \.0) { Text($0.1).tag($0.0) }
                }
                Button("Добавить") {
                    store.settings.ruleSets.append(RuleSet(name: name, url: url.trimmingCharacters(in: .whitespaces), action: action))
                    name = ""
                    url = ""
                }
                .disabled(!url.lowercased().hasPrefix("https://"))
            }
        }
        .mobileForm()
        .navigationTitle("Списки правил")
        .toolbar { EditButton() }
    }
}

/// QR codes in a picture (RawlineMobile's import from a photo), read with Core Image.
enum QRCodes {
    static func read(_ data: Data) -> [String] {
        guard let image = CIImage(data: data, options: [.applyOrientationProperty: true]),
              let detector = CIDetector(ofType: CIDetectorTypeQRCode, context: nil, options: [CIDetectorAccuracy: CIDetectorAccuracyHigh])
        else { return [] }
        return detector.features(in: image).compactMap { ($0 as? CIQRCodeFeature)?.messageString }
    }

    /// A QR code of text (a share link), sharp at any size; nil when the text is too long for one.
    static func make(_ text: String) -> UIImage? {
        guard let filter = CIFilter(name: "CIQRCodeGenerator") else { return nil }
        filter.setValue(Data(text.utf8), forKey: "inputMessage")
        filter.setValue("M", forKey: "inputCorrectionLevel")
        guard let output = filter.outputImage?.transformed(by: CGAffineTransform(scaleX: 10, y: 10)),
              let cg = CIContext().createCGImage(output, from: output.extent) else { return nil }
        return UIImage(cgImage: cg)
    }
}

/// A server's link as a QR code to scan on another device (RawlineMobile's QR share).
struct ServerQRView: View {
    let title: String
    let link: String?
    @Environment(\.dismiss) private var dismiss

    init(profile: StoredProfile) { title = profile.name; link = profile.link }
    init(title: String, link: String) { self.title = title; self.link = link }

    var body: some View {
        NavigationStack {
            VStack(spacing: 16) {
                if let link, let image = QRCodes.make(link) {
                    Image(uiImage: image).interpolation(.none).resizable().scaledToFit()
                        .padding().background(Color.white).cornerRadius(12).padding()
                    Text("Ссылка даёт полный доступ к серверу: показывайте код только своим устройствам.")
                        .font(.footnote).foregroundStyle(.secondary).multilineTextAlignment(.center).padding(.horizontal)
                    ShareLink(item: link) { Label("Поделиться ссылкой", systemImage: "square.and.arrow.up") }
                } else {
                    Text("Ссылка слишком длинная для QR-кода или её нет.").foregroundStyle(.secondary)
                }
                Spacer()
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Закрыть") { dismiss() } } }
        }
        .presentationDetents([.medium, .large])
    }
}
