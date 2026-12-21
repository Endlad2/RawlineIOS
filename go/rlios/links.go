package rlios

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Profile is what the app stores per server. Outbound is a sing-box outbound (or, for WireGuard, an
// endpoint) without its tag; the config builder tags it. Native transports that are not linked into
// the iOS core yet keep their link and stay Supported=false until their stage lands.
type Profile struct {
	Name     string         `json:"name"`
	Type     string         `json:"type"`
	Link     string         `json:"link,omitempty"`
	Outbound map[string]any `json:"outbound,omitempty"`
	// Xray is an Xray outbound for links sing-box cannot carry; the extension runs it behind a
	// loopback SOCKS bridge (see xray.go).
	Xray      map[string]any `json:"xray,omitempty"`
	Endpoint  bool           `json:"endpoint,omitempty"`
	Native    bool           `json:"native,omitempty"`
	Supported bool           `json:"supported"`
	Note      string         `json:"note,omitempty"`
	// Members of a group profile: Type "chain" (traffic enters Members[0] first, leaves the last)
	// or "urltest" (the core picks the fastest member). See groups.go.
	Members []Profile `json:"members,omitempty"`
	// Carrier is a native transport's bridge config (Type names the transport); see carrier.go.
	Carrier map[string]any `json:"carrier,omitempty"`

	// TCPOnly: the transport's SOCKS bridge carries TCP alone (no UDP ASSOCIATE).
	TCPOnly bool `json:"tcp_only,omitempty"`

	// Config: the whole sing-box config of a "fullconfig" profile (fullconfig.go).
	Config map[string]any `json:"config,omitempty"`

	// Account: the profile runs on a bound account ("vk"), which the app adds when it connects.
	Account string `json:"account,omitempty"`

	needsAccount bool
}

// Schemes RawlineMobile imports that run through a native client process on Android. On iOS each
// one must become an in-process library first.
var nativeSchemes = map[string]string{}

// ParseText splits a pasted text, a QR payload or a subscription body into profiles. Base64
// subscription bodies, sing-box JSON (one outbound or a full config) and line lists are accepted.
func ParseText(text string) ([]Profile, error) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if text == "" {
		return nil, errors.New("empty input")
	}
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		if profiles, err := parseJSON(text); err == nil {
			return profiles, nil
		}
	}
	if looksLikeOvpn(text) {
		p, err := parseOvpn(text)
		if err != nil {
			return nil, fmt.Errorf("openvpn: %w", err)
		}
		p.Supported = true
		return []Profile{p}, nil
	}
	if looksLikeWGConf(text) {
		p, err := parseWGConf(strings.ReplaceAll(text, "\r\n", "\n"), "")
		if err != nil {
			return nil, err
		}
		p.Supported = true
		return []Profile{p}, nil
	}
	if looksLikeClash(text) {
		return parseClash(text)
	}
	if !strings.Contains(text, "://") {
		if decoded, ok := decodeBase64(text); ok && strings.Contains(decoded, "://") {
			text = decoded
		}
	}
	var profiles []Profile
	var failures []string
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		profile, err := ParseLink(line)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		profiles = append(profiles, profile)
	}
	if len(profiles) == 0 {
		if len(failures) > 0 {
			return nil, errors.New(failures[0])
		}
		return nil, errors.New("no profiles found")
	}
	return profiles, nil
}

