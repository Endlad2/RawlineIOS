package rlios

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Settings are the app's VPN settings (Settings screen), stored as JSON in the app group.
type Settings struct {
	LogLevel    string `json:"log_level,omitempty"`
	RemoteDNS   string `json:"remote_dns,omitempty"`
	DirectDNS   string `json:"direct_dns,omitempty"`
	MTU         int    `json:"mtu,omitempty"`
	IPv6        bool   `json:"ipv6"`
	BypassLAN   bool   `json:"bypass_lan"`
	Sniff       bool   `json:"sniff"`
	StrictRoute bool   `json:"strict_route,omitempty"`
	// Extra direct domains/suffixes and CIDRs (split tunnelling by destination; iOS has no per-app VPN
	// for a consumer app, see PORTING.md).
	DirectDomains []string `json:"direct_domains,omitempty"`
	DirectCIDRs   []string `json:"direct_cidrs,omitempty"`
}

func DefaultSettings() Settings {
	return Settings{
		LogLevel:  "info",
		RemoteDNS: "https://1.1.1.1/dns-query",
		DirectDNS: "local",
		// 0: sing-box picks 4064 inside a Network Extension (utun slows down sharply above it).
		MTU:       0,
		IPv6:      true,
		BypassLAN: true,
		Sniff:     true,
	}
}

const (
	tagProxy     = "proxy"
	tagDirect    = "direct"
	tagDNSRemote = "dns-remote"
	tagDNSDirect = "dns-direct"
)

// dnsServer turns "https://1.1.1.1/dns-query", "tls://dns.google", "udp://8.8.8.8:53", "8.8.8.8" or
// "local" into a sing-box 1.12+ DNS server.
func dnsServer(tag, address, detour string) (map[string]any, error) {
	address = strings.TrimSpace(address)
	if address == "" || address == "local" {
		return map[string]any{"type": "local", "tag": tag}, nil
	}
	if !strings.Contains(address, "://") {
		address = "udp://" + address
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("dns %q: %w", address, err)
	}
	server := map[string]any{"tag": tag, "server": u.Hostname()}
	switch u.Scheme {
	case "udp", "tcp", "tls", "quic":
		server["type"] = u.Scheme
	case "https":
		server["type"] = "https"
		if u.Path != "" && u.Path != "/dns-query" {
			server["path"] = u.Path
		}
	case "h3":
		server["type"] = "h3"
		if u.Path != "" && u.Path != "/dns-query" {
			server["path"] = u.Path
		}
	default:
		return nil, fmt.Errorf("dns %q: unsupported scheme", address)
	}
	if p := u.Port(); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil {
			return nil, fmt.Errorf("dns %q: bad port", address)
		}
		server["server_port"] = port
	}
	if detour != "" {
		server["detour"] = detour
	}
	// A hostname server needs a resolver that does not loop through itself.
	if net.ParseIP(u.Hostname()) == nil {
		server["domain_resolver"] = tagDNSDirect
	}
	return server, nil
}

// RunConfig is what the extension runs: a sing-box config and, for Xray profiles, an Xray config
// behind a loopback SOCKS bridge whose port the extension assigns (AssignBridgePort).
type RunConfig struct {
	Core map[string]any `json:"core"`
	Xray map[string]any `json:"xray,omitempty"`
	// Xray outbound domain strategy for RawlineCore's Xray DNS through sing-box.
	XrayDNSStrategy string `json:"xray_dns_strategy,omitempty"`
}

