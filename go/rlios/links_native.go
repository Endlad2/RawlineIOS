package rlios

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Native transports' share links, read like RawlineMobile's outbound/types/<Type>.kt. The profile
// keeps the private bridge config those types' privateConfig() writes, minus the per-launch loopback
// ports and SOCKS credentials, which the run config adds.

var vkCallPrefixes = []string{"https://vk.com/call/join/", "https://vk.ru/call/join/", "http://vk.com/call/join/",
	"vk.com/call/join/", "vk.ru/call/join/", "https://m.vk.com/call/join/"}

func stripVKHash(s string) string {
	h := strings.TrimSpace(s)
	for _, p := range vkCallPrefixes {
		if len(h) >= len(p) && strings.EqualFold(h[:len(p)], p) {
			h = h[len(p):]
			break
		}
	}
	if i := strings.IndexAny(h, "?#"); i >= 0 {
		h = h[:i]
	}
	return strings.TrimRight(h, "/")
}

func newDeviceID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// parseQwdtt reads qwdtt://config?peer=host:port&pass=&hashes=&mode=wg|raw&... (Qwdtt.readQwdttLink).
func parseQwdtt(link string) (Profile, error) {
	u, err := url.Parse(strings.Replace(link, "qwdtt:config", "qwdtt://config", 1))
	if err != nil || u.Host != "config" {
		return Profile{}, errors.New("not a qwdtt://config link")
	}
	q := u.Query()
	peer := q.Get("peer")
	host, portText, err := net.SplitHostPort(peer)
	if err != nil {
		host, portText = strings.Trim(peer, "[]"), "56000"
	}
	if host == "" {
		return Profile{}, errors.New("missing peer")
	}
	port, _ := strconv.Atoi(portText)
	for _, k := range []string{"dtls_port", "server_port"} {
		if v := q.Get(k); v != "" {
			port, _ = strconv.Atoi(v)
		}
	}
	intParam := func(keys []string, def int) int {
		for _, k := range keys {
			if v := q.Get(k); v != "" {
				if n, err := strconv.Atoi(v); err == nil {
					return n
				}
			}
		}
		return def
	}
	rawPort := intParam([]string{"raw_port", "raw"}, 56003)
	directPort := intParam([]string{"direct_port", "direct"}, 56002)
	if port < 1 || port > 65535 || rawPort < 1 || rawPort > 65535 || directPort < 1 || directPort > 65535 {
		return Profile{}, errors.New("bad port")
	}
	password := firstNonEmpty(q.Get("pass"), q.Get("password"))
	if password == "" || strings.ContainsAny(password, "|\r\n") {
		return Profile{}, errors.New("missing or invalid password")
	}
	var hashes []string
	seen := map[string]bool{}
	for _, h := range strings.FieldsFunc(q.Get("hashes"), func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		if h = stripVKHash(h); h != "" && !seen[h] && len(hashes) < 6 {
			seen[h] = true
			hashes = append(hashes, h)
		}
	}
	hashSource := "manual"
	if q.Get("hash_source") == "auto" {
		hashSource = "auto"
	}
	mode := "wg"
	if m := strings.ToLower(q.Get("mode")); m == "raw" || m == "rawtun" {
		mode = "raw"
	}
	slots := len(hashes)
	if hashSource == "auto" || slots == 0 {
		slots = 6
	}
	workers := intParam([]string{"workers"}, 9)
	workers = max(9, min(workers, slots*27)) / 9 * 9
	turnTCP := true
	if q.Has("turn_tcp") {
		turnTCP = q.Get("turn_tcp") == "1" || q.Get("turn_tcp") == "true"
	}
	switch strings.ToLower(q.Get("turn_transport")) {
	case "udp":
		turnTCP = false
	case "tcp", "tls":
		turnTCP = true
	}
	deviceID := firstNonEmpty(q.Get("device_id"), newDeviceID())
	peerPort := port
	if mode == "raw" {
		peerPort = rawPort
	}
	cfg := map[string]any{
		"peer":         net.JoinHostPort(host, strconv.Itoa(peerPort)),
		"password":     password,
		"hashes":       hashes,
		"hash_source":  hashSource,
		"mode":         mode,
		"workers":      workers,
		"turn_tcp":     turnTCP,
		"obfs":         firstNonEmpty(q.Get("obfs"), "audio"),
		"go_dns":       firstNonEmpty(q.Get("go_dns"), "yandex"),
		"device_id":    deviceID,
		"vk_anon_path": firstNonEmpty(q.Get("vk_anon_path"), "vkcalls"),
		"captcha_mode": firstNonEmpty(q.Get("captcha_mode"), "auto"),
		"diag_ports":   fmt.Sprintf("dtls=%d,raw=%d,direct=%d", port, rawPort, directPort),
	}
	if dk := strings.TrimSpace(firstNonEmpty(q.Get("dk"), q.Get("diag_key"))); dk != "" {
		cfg["diag_key"] = dk
	}
	if ips := strings.TrimSpace(q.Get("custom_turn_ips")); ips != "" {
		cfg["custom_turn_ips"] = ips
	}
	if len(hashes) == 0 && hashSource != "auto" {
		return Profile{}, errors.New("add VK call hashes to the link")
	}
	name := firstNonEmpty(q.Get("name"), u.Fragment, "qWDTT "+host)
	return Profile{Name: name, Type: "qwdtt", Carrier: cfg, Native: true}, nil
}

// parseSstp reads sstp://user:pass@host[:port]?sni=&insecure=1&use_server_dns=1#name (Sstp.kt).
func parseSstp(link string) (Profile, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Hostname() == "" || u.User == nil {
		return Profile{}, errors.New("sstp link needs user:password@host")
	}
	port := 443
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil || port < 1 || port > 65535 {
			return Profile{}, errors.New("bad port")
		}
	}
	user := strings.TrimSpace(u.User.Username())
	pass, _ := u.User.Password()
	if user == "" || pass == "" || strings.ContainsAny(user, "\x00\r\n\t") {
		return Profile{}, errors.New("sstp link needs user:password@host")
	}
	q := u.Query()
	truthy := func(k string) bool { v := strings.TrimSpace(q.Get(k)); return v == "1" || strings.EqualFold(v, "true") }
	cfg := map[string]any{
		"type": "sstp", "backend": "sstp", "server": u.Hostname(), "server_port": port,
		"username": user, "password": pass, "use_server_dns": truthy("use_server_dns"),
	}
	if sni := strings.TrimSpace(q.Get("sni")); sni != "" {
		cfg["sni"] = sni
	}
	if truthy("insecure") {
		cfg["allow_insecure"] = true
	}
	return Profile{Name: firstNonEmpty(u.Fragment, "SSTP "+u.Hostname()), Type: "sstp", Carrier: cfg, Native: true}, nil
}
