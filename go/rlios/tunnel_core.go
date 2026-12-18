//go:build rlios_core && darwin

package rlios

import (
	"encoding/json"
	"errors"
	"net"
	"runtime/debug"
	"strings"
	"sync"

	"RawlineCore/mobile"

	"golang.org/x/sys/unix"
)

// TunnelHost is implemented in Swift by PacketTunnelProvider.
type TunnelHost interface {
	// ApplyNetworkSettings must block until setTunnelNetworkSettings completes. settingsJSON is
	// NetworkSettings below.
	ApplyNetworkSettings(settingsJSON string) error
	WriteLog(level int32, message string)
}

type NetworkSettings struct {
	MTU          int32      `json:"mtu"`
	IPv4         []Prefix   `json:"ipv4,omitempty"`
	IPv6         []Prefix   `json:"ipv6,omitempty"`
	IPv4Included []Prefix   `json:"ipv4_included,omitempty"`
	IPv4Excluded []Prefix   `json:"ipv4_excluded,omitempty"`
	IPv6Included []Prefix   `json:"ipv6_included,omitempty"`
	IPv6Excluded []Prefix   `json:"ipv6_excluded,omitempty"`
	DNSServers   []string   `json:"dns_servers,omitempty"`
	HTTPProxy    *HTTPProxy `json:"http_proxy,omitempty"`
}

type Prefix struct {
	Address string `json:"address"`
	Prefix  int32  `json:"prefix"`
	Mask    string `json:"mask,omitempty"`
}

type HTTPProxy struct {
	Server string   `json:"server"`
	Port   int32    `json:"port"`
	Bypass []string `json:"bypass,omitempty"`
	Match  []string `json:"match,omitempty"`
}

// The extension's jetsam limit is ~50 MB; keep the Go heap well below it.
const extensionMemoryLimit = 30 << 20

type Tunnel struct {
	host     TunnelHost
	access   sync.Mutex
	instance *mobile.Instance

	ifaceAccess sync.Mutex
	listener    mobile.InterfaceUpdateListener
	ifaceName   string
	ifaceIndex  int32
	expensive   bool
	constrained bool
	haveIface   bool
}

type logSink struct{ host TunnelHost }

func (s logSink) Write(level int32, message string) { s.host.WriteLog(level, message) }

// NewTunnel prepares the core inside the extension. basePath holds geo assets and rule sets,
// workingPath the cache file, tempPath scratch files; all three live in the app group container.
func NewTunnel(host TunnelHost, basePath, workingPath, tempPath string, debugLog bool) (*Tunnel, error) {
	if host == nil {
		return nil, errors.New("nil host")
	}
	debug.SetMemoryLimit(extensionMemoryLimit)
	debug.SetGCPercent(50)
	if err := mobile.Setup(&mobile.SetupOptions{
		BasePath: basePath, WorkingPath: workingPath, TempPath: tempPath, LogMaxLines: 2048, Debug: debugLog,
	}); err != nil {
		return nil, err
	}
	mobile.SetLogSink(logSink{host})
	return &Tunnel{host: host}, nil
}

// Start runs one sing-box config (from BuildConfigJSON).
func (t *Tunnel) Start(config string) error {
	t.access.Lock()
	defer t.access.Unlock()
	if t.instance != nil {
		return errors.New("already started")
	}
	instance, err := mobile.NewInstance(&platform{t}, &mobile.StartOptions{CoreConfig: config})
	if err != nil {
		return err
	}
	if err := instance.Start(); err != nil {
		_ = instance.Close()
		return err
	}
	t.instance = instance
	return nil
}

func (t *Tunnel) Stop() error {
	t.access.Lock()
	defer t.access.Unlock()
	if t.instance == nil {
		return nil
	}
	err := t.instance.Close()
	t.instance = nil
	return err
}

// Sleep/Wake mirror NEPacketTunnelProvider.sleep/wake.
func (t *Tunnel) Sleep() {
	t.access.Lock()
	defer t.access.Unlock()
	if t.instance != nil {
		t.instance.Pause()
	}
}

func (t *Tunnel) Wake() {
	t.access.Lock()
	defer t.access.Unlock()
	if t.instance != nil {
		t.instance.Wake()
	}
}

