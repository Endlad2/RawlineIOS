package rlios

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"testing"
)

func mrttEncrypt(plain string) string {
	key := sha256.Sum256([]byte("mrtt-chiper-key"))
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte(plain))
	nonce := mac.Sum(nil)[:12]
	block, _ := aes.NewCipher(key[:])
	gcm, _ := cipher.NewGCM(block)
	return "mrtt://" + base64.RawURLEncoding.EncodeToString(append(nonce, gcm.Seal(nil, nonce, []byte(plain), nil)...))
}

func TestMrttLinks(t *testing.T) {
	RegisterCarrier("mrtt", func() Carrier { return fakeCarrier{} })
	pin := "sha256/" + base64.StdEncoding.EncodeToString(make([]byte, 32))
	sa := url.QueryEscape(`{"pin":"` + pin + `","server_selected":true}`)
	p, err := ParseLink(mrttEncrypt("connect?v=2&name=Srv&host=203.0.113.5&peer=46000&password=pw1&workers=30&sa=" + sa))
	if err != nil || !p.Supported || p.Name != "Srv" {
		t.Fatalf("v2 binding %v %+v", err, p)
	}
	b := p.Carrier["binding"].(map[string]any)
	if b["url"] != "https://203.0.113.5:56002/api/turn-binding" || b["grant"] != mrttBindingGrant("vk", "pw1") || p.Carrier["workers"] != 30 {
		t.Fatalf("binding %v", p.Carrier)
	}
	own, err := ParseLink(mrttEncrypt("connect?v=2&host=203.0.113.5&peer=46000&password=pw1"))
	if err != nil || !own.Supported || own.Account != "vk" {
		t.Fatalf("own account %v %+v", err, own)
	}
	if _, err := ParseLink(mrttEncrypt("connect?v=2&host=localhost&peer=1&password=x")); err == nil {
		t.Fatal("loopback host accepted")
	}
}

func TestWdttLegacyLinks(t *testing.T) {
	RegisterCarrier("qwdtt", func() Carrier { return fakeCarrier{} })
	defer func() { carrierAccess.Lock(); delete(carriers, "qwdtt"); carrierAccess.Unlock() }()
	p, err := ParseLink("wdtt://203.0.113.7:56000:0:0:secret:abcdef#Home")
	if err != nil || !p.Supported || p.Name != "Home" || p.Type != "qwdtt" || p.Carrier["peer"] != "203.0.113.7:56000" {
		t.Fatalf("legacy %v %+v", err, p)
	}
	b := base64.StdEncoding.EncodeToString([]byte(`{"ip":"203.0.113.8","dtls":56010,"pass":"pw","hash":"h1","name":"Panel"}`))
	if p, err := ParseLink("wdtt://" + b); err != nil || p.Name != "Panel" || p.Carrier["peer"] != "203.0.113.8:56010" {
		t.Fatalf("panel %v %+v", err, p)
	}
	RegisterCarrier("wdttplus", func() Carrier { return fakeCarrier{} })
	p, err = ParseLink("wdtt://connect?v=1&host=h.example&dtls=56000&wg=56001&local=9000&password=x&hashes=a,b&name=T&max_workers=27")
	if err != nil || !p.Supported || p.Name != "T" || p.Carrier["workers"] != 27 || len(p.Carrier["hashes"].([]any)) != 2 {
		t.Fatalf("tarvis %v %+v", err, p)
	}
}

func TestBindVKAccount(t *testing.T) {
	RegisterCarrier("mrtt", func() Carrier { return fakeCarrier{} })
	p, _ := ParseLink(mrttEncrypt("connect?v=2&host=203.0.113.5&peer=46000&password=pw1"))
	if _, err := BuildConfig(p, DefaultSettings()); err == nil {
		t.Fatal("built without a VK account")
	}
	s := DefaultSettings()
	s.VKAccount = &VKAccount{Token: "tok", DeviceID: "dev"}
	run, err := BuildConfig(p, s)
	if err != nil {
		t.Fatal(err)
	}
	acct := run.Carriers[0].Config["turn_account"].(map[string]any)
	if acct["token"] != "tok" || acct["provider"] != "vk" {
		t.Fatalf("turn_account %v", acct)
	}
}
