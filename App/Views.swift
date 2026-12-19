import RawlineCore
import SwiftUI
import CoreImage
import PhotosUI
import UIKit
import UniformTypeIdentifiers

struct HomeView: View {
    @EnvironmentObject private var store: ProfileStore
    @EnvironmentObject private var vpn: VPNController
    @State private var memory: TunnelMemory?
    @State private var transports: [TransportState] = []
    @State private var captcha: CaptchaRequest?
    @State private var openConnect: OpenConnectChallenge?
    @State private var dismissedOpenConnect = ""

    var body: some View {
        NavigationStack {
            VStack(spacing: 28) {
                Spacer()
                Button(action: toggle) {
                    ZStack {
                        Circle()
                            .fill(vpn.isActive ? Color.green.opacity(0.85) : Color.secondary.opacity(0.25))
                            .frame(width: 180, height: 180)
                        Image(systemName: "power")
                            .font(.system(size: 64, weight: .semibold))
                            .foregroundStyle(.white)
                    }
                }
                .buttonStyle(.plain)
                .disabled(store.selected == nil || store.selected?.supported == false)
                Text(vpn.status.title).font(.title3.weight(.medium))
                if let profile = store.selected {
                    VStack(spacing: 4) {
                        Text(profile.name).font(.headline)
                        Text(profile.type.uppercased()).font(.caption).foregroundStyle(.secondary)
                        if !profile.supported, let note = profile.note {
                            Text(note).font(.caption).foregroundStyle(.orange)
                        }
                    }
                } else {
                    Text("Добавьте сервер на вкладке «Серверы»").foregroundStyle(.secondary)
                }
                if let memory {
                    Text(memory.text).font(.caption.monospacedDigit()).foregroundStyle(.secondary)
                }
                ForEach(transports, id: \.self) { state in
                    Text(state.text).font(.caption.monospacedDigit())
                        .foregroundStyle(state.error.isEmpty ? Color.secondary : Color.red)
                }
                if let error = vpn.lastError {
                    Text(error).font(.footnote).foregroundStyle(.red).multilineTextAlignment(.center).padding(.horizontal)
                }
                Spacer()
            }
            .navigationTitle("Rawline")
            .task(id: vpn.status) {
                memory = nil
                transports = []
                while vpn.isActive, !Task.isCancelled {
                    if vpn.status == .connected {
                        memory = await vpn.memoryStatus()
                        transports = await vpn.transportStatus()
                    }
                    if captcha == nil, let request = await vpn.pendingCaptcha() {
                        captcha = request
                    }
                    if openConnect == nil, let challenge = await vpn.pendingOpenConnectAuth(),
                       challenge.challenge.id != dismissedOpenConnect {
                        openConnect = challenge
                    }
                    try? await Task.sleep(nanoseconds: 2_000_000_000)
                }
            }
            .sheet(item: $openConnect) { challenge in
                OpenConnectAuthView(challenge: challenge) { values, cancel in
                    dismissedOpenConnect = challenge.challenge.id
                    openConnect = nil
                    Task {
                        if let error = await vpn.replyOpenConnectAuth(challenge, values: values, cancel: cancel) {
                            vpn.lastError = error
                        }
                    }
                }
            }
            .sheet(item: $captcha) { request in
                CaptchaView(request: request) { result in
                    captcha = nil
                    Task { await vpn.submitCaptcha(result) }
                }
            }
        }
    }

    private func toggle() {
        if vpn.isActive {
            vpn.disconnect()
        } else if let profile = store.selected {
            Task { await vpn.connect(profile: profile, settings: store.settings) }
        }
    }
}

struct ProfilesView: View {
    @EnvironmentObject private var store: ProfileStore
    @State private var showingImport = false
    @State private var importText = ""
    @State private var editing: EditorTarget?
    @State private var testingServer: StoredProfile?
    @State private var checkingHashes: StoredProfile?
    @State private var sharingQR: StoredProfile?
    @State private var choosingWarp = false
    @State private var buildingGroup = false
    @State private var scanning = false
    @State private var qrPhoto: PhotosPickerItem?
    @State private var pickingQRPhoto = false
    @State private var importingFile = false
    @State private var sharing: ShareTarget?

