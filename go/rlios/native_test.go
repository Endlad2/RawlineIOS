package rlios

import (
	"context"
	"testing"
)

type fakeCarrier struct{}

func (fakeCarrier) Start(context.Context, CarrierSpec, func(string)) error { return nil }
func (fakeCarrier) Send(string) error                                      { return nil }
func (fakeCarrier) Close() error                                           { return nil }

func TestQwdttLink(t *testing.T) {
	link := "qwdtt://config?peer=203.0.113.7:56000&pass=p%40ss&hashes=https://vk.com/call/join/AbC123,def456&mode=raw&workers=40&turn_tcp=0&name=Home"

	p, err := ParseLink(link)
	if err != nil {
		t.Fatal(err)
	}
	if p.Supported || p.Type != "qwdtt" || p.Carrier == nil {
		t.Fatalf("without the carrier linked: %+v", p)
	}

	RegisterCarrier("qwdtt", func() Carrier { return fakeCarrier{} })
	defer func() { carrierAccess.Lock(); delete(carriers, "qwdtt"); carrierAccess.Unlock() }()
	p, err = ParseLink(link)
	if err != nil || !p.Supported || p.Name != "Home" {
		t.Fatalf("%v %+v", err, p)
	}
	c := p.Carrier
	if c["peer"] != "203.0.113.7:56003" || c["password"] != "p@ss" || c["mode"] != "raw" || c["turn_tcp"] != false || c["workers"] != 36 {
		t.Fatalf("config %v", c)
	}
	if h := c["hashes"].([]string); len(h) != 2 || h[0] != "AbC123" {
		t.Fatalf("hashes %v", h)
	}
	if len(c["device_id"].(string)) != 36 {
		t.Fatalf("device id %v", c["device_id"])
	}

	run, err := BuildConfig(p, DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Carriers) != 1 || run.Carriers[0].Tag != "proxy" {
		t.Fatalf("carriers %+v", run.Carriers)
	}
	rules := run.Core["route"].(map[string]any)["rules"].([]any)
	found := false
	for _, r := range rules {
		if m := r.(map[string]any); m["outbound"] == "direct" && m["domain_suffix"] != nil {
			found = found || m["domain_suffix"].([]string)[0] == "vk.com"
		}
	}
	if !found {
		t.Fatal("VK captcha hosts are not direct")
	}
	port := 50000
	if err := run.AssignBridgePorts(func() (int, error) { port++; return port, nil }); err != nil {
		t.Fatal(err)
	}
	priv := run.Carriers[0].PrivateConfig()
	proxy := run.Core["outbounds"].([]any)[0].(map[string]any)
	if priv["socks"] != "127.0.0.1:50001" || priv["listen"] != "127.0.0.1:50002" || proxy["server_port"] != 50001 || priv["socks_user"] != proxy["username"] {
		t.Fatalf("bridge %v / %v", priv, proxy)
	}

	if _, err := NewGroup("chain", "", []Profile{mustParse(t, "trojan://pass@t.example.com:443"), p}); err == nil {
		t.Fatal("native transport accepted as a later hop")
	}
	s, err := ParseLink("sstp://vpn%40corp:p%3Ass@vpn.example.com:8443?sni=front.example.com&insecure=1#Work")
	if err != nil || s.Type != "sstp" || s.Name != "Work" || s.Carrier["username"] != "vpn@corp" ||
		s.Carrier["password"] != "p:ss" || s.Carrier["server_port"] != 8443 || s.Carrier["allow_insecure"] != true {
		t.Fatalf("sstp %v %+v", err, s)
	}
	if _, err := ParseLink("qwdtt:config?peer=1.2.3.4&pass=x&hashes=a"); err != nil {
		t.Fatalf("qwdtt:config form: %v", err)
	}
}
