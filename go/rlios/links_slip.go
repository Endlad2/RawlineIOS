package rlios

import (
	"errors"
	"net"
	"strconv"
	"strings"
)

// slipstreamProfile: a SlipStream DNS tunnel (slipstream-rust, in process) behind Rawline's dnstun helper,
// the same private JSON as RawlineMobile's DnsTunnel.privateConfig for type "slipstream".
func slipstreamProfile(d dnstLink, authoritative bool, keepAlive int, congestion string) (Profile, error) {
	if d.domain == "" || strings.ContainsAny(d.domain, "/ \r\n") {
		return Profile{}, errors.New("SlipStream needs a domain")
	}
	var resolvers []any
	for _, r := range d.resolvers {
		r = strings.TrimPrefix(strings.TrimSpace(r), "udp://")
		if r == "" {
			continue
		}
		if strings.Contains(r, "://") {
			return Profile{}, errors.New("SlipStream resolvers are UDP addresses")
		}
		if _, _, err := net.SplitHostPort(r); err != nil {
			r = net.JoinHostPort(strings.Trim(r, "[]"), "53")
		}
		resolvers = append(resolvers, r)
	}
	backend := map[string]any{"type": d.backend}
	switch d.backend {
	case "socks", "":
		backend["type"] = "socks"
		for k, key := range map[string]string{"user": "user", "password": "password"} {
			if v := d.params[k]; v != "" {
				backend[key] = v
			}
		}
	case "ssh":
		backend["user"], backend["password"] = d.params["user"], d.params["password"]
		if pk := strings.TrimSpace(d.params["pk"]); pk != "" {
			backend["pk"] = pk
		}
	case "shadowsocks":
		backend["method"], backend["password"] = strings.ToLower(d.params["method"]), d.params["password"]
	default:
		return Profile{}, errors.New("SlipStream backend " + d.backend + " is not supported")
	}
	cfg := map[string]any{"type": "slipstream", "domain": strings.ToLower(d.domain), "authoritative": authoritative,
		"backend": backend, "resolvers": anyList(resolvers), "system_resolvers": publicResolvers}
	if cert := strings.TrimSpace(d.params["cert"]); cert != "" {
		cfg["cert"] = cert
	}
	if keepAlive > 0 && keepAlive <= 65535 {
		cfg["keep_alive_interval"] = keepAlive
	}
	if congestion == "bbr" || congestion == "dcubic" {
		cfg["congestion_control"] = congestion
	}
	return Profile{Name: firstNonEmpty(d.tag, "SlipStream "+d.domain), Type: "slipstream", Carrier: cfg, Native: true, TCPOnly: true}, nil
}

// slipnetTypes: SlipNet's tunnel types that are DNS tunnels, by export name (DnsTunnel.SLIPNET_TYPES).
var slipnetTypes = map[string][2]string{"dnstt": {"dnstt", "socks"}, "dnstt_ssh": {"dnstt", "ssh"},
	"vaydns": {"vaydns", "socks"}, "vaydns_ssh": {"vaydns", "ssh"},
	"ss": {"slipstream", "socks"}, "slipstream_ssh": {"slipstream", "ssh"}}

// parseSlipNet reads SlipNet's export: slipnet://base64 of pipe-separated fields (new versions only append).
// DNSTT and VayDNS become the core's own outbounds; SlipStream runs in process.
func parseSlipNet(link string) (Profile, error) {
	body := strings.TrimSpace(link[len("slipnet://"):])
	if i := strings.IndexByte(body, '#'); i >= 0 {
		body = body[:i]
	}
	raw, ok := decodeBase64(body)
	if !ok {
		return Profile{}, errors.New("bad slipnet link")
	}
	f := strings.Split(raw, "|")
	if len(f) < 11 {
		return Profile{}, errors.New("bad slipnet link")
	}
	field := func(i int) string {
		if i < len(f) {
			return strings.TrimSpace(f[i])
		}
		return ""
	}
	kind, ok := slipnetTypes[field(1)]
	if !ok {
		return Profile{}, errors.New("SlipNet tunnel type " + field(1) + " is not supported")
	}
	d := dnstLink{tag: field(2), domain: field(3), transport: kind[0], backend: kind[1], params: map[string]string{}}
	authoritative := false
	resolverField := firstNonEmpty(field(4), field(37))
	for _, item := range strings.Split(resolverField, ",") {
		parts := strings.Split(item, ":")
		if len(parts) < 2 || strings.TrimSpace(parts[0]) == "" {
			continue
		}
		if len(parts) > 2 && parts[2] == "1" {
			authoritative = true
		}
		port, err := strconv.Atoi(parts[1])
		if err != nil {
			port = 53
		}
		address := net.JoinHostPort(parts[0], strconv.Itoa(port))
		switch field(22) {
		case "dot":
			address = "tls://" + address
		case "doh":
			continue
		}
		d.resolvers = append(d.resolvers, address)
	}
	if field(22) == "doh" && strings.HasPrefix(field(21), "https://") {
		d.resolvers = []string{field(21)}
	}
	if kind[1] == "ssh" {
		d.params["user"], d.params["password"] = field(15), field(16)
		if pk, ok := decodeBase64(field(24)); ok && strings.TrimSpace(pk) != "" {
			d.params["pk"] = pk
		}
	} else {
		d.params["user"], d.params["password"] = field(12), field(13)
	}
	if kind[0] == "slipstream" {
		keepAlive, _ := strconv.Atoi(field(6))
		return slipstreamProfile(d, authoritative, keepAlive, field(7))
	}
	d.params["pubkey"] = field(11)
	if kind[0] == "vaydns" {
		if field(41) == "1" {
			d.params["dnstt-compat"] = "true"
		}
		d.params["record-type"] = field(42)
		d.params["clientid-size"] = field(49)
	}
	p, err := dnsttProfile(d)
	if err == nil && p.Name == "" {
		p.Name = d.domain
	}
	return p, err
}
