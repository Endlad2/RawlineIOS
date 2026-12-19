package rlios

import (
	"strings"
	"testing"
)

func TestWdttPlusAdmin(t *testing.T) {
	m, err := wdttPlusAnswer("sudo noise\n{\"ok\":true,\"passwords\":[]}\n")
	if err != nil || m["passwords"] == nil {
		t.Fatal(m, err)
	}
	if _, err := wdttPlusAnswer(`{"ok":false,"message":"unauthorized"}`); err == nil || !strings.Contains(err.Error(), "Главный пароль") {
		t.Fatal(err)
	}
	link := wdttPlusAccessLink(deployServer{"host": "h.example"}, map[string]any{"public_ip": "1.2.3.4"},
		map[string]any{"password": "pw", "label": "Мой", "vk_hash": "aaa; bbb", "ports": "1000,1001,1002"})
	p, err := ParseLink(link)
	if err != nil || p.Name != "Мой" || !strings.Contains(link, "host=1.2.3.4") || !strings.Contains(link, "hashes=aaa%2Cbbb") {
		t.Fatal(link, p, err)
	}
}
