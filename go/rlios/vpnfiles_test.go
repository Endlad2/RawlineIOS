package rlios

import (
	"strings"
	"testing"
)

const ovpnSample = `# OVPN_FRIENDLY_PROFILE_NAME=Office
client
dev tun
proto udp
remote vpn.example.com 1194
remote vpn2.example.com 443 tcp
remote-random
resolv-retry infinite
nobind
cipher aes-256-gcm
data-ciphers AES-256-GCM:chacha20-poly1305
auth SHA256
remote-cert-tls server
auth-user-pass
key-direction 1
<ca>
-----BEGIN CERTIFICATE-----
MIIB
-----END CERTIFICATE-----
</ca>
<tls-crypt>
-----BEGIN OpenVPN Static key V1-----
abcd
-----END OpenVPN Static key V1-----
</tls-crypt>
`

func TestOpenVPNConfig(t *testing.T) {
	profiles, err := ParseText(ovpnSample)
	if err != nil {
		t.Fatal(err)
	}
	p := profiles[0]
	if p.Name != "Office" || !p.Endpoint || !p.Supported || p.Outbound["type"] != "openvpn-client" {
		t.Fatalf("%+v", p)
	}
	servers := p.Outbound["servers"].([]any)
	if len(servers) != 2 || servers[1].(map[string]any)["network"] != "tcp" || servers[0].(map[string]any)["network"] != "udp" {
		t.Fatalf("servers %v", servers)
	}
	// key-direction in TLS mode belongs to tls-auth only (RawlineMobile OpenVpn.kt); tls-crypt has none.
	if get(p.Outbound, "tls", "control_wrap", "type") != "tls_crypt" || p.Outbound["key_direction"] != nil {
		t.Fatalf("tls %v", p.Outbound["tls"])
	}
	auth, err := ParseText(strings.Replace(strings.ReplaceAll(ovpnSample, "tls-crypt>", "tls-auth>"), "key-direction 1\n", "", 1) +
		"key-direction 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if get(auth[0].Outbound, "tls", "control_wrap", "direction") != "client" || auth[0].Outbound["key_direction"] != nil {
		t.Fatalf("tls-auth %v / %v", auth[0].Outbound["tls"], auth[0].Outbound["key_direction"])
	}
	if !strings.Contains(p.Note, "username") {
		t.Fatalf("note %q", p.Note)
	}
	if _, err := ParseText("client\nremote a.example.com\nca /etc/ca.crt\n"); err == nil {
		t.Fatal("file reference accepted")
	}
	if _, err := ParseText("server 10.8.0.0 255.255.255.0\nremote x\ndev tun\n"); err == nil {
		t.Fatal("server config accepted")
	}
}