    var body: some View {
        NavigationStack {
            List {
                if !store.db.subscriptions.isEmpty {
                    Section("Подписки") {
                        ForEach(store.db.subscriptions) { sub in
                            HStack {
                                NavigationLink { SubscriptionView(sub: sub) } label: {
                                    VStack(alignment: .leading) {
                                        Text(sub.name)
                                        if let error = sub.lastError {
                                            Text(error).font(.caption).foregroundStyle(.red).lineLimit(1)
                                        } else if let updated = sub.updated {
                                            Text(updated, style: .relative).font(.caption).foregroundStyle(.secondary)
                                        }
                                        if let info = sub.info, info.hasQuota == true, let total = info.total, total > 0 {
                                            Text("\(SubscriptionView.size((info.upload ?? 0) + (info.download ?? 0))) / \(SubscriptionView.size(total))")
                                                .font(.caption2).foregroundStyle(.secondary)
                                        }
                                    }
                                }
                                Spacer()
                                Button {
                                    Task { await store.update(sub) }
                                } label: { Image(systemName: "arrow.clockwise") }
                                    .buttonStyle(.borderless)
                            }
                            .swipeActions { Button("Удалить", role: .destructive) { store.removeSubscription(sub) } }
                        }
                    }
                }
                Section("Серверы") {
                    let list = store.db.profiles
                    ForEach(list) { profile in
                        Button { store.select(profile) } label: {
                            ProfileRow(profile: profile, selected: profile.id == store.selected?.id, latency: store.latency[profile.id],
                                       exitInfo: store.exitInfo[profile.id])
                        }
                        .swipeActions(edge: .leading) {
                            if !profile.isGroup {
                                Button("Изменить") { editing = EditorTarget(profile: profile) }.tint(.blue)
                            }
                        }
                        .contextMenu {
                            Button { editing = EditorTarget(profile: profile) } label: { Label("Изменить", systemImage: "pencil") }
                                .disabled(profile.isGroup)
                            Button { store.ipTest(profile) } label: { Label("Узнать IP и страну", systemImage: "globe") }
                                .disabled(!profile.supported)
                            Button { testingServer = profile } label: { Label("Скорость и сервисы", systemImage: "speedometer") }
                                .disabled(!profile.supported)
                            if ["qwdtt", "wdttplus", "csqtt"].contains(profile.type), !RliosProfileHashes(profile.json).isEmpty {
                                Button { checkingHashes = profile } label: { Label("Проверить хеши", systemImage: "checkmark.shield") }
                            }
                            if let link = profile.link {
                                Button { UIPasteboard.general.string = link } label: { Label("Копировать ссылку", systemImage: "doc.on.doc") }
                                Button { sharingQR = profile } label: { Label("QR-код", systemImage: "qrcode") }
                            }
                            if VKAccountChoice.teamsTypes.contains(profile.type) {
                                Menu {
                                    Button("Как в профиле (аккаунт или хеши)") { VKAccountChoice.set(nil, for: profile) }
                                    Button("VK Teams — гостевые звонки") { VKAccountChoice.set(0, for: profile) }
                                    if profile.json.contains("\"account\":\"vk\"") {
                                        ForEach(VKAccountStore.linked, id: \.slot) { store in
                                            Button(store.title) { VKAccountChoice.set(store.slot, for: profile) }
                                        }
                                    }
                                } label: { Label("Звонки VK", systemImage: "person.crop.circle") }
                            }
                            if profile.json.contains("\"account\":\"max\""), MAXAccountStore.shared.linkedSlots.count > 1 {
                                Menu {
                                    Button("Первый привязанный") { MAXAccountChoice.set(nil, for: profile) }
                                    ForEach(MAXAccountStore.shared.linkedSlots, id: \.self) { slot in
                                        Button("MAX \(slot): группа \(MAXAccountStore.shared.bindings[slot]?.group ?? "")") {
                                            MAXAccountChoice.set(slot, for: profile)
                                        }
                                    }
                                } label: { Label("Аккаунт MAX", systemImage: "person.2.circle") }
                            }
                        }
                    }
                    .onDelete { store.delete(at: $0, in: list) }
                }
            }
            .navigationTitle("Серверы")
            .refreshable { await store.updateAll() }
            .toolbar {
                ToolbarItem(placement: .navigationBarLeading) {
                    if store.testing {
                        Button { store.stopTests() } label: { ProgressView() }
                    } else {
                        Button { store.testAll() } label: { Label("Пинг", systemImage: "speedometer") }
                            .disabled(store.db.profiles.isEmpty)
                    }
                }
                ToolbarItem(placement: .primaryAction) {
                    Menu {
                        Button {
                            if let text = UIPasteboard.general.string { Task { await store.importText(text) } }
                        } label: { Label("Из буфера обмена", systemImage: "doc.on.clipboard") }
                        Button { scanning = true } label: { Label("Сканировать QR", systemImage: "qrcode.viewfinder") }
                        Button { pickingQRPhoto = true } label: { Label("QR с фото", systemImage: "photo") }
                        Button { importingFile = true } label: { Label("Из файла (.ovpn, .yaml, .json, .txt)", systemImage: "doc") }
                        Button { showingImport = true } label: { Label("Ввести ссылку или подписку", systemImage: "link") }
                        Button { editing = EditorTarget(profile: nil) } label: { Label("Вручную (JSON)", systemImage: "curlybraces") }
                        Button { choosingWarp = true } label: { Label("Cloudflare WARP", systemImage: "cloud") }
                            .disabled(store.registeringWarp)
                        Button { buildingGroup = true } label: { Label("Цепочка или автовыбор", systemImage: "point.3.connected.trianglepath.dotted") }
                            .disabled(store.db.profiles.isEmpty)
                        Divider()
                        Button { sharing = store.exportBackup().map(ShareTarget.init) } label: { Label("Сохранить резервную копию", systemImage: "square.and.arrow.up") }
                        Button { sharing = store.exportRwlBackup().map(ShareTarget.init) } label: { Label("Резервная копия для Android и компьютера (.rwlbackup)", systemImage: "square.and.arrow.up.on.square") }
                        Button { importingFile = true } label: { Label("Восстановить (.json, .rwlbackup)", systemImage: "clock.arrow.circlepath") }
                    } label: { Image(systemName: "plus") }
                }
            }
            .confirmationDialog("Новое устройство WARP", isPresented: $choosingWarp, titleVisibility: .visible) {
                Button("WireGuard") { Task { await store.addWarp(mode: "wireguard") } }
                Button("AmneziaWG") { Task { await store.addWarp(mode: "amnezia") } }
                Button("MASQUE (HTTP/3)") { Task { await store.addWarp(mode: "masque") } }
                Button("Отмена", role: .cancel) {}
            } message: {
                Text("Регистрирует бесплатное устройство в Cloudflare WARP и добавляет его как сервер. Чтобы пустить трафик через WARP после другого сервера, соберите цепочку «сервер → WARP».")
            }
            .sheet(isPresented: $buildingGroup) { GroupBuilderView() }
            .sheet(item: $sharing) { target in ShareSheet(url: target.url) }
            .photosPicker(isPresented: $pickingQRPhoto, selection: $qrPhoto, matching: .images)
            .onChange(of: qrPhoto) { item in
                guard let item else { return }
                qrPhoto = nil
                Task {
                    let data = try? await item.loadTransferable(type: Data.self)
                    let codes = data.map(QRCodes.read) ?? []
                    if codes.isEmpty {
                        store.message = String(localized: "На фото не найден QR-код")
                    } else {
                        await store.importText(codes.joined(separator: "\n"))
                    }
                }
            }
            .sheet(isPresented: $scanning) {
                QRScannerView { code in Task { await store.importText(code) } }
            }
            .fileImporter(isPresented: $importingFile, allowedContentTypes: [.data, .text, .json, .yaml], allowsMultipleSelection: false) { result in
                guard case .success(let urls) = result, let url = urls.first else { return }
                let scoped = url.startAccessingSecurityScopedResource()
                defer { if scoped { url.stopAccessingSecurityScopedResource() } }
                if store.restoreIfBackup(url) { return }
                if let data = try? Data(contentsOf: url), data.count < 4 << 20 {
                    let text = String(decoding: data, as: UTF8.self)
                    Task { await store.importText(text) }
                } else {
                    store.message = "Не удалось прочитать файл"
                }
            }
            .sheet(item: $checkingHashes) { HashCheckView(profile: $0) }
            .sheet(item: $sharingQR) { ServerQRView(profile: $0) }
            .sheet(item: $testingServer) { profile in
                ServerTestsView(profile: profile).environmentObject(store)
            }
            .sheet(item: $editing) { target in
                ProfileEditorView(original: target.profile)
            }
            .alert("Ссылка или подписка", isPresented: $showingImport) {
                TextField("vless://… или https://…", text: $importText)
                Button("Добавить") {
                    let text = importText
                    importText = ""
                    Task { await store.importText(text) }
                }
                Button("Отмена", role: .cancel) {}
            }
            .overlay(alignment: .bottom) {
                if let message = store.message {
                    Text(message)
                        .font(.footnote)
                        .padding(10)
                        .background(.thinMaterial, in: Capsule())
                        .padding(.bottom, 12)
                        .onTapGesture { store.message = nil }
                }
            }
        }
    }
}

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

