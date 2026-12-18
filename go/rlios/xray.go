package rlios

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// Xray runs in the same Go runtime as sing-box (RawlineCore/mobile starts it in-process). On iOS it is
// used only where sing-box cannot carry the link (xhttp, mKCP, XDRIVE, VLESS Encryption, finalmask,
// ML-DSA REALITY...), the same rule as RawlineMobile's useXrayVless with its default preference minus
// "REALITY goes to Xray": sing-box is the lighter engine, which matters under the 50 MB budget.

var xrayNetworks = map[string]bool{"raw": true, "tcp": true, "xhttp": true, "splithttp": true, "ws": true, "httpupgrade": true, "grpc": true, "kcp": true, "xdrive": true}

func normalizeXrayNetwork(network string) string {
	switch n := strings.ToLower(strings.TrimSpace(network)); n {
	case "tcp":
		return "raw"
	case "splithttp":
		return "xhttp"
	case "mkcp":
		return "kcp"
	default:
		return n
	}
}

// vlessNeedsXray mirrors OutboundFactory.useXrayVless (RawlineMobile) for the iOS preference.
func vlessNeedsXray(q url.Values) bool {
	transport := normalizeXrayNetwork(first(q, "type", "net"))
	encryption := q.Get("encryption")
	security := strings.ToLower(strings.TrimSpace(q.Get("security")))
	xrayOnly := q.Has("fm") || q.Has("finalmask") || q.Has("vcn") || q.Has("cs") ||
		strings.EqualFold(strings.TrimSpace(q.Get("flow")), "xtls-rprx-vision-udp443") ||
		(encryption != "" && encryption != "none") ||
		q.Get("extra") != "" ||
		(security == "reality" && strings.TrimSpace(q.Get("pqv")) != "")
	if transport != "" && !xrayNetworks[transport] {
		return xrayOnly
	}
	if transport == "kcp" || transport == "xhttp" || transport == "xdrive" {
		return true
	}
	rawHTTPOverTLS := (transport == "" || transport == "raw") && q.Get("headerType") == "http" &&
		(security == "tls" || q.Get("sni") != "")
	return xrayOnly || rawHTTPOverTLS
}

// xrayVLESSOutbound builds the Xray outbound for a VLESS share link (Xray's own link format).
func xrayVLESSOutbound(u *url.URL, q url.Values, server string, port int) (map[string]any, error) {
	encryption := q.Get("encryption")
	if encryption == "" {
		encryption = "none"
	}
	settings := map[string]any{"address": server, "port": port, "id": u.User.Username(), "encryption": encryption}
	if flow := q.Get("flow"); flow != "" && flow != "none" {
		settings["flow"] = flow
	}
	stream, err := xrayStreamSettings(q, server)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"protocol": "vless", "settings": settings, "streamSettings": stream}
	if normalizeXrayNetwork(first(q, "type", "net")) == "xdrive" {
		// Xray refuses XDRIVE without Mux.
		out["mux"] = map[string]any{"enabled": true}
	}
	return out, nil
}

