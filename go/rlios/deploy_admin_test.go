package rlios

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminAPI(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 32) {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":"bad token"}`))
			return
		}
		switch r.URL.Path {
		case "/admin/passwords":
			if r.Method == http.MethodPost {
				_ = r.ParseForm()
				_, _ = w.Write([]byte(`{"password":"new1","label":"` + r.Form.Get("label") + `","vk_hash":"` + r.Form.Get("vk_hash") + `","max_devices":2}`))
				return
			}
			_, _ = w.Write([]byte(`{"passwords":[{"password":"owner"},{"password":"p1","label":"Аня","vk_hash":"h1,h2","device_ids":["d"],"active_devices":1}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "https://"))
	sum := sha256.Sum256(srv.Certificate().Raw)
	s := newDeployServer("qwdtt")
	s["host"], s["adminPort"], s["installed"], s["password"] = host, port, "true", "owner"
	s["adminToken"], s["adminPin"] = strings.Repeat("a", 32), "sha256/"+base64.StdEncoding.EncodeToString(sum[:])
	out, err := AdminList(s.json())
	var list []AdminAccess
	_ = json.Unmarshal([]byte(out), &list)
	if err != nil || len(list) != 1 || list[0].Label != "Аня" || !strings.Contains(list[0].Link, "hashes=h1%2Ch2") || !strings.Contains(list[0].Link, "pass=p1") {
		t.Fatal(out, err)
	}
	if out, err := AdminCreate(s.json(), "Боб", "h9", 30, 2); err != nil || !strings.Contains(out, `"label":"Боб"`) {
		t.Fatal(out, err)
	}
	s["adminPin"] = "sha256/" + base64.StdEncoding.EncodeToString(make([]byte, 32))
	if _, err := AdminList(s.json()); err == nil || !strings.Contains(err.Error(), "не совпадает") {
		t.Fatal("wrong pin accepted", err)
	}
}