// ParseLink parses one share link.
func ParseLink(link string) (Profile, error) {
	if len(link) > 13 && strings.EqualFold(link[:13], "qwdtt:config?") {
		link = "qwdtt://config?" + link[13:]
	}
	scheme, _, ok := strings.Cut(link, "://")
	if !ok {
		return Profile{}, fmt.Errorf("not a link: %.32s", link)
	}
	scheme = strings.ToLower(scheme)
	var (
		p   Profile
		err error
	)
	switch scheme {
	case "phobos":
		p, err = parsePhobos(link)
	case "vless":
		p, err = parseVLESS(link)
	case "vmess":
		p, err = parseVMess(link)
	case "trojan":
		p, err = parseTrojan(link)
	case "ss":
		p, err = parseShadowsocks(link)
	case "hysteria2", "hy2":
		p, err = parseHysteria2(link)
	case "hysteria":
		p, err = parseHysteria(link)
	case "tuic":
		p, err = parseTUIC(link)
	case "socks", "socks5", "socks4", "socks4a":
		p, err = parseSocks(link, scheme)
	case "http", "https":
		p, err = parseHTTP(link, scheme)
	case "wireguard", "wg", "awg", "amneziawg":
		p, err = parseWireGuard(link)
	case "anytls":
		p, err = parseAnyTLS(link)
	case "naive+https", "naive+quic":
		p, err = parseNaive(link)
	case "ssr":
		p, err = parseSSR(link)
	case "shadowtls":
		p, err = parseShadowTLS(link)
	case "juicity":
		p, err = parseJuicity(link)
	case "snell":
		p, err = parseSnell(link)
	case "mieru", "mierus":
		p, err = parseMieru(link)
	case "ssh":
		p, err = parseSSH(link)
	case "tt":
		p, err = parseTrustTunnel(link)
	case "qwdtt":
		p, err = parseQwdtt(link)
	case "aivpn":
		p, err = parseAivpn(link)
	case "sstp":
		p, err = parseSstp(link)
	case "freeturn":
		p, err = parseFreeturn(link)
	case "wdtt":
		p, err = parseWdtt(link)
	case "mrtt":
		p, err = parseMrtt(link)
	case "olcrtc":
		p, err = parseOlcRTC(link)
	case "openflux":
		p, err = parseOpenFlux(link)
	case "masterdns":
		p, err = parseMasterDNSLink(link)
	case "stormdns", "cottendns", "soar":
		p, err = parseWhiteDNS(link, scheme)
	case "dnst":
		p, err = parseDnst(link)
	case "csqtt":
		p, err = parseCsqtt(link)
	case "slipnet":
		p, err = parseSlipNet(link)
	case "masque":
		p, err = parseMasque(link)
	default:
		if kind, native := nativeSchemes[scheme]; native {
			return Profile{
				Name: fragmentName(link, kind), Type: kind, Link: link, Native: true,
				Note: "native transport: not linked into the iOS core yet",
			}, nil
		}
		return Profile{Name: fragmentName(link, scheme), Type: scheme, Link: link,
			Note: "link type not supported on iOS yet"}, nil
	}
	if err != nil {
		return Profile{}, fmt.Errorf("%s: %w", scheme, err)
	}
	p.Link = link
	p.Supported = true
	if p.Carrier != nil && !carrierLinked(p.Type) {
		p.Supported = false
		p.Note = "native transport: not linked into this build"
	} else if p.needsAccount {
		p.Supported = false
	}
	if p.Name == "" {
		if p.Outbound != nil {
			p.Name = fmt.Sprintf("%s %v:%v", p.Type, p.Outbound["server"], p.Outbound["server_port"])
		} else {
			p.Name = p.Type
		}
	}
	return p, nil
}

func fragmentName(link, fallback string) string {
	if i := strings.LastIndexByte(link, '#'); i >= 0 {
		if name, err := url.PathUnescape(link[i+1:]); err == nil && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	return fallback
}

func decodeBase64(s string) (string, bool) {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return string(b), true
		}
	}
	return "", false
}

// parseURL is url.Parse with the user info escaped first: base64 keys and passwords in share links
// often carry '/', which would otherwise end the authority.
func parseURL(link string) (*url.URL, error) {
	scheme, rest, ok := strings.Cut(link, "://")
	if !ok {
		return nil, errors.New("not a URL")
	}
	end := strings.IndexAny(rest, "?#")
	if end < 0 {
		end = len(rest)
	}
	if at := strings.LastIndexByte(rest[:end], '@'); at >= 0 {
		userinfo := strings.NewReplacer("/", "%2F", "%", "%25").Replace(rest[:at])
		// Keep already percent-encoded user info intact.
		if _, err := url.PathUnescape(rest[:at]); err == nil && strings.Contains(rest[:at], "%") {
			userinfo = strings.ReplaceAll(rest[:at], "/", "%2F")
		}
		rest = userinfo + rest[at:]
	}
	u, err := url.Parse(scheme + "://" + rest)
	if err != nil {
		return nil, err
	}
	// Share links carry base64 keys (WireGuard, SS 2022) in the query: '+' is a literal plus there,
	// not the form-encoding space url.Query() would make of it.
	u.RawQuery = strings.ReplaceAll(u.RawQuery, "+", "%2B")
	return u, nil
}