// UpdateDefaultInterface is fed by NWPathMonitor in the extension.
func (t *Tunnel) UpdateDefaultInterface(name string, index int32, expensive, constrained bool) {
	t.ifaceAccess.Lock()
	t.ifaceName, t.ifaceIndex, t.expensive, t.constrained, t.haveIface = name, index, expensive, constrained, true
	listener := t.listener
	t.ifaceAccess.Unlock()
	if listener != nil {
		listener.UpdateDefaultInterface(name, index, expensive, constrained)
	}
	t.access.Lock()
	instance := t.instance
	t.access.Unlock()
	if instance != nil {
		instance.ResetNetwork()
	}
}

// CheckConfig validates a config without starting it (used by the app before saving).
func CheckConfig(config string) error { return mobile.CheckConfig(config) }

func CoreVersion() string { return "sing-box " + mobile.Version() + ", Xray " + mobile.XrayVersion() }

func GoVersion() string { return mobile.GoVersion() }

// platform implements mobile.PlatformInterface for iOS.
type platform struct{ t *Tunnel }

var _ mobile.PlatformInterface = (*platform)(nil)

func (p *platform) LocalDNSTransport() mobile.LocalDNSTransport { return nil }

// Sockets of a packet tunnel provider never route into its own tunnel, so there is nothing to bind;
// answering true keeps sing-box from binding sockets to the physical interface itself.
func (p *platform) UsePlatformAutoDetectInterfaceControl() bool { return true }

func (p *platform) AutoDetectInterfaceControl(fd int32) error { return nil }

func (p *platform) OpenTun(options mobile.TunOptions) (int32, error) {
	settings := NetworkSettings{MTU: options.GetMTU()}
	settings.IPv4 = prefixes(options.GetInet4Address())
	settings.IPv6 = prefixes(options.GetInet6Address())
	if options.GetAutoRoute() {
		settings.IPv4Included = prefixes(options.GetInet4RouteAddress())
		settings.IPv6Included = prefixes(options.GetInet6RouteAddress())
		if len(settings.IPv4Included) == 0 && len(settings.IPv4) > 0 {
			settings.IPv4Included = []Prefix{{Address: "0.0.0.0", Prefix: 0, Mask: "0.0.0.0"}}
		}
		if len(settings.IPv6Included) == 0 && len(settings.IPv6) > 0 {
			settings.IPv6Included = []Prefix{{Address: "::", Prefix: 0}}
		}
		settings.IPv4Excluded = prefixes(options.GetInet4RouteExcludeAddress())
		settings.IPv6Excluded = prefixes(options.GetInet6RouteExcludeAddress())
	}
	if servers, err := options.GetDNSServerAddress(); err == nil && servers != nil {
		for servers.HasNext() {
			settings.DNSServers = append(settings.DNSServers, servers.Next())
		}
	}
	if options.IsHTTPProxyEnabled() {
		settings.HTTPProxy = &HTTPProxy{
			Server: options.GetHTTPProxyServer(), Port: options.GetHTTPProxyServerPort(),
			Bypass: strings_(options.GetHTTPProxyBypassDomain()), Match: strings_(options.GetHTTPProxyMatchDomain()),
		}
	}
	b, err := json.Marshal(settings)
	if err != nil {
		return -1, err
	}
	if err := p.t.host.ApplyNetworkSettings(string(b)); err != nil {
		return -1, err
	}
	fd := TunnelFileDescriptor()
	if fd < 0 {
		return -1, errors.New("utun file descriptor not found")
	}
	return fd, nil
}

// TunnelFileDescriptor finds the utun socket NEPacketTunnelProvider opened, as sing-box's libbox
// does: the control socket whose UTUN_OPT_IFNAME is utunN. No private API involved.
func TunnelFileDescriptor() int32 {
	const (
		sysprotoControl = 2 // SYSPROTO_CONTROL
		utunOptIfname   = 2 // UTUN_OPT_IFNAME
	)
	for fd := 0; fd < 1024; fd++ {
		name, err := unix.GetsockoptString(fd, sysprotoControl, utunOptIfname)
		if err == nil && strings.HasPrefix(name, "utun") {
			return int32(fd)
		}
	}
	return -1
}

func (p *platform) UseProcFS() bool { return false }

