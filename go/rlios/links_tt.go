package rlios

import (
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net"
	"strconv"
	"strings"
)

// parseTrustTunnelDeepLink reads the official deep link tt://?<base64url TLV> (TrustTunnel DEEP_LINK.md, as
// RawlineMobile's TrustTunnel.parseFromDeepLink): QUIC varint tags and lengths; 0x00 version (≤ 2), 0x01 SNI,
// 0x02 first host[:port], 0x03 custom SNI, 0x05/0x06 credentials, 0x07 insecure, 0x08 DER chain, 0x09 QUIC
// when 2, 0x0A anti-DPI (TLS fragment), 0x0B client random, 0x0C name, 0x0E subscription URL (https only),
// 0x0F client random auth key. Other tags are skipped.
func parseTrustTunnelDeepLink(payload string) (Profile, error) {
	payload = strings.TrimRight(strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimSpace(payload)), "=")
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || len(data) == 0 {
		return Profile{}, errors.New("TrustTunnel: bad deep link")
	}
	varint := func(b []byte, pos int) (uint64, int, bool) {
		if pos >= len(b) {
			return 0, pos, false
		}
		n := 1 << (b[pos] >> 6)
		if pos+n > len(b) {
			return 0, pos, false
		}
		v := uint64(b[pos] & 0x3f)
		for i := 1; i < n; i++ {
			v = v<<8 | uint64(b[pos+i])
		}
		return v, pos + n, true
	}
	out := map[string]any{"type": "trusttunnel"}
	tls := map[string]any{"enabled": true}
	name, server, port := "", "", 443
	for pos := 0; pos < len(data); {
		tag, next, ok := varint(data, pos)
		if !ok {
			return Profile{}, errors.New("TrustTunnel: bad deep link")
		}
		length, next, ok := varint(data, next)
		if !ok || length > uint64(len(data)-next) {
			return Profile{}, errors.New("TrustTunnel: bad deep link")
		}
		value := data[next : next+int(length)]
		pos = next + int(length)
		text := string(value)
		flag := len(value) > 0 && value[0] != 0
		switch tag {
		case 0x00:
			if v, _, ok := varint(value, 0); !ok || v > 2 {
				return Profile{}, errors.New("TrustTunnel: unsupported deep link version")
			}
		case 0x01:
			tls["server_name"] = text
		case 0x02:
			if server != "" {
				continue // a profile has one server
			}
			host, p, err := net.SplitHostPort(text)
			if err != nil {
				host, p = strings.Trim(text, "[]"), "443"
			}
			if port, err = strconv.Atoi(p); err != nil || host == "" || port < 1 || port > 65535 {
				return Profile{}, errors.New("TrustTunnel: bad address")
			}
			server = host
		case 0x03:
			if v := strings.TrimSpace(text); v != "" {
				out["custom_sni"] = v
			}
		case 0x05:
			out["username"] = text
		case 0x06:
			out["password"] = text
		case 0x07:
			if flag {
				tls["insecure"] = true
			}
		case 0x08:
			var certs []string
			for rest := value; len(rest) > 0; {
				n, ok := derLength(rest)
				if !ok {
					return Profile{}, errors.New("TrustTunnel: bad certificate")
				}
				certs = append(certs, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rest[:n]})))
				rest = rest[n:]
			}
			tls["certificate"] = certs
		case 0x09:
			if len(value) > 0 && value[0] == 2 {
				out["quic"] = true
			}
		case 0x0A:
			if flag {
				tls["fragment"] = true
			}
		case 0x0B:
			if v := strings.TrimSpace(text); v != "" {
				out["client_random"] = v
			}
		case 0x0C:
			name = text
		case 0x0E:
			if !strings.HasPrefix(text, "https://") {
				return Profile{}, errors.New("TrustTunnel: subscription URL must be https")
			}
		case 0x0F:
			if v := strings.TrimSpace(text); v != "" {
				out["client_random_auth_key"] = v
			}
		}
	}
	if out["client_random_auth_key"] != nil {
		delete(out, "client_random")
	}
	if server == "" || tls["server_name"] == nil || tls["server_name"] == "" || str(out["username"]) == "" || str(out["password"]) == "" {
		return Profile{}, errors.New("TrustTunnel: the deep link lacks the address, SNI or credentials")
	}
	out["server"], out["server_port"], out["tls"] = server, port, tls
	return Profile{Name: firstNonEmpty(name, "TrustTunnel "+server), Type: "trusttunnel", Outbound: out}, nil
}

// derLength is the size of the DER SEQUENCE at the start of b.
func derLength(b []byte) (int, bool) {
	if len(b) < 2 || b[0] != 0x30 {
		return 0, false
	}
	header, length := 2, int(b[1])
	if length&0x80 != 0 {
		n := length & 0x7f
		if n == 0 || n > 4 || len(b) < 2+n {
			return 0, false
		}
		length = 0
		for i := 0; i < n; i++ {
			length = length<<8 | int(b[2+i])
		}
		header += n
	}
	if header+length > len(b) {
		return 0, false
	}
	return header + length, true
}
