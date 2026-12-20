package rlios

import "sync/atomic"

// probeInterface is the device's physical network (en0, pdp_ip0) as the app last saw it. The app's
// own tests (ping, exit IP, speed) bind to it: with the VPN on, their sockets would otherwise go into
// the tunnel, so every ping carried the running server's round trip on top, and a test of the running
// server's own address looped through itself. RawlineMobile's tests are protected from the VPN the
// same way (VpnService.protect).
var probeInterface atomic.Value

// SetProbeInterface names the physical interface the app's tests use; "" lets the system route.
func SetProbeInterface(name string) { probeInterface.Store(name) }

func currentProbeInterface() string {
	name, _ := probeInterface.Load().(string)
	return name
}

// bindProbeToInterface pins a probe RunConfig's sockets to the physical interface: sing-box through
// route.default_interface, Xray through sockopt.interface (IP_BOUND_IF; loopback bridges are left
// alone by Xray). Server names still go to the system resolver: only the lookup may pass the tunnel,
// the measured connection does not. A fixed UDP resolver (1.1.1.1) instead failed on networks that
// block or rewrite it, and every server given by name then failed its ping.
func bindProbeToInterface(run *RunConfig, iface string) {
	if iface == "" {
		return
	}
	if route, ok := run.Core["route"].(map[string]any); ok {
		route["default_interface"] = iface
	}
	if run.Xray == nil {
		return
	}
	outbounds, _ := run.Xray["outbounds"].([]any)
	for i, item := range outbounds {
		out, ok := item.(map[string]any)
		if !ok {
			continue
		}
		o := copyMap(out)
		stream, _ := o["streamSettings"].(map[string]any)
		stream = copyMap(stream)
		sockopt, _ := stream["sockopt"].(map[string]any)
		sockopt = copyMap(sockopt)
		sockopt["interface"] = iface
		stream["sockopt"] = sockopt
		o["streamSettings"] = stream
		outbounds[i] = o
	}
}
