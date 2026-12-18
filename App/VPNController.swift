import Foundation
import NetworkExtension
import RawlineCore

/// Owns the NETunnelProviderManager of the packet tunnel extension.
@MainActor
final class VPNController: ObservableObject {
    @Published private(set) var status: NEVPNStatus = .invalid
    @Published var lastError: String?
    private var manager: NETunnelProviderManager?
    private var observer: NSObjectProtocol?

    init() {
        Task { await load() }
    }

    func load() async {
        do {
            let managers = try await NETunnelProviderManager.loadAllFromPreferences()
            manager = managers.first
            observe()
            status = manager?.connection.status ?? .invalid
        } catch {
            lastError = error.localizedDescription
        }
    }

    private func observe() {
        if let observer { NotificationCenter.default.removeObserver(observer) }
        guard let connection = manager?.connection else { return }
        observer = NotificationCenter.default.addObserver(forName: .NEVPNStatusDidChange, object: connection, queue: .main) { [weak self] _ in
            Task { @MainActor in self?.status = connection.status }
        }
    }

    private func prepareManager() async throws -> NETunnelProviderManager {
        let manager = self.manager ?? NETunnelProviderManager()
        let proto = (manager.protocolConfiguration as? NETunnelProviderProtocol) ?? NETunnelProviderProtocol()
        proto.providerBundleIdentifier = AppGroup.tunnelBundleIdentifier
        proto.serverAddress = "Rawline"
        manager.protocolConfiguration = proto
        manager.localizedDescription = "Rawline"
        manager.isEnabled = true
        try await manager.saveToPreferences()
        try await manager.loadFromPreferences()
        self.manager = manager
        observe()
        return manager
    }

    /// Builds and checks the config in the app (where memory is not tight), then starts the extension.
    func connect(profile: StoredProfile, settings: VPNSettings) async {
        lastError = nil
        do {
            var error: NSError?
            let config = RliosBuildConfigJSON(profile.json, settings.json, &error)
            if let error { throw error }
            if !RliosCheckConfig(config, &error), let error { throw error }
            try config.write(to: AppGroup.activeConfigFile, atomically: true, encoding: .utf8)
            let manager = try await prepareManager()
            try manager.connection.startVPNTunnel()
        } catch {
            lastError = error.localizedDescription
        }
    }

    func disconnect() {
        manager?.connection.stopVPNTunnel()
    }

    var isActive: Bool {
        [.connected, .connecting, .reasserting].contains(status)
    }
}

extension NEVPNStatus {
    var title: String {
        switch self {
        case .connected: return String(localized: "Подключено")
        case .connecting: return String(localized: "Подключение…")
        case .disconnecting: return String(localized: "Отключение…")
        case .reasserting: return String(localized: "Переподключение…")
        case .disconnected: return String(localized: "Отключено")
        case .invalid: return String(localized: "Не настроено")
        @unknown default: return "?"
        }
    }
}