// BuildConfig assembles the configs the extension runs for one profile.
func BuildConfig(profile Profile, settings Settings) (RunConfig, error) {
	if !profile.Supported || (profile.Outbound == nil && profile.Xray == nil) {
		return RunConfig{}, fmt.Errorf("%s: %s", profile.Type, firstNonEmpty(profile.Note, "not supported on iOS yet"))
	}
	d := DefaultSettings()
	if settings.LogLevel == "" {
		settings.LogLevel = d.LogLevel
	}
	if settings.RemoteDNS == "" {
		settings.RemoteDNS = d.RemoteDNS
	}

	var run RunConfig
	proxy := map[string]any{}
	if profile.Xray != nil {
		auth := randomAuth()
		run.Xray = xrayRunConfig(profile.Xray, auth, settings.LogLevel)
		run.XrayDNSStrategy = xrayDomainStrategy(settings.IPv6)
		proxy = map[string]any{"type": "socks", "server": "127.0.0.1", "server_port": 0, "version": "5",
			"username": auth, "password": auth}
	} else {
		for k, v := range profile.Outbound {
			proxy[k] = v
		}
		if _, ok := proxy["type"].(string); !ok {
			return RunConfig{}, errors.New("outbound has no type")
		}
	}
	proxy["tag"] = tagProxy

	remoteDNS, err := dnsServer(tagDNSRemote, settings.RemoteDNS, tagProxy)
	if err != nil {
		return RunConfig{}, err
	}
	directDNS, err := dnsServer(tagDNSDirect, settings.DirectDNS, "")
	if err != nil {
		return RunConfig{}, err
	}
	strategy := "prefer_ipv4"
	address := []string{"172.19.0.1/30"}
	if settings.IPv6 {
		address = append(address, "fdfe:dcba:9876::1/126")
	} else {
		strategy = "ipv4_only"
	}

	var rules []any
	if settings.Sniff {
		rules = append(rules, map[string]any{"action": "sniff"})
	}
	rules = append(rules, map[string]any{"protocol": "dns", "action": "hijack-dns"})
	if settings.BypassLAN {
		rules = append(rules, map[string]any{"ip_is_private": true, "outbound": tagDirect})
	}
	if len(settings.DirectDomains) > 0 {
		rules = append(rules, map[string]any{"domain_suffix": settings.DirectDomains, "outbound": tagDirect})
	}
	if len(settings.DirectCIDRs) > 0 {
		rules = append(rules, map[string]any{"ip_cidr": settings.DirectCIDRs, "outbound": tagDirect})
	}

	dnsRules := []any{}
	if len(settings.DirectDomains) > 0 {
		dnsRules = append(dnsRules, map[string]any{"domain_suffix": settings.DirectDomains, "server": tagDNSDirect})
	}

	tun := map[string]any{
		"type":         "tun",
		"tag":          "tun-in",
		"address":      address,
		"auto_route":   true,
		"strict_route": settings.StrictRoute,
		// No "stack": sing-box 1.15 uses sing-tun's own TCP/IP stack, lighter than gVisor; gVisor is
		// not even linked into the iOS build (scripts/build_core_ios.sh).
	}
	if settings.MTU > 0 {
		tun["mtu"] = settings.MTU
	}
	config := map[string]any{
		"log": map[string]any{"level": settings.LogLevel, "timestamp": true},
		"dns": map[string]any{
			"servers":  []any{remoteDNS, directDNS},
			"rules":    dnsRules,
			"final":    tagDNSRemote,
			"strategy": strategy,
		},
		"inbounds":  []any{tun},
		"outbounds": []any{map[string]any{"type": "direct", "tag": tagDirect}},
		"route": map[string]any{
			"rules":                   rules,
			"final":                   tagProxy,
			"auto_detect_interface":   true,
			"default_domain_resolver": tagDNSDirect,
		},
		// In a Network Extension (UnderNetworkExtension, patch_core_ios.py) sing-box watches
		// DISPATCH_MEMORYPRESSURE against the 50 MB budget and closes connections under pressure, so
		// heavy transports (xhttp through Xray, QUIC) shed load instead of jetsam killing the tunnel.
		"services": []any{map[string]any{"type": "oom-killer", "tag": "oom-killer"}},
	}
	if profile.Endpoint {
		config["endpoints"] = []any{proxy}
	} else {
		config["outbounds"] = append([]any{proxy}, config["outbounds"].([]any)...)
	}
	run.Core = config
	return run, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// ProbeTag is the outbound tag of profiles[i] in a probe config.
func ProbeTag(i int) string { return "probe-" + strconv.Itoa(i) }

// BuildProbeConfig puts many profiles into one config for URL tests in the app (never in the
// extension, whose memory is reserved for the tunnel): no inbounds, each profile tagged ProbeTag(i),
// Xray profiles behind their own bridges in one shared Xray config. Profiles that cannot run are
// returned in skipped (index -> reason). Bridge ports are 0 until AssignProbePorts.
func BuildProbeConfig(profiles []Profile, settings Settings) (RunConfig, map[int]string, error) {
	skipped := map[int]string{}
	var outbounds, endpoints, xrayInbounds, xrayOutbounds, xrayRules []any
	for i, p := range profiles {
		tag := ProbeTag(i)
		switch {
		case !p.Supported || (p.Outbound == nil && p.Xray == nil):
			skipped[i] = firstNonEmpty(p.Note, "not supported on iOS yet")
		case p.Xray != nil:
			auth := randomAuth()
			out := map[string]any{}
			for k, v := range p.Xray {
				out[k] = v
			}
			out["tag"] = tag
			xrayOutbounds = append(xrayOutbounds, out)
			inTag := tag + "-in"
			xrayInbounds = append(xrayInbounds, map[string]any{
				"tag": inTag, "listen": "127.0.0.1", "port": 0, "protocol": "socks",
				"settings": map[string]any{"auth": "password", "udp": true, "ip": "127.0.0.1",
					"accounts": []any{map[string]any{"user": auth, "pass": auth}}},
			})
			xrayRules = append(xrayRules, map[string]any{"type": "field", "inboundTag": []any{inTag}, "outboundTag": tag})
			outbounds = append(outbounds, map[string]any{"type": "socks", "tag": tag, "server": "127.0.0.1",
				"server_port": 0, "version": "5", "username": auth, "password": auth})
		default:
			out := map[string]any{}
			for k, v := range p.Outbound {
				out[k] = v
			}
			out["tag"] = tag
			if p.Endpoint {
				endpoints = append(endpoints, out)
			} else {
				outbounds = append(outbounds, out)
			}
		}
	}
	if len(outbounds)+len(endpoints) == 0 {
		return RunConfig{}, skipped, errors.New("nothing to test")
	}
	outbounds = append(outbounds, map[string]any{"type": "direct", "tag": tagDirect})
	strategy := "prefer_ipv4"
	if !settings.IPv6 {
		strategy = "ipv4_only"
	}
	core := map[string]any{
		"log":       map[string]any{"level": "warn"},
		"dns":       map[string]any{"servers": []any{map[string]any{"type": "local", "tag": tagDNSDirect}}, "strategy": strategy},
		"outbounds": outbounds,
		"route":     map[string]any{"final": tagDirect, "default_domain_resolver": tagDNSDirect},
	}
	if len(endpoints) > 0 {
		core["endpoints"] = endpoints
	}
	run := RunConfig{Core: core}
	if len(xrayOutbounds) > 0 {
		run.Xray = map[string]any{
			"log":       map[string]any{"loglevel": "warning", "access": "none"},
			"inbounds":  xrayInbounds,
			"outbounds": xrayOutbounds,
			"routing":   map[string]any{"domainStrategy": "AsIs", "rules": xrayRules},
		}
		run.XrayDNSStrategy = xrayDomainStrategy(settings.IPv6)
	}
	return run, skipped, nil
}

// AssignProbePorts gives every probe bridge its loopback port (ports[k] for the k-th Xray profile).
func (r *RunConfig) AssignProbePorts(next func() (int, error)) error {
	if r.Xray == nil {
		return nil
	}
	byAuth := map[string]int{}
	for _, in := range r.Xray["inbounds"].([]any) {
		m := in.(map[string]any)
		port, err := next()
		if err != nil {
			return err
		}
		m["port"] = port
		accounts := m["settings"].(map[string]any)["accounts"].([]any)
		byAuth[accounts[0].(map[string]any)["user"].(string)] = port
	}
	for _, o := range r.Core["outbounds"].([]any) {
		m := o.(map[string]any)
		if user, ok := m["username"].(string); ok && m["type"] == "socks" {
			if port, ok := byAuth[user]; ok {
				m["server_port"] = port
			}
		}
	}
	return nil
}
