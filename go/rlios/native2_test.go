package rlios

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"strings"
	"testing"
)

func TestOtherNativeLinks(t *testing.T) {
	for _, k := range []string{"olcrtc", "openflux", "openfluxkey", "cottendns", "soar"} {
		RegisterCarrier(k, func() Carrier { return fakeCarrier{} })
	}
	key := strings.Repeat("ab", 32)
	o, err := ParseLink("olcrtc://vkcalls?vp8<fps=30&batch=8>@https://vk.com/call/join/xyz#" + key + "%dev$My%20room")
	if err != nil || !o.Supported || o.Name != "My room" || o.TCPOnly || o.Carrier["transport"] != "vp8channel" {
		t.Fatalf("olcrtc %v %+v", err, o)
	}
	if opts := o.Carrier["options"].(map[string]any); opts["vp8-fps"] != "30" || opts["vp8-batch"] != "8" || opts["fps"] != nil {
		t.Fatalf("olcrtc options %v", opts)
	}
	j, err := ParseLink("olcrtc://jitsi?datachannel@meet.example.com/room#" + key)
	if err != nil || !j.TCPOnly {
		t.Fatalf("olcrtc jitsi %v %+v", err, j)
	}
	run, err := BuildConfig(j, DefaultSettings())
	if err != nil || run.Core["outbounds"].([]any)[0].(map[string]any)["network"] != "tcp" {
		t.Fatalf("tcp-only bridge %v", err)
	}

	var packed bytes.Buffer
	w, _ := flate.NewWriter(&packed, flate.BestCompression)
	_, _ = w.Write([]byte(`{"transports":[{"type":"yandex","url":"https://disk.yandex.ru/d/x"}],"name":"F"}`))
	_ = w.Close()
	f, err := ParseLink("openflux://v1/" + base64.RawURLEncoding.EncodeToString(packed.Bytes()))
	if err != nil || !f.Supported || f.Name != "F" || f.Type != "openflux" {
		t.Fatalf("openflux %v %+v", err, f)
	}
	k, err := ParseLink("openflux://import?data=" + base64.RawURLEncoding.EncodeToString([]byte(`{"name":"K","transport":"yandex","doc_urls":["https://docs.example.com/d"],"mtu":"1400"}`)))
	if err != nil || k.Type != "openfluxkey" || k.Carrier["doc_url"] != "https://docs.example.com/d" || k.Carrier["mtu"] != 1400 {
		t.Fatalf("openfluxkey %v %+v", err, k)
	}

	white := func(importType, server string) string {
		return base64.StdEncoding.EncodeToString([]byte(`{"schema":"whitedns.profile","import_type":"` + importType +
			`","profile":{"name":"W","resolvers":["1.1.1.1"],"server":` + server + `,"cottenSettings":{"configPreset":"survival"}}}`))
	}
	c, err := ParseLink("cottendns://" + white("cottendns", `{"domains":["t.example.com"],"encryption_key":"k","encryption_method":2}`))
	if err != nil || c.Type != "cottendns" || c.Carrier["options"].(map[string]any)["MTU_PROBE_SAMPLES"] != 5 {
		t.Fatalf("cottendns %v %+v", err, c)
	}
	pub := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	s, err := ParseLink("soar://" + white("soar", `{"domain":"s.example.com","public_key":"`+pub+`"}`))
	if err != nil || s.Type != "soar" || s.Carrier["server_public_key"] != pub {
		t.Fatalf("soar %v %+v", err, s)
	}
	m, err := ParseLink("stormdns://" + white("stormdns", `{"domain":"m.example.com","encryptionKey":"k","encryptionMethod":3}`))
	if err != nil || m.Type != "masterdns" || m.Outbound == nil || m.Outbound["encryption_method"] != "aes-128-gcm" {
		t.Fatalf("stormdns %v %+v", err, m)
	}
}

func TestProbeNativeProfiles(t *testing.T) {
	RegisterCarrier("sstp", func() Carrier { return fakeCarrier{} })
	a, _ := ParseLink("sstp://u:p@vpn.example.com:443#A")
	b, _ := ParseLink("sstp://u:p@vpn2.example.com:443#B")
	run, skipped, err := buildProbeConfig([]Profile{a, b}, DefaultSettings(), true)
	if err != nil || len(run.Carriers) != 1 || skipped[1] == "" || skipped[0] != "" {
		t.Fatalf("%v %v %v", err, run.Carriers, skipped)
	}
	if _, skipped, _ := BuildProbeConfig([]Profile{a}, DefaultSettings()); skipped[0] == "" {
		t.Fatal("the plain probe must skip native profiles")
	}
}
