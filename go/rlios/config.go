package rlios

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Settings are the app's VPN settings (Settings screen), stored as JSON in the app group.
type Settings struct {
	LogLevel  string `json:"log_level,omitempty"`
	RemoteDNS string `json:"remote_dns,omitempty"`
	DirectDNS string `json:"direct_dns,omitempty"`
	// gvisor (default) or system. "mixed" is avoided: two stacks cost memory in the extension.
	Stack       string `json:"stack,omitempty"`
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
		Stack:     "gvisor",
		MTU:       9000,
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

// BuildConfig assembles the sing-box config the extension runs for one profile.
func BuildConfig(profile Profile, settings Settings) (string, error) {
	if !profile.Supported || profile.Outbound == nil {
		return "", fmt.Errorf("%s: %s", profile.Type, firstNonEmpty(profile.Note, "not supported on iOS yet"))
	}
	d := DefaultSettings()
	if settings.LogLevel == "" {
		settings.LogLevel = d.LogLevel
	}
	if settings.RemoteDNS == "" {
		settings.RemoteDNS = d.RemoteDNS
	}
	if settings.Stack == "" {
		settings.Stack = d.Stack
	}
	if settings.MTU <= 0 {
		settings.MTU = d.MTU
	}

	proxy := map[string]any{}
	for k, v := range profile.Outbound {
		proxy[k] = v
	}
	proxy["tag"] = tagProxy
	if _, ok := proxy["type"].(string); !ok {
		return "", errors.New("outbound has no type")
	}

	remoteDNS, err := dnsServer(tagDNSRemote, settings.RemoteDNS, tagProxy)
	if err != nil {
		return "", err
	}
	directDNS, err := dnsServer(tagDNSDirect, settings.DirectDNS, "")
	if err != nil {
		return "", err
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

	config := map[string]any{
		"log": map[string]any{"level": settings.LogLevel, "timestamp": true},
		"dns": map[string]any{
			"servers":  []any{remoteDNS, directDNS},
			"rules":    dnsRules,
			"final":    tagDNSRemote,
			"strategy": strategy,
		},
		"inbounds": []any{map[string]any{
			"type":         "tun",
			"tag":          "tun-in",
			"address":      address,
			"mtu":          settings.MTU,
			"auto_route":   true,
			"strict_route": settings.StrictRoute,
			"stack":        settings.Stack,
		}},
		"outbounds": []any{map[string]any{"type": "direct", "tag": tagDirect}},
		"route": map[string]any{
			"rules":                   rules,
			"final":                   tagProxy,
			"auto_detect_interface":   true,
			"default_domain_resolver": tagDNSDirect,
		},
	}
	if profile.Endpoint {
		config["endpoints"] = []any{proxy}
	} else {
		config["outbounds"] = append([]any{proxy}, config["outbounds"].([]any)...)
	}
	b, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