func (p *platform) FindConnectionOwner(int32, string, int32, string, int32) (*mobile.ConnectionOwner, error) {
	return nil, errors.New("not supported on iOS")
}

func (p *platform) PackageNamesByUid(int32) (mobile.StringIterator, error) {
	return nil, errors.New("not supported on iOS")
}

func (p *platform) StartDefaultInterfaceMonitor(listener mobile.InterfaceUpdateListener) error {
	t := p.t
	t.ifaceAccess.Lock()
	t.listener = listener
	have, name, index, expensive, constrained := t.haveIface, t.ifaceName, t.ifaceIndex, t.expensive, t.constrained
	t.ifaceAccess.Unlock()
	if !have {
		// NWPathMonitor has not reported yet: take the first up, non-loopback, non-utun interface.
		if ifaces, err := net.Interfaces(); err == nil {
			for _, iface := range ifaces {
				if iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagLoopback == 0 && !strings.HasPrefix(iface.Name, "utun") &&
					(strings.HasPrefix(iface.Name, "en") || strings.HasPrefix(iface.Name, "pdp_ip")) {
					name, index, have = iface.Name, int32(iface.Index), true
					break
				}
			}
		}
	}
	if have {
		listener.UpdateDefaultInterface(name, index, expensive, constrained)
	}
	return nil
}

func (p *platform) CloseDefaultInterfaceMonitor(listener mobile.InterfaceUpdateListener) error {
	t := p.t
	t.ifaceAccess.Lock()
	if t.listener == listener {
		t.listener = nil
	}
	t.ifaceAccess.Unlock()
	return nil
}

func (p *platform) GetInterfaces() (mobile.NetworkInterfaceIterator, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []*mobile.NetworkInterface
	for _, iface := range ifaces {
		addrs, _ := iface.Addrs()
		var addresses []string
		for _, a := range addrs {
			addresses = append(addresses, a.String())
		}
		typ := mobile.InterfaceTypeOther
		switch {
		case strings.HasPrefix(iface.Name, "en"):
			typ = mobile.InterfaceTypeWIFI
		case strings.HasPrefix(iface.Name, "pdp_ip"):
			typ = mobile.InterfaceTypeCellular
		}
		out = append(out, &mobile.NetworkInterface{
			Index: int32(iface.Index), MTU: int32(iface.MTU), Name: iface.Name,
			Addresses: &stringIterator{values: addresses}, Flags: int32(iface.Flags), Type: typ,
			DNSServer: &stringIterator{}, Gateway: &stringIterator{},
		})
	}
	return &interfaceIterator{values: out}, nil
}

// SSID needs the Access WiFi Information entitlement plus location permission; wifi_ssid rules are
// a later stage.
func (p *platform) ReadWIFIState() *mobile.WIFIState { return mobile.NewWIFIState("", "") }

func (p *platform) ClearDNSCache() {}

func (p *platform) SendNotification(n *mobile.Notification) error {
	p.t.host.WriteLog(mobile.LogLevelInfo, "notification: "+n.Title+": "+n.Body)
	return nil
}

func (p *platform) CancelNotification(string, int32) error { return nil }

func prefixes(it mobile.RoutePrefixIterator) []Prefix {
	var out []Prefix
	if it == nil {
		return out
	}
	for it.HasNext() {
		p := it.Next()
		out = append(out, Prefix{Address: p.Address(), Prefix: p.Prefix(), Mask: p.Mask()})
	}
	return out
}

func strings_(it mobile.StringIterator) []string {
	var out []string
	if it == nil {
		return out
	}
	for it.HasNext() {
		out = append(out, it.Next())
	}
	return out
}

type stringIterator struct {
	values []string
	i      int
}

func (s *stringIterator) Len() int32    { return int32(len(s.values)) }
func (s *stringIterator) HasNext() bool { return s.i < len(s.values) }
func (s *stringIterator) Next() string {
	if s.i >= len(s.values) {
		return ""
	}
	s.i++
	return s.values[s.i-1]
}

type interfaceIterator struct {
	values []*mobile.NetworkInterface
	i      int
}

func (s *interfaceIterator) HasNext() bool { return s.i < len(s.values) }
func (s *interfaceIterator) Next() *mobile.NetworkInterface {
	if s.i >= len(s.values) {
		return nil
	}
	s.i++
	return s.values[s.i-1]
}