func xrayStreamSettings(q url.Values, server string) (map[string]any, error) {
	network := normalizeXrayNetwork(first(q, "type", "net"))
	if network == "" {
		network = "raw"
	}
	stream := map[string]any{"network": network}
	host, path := q.Get("host"), q.Get("path")
	switch network {
	case "raw":
		if q.Get("headerType") == "http" {
			request := map[string]any{}
			if path != "" {
				request["path"] = splitList(path)
			}
			if host != "" {
				request["headers"] = map[string]any{"Host": splitList(host)}
			}
			stream["rawSettings"] = map[string]any{"header": map[string]any{"type": "http", "request": request}}
		}
	case "xhttp":
		x := map[string]any{}
		if host != "" {
			x["host"] = host
		}
		if path != "" {
			x["path"] = path
		}
		if mode := q.Get("mode"); mode != "" {
			x["mode"] = mode
		}
		if extra := q.Get("extra"); extra != "" {
			var e map[string]any
			if err := json.Unmarshal([]byte(extra), &e); err != nil {
				return nil, fmt.Errorf("xhttp extra: %w", err)
			}
			for k, v := range e {
				x[k] = v
			}
		}
		stream["xhttpSettings"] = x
	case "ws":
		w := map[string]any{}
		if path != "" {
			w["path"] = path
		}
		if host != "" {
			w["host"] = host
		}
		stream["wsSettings"] = w
	case "httpupgrade":
		h := map[string]any{}
		if path != "" {
			h["path"] = path
		}
		if host != "" {
			h["host"] = host
		}
		stream["httpupgradeSettings"] = h
	case "grpc":
		g := map[string]any{"serviceName": first(q, "serviceName", "path")}
		if q.Get("mode") == "multi" {
			g["multiMode"] = true
		}
		if a := q.Get("authority"); a != "" {
			g["authority"] = a
		}
		stream["grpcSettings"] = g
	case "kcp":
		k := map[string]any{}
		if seed := q.Get("seed"); seed != "" {
			k["seed"] = seed
		}
		if ht := q.Get("headerType"); ht != "" && ht != "none" {
			k["header"] = map[string]any{"type": ht}
		}
		stream["kcpSettings"] = k
	case "xdrive":
		return nil, errors.New("XDRIVE links need the profile editor (stage 2b)")
	}

	security := strings.ToLower(q.Get("security"))
	sni := first(q, "sni", "peer", "serverName")
	if sni == "" && net.ParseIP(server) == nil && security != "" && security != "none" {
		sni = server
	}
	fp := q.Get("fp")
	switch security {
	case "tls":
		t := map[string]any{}
		if sni != "" {
			t["serverName"] = sni
		}
		if fp != "" {
			t["fingerprint"] = fp
		}
		if alpn := splitList(q.Get("alpn")); len(alpn) > 0 {
			t["alpn"] = alpn
		}
		if truthy(first(q, "allowInsecure", "insecure")) {
			t["allowInsecure"] = true
		}
		if vcn := q.Get("vcn"); vcn != "" {
			t["verifyPeerCertByName"] = vcn
		}
		if ech := q.Get("ech"); ech != "" {
			t["echConfigList"] = ech
		}
		stream["security"] = "tls"
		stream["tlsSettings"] = t
	case "reality":
		if fp == "" {
			fp = "chrome"
		}
		r := map[string]any{"publicKey": first(q, "pbk", "publicKey"), "fingerprint": fp}
		if sni != "" {
			r["serverName"] = sni
		}
		if sid := first(q, "sid", "shortId"); sid != "" {
			r["shortId"] = sid
		}
		if spx := first(q, "spx", "spiderX"); spx != "" {
			r["spiderX"] = spx
		}
		if pqv := q.Get("pqv"); pqv != "" {
			r["mldsa65Verify"] = pqv
		}
		stream["security"] = "reality"
		stream["realitySettings"] = r
	}
	if fm := first(q, "fm", "finalmask"); fm != "" {
		var m any
		if err := json.Unmarshal([]byte(fm), &m); err != nil {
			return nil, fmt.Errorf("finalmask: %w", err)
		}
		stream["finalmask"] = m
	}
	return stream, nil
}

const xrayBridgeTag = "rawline-bridge"

func randomAuth() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// xrayRunConfig wraps one Xray outbound into the Xray config the extension runs, with the
// sing-box -> Xray SOCKS bridge (ChainBuilder.xraySocksInbound on Android) and the iOS memory policy:
// 4 KB per-connection buffers instead of Xray's default, short idle timeouts so dead streams free
// their buffers, no access log, no geo tables (AsIs routing by inbound tag only).
func xrayRunConfig(outbound map[string]any, auth string, logLevel string) map[string]any {
	proxy := map[string]any{}
	for k, v := range outbound {
		proxy[k] = v
	}
	proxy["tag"] = tagProxy
	switch logLevel {
	case "trace", "debug":
		logLevel = "debug"
	case "info":
		logLevel = "info"
	case "error", "fatal", "panic":
		logLevel = "error"
	default:
		logLevel = "warning"
	}
	return map[string]any{
		"log": map[string]any{"loglevel": logLevel, "access": "none"},
		"policy": map[string]any{
			"levels": map[string]any{"0": map[string]any{
				"handshake": 4, "connIdle": 120, "uplinkOnly": 1, "downlinkOnly": 1, "bufferSize": 4,
			}},
		},
		"inbounds": []any{map[string]any{
			"tag": xrayBridgeTag, "listen": "127.0.0.1", "port": 0, "protocol": "socks",
			"settings": map[string]any{
				"auth": "password", "udp": true, "ip": "127.0.0.1",
				"accounts": []any{map[string]any{"user": auth, "pass": auth}},
			},
		}},
		"outbounds": []any{proxy},
		"routing": map[string]any{
			"domainStrategy": "AsIs",
			"rules":          []any{map[string]any{"type": "field", "inboundTag": []any{xrayBridgeTag}, "outboundTag": tagProxy}},
		},
	}
}

// AssignBridgePort writes the loopback port picked in the extension into both sides of the bridge.
func (r *RunConfig) AssignBridgePort(port int) error {
	if r.Xray == nil {
		return nil
	}
	found := 0
	if outs, ok := r.Core["outbounds"].([]any); ok {
		for _, o := range outs {
			if m, ok := o.(map[string]any); ok && m["tag"] == tagProxy && m["type"] == "socks" {
				m["server_port"] = port
				found++
			}
		}
	}
	if ins, ok := r.Xray["inbounds"].([]any); ok {
		for _, i := range ins {
			if m, ok := i.(map[string]any); ok && m["tag"] == xrayBridgeTag {
				m["port"] = port
				found++
			}
		}
	}
	if found != 2 {
		return errors.New("xray bridge not found in config")
	}
	return nil
}

func xrayDomainStrategy(ipv6 bool) string {
	if ipv6 {
		return "UseIPv4v6"
	}
	return "UseIPv4"
}
