import Foundation
import Network
import RawlineCore

/// Keeps the core told which physical network (Wi-Fi en0, cellular pdp_ip0) the app's own tests use.
/// With the VPN on, a ping from the app would otherwise travel through the tunnel: every result
/// carried the running server's round trip, and the running server's own address looped through
/// itself and failed (go/rlios/probe_iface.go binds the test sockets to this interface).
enum ProbeNetwork {
    private static let monitor = NWPathMonitor()

    static func start() {
        monitor.pathUpdateHandler = { path in
            let iface = path.status == .satisfied
                ? path.availableInterfaces.first { $0.type == .wifi || $0.type == .cellular || $0.type == .wiredEthernet }
                : nil
            RliosSetProbeInterface(iface?.name ?? "")
        }
        monitor.start(queue: DispatchQueue(label: "rawline.probe-network"))
    }
}
