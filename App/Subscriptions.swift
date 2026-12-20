import BackgroundTasks
import RawlineCore
import SwiftUI

/// One subscription: what the provider says (quota, expiry, announce, links), its filters, routing and updates
/// (RawlineMobile's group settings and subscription info).
struct SubscriptionView: View {
    @EnvironmentObject private var store: ProfileStore
    @State var sub: Subscription
    @State private var filterError: String?

    private var servers: Int { store.db.profiles.filter { $0.group == sub.id.uuidString }.count }

    var body: some View {
        Form {
            Section {
                TextField("Название", text: $sub.name)
                if sub.hidden == true {
                    LabeledContent("Адрес", value: "скрыт провайдером")
                } else {
                    Text(sub.url).font(.caption).textSelection(.enabled).lineLimit(3)
                }
                LabeledContent("Серверов", value: "\(servers)")
                if let updated = sub.updated {
                    LabeledContent("Обновлена") { Text(updated, style: .relative) }
                }
                if let error = sub.lastError { Text(error).font(.footnote).foregroundStyle(.red) }
                Button("Обновить сейчас") { Task { await store.update(sub); reload() } }
            }
            if let info = sub.info {
                Section("От провайдера") {
                    if let title = info.title, !title.isEmpty { LabeledContent("Профиль", value: title) }
                    if info.hasQuota == true {
                        let used = (info.upload ?? 0) + (info.download ?? 0)
                        if let total = info.total, total > 0 {
                            ProgressView(value: Double(min(used, total)), total: Double(total))
                            LabeledContent("Трафик", value: "\(Self.size(used)) из \(Self.size(total))")
                        } else {
                            LabeledContent("Трафик", value: Self.size(used))
                        }
                    }
                    if let expire = info.expire, expire > 0 {
                        LabeledContent("Действует до", value: Date(timeIntervalSince1970: TimeInterval(expire)).formatted(date: .abbreviated, time: .omitted))
                    }
                    if let hours = info.intervalHours { LabeledContent("Обновлять каждые", value: "\(hours) ч") }
                    if let announce = info.announce, !announce.isEmpty { Text(announce).font(.callout) }
                    if let web = info.webURL, let url = URL(string: web) { Link("Сайт провайдера", destination: url) }
                    if let support = info.supportURL, let url = URL(string: support) { Link("Поддержка", destination: url) }
                }
            }
            Section {
                TextField("Оставлять серверы (регулярное выражение)", text: Binding(get: { sub.include ?? "" }, set: { sub.include = $0 }))
                    .textInputAutocapitalization(.never).autocorrectionDisabled()
                TextField("Убирать серверы (регулярное выражение)", text: Binding(get: { sub.exclude ?? "" }, set: { sub.exclude = $0 }))
                    .textInputAutocapitalization(.never).autocorrectionDisabled()
                if let filterError { Text(filterError).font(.footnote).foregroundStyle(.red) }
            } header: { Text("Фильтр по имени") } footer: {
                Text("Без учёта регистра, например «germany|нидерланды». Применяется при следующем обновлении.")
            }
            Section {
                Toggle("Обновлять автоматически", isOn: Binding(get: { sub.autoUpdate != false }, set: { sub.autoUpdate = $0 }))
                if sub.route != nil {
                    Toggle("Маршрутизация провайдера", isOn: Binding(get: { sub.useRoute != false }, set: { sub.useRoute = $0 }))
                }
            } footer: {
                if sub.route != nil {
                    Text("Провайдер прислал правила: какие сайты идут напрямую, через прокси или блокируются. Они действуют для серверов этой подписки.")
                }
            }
        }
        .mobileForm()
        .navigationTitle(sub.name)
        .onDisappear(perform: save)
    }

    private func reload() {
        if let fresh = store.db.subscriptions.first(where: { $0.id == sub.id }) { sub = fresh }
    }

    private func save() {
        var error: NSError?
        _ = RliosFilterProfiles("[]", sub.include ?? "", sub.exclude ?? "", &error)
        filterError = error?.localizedDescription
        if error != nil {
            sub.include = nil
            sub.exclude = nil
        }
        store.updateSubscription(sub)
    }

    static func size(_ bytes: Int64) -> String { ByteCountFormatter.string(fromByteCount: bytes, countStyle: .binary) }
}

/// Subscriptions refresh in the background too (RawlineMobile's SubscriptionScheduler), when iOS grants time.
enum SubscriptionRefresh {
    static let identifier = "app.rawline.ios.subscriptions"

    static func register() {
        BGTaskScheduler.shared.register(forTaskWithIdentifier: identifier, using: nil) { task in
            schedule()
            let work = Task { @MainActor in
                // The store the UI uses: a second one would overwrite its changes in profiles.json.
                let store = ProfileStore.shared
                store.reloadIfUnread()
                if !ProfileDatabase.unreadable { await store.autoUpdateSubscriptions() }
                task.setTaskCompleted(success: true)
            }
            task.expirationHandler = { work.cancel() }
        }
    }

    static func schedule() {
        let request = BGAppRefreshTaskRequest(identifier: identifier)
        request.earliestBeginDate = Date(timeIntervalSinceNow: 3 * 3600)
        try? BGTaskScheduler.shared.submit(request)
    }
}
