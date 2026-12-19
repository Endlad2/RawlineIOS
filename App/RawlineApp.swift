import RawlineCore
import SwiftUI
import UserNotifications

@main
struct RawlineApp: App {
    @StateObject private var store = ProfileStore()
    @StateObject private var vpn = VPNController()
    @Environment(\.scenePhase) private var scenePhase

    init() {
        // Device state of native transports (AIVPN's device key) is shared with the extension.
        RliosSetDataDir(AppGroup.basePath.path)
        SubscriptionRefresh.register()
    }

    var body: some Scene {
        WindowGroup {
            TabView {
                HomeView()
                    .tabItem { Label("Главная", systemImage: "power.circle") }
                ProfilesView()
                    .tabItem { Label("Серверы", systemImage: "list.bullet") }
                SettingsView()
                    .tabItem { Label("Настройки", systemImage: "gearshape") }
                LogView()
                    .tabItem { Label("Журнал", systemImage: "doc.plaintext") }
            }
            .environmentObject(store)
            .task {
                // The tunnel tells about a captcha it waits for with a local notification.
                _ = try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound])
            }
            .environmentObject(vpn)
            .onChange(of: scenePhase) { phase in
                if phase == .active { Task { await store.autoUpdateSubscriptions() } }
                if phase == .background, !store.db.subscriptions.isEmpty { SubscriptionRefresh.schedule() }
            }
            .onOpenURL { url in
                // rawline://import?url=<subscription> or a share link opened with the app.
                Task { await store.importText(ImportLink.payload(from: url)) }
            }
        }
    }
}

enum ImportLink {
    static func payload(from url: URL) -> String {
        if url.scheme == "rawline",
           let item = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first(where: { $0.name == "url" }),
           let value = item.value {
            return value
        }
        return url.absoluteString
    }
}
