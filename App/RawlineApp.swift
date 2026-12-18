import SwiftUI

@main
struct RawlineApp: App {
    @StateObject private var store = ProfileStore()
    @StateObject private var vpn = VPNController()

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
            .environmentObject(vpn)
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
