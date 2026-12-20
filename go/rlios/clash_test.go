package rlios

import "testing"

const clashSample = `
mixed-port: 7890
proxies:
  - name: "ss obfs"
    type: ss
    server: ss.example.com
    port: 8388
    cipher: aes-128-gcm
    password: "pw"
    plugin: obfs
    plugin-opts: {mode: http, host: bing.com}
  - name: vm-ws
    type: vmess
    server: vm.example.com
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
    alterId: 0
    cipher: auto
    tls: true
    servername: vm.example.com
    network: ws
    ws-opts:
      path: /ray
      headers: {Host: cdn.example.com}
  - name: vl-reality
    type: vless
    server: 1.2.3.4
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
    network: tcp
    tls: true
    flow: xtls-rprx-vision
    servername: www.microsoft.com
    client-fingerprint: chrome
    reality-opts: {public-key: SbVKOEMjK0sIlbwg4akyBg5mL5KZwwB-ed4eEE7YnRc, short-id: ab}
  - {name: tr, type: trojan, server: t.example.com, port: 443, password: pw, sni: t.example.com, network: grpc, grpc-opts: {grpc-service-name: svc}}
  - {name: hy, type: hysteria2, server: hy.example.com, port: 443, password: pw, obfs: salamander, obfs-password: x, sni: hy.example.com}
  - {name: tu, type: tuic, server: tu.example.com, port: 443, uuid: 11111111-2222-3333-4444-555555555555, password: pw, alpn: [h3]}
  - {name: wg, type: wireguard, server: wg.example.com, port: 51820, ip: 10.0.0.2, private-key: YNXtAzepDqRv9H52osJVDQnznT5AL11eVK3Esi4aaV4=, public-key: Z1XXLsKYkYxuiYjJIkRvtIKFepCYHTgON+GwPq7SOV4=, reserved: [1, 2, 3]}
  - {name: so, type: socks5, server: 1.2.3.4, port: 1080, username: u, password: p}
  - {name: weird, type: unknownproto, server: x, port: 1}
proxy-groups:
  - {name: auto, type: url-test, proxies: [tr]}
`

func TestClashSubscription(t *testing.T) {
	profiles, err := ParseText(clashSample)
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 9 {
		t.Fatalf("got %d profiles", len(profiles))
	}
	want := []string{"shadowsocks", "vmess", "vless", "trojan", "hysteria2", "tuic", "wireguard", "socks"}
	for i, typ := range want {
		if profiles[i].Type != typ || !profiles[i].Supported {
			t.Fatalf("%d: %+v", i, profiles[i])
		}
	}
	if profiles[0].Name != "ss obfs" || get(profiles[0].Outbound, "plugin") != "obfs-local" {
		t.Fatalf("ss %v", profiles[0].Outbound)
	}
	if get(profiles[1].Outbound, "transport", "path") != "/ray" || get(profiles[1].Outbound, "transport", "headers", "Host") != "cdn.example.com" {
		t.Fatalf("vmess %v", profiles[1].Outbound)
	}
	if get(profiles[2].Xray, "streamSettings", "realitySettings", "publicKey") == nil || get(profiles[2].Xray, "settings", "flow") != "xtls-rprx-vision" {
		t.Fatalf("vless %v", profiles[2].Xray)
	}
	if get(profiles[3].Outbound, "transport", "service_name") != "svc" {
		t.Fatalf("trojan %v", profiles[3].Outbound)
	}
	if profiles[8].Supported {
		t.Fatal("unknown type marked supported")
	}
}
