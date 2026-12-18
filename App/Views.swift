import RawlineCore
import SwiftUI
import UIKit

struct HomeView: View {
    @EnvironmentObject private var store: ProfileStore
    @EnvironmentObject private var vpn: VPNController
    @State private var memory: TunnelMemory?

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
                if let error = vpn.lastError {
                    Text(error).font(.footnote).foregroundStyle(.red).multilineTextAlignment(.center).padding(.horizontal)
                }
                Spacer()
            }
            .navigationTitle("Rawline")
            .task(id: vpn.status) {
                memory = nil
                while vpn.status == .connected, !Task.isCancelled {
                    memory = await vpn.memoryStatus()
                    try? await Task.sleep(nanoseconds: 3_000_000_000)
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

    var body: some View {
        NavigationStack {
            List {
                if !store.db.subscriptions.isEmpty {
                    Section("Подписки") {
                        ForEach(store.db.subscriptions) { sub in
                            HStack {
                                VStack(alignment: .leading) {
                                    Text(sub.name)
                                    if let updated = sub.updated {
                                        Text(updated, style: .relative).font(.caption).foregroundStyle(.secondary)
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
                            ProfileRow(profile: profile, selected: profile.id == store.selected?.id, latency: store.latency[profile.id])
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
                        Button { showingImport = true } label: { Label("Ввести ссылку или подписку", systemImage: "link") }
                    } label: { Image(systemName: "plus") }
                }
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

    var body: some View {
        HStack {
            Image(systemName: selected ? "checkmark.circle.fill" : "circle")
                .foregroundStyle(selected ? Color.accentColor : Color.secondary)
            VStack(alignment: .leading, spacing: 2) {
                Text(profile.name).foregroundStyle(.primary)
                Text(profile.supported ? profile.type.uppercased() : "\(profile.type.uppercased()) · скоро")
                    .font(.caption)
                    .foregroundStyle(profile.supported ? Color.secondary : Color.orange)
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
            }
            .onAppear(perform: reload)
        }
    }

    private func reload() {
        text = (try? String(contentsOf: AppGroup.tunnelLogFile, encoding: .utf8)) ?? ""
    }
}