struct SettingsView: View {
    @EnvironmentObject private var store: ProfileStore

    var body: some View {
        NavigationStack {
            Form {
                Section("DNS") {
                    TextField("Удалённый DNS", text: $store.settings.remoteDNS)
                        .textInputAutocapitalization(.never).autocorrectionDisabled()
                    TextField("Прямой DNS", text: $store.settings.directDNS)
                        .textInputAutocapitalization(.never).autocorrectionDisabled()
                }
                Section {
                    Toggle("Российские сайты напрямую", isOn: $store.settings.directRU)
                    NavigationLink {
                        RuleSetsView()
                    } label: {
                        LabeledContent("Списки правил", value: "\(store.settings.ruleSets.count)")
                    }
                } header: {
                    Text("Маршрутизация")
                } footer: {
                    Text("Домены .ru/.su/.рф и российские IP идут мимо прокси. Списки правил (sing-box .srs/.json по https) скачиваются напрямую раз в неделю; большие списки занимают память туннеля.")
                }
                Section("Аккаунты") {
                    NavigationLink {
                        VKAccountsView()
                    } label: {
                        LabeledContent("Аккаунты VK", value: VKAccountStore.linked.isEmpty ? "не привязаны" : "\(VKAccountStore.linked.count)")
                    }
                    NavigationLink {
                        MAXAccountView()
                    } label: {
                        LabeledContent("Аккаунты MAX", value: MAXAccountStore.shared.linkedSlots.isEmpty ? "не привязаны" : "\(MAXAccountStore.shared.linkedSlots.count)")
                    }
                }
                Section {
                    Toggle("Отправлять HWID устройства", isOn: $store.settings.subscriptionHWID)
                } header: { Text("Подписки") } footer: {
                    Text("Некоторые провайдеры ограничивают число устройств и требуют заголовки x-hwid, x-device-os, x-ver-os, x-device-model. HWID — идентификатор приложения на этом iPhone.")
                }
                Section("Резервные копии") {
                    NavigationLink("WebDAV") { WebDAVView() }
                }
                Section("Серверы") {
                    NavigationLink("Мои серверы (установка по SSH)") { DeployListView() }
                }
                Section {
                    NavigationLink("Скорость и соединения") { StatsView() }
                    Toggle("Статистика туннеля", isOn: $store.settings.stats)
                    Toggle("Дашборд sing-box", isOn: $store.settings.dashboard)
                        .disabled(!Dashboard.bundled)
                } header: { Text("Статистика") } footer: {
                    Text("Статистика и дашборд работают только на этом устройстве (127.0.0.1) под секретным ключом; дашборд занимает часть памяти туннеля. Изменения применяются при следующем подключении.")
                }
                Section("Туннель") {
                    Toggle("IPv6", isOn: $store.settings.ipv6)
                    Toggle("Локальная сеть напрямую", isOn: $store.settings.bypassLAN)
                    Toggle("Sniffing", isOn: $store.settings.sniff)
                    Picker("MTU", selection: $store.settings.mtu) {
                        Text("Авто (4064)").tag(0)
                        ForEach([1280, 1400, 1500, 4064, 9000], id: \.self) { Text("\($0)").tag($0) }
                    }
                }
                Section("Журнал") {
                    Picker("Уровень", selection: $store.settings.logLevel) {
                        ForEach(["error", "warn", "info", "debug", "trace"], id: \.self) { Text($0).tag($0) }
                    }
                }
                Section("О программе") {
                    LabeledContent("Ядро", value: RliosCoreVersion())
                    LabeledContent("Go", value: RliosGoVersion())
                    LabeledContent("Нативные транспорты", value: RliosLinkedCarriers().isEmpty ? "—" : RliosLinkedCarriers())
                }
            }
            .navigationTitle("Настройки")
            .onChange(of: store.settings) { _ in store.saveSettings() }
        }
    }
}

struct LogView: View {
    @State private var text = ""

    var body: some View {
        NavigationStack {
            ScrollView {
                Text(text.isEmpty ? "Журнал пуст" : text)
                    .font(.system(.caption2, design: .monospaced))
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding()
                    .textSelection(.enabled)
            }
            .navigationTitle("Журнал")
            .toolbar {
                Button { reload() } label: { Image(systemName: "arrow.clockwise") }
                Button { sharing = Diagnostics.export().map(ShareTarget.init) } label: { Image(systemName: "stethoscope") }
                    .accessibilityLabel("Экспорт диагностики")
            }
            .sheet(item: $sharing) { ShareSheet(url: $0.url) }
            .onAppear(perform: reload)
        }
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
    let profile: StoredProfile
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            VStack(spacing: 16) {
                if let link = profile.link, let image = QRCodes.make(link) {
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
            .navigationTitle(profile.name)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Закрыть") { dismiss() } } }
        }
    }
}
