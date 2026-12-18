package rlios

import (
	"encoding/json"
	"strings"
	"testing"
)

func buildFor(t *testing.T, link string, settings Settings) map[string]any {
	t.Helper()
	p := mustParse(t, link)
	text, err := BuildConfig(p, settings)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal([]byte(text), &config); err != nil {
		t.Fatal(err)
	}
	return config
}

func TestBuildConfigOutbound(t *testing.T) {
	c := buildFor(t, "trojan://a@h.example:443#x", DefaultSettings())
	outs := c["outbounds"].([]any)
	if outs[0].(map[string]any)["tag"] != "proxy" || outs[1].(map[string]any)["tag"] != "direct" {
		t.Fatalf("bad outbounds %v", outs)
	}
	route := c["route"].(map[string]any)
	if route["final"] != "proxy" || route["default_domain_resolver"] != "dns-direct" {
		t.Fatalf("bad route %v", route)
	}
	tun := c["inbounds"].([]any)[0].(map[string]any)
	if tun["type"] != "tun" || len(tun["address"].([]any)) != 2 {
		t.Fatalf("bad tun %v", tun)
	}
	servers := c["dns"].(map[string]any)["servers"].([]any)
	remote := servers[0].(map[string]any)
	if remote["type"] != "https" || remote["server"] != "1.1.1.1" || remote["detour"] != "proxy" {
		t.Fatalf("bad remote dns %v", remote)
	}
	if servers[1].(map[string]any)["type"] != "local" {
		t.Fatalf("bad direct dns %v", servers[1])
	}
}

func TestBuildConfigWireGuardEndpoint(t *testing.T) {
	c := buildFor(t, "wireguard://KEY@1.2.3.4:51820?publickey=PUB&address=10.0.0.2", Settings{IPv6: false})
	eps := c["endpoints"].([]any)
	if eps[0].(map[string]any)["tag"] != "proxy" {
		t.Fatalf("bad endpoints %v", eps)
	}
	if len(c["outbounds"].([]any)) != 1 {
		t.Fatal("only direct must be an outbound")
	}
	if c["dns"].(map[string]any)["strategy"] != "ipv4_only" {
		t.Fatal("ipv6 off must force ipv4_only")
	}
}

func TestBuildConfigRefusesNative(t *testing.T) {
	p := mustParse(t, "mrtt://x")
	if _, err := BuildConfig(p, DefaultSettings()); err == nil || !strings.Contains(err.Error(), "mrtt") {
		t.Fatalf("got %v", err)
	}
}

func TestDNSServerForms(t *testing.T) {
	for addr, typ := range map[string]string{"tls://dns.google": "tls", "8.8.8.8": "udp", "h3://dns.example/q": "h3", "local": "local"} {
		s, err := dnsServer("t", addr, "")
		if err != nil || s["type"] != typ {
			t.Fatalf("%s: %v %v", addr, s, err)
		}
	}
	s, _ := dnsServer("t", "tls://dns.google:853", "")
	if s["server_port"] != 853 || s["domain_resolver"] != tagDNSDirect {
		t.Fatalf("bad %v", s)
	}
}