// userSecret is the whole user part of a link as one password: a ':' inside it belongs to the password
// (trojan, anytls, hysteria2, snell), where u.User.Username() would cut it.
func userSecret(u *url.URL) string {
	if u.User == nil {
		return ""
	}
	secret := u.User.Username()
	if pw, ok := u.User.Password(); ok {
		secret += ":" + pw
	}
	return secret
}

// hostPort splits u.Host, accepting bracketed IPv6.
func hostPort(u *url.URL, defaultPort int) (string, int, error) {
	host := u.Hostname()
	if host == "" {
		return "", 0, errors.New("missing server")
	}
	portText := u.Port()
	if portText == "" {
		if defaultPort == 0 {
			return "", 0, errors.New("missing port")
		}
		return host, defaultPort, nil
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, fmt.Errorf("bad port %q", portText)
	}
	return host, port, nil
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func splitList(v string) []string {
	var out []string
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func first(q url.Values, keys ...string) string {
	for _, k := range keys {
		if v := q.Get(k); v != "" {
			return v
		}
	}
	return ""
}

// tlsOptions maps the common v2rayN/Xray share-link TLS keys onto sing-box outbound TLS.
func tlsOptions(q url.Values, server string, forceEnabled bool) map[string]any {
	security := strings.ToLower(q.Get("security"))
	if !forceEnabled && security != "tls" && security != "reality" && security != "xtls" {
		return nil
	}
	tls := map[string]any{"enabled": true}
	sni := first(q, "sni", "peer", "serverName")
	if sni == "" && net.ParseIP(server) == nil {
		sni = server
	}
	if sni != "" {
		tls["server_name"] = sni
	}
	if truthy(first(q, "allowInsecure", "insecure", "allow_insecure", "skip-cert-verify")) {
		tls["insecure"] = true
	}
	if alpn := splitList(q.Get("alpn")); len(alpn) > 0 {
		tls["alpn"] = alpn
	}
	fp := q.Get("fp")
	if security == "reality" {
		reality := map[string]any{"enabled": true, "public_key": first(q, "pbk", "publicKey")}
		if sid := first(q, "sid", "shortId"); sid != "" {
			reality["short_id"] = sid
		}
		tls["reality"] = reality
		if fp == "" {
			fp = "chrome"
		}
	}
	if fp != "" && fp != "none" {
		tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
	}
	return tls
}

// transportOptions maps type/net + host/path/serviceName onto a sing-box V2Ray transport.
// ok=false means the transport needs Xray (xhttp/splithttp/kcp/quic), which is a later stage.
func transportOptions(network, host, path, serviceName, headerType string) (map[string]any, bool) {
	switch strings.ToLower(network) {
	case "", "tcp", "raw":
		if strings.EqualFold(headerType, "http") {
			t := map[string]any{"type": "http"}
			if host != "" {
				t["host"] = splitList(host)
			}
			if path != "" {
				t["path"] = path
			}
			return t, true
		}
		return nil, true
	case "ws", "websocket":
		t := map[string]any{"type": "ws"}
		if path != "" {
			p, ed := splitEarlyData(path)
			t["path"] = p
			if ed > 0 {
				t["max_early_data"] = ed
				t["early_data_header_name"] = "Sec-WebSocket-Protocol"
			}
		}
		if host != "" {
			t["headers"] = map[string]any{"Host": host}
		}
		return t, true
	case "grpc":
		t := map[string]any{"type": "grpc"}
		if serviceName == "" {
			serviceName = path
		}
		if serviceName != "" {
			t["service_name"] = serviceName
		}
		return t, true
	case "h2", "http":
		t := map[string]any{"type": "http"}
		if host != "" {
			t["host"] = splitList(host)
		}
		if path != "" {
			t["path"] = path
		}
		return t, true
	case "httpupgrade":
		t := map[string]any{"type": "httpupgrade"}
		if host != "" {
			t["host"] = host
		}
		if path != "" {
			t["path"] = path
		}
		return t, true
	}
	return nil, false
}

func splitEarlyData(path string) (string, int) {
	u, err := url.Parse(path)
	if err != nil {
		return path, 0
	}
	q := u.Query()
	ed, _ := strconv.Atoi(q.Get("ed"))
	if ed <= 0 {
		return path, 0
	}
	q.Del("ed")
	u.RawQuery = q.Encode()
	return u.String(), ed
}

func parseVLESS(link string) (Profile, error) { return parseVLESSWith(link, true) }

func parseVLESSWith(link string, realityToXray bool) (Profile, error) {
	u, err := parseURL(link)
	if err != nil {
		return Profile{}, err
	}
	server, port, err := hostPort(u, 443)
	if err != nil {
		return Profile{}, err
	}
	q := u.Query()
	if vlessEngineXray(q, realityToXray) {
		x, err := xrayVLESSOutbound(u, q, server, port)
		if err != nil {
			return Profile{}, err
		}
		return Profile{Name: fragmentName(link, ""), Type: "vless", Xray: x,
			Note: "Xray: " + normalizeXrayNetwork(firstNonEmpty(first(q, "type", "net"), "raw"))}, nil
	}
	out := map[string]any{"type": "vless", "server": server, "server_port": port, "uuid": u.User.Username()}
	if flow := q.Get("flow"); flow != "" {
		out["flow"] = flow
	}
	if pe := q.Get("packetEncoding"); pe != "" {
		out["packet_encoding"] = pe
	} else {
		out["packet_encoding"] = "xudp"
	}
	if tls := tlsOptions(q, server, false); tls != nil {
		out["tls"] = tls
	}
	transport, ok := transportOptions(first(q, "type", "net"), q.Get("host"), q.Get("path"), q.Get("serviceName"), q.Get("headerType"))
	p := Profile{Name: fragmentName(link, ""), Type: "vless", Outbound: out}
	if !ok {
		return Profile{}, fmt.Errorf("transport %q is not supported", q.Get("type"))
	}
	if transport != nil {
		out["transport"] = transport
	}
	return p, nil
}

func parseVMess(link string) (Profile, error) {
	body := link[len("vmess://"):]
	if i := strings.IndexByte(body, '#'); i >= 0 {
		body = body[:i]
	}
	decoded, ok := decodeBase64(body)
	if !ok {
		// Some clients export vmess in the vless-like URI form.
		u, err := parseURL(link)
		if err != nil {
			return Profile{}, errors.New("bad base64")
		}
		server, port, err := hostPort(u, 443)
		if err != nil {
			return Profile{}, err
		}
		q := u.Query()
		out := map[string]any{"type": "vmess", "server": server, "server_port": port, "uuid": u.User.Username(), "security": "auto"}
		if tls := tlsOptions(q, server, false); tls != nil {
			out["tls"] = tls
		}
		if t, ok := transportOptions(q.Get("type"), q.Get("host"), q.Get("path"), q.Get("serviceName"), q.Get("headerType")); ok && t != nil {
			out["transport"] = t
		}
		return Profile{Name: fragmentName(link, ""), Type: "vmess", Outbound: out}, nil
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(decoded), &v); err != nil {
		return Profile{}, err
	}
	str := func(k string) string {
		switch x := v[k].(type) {
		case string:
			return x
		case float64:
			return strconv.Itoa(int(x))
		}
		return ""
	}
	server := str("add")
	port, _ := strconv.Atoi(str("port"))
	if server == "" || port <= 0 {
		return Profile{}, errors.New("missing server")
	}
	security := str("scy")
	if security == "" {
		security = "auto"
	}
	out := map[string]any{"type": "vmess", "server": server, "server_port": port, "uuid": str("id"), "security": security}
	if aid, _ := strconv.Atoi(str("aid")); aid > 0 {
		out["alter_id"] = aid
	}
	q := url.Values{}
	q.Set("security", str("tls"))
	q.Set("sni", str("sni"))
	q.Set("alpn", str("alpn"))
	q.Set("fp", str("fp"))
	if tls := tlsOptions(q, server, false); tls != nil {
		out["tls"] = tls
	}
	t, ok := transportOptions(str("net"), str("host"), str("path"), str("path"), str("type"))
	if !ok {
		return Profile{}, fmt.Errorf("transport %q needs the Xray core (later stage)", str("net"))
	}
	if t != nil {
		out["transport"] = t
	}
	return Profile{Name: str("ps"), Type: "vmess", Outbound: out}, nil
}

func parseTrojan(link string) (Profile, error) {
	u, err := parseURL(link)
	if err != nil {
		return Profile{}, err
	}
	server, port, err := hostPort(u, 443)
	if err != nil {
		return Profile{}, err
	}
	q := u.Query()
	out := map[string]any{"type": "trojan", "server": server, "server_port": port, "password": userSecret(u)}
	if !strings.EqualFold(q.Get("security"), "none") {
		if q.Get("security") == "" {
			q.Set("security", "tls")
		}
		out["tls"] = tlsOptions(q, server, true)
	}
	t, ok := transportOptions(q.Get("type"), q.Get("host"), q.Get("path"), q.Get("serviceName"), q.Get("headerType"))
	if !ok {
		return Profile{}, fmt.Errorf("transport %q needs the Xray core (later stage)", q.Get("type"))
	}
	if t != nil {
		out["transport"] = t
	}
	return Profile{Name: fragmentName(link, ""), Type: "trojan", Outbound: out}, nil
}

func parseShadowsocks(link string) (Profile, error) {
	name := fragmentName(link, "")
	body := link[len("ss://"):]
	if i := strings.IndexByte(body, '#'); i >= 0 {
		body = body[:i]
	}
	// Legacy form: ss://base64(method:password@host:port)
	if !strings.Contains(body, "@") {
		query := ""
		if i := strings.IndexByte(body, '?'); i >= 0 {
			body, query = body[:i], body[i:]
		}
		decoded, ok := decodeBase64(strings.TrimSuffix(body, "/"))
		if !ok {
			return Profile{}, errors.New("bad base64")
		}
		body = decoded + query
	}
	u, err := parseURL("ss://" + body)
	if err != nil {
		return Profile{}, err
	}
	server, port, err := hostPort(u, 0)
	if err != nil {
		return Profile{}, err
	}
	var method, password string
	if pw, has := u.User.Password(); has {
		method, password = u.User.Username(), pw
	} else {
		decoded, ok := decodeBase64(u.User.Username())
		if !ok {
			return Profile{}, errors.New("bad user info")
		}
		method, password, _ = strings.Cut(decoded, ":")
	}
	if method == "" {
		return Profile{}, errors.New("missing method")
	}
	out := map[string]any{"type": "shadowsocks", "server": server, "server_port": port, "method": method, "password": password}
	if plugin := u.Query().Get("plugin"); plugin != "" {
		name, opts, _ := strings.Cut(plugin, ";")
		switch name {
		case "simple-obfs", "obfs-local":
			name = "obfs-local"
		case "v2ray-plugin":
		default:
			return Profile{}, fmt.Errorf("plugin %q is not supported", name)
		}
		out["plugin"] = name
		out["plugin_opts"] = opts
	}
	return Profile{Name: name, Type: "shadowsocks", Outbound: out}, nil
}

var portRange = regexp.MustCompile(`^([^?#]*@)?(\[[^\]]+\]|[^:/?#\[]+):(\d+)-(\d+)`)

func parseHysteria2(link string) (Profile, error) {
	// Port hopping: hy2://auth@host:1000-2000 (net/url rejects the range) or mport=.
	var hop string
	scheme, rest, _ := strings.Cut(link, "://")
	if m := portRange.FindStringSubmatchIndex(rest); m != nil {
		hop = rest[m[6]:m[7]] + ":" + rest[m[8]:m[9]]
		rest = rest[:m[6]] + rest[m[6]:m[7]] + rest[m[9]:]
		link = scheme + "://" + rest
	}
	u, err := parseURL(link)
	if err != nil {
		return Profile{}, err
	}
	q := u.Query()
	server, port, err := hostPort(u, 443)
	if err != nil {
		return Profile{}, err
	}
	password := userSecret(u)
	out := map[string]any{"type": "hysteria2", "server": server, "server_port": port, "password": password}
	if m := q.Get("mport"); m != "" {
		hop = strings.ReplaceAll(m, "-", ":")
	}
	if hop != "" {
		out["server_ports"] = splitList(hop)
	}
	if obfs := q.Get("obfs"); obfs != "" && obfs != "none" {
		out["obfs"] = map[string]any{"type": obfs, "password": q.Get("obfs-password")}
	}
	if up := q.Get("upmbps"); up != "" {
		out["up_mbps"], _ = strconv.Atoi(up)
	}
	if down := q.Get("downmbps"); down != "" {
		out["down_mbps"], _ = strconv.Atoi(down)
	}
	out["tls"] = tlsOptions(q, server, true)
	return Profile{Name: fragmentName(link, ""), Type: "hysteria2", Outbound: out}, nil
}

func parseHysteria(link string) (Profile, error) {
	u, err := parseURL(link)
	if err != nil {
		return Profile{}, err
	}
	server, port, err := hostPort(u, 443)
	if err != nil {
		return Profile{}, err
	}
	q := u.Query()
	out := map[string]any{"type": "hysteria", "server": server, "server_port": port}
	up, _ := strconv.Atoi(first(q, "upmbps", "up"))
	down, _ := strconv.Atoi(first(q, "downmbps", "down"))
	if up <= 0 {
		up = 10
	}
	if down <= 0 {
		down = 50
	}
	out["up_mbps"], out["down_mbps"] = up, down
	if auth := first(q, "auth", "auth_str"); auth != "" {
		out["auth_str"] = auth
	}
	if obfs := first(q, "obfsParam", "obfs-password"); obfs != "" {
		out["obfs"] = obfs
	}
	tls := tlsOptions(q, server, true)
	if peer := q.Get("peer"); peer != "" {
		tls["server_name"] = peer
	}
	out["tls"] = tls
	return Profile{Name: fragmentName(link, ""), Type: "hysteria", Outbound: out}, nil
}

func parseTUIC(link string) (Profile, error) {
	u, err := parseURL(link)
	if err != nil {
		return Profile{}, err
	}
	server, port, err := hostPort(u, 443)
	if err != nil {
		return Profile{}, err
	}
	q := u.Query()
	password, _ := u.User.Password()
	out := map[string]any{"type": "tuic", "server": server, "server_port": port, "uuid": u.User.Username(), "password": password}
	if cc := first(q, "congestion_control", "congestion"); cc != "" {
		out["congestion_control"] = cc
	}
	if mode := q.Get("udp_relay_mode"); mode != "" {
		out["udp_relay_mode"] = mode
	}
	if truthy(q.Get("reduce_rtt")) {
		out["zero_rtt_handshake"] = true
	}
	tls := tlsOptions(q, server, true)
	if truthy(q.Get("disable_sni")) {
		tls["disable_sni"] = true
	}
	out["tls"] = tls
	return Profile{Name: fragmentName(link, ""), Type: "tuic", Outbound: out}, nil
}

func parseSocks(link, scheme string) (Profile, error) {
	u, err := parseURL(link)
	if err != nil {
		return Profile{}, err
	}
	server, port, err := hostPort(u, 1080)
	if err != nil {
		return Profile{}, err
	}
	version := "5"
	switch scheme {
	case "socks4":
		version = "4"
	case "socks4a":
		version = "4a"
	}
	q := u.Query()
	// socks::ParseFromLink (RawlineMobile Socks.kt): ?version= wins over the scheme; anything but 4 and 4a is 5.
	if v := strings.ToLower(strings.TrimSpace(q.Get("version"))); q.Has("version") {
		switch v {
		case "4", "4a":
			version = v
		default:
			version = "5"
		}
	}
	out := map[string]any{"type": "socks", "server": server, "server_port": port, "version": version}
	// uot=true or a positive number: UDP over TCP, the core's udp_over_tcp (Socks.build). SOCKS4 carries no
	// UDP at all, so it stays off there.
	uot := strings.TrimSpace(q.Get("uot"))
	if n, err := strconv.Atoi(uot); (uot == "true" || (err == nil && n > 0)) && version == "5" {
		out["udp_over_tcp"] = true
	}
	if u.User != nil {
		user := u.User.Username()
		pass, hasPass := u.User.Password()
		if !hasPass {
			if decoded, ok := decodeBase64(user); ok && strings.Contains(decoded, ":") {
				user, pass, _ = strings.Cut(decoded, ":")
			}
		}
		if user != "" {
			out["username"] = user
			out["password"] = pass
		}
	}
	return Profile{Name: fragmentName(link, ""), Type: "socks", Outbound: out}, nil
}

// ErrSubscriptionURL marks an http(s) link with a path: a subscription to fetch, not a proxy.
var ErrSubscriptionURL = errors.New("subscription URL")

func parseHTTP(link, scheme string) (Profile, error) {
	u, err := parseURL(link)
	if err != nil {
		return Profile{}, err
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Port() == "" {
		return Profile{}, ErrSubscriptionURL
	}
	server, port, err := hostPort(u, 0)
	if err != nil {
		return Profile{}, err
	}
	out := map[string]any{"type": "http", "server": server, "server_port": port}
	if u.User != nil {
		out["username"] = u.User.Username()
		if pw, ok := u.User.Password(); ok {
			out["password"] = pw
		}
	}
	if scheme == "https" {
		out["tls"] = tlsOptions(u.Query(), server, true)
	}
	return Profile{Name: fragmentName(link, ""), Type: "http", Outbound: out}, nil
}

func parseWireGuard(link string) (Profile, error) {
	u, err := parseURL(link)
	if err != nil {
		return Profile{}, err
	}
	server, port, err := hostPort(u, 51820)
	if err != nil {
		return Profile{}, err
	}
	q := u.Query()
	privateKey := u.User.Username()
	if privateKey == "" {
		privateKey = first(q, "privatekey", "private_key", "secretKey")
	}
	if privateKey == "" {
		return Profile{}, errors.New("missing private key")
	}
	addresses := splitList(first(q, "address", "ip"))
	if len(addresses) == 0 {
		return Profile{}, errors.New("missing address")
	}
	for i, a := range addresses {
		if !strings.Contains(a, "/") {
			if ip := net.ParseIP(a); ip != nil && ip.To4() == nil {
				addresses[i] = a + "/128"
			} else {
				addresses[i] = a + "/32"
			}
		}
	}
	peer := map[string]any{
		"address":     server,
		"port":        port,
		"public_key":  first(q, "publickey", "public_key", "publicKey"),
		"allowed_ips": []string{"0.0.0.0/0", "::/0"},
	}
	if psk := first(q, "presharedkey", "pre_shared_key", "psk"); psk != "" {
		peer["pre_shared_key"] = psk
	}
	if reserved := splitList(q.Get("reserved")); len(reserved) == 3 {
		var r []int
		for _, s := range reserved {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 || n > 255 {
				r = nil
				break
			}
			r = append(r, n)
		}
		if r != nil {
			peer["reserved"] = r
		}
	}
	if ka, _ := strconv.Atoi(first(q, "keepalive", "persistent_keepalive_interval")); ka > 0 {
		peer["persistent_keepalive_interval"] = ka
	}
	out := map[string]any{"type": "wireguard", "address": addresses, "private_key": privateKey, "peers": []any{peer}}
	if mtu, _ := strconv.Atoi(q.Get("mtu")); mtu > 0 {
		out["mtu"] = mtu
	}
	// AmneziaWG parameters (the throneproj sing-box fork's amnezia_wg block).
	awg := map[string]any{}
	for _, k := range []string{"jc", "jmin", "jmax", "s1", "s2", "s3", "s4"} {
		if n, err := strconv.Atoi(q.Get(k)); err == nil {
			awg[k] = n
		}
	}
	for _, k := range []string{"h1", "h2", "h3", "h4", "i1", "i2", "i3", "i4", "i5"} {
		if v := q.Get(k); v != "" {
			awg[k] = v
		}
	}
	typ := "wireguard"
	if len(awg) > 0 {
		out["amnezia_wg"] = awg
		typ = "amneziawg"
	}
	return Profile{Name: fragmentName(link, ""), Type: typ, Outbound: out, Endpoint: true}, nil
}

func parseAnyTLS(link string) (Profile, error) {
	u, err := parseURL(link)
	if err != nil {
		return Profile{}, err
	}
	server, port, err := hostPort(u, 443)
	if err != nil {
		return Profile{}, err
	}
	out := map[string]any{"type": "anytls", "server": server, "server_port": port, "password": userSecret(u)}
	out["tls"] = tlsOptions(u.Query(), server, true)
	return Profile{Name: fragmentName(link, ""), Type: "anytls", Outbound: out}, nil
}

var proxyTypes = map[string]bool{
	"vless": true, "vmess": true, "trojan": true, "shadowsocks": true, "shadowsocksr": true, "hysteria": true,
	"hysteria2": true, "tuic": true, "socks": true, "http": true, "wireguard": true, "anytls": true,
	"shadowtls": true, "naive": true, "ssh": true, "mieru": true, "snell": true, "juicity": true,
	"openvpn": true, "openconnect": true, "masque": true, "dnstt": true, "masterdns": true, "trusttunnel": true,
	"phobos": true,
}

var xrayProxyProtocols = map[string]bool{
	"vless": true, "vmess": true, "trojan": true, "shadowsocks": true, "socks": true, "http": true,
	"wireguard": true, "hysteria": true,
}

// parseJSON accepts one sing-box outbound, a list of them, or a config with outbounds/endpoints.
func parseJSON(text string) ([]Profile, error) {
	var raw any
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return nil, err
	}
	var items []any
	switch v := raw.(type) {
	case []any:
		items = v
	case map[string]any:
		if outs, ok := v["outbounds"].([]any); ok {
			// The original S3 Bypass app's Xray config: its fedarisha outbound, named by remarks.
			for _, o := range outs {
				if m, ok := o.(map[string]any); ok && m["protocol"] == "fedarisha" {
					name, _ := v["remarks"].(string)
					if tag, _ := m["tag"].(string); name == "" && tag != "proxy" {
						name = tag
					}
					settings, _ := m["settings"].(map[string]any)
					p, err := s3BypassProfile(name, settings)
					if err != nil {
						return nil, err
					}
					return []Profile{p}, nil
				}
			}
			items = append(items, outs...)
			if eps, ok := v["endpoints"].([]any); ok {
				items = append(items, eps...)
			}
		} else {
			items = []any{v}
		}
	}
	var profiles []Profile
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if protocol, ok := obj["protocol"].(string); ok && obj["type"] == nil {
			if !xrayProxyProtocols[protocol] {
				continue
			}
			name, _ := obj["tag"].(string)
			delete(obj, "tag")
			profiles = append(profiles, Profile{Name: firstNonEmpty(name, protocol), Type: protocol, Xray: obj, Supported: true, Note: "Xray"})
			continue
		}
		typ, _ := obj["type"].(string)
		if typ == "olcrtc" {
			p, err := parseOlcRTCJSON(obj)
			if err != nil {
				return nil, err
			}
			profiles = append(profiles, p)
			continue
		}
		if typ == "s3bypass" {
			name, _ := obj["name"].(string)
			p, err := s3BypassProfile(firstNonEmpty(name, str(obj["tag"])), obj)
			if err != nil {
				return nil, err
			}
			profiles = append(profiles, p)
			continue
		}
		if !proxyTypes[typ] {
			continue
		}
		name, _ := obj["tag"].(string)
		if name == "" {
			name = typ
		}
		delete(obj, "tag")
		delete(obj, "detour")
		profiles = append(profiles, Profile{Name: name, Type: typ, Outbound: obj, Endpoint: typ == "wireguard", Supported: true})
	}
	if len(profiles) == 0 {
		return nil, errors.New("no outbounds in JSON")
	}
	return profiles, nil
}
