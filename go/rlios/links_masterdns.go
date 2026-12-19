package rlios

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// masterdns:// as RawlineMobile's MasterDns.parseFromLink: v1/<base64url TOML> (lucx-ui), v1?… (yptun) and
// base64 profile JSON (whitedns/masterdns/stormdns.profile, version 1). dnst://…/masterdns/… is links_dns.go.

var (
	masterDNSCompressions = []string{"off", "zstd", "lz4", "zlib"}
	// RESOLVER_BALANCING_STRATEGY ids: 0 and 2 are both round robin.
	masterDNSBalancing = []string{"round_robin", "random", "round_robin", "least_loss", "lowest_latency", "hybrid",
		"loss_then_latency", "least_loss_top_random", "least_loss_top_round_robin"}
	masterDNSSeparators = regexp.MustCompile(`[,;\s]+`)
)

func masterDNSSplit(s string) []string {
	var out []string
	for _, p := range masterDNSSeparators.Split(s, -1) {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func masterDNSDomains(items []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range items {
		d = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d), "."))
		if d != "" && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

// masterDNSMethod reads DATA_ENCRYPTION_METHOD (an id; empty is XOR).
func masterDNSMethod(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "xor", nil
	}
	id, err := strconv.Atoi(strings.TrimSuffix(v, ".0"))
	if err != nil || id < 0 || id >= len(masterDNSMethods) {
		return "", errors.New("MasterDNS: unknown encryption method " + v)
	}
	return masterDNSMethods[id], nil
}

// masterDNSID maps an id to a name; an invalid id is skipped (ok false), as the original warns and keeps the default.
func masterDNSID(v string, names []string, zeroIsDefault bool) (string, bool) {
	id, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(v), ".0"))
	if err != nil || id < 0 || id >= len(names) {
		return "", false
	}
	if zeroIsDefault && id == 0 {
		return "", false
	}
	return names[id], true
}

func masterDNSCount(v string, lo, hi int) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(v), ".0"))
	return n, err == nil && n >= lo && n <= hi
}

// masterDNSResolverList: host[:port], system and ranges of up to 65536 hosts; URLs are DNSTT's only.
func masterDNSResolverList(lines []string) ([]string, error) {
	var out []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		case strings.EqualFold(line, "system"):
			out = append(out, "system")
			continue
		case strings.Contains(line, "://"):
			return nil, errors.New("MasterDNS: resolver " + line + " must be an address, not a URL")
		}
		if r, isRange, err := parseResolverRange(line); isRange {
			if err == nil {
				err = r.checkLimit(masterDNSRangeHosts, line)
			}
			if err != nil {
				return nil, err
			}
			out = append(out, r.text())
			continue
		}
		out = append(out, line)
	}
	if len(out) == 0 {
		out = []string{"system"}
	}
	return out, nil
}

func parseMasterDNSLink(link string) (Profile, error) {
	rest := strings.TrimSpace(link[strings.Index(link, "://")+3:])
	low := strings.ToLower(rest)
	switch {
	case strings.HasPrefix(low, "v1/"):
		return parseMasterDNSToml(rest[3:])
	case low == "v1" || strings.HasPrefix(low, "v1?") || strings.HasPrefix(low, "v1#"):
		return parseMasterDNSYptun(rest[2:])
	}
	return parseMasterDNSProfile(rest)
}

func masterDNSOut(domains []string, method, key, mode string) map[string]any {
	out := map[string]any{"type": "masterdns", "domain": domains, "encryption_method": method, "mode": mode}
	if key != "" {
		out["encryption_key"] = key
	}
	return out
}

func cutName(s string) (body, name string) {
	if i := strings.IndexByte(s, '#'); i >= 0 {
		name, _ = url.PathUnescape(s[i+1:])
		return s[:i], strings.TrimSpace(name)
	}
	return s, ""
}

// yptun: v1?domains=&key=&enc=&resolvers=[&bal=][&dup=]#name; lists split on commas, semicolons or spaces.
func parseMasterDNSYptun(text string) (Profile, error) {
	body, name := cutName(text)
	q := map[string]string{}
	for _, pair := range strings.Split(strings.TrimPrefix(body, "?"), "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		k, _ = url.QueryUnescape(k)
		v, _ = url.QueryUnescape(v)
		k = strings.ToLower(strings.TrimSpace(k))
		if _, dup := q[k]; !dup {
			q[k] = v
		}
	}
	method, err := masterDNSMethod(q["enc"])
	if err != nil {
		return Profile{}, err
	}
	domains := masterDNSDomains(masterDNSSplit(q["domains"]))
	if len(domains) == 0 {
		return Profile{}, errors.New("MasterDNS: no domain")
	}
	out := masterDNSOut(domains, method, q["key"], "socks5")
	resolvers, err := masterDNSResolverList(masterDNSSplit(q["resolvers"]))
	if err != nil {
		return Profile{}, err
	}
	out["resolvers"] = resolvers
	if b, ok := masterDNSID(q["bal"], masterDNSBalancing, true); ok {
		out["balancing_strategy"] = b
	}
	if n, ok := masterDNSCount(q["dup"], 1, 10); ok {
		out["packet_duplication"] = n
	}
	return Profile{Name: firstNonEmpty(name, "MasterDNS "+domains[0]), Type: "masterdns", Outbound: out}, nil
}

// The WhiteDNS / Hidden-Node profile JSON (schema version 1).
func parseMasterDNSProfile(text string) (Profile, error) {
	if i := strings.IndexAny(text, "#?"); i >= 0 {
		text = text[:i]
	}
	raw, err := decodeB64(strings.TrimSpace(text))
	if err != nil {
		return Profile{}, errors.New("MasterDNS: damaged link")
	}
	var root struct {
		Schema  string          `json:"schema"`
		Version json.RawMessage `json:"version"`
		Profile struct {
			Name   string         `json:"name"`
			Server map[string]any `json:"server"`
		} `json:"profile"`
	}
	if json.Unmarshal(raw, &root) != nil {
		return Profile{}, errors.New("MasterDNS: damaged link")
	}
	switch strings.ToLower(strings.TrimSpace(root.Schema)) {
	case "whitedns.profile", "masterdns.profile", "stormdns.profile":
	default:
		return Profile{}, errors.New("MasterDNS: unknown profile format")
	}
	if v := strings.Trim(string(root.Version), `" `); v != "1" {
		return Profile{}, errors.New("MasterDNS: unsupported profile version " + v)
	}
	srv := root.Profile.Server
	pick := func(snake, camel string) any {
		if v, ok := srv[snake]; ok {
			return v
		}
		return srv[camel]
	}
	var items []string
	if d, ok := srv["domain"].(string); ok {
		items = append(items, d)
	}
	if list, ok := srv["domains"].([]any); ok {
		for _, d := range list {
			items = append(items, str(d))
		}
	}
	domains := masterDNSDomains(items)
	if len(domains) == 0 {
		return Profile{}, errors.New("MasterDNS: no domain")
	}
	methodText := ""
	switch m := pick("encryption_method", "encryptionMethod").(type) {
	case float64:
		methodText = strconv.Itoa(int(m))
	case string:
		methodText = m
	}
	method, err := masterDNSMethod(methodText)
	if err != nil {
		return Profile{}, err
	}
	key, _ := pick("encryption_key", "encryptionKey").(string)
	out := masterDNSOut(domains, method, key, "socks5")
	out["resolvers"] = []string{"system"}
	return Profile{Name: firstNonEmpty(strings.TrimSpace(root.Profile.Name), "MasterDNS "+domains[0]), Type: "masterdns", Outbound: out}, nil
}

// lucx-ui: v1/<base64url of the client TOML>, which never carries resolvers.
func parseMasterDNSToml(text string) (Profile, error) {
	body, name := cutName(text)
	raw, err := decodeB64(strings.TrimSpace(body))
	if err != nil {
		return Profile{}, errors.New("MasterDNS: damaged link")
	}
	values, order, ok := readMasterDNSToml(string(raw))
	if !ok {
		return Profile{}, errors.New("MasterDNS: unreadable client config")
	}
	var domains []string
	method, key, mode := "xor", "", "socks5"
	extra := map[string]any{}
	mtu := map[string]any{}
	for _, k := range order {
		v := values[k]
		vt := strings.TrimSpace(tomlText(v))
		switch strings.ToUpper(k) {
		case "DOMAINS":
			if list, ok := v.([]any); ok {
				var items []string
				for _, x := range list {
					if s, ok := x.(string); ok {
						items = append(items, s)
					}
				}
				domains = masterDNSDomains(items)
			} else {
				domains = masterDNSDomains(masterDNSSplit(vt))
			}
		case "DATA_ENCRYPTION_METHOD":
			if method, err = masterDNSMethod(vt); err != nil {
				return Profile{}, err
			}
		case "ENCRYPTION_KEY":
			key = tomlText(v)
		case "PROTOCOL_TYPE":
			switch strings.ToUpper(vt) {
			case "SOCKS5":
				mode = "socks5"
			case "TCP":
				mode = "tcp"
			default:
				return Profile{}, errors.New("MasterDNS: unknown PROTOCOL_TYPE " + vt)
			}
		case "BASE_ENCODE_DATA":
			if b, ok := v.(bool); ok && b {
				extra["base64_response"] = true
			}
		case "UPLOAD_COMPRESSION_TYPE":
			if s, ok := masterDNSID(vt, masterDNSCompressions, false); ok {
				extra["upload_compression"] = s
			}
		case "DOWNLOAD_COMPRESSION_TYPE":
			if s, ok := masterDNSID(vt, masterDNSCompressions, false); ok {
				extra["download_compression"] = s
			}
		case "RESOLVER_BALANCING_STRATEGY":
			if s, ok := masterDNSID(vt, masterDNSBalancing, false); ok {
				extra["balancing_strategy"] = s
			}
		case "PACKET_DUPLICATION_COUNT":
			if n, ok := masterDNSCount(vt, 1, 10); ok {
				extra["packet_duplication"] = n
			}
		case "SETUP_PACKET_DUPLICATION_COUNT":
			if n, ok := masterDNSCount(vt, 1, 12); ok {
				extra["setup_packet_duplication"] = n
			}
		case "MIN_UPLOAD_MTU", "MAX_UPLOAD_MTU", "MIN_DOWNLOAD_MTU", "MAX_DOWNLOAD_MTU":
			if n, ok := masterDNSCount(vt, 0, 65535); ok && n > 0 {
				f := strings.Split(strings.ToLower(k), "_")
				mtu[f[0]+"_"+f[1]] = n
			}
		case "AUTO_REMOVE_LOW_MTU_SERVERS":
			if b, ok := v.(bool); ok && !b {
				mtu["auto_remove_low"] = false
			}
		case "MTU_TEST_RETRIES":
			if n, ok := masterDNSCount(vt, 0, 1000); ok && n > 0 {
				mtu["test_retries"] = n
			}
		case "MTU_TEST_TIMEOUT":
			if f, err := strconv.ParseFloat(vt, 64); err == nil && f > 0 && f < 86400 {
				mtu["test_timeout"] = strconv.FormatFloat(f, 'g', 15, 64) + "s"
			}
		case "MTU_TEST_PARALLELISM":
			if n, ok := masterDNSCount(vt, 1, 4096); ok {
				mtu["test_parallelism"] = n
			}
		}
	}
	if len(domains) == 0 {
		return Profile{}, errors.New("MasterDNS: no domain")
	}
	out := masterDNSOut(domains, method, key, mode)
	for k, v := range extra {
		out[k] = v
	}
	if len(mtu) > 0 {
		out["mtu"] = mtu
	}
	out["resolvers"] = []string{"system"}
	return Profile{Name: firstNonEmpty(name, "MasterDNS "+domains[0]), Type: "masterdns", Outbound: out}, nil
}

func tomlText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'g', 15, 64)
	}
	return ""
}

// readMasterDNSToml reads the TOML subset MasterDnsVPN client configs use: KEY = string, number, boolean or a
// flat array of them, # comments; [section] lines are skipped. Values are string, bool, float64 or []any.
func readMasterDNSToml(text string) (map[string]any, []string, bool) {
	values, order := map[string]any{}, []string(nil)
	pos := 0
	atEnd := func() bool { return pos >= len(text) }
	skip := func(newlines bool) {
		for !atEnd() {
			c := text[pos]
			if c == '#' {
				for !atEnd() && text[pos] != '\n' {
					pos++
				}
			} else if c == ' ' || c == '\t' || c == '\r' || (newlines && c == '\n') {
				pos++
			} else {
				return
			}
		}
	}
	readString := func() (string, bool) {
		quote := text[pos]
		pos++
		var b strings.Builder
		for !atEnd() {
			c := text[pos]
			pos++
			if c == quote {
				return b.String(), true
			}
			if c == '\n' {
				return "", false
			}
			if c != '\\' || quote == '\'' {
				b.WriteByte(c)
				continue
			}
			if atEnd() {
				return "", false
			}
			e := text[pos]
			pos++
			switch e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case '"', '\\':
				b.WriteByte(e)
			case 'u', 'U':
				n := 4
				if e == 'U' {
					n = 8
				}
				if pos+n > len(text) {
					return "", false
				}
				code, err := strconv.ParseUint(text[pos:pos+n], 16, 32)
				if err != nil || code > 0x10FFFF || (code >= 0xD800 && code <= 0xDFFF) {
					return "", false
				}
				pos += n
				b.WriteRune(rune(code))
			default:
				return "", false
			}
		}
		return "", false
	}
	var readValue func(inArray bool) (any, bool)
	readValue = func(inArray bool) (any, bool) {
		skip(inArray)
		if atEnd() {
			return nil, false
		}
		switch c := text[pos]; {
		case c == '"' || c == '\'':
			return readString()
		case c == '[':
			if inArray {
				return nil, false
			}
			pos++
			arr := []any{}
			for {
				skip(true)
				if atEnd() {
					return nil, false
				}
				if text[pos] == ']' {
					break
				}
				if len(arr) >= 4096 {
					return nil, false
				}
				v, ok := readValue(true)
				if !ok {
					return nil, false
				}
				arr = append(arr, v)
				skip(true)
				if atEnd() {
					return nil, false
				}
				if text[pos] == ',' {
					pos++
				} else if text[pos] != ']' {
					return nil, false
				}
			}
			pos++
			return arr, true
		}
		start := pos
		for !atEnd() && !strings.ContainsRune(",]#\n\r\t ", rune(text[pos])) {
			pos++
		}
		word := text[start:pos]
		if word == "true" || word == "false" {
			return word == "true", true
		}
		f, err := strconv.ParseFloat(strings.ReplaceAll(word, "_", ""), 64)
		return f, err == nil
	}
	for {
		skip(true)
		if atEnd() {
			return values, order, true
		}
		if text[pos] == '[' {
			for !atEnd() && text[pos] != '\n' {
				pos++
			}
			continue
		}
		start := pos
		for !atEnd() {
			c := text[pos]
			if !(c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
				break
			}
			pos++
		}
		key := text[start:pos]
		skip(false)
		if key == "" || atEnd() || text[pos] != '=' {
			return nil, nil, false
		}
		pos++
		v, ok := readValue(false)
		if !ok {
			return nil, nil, false
		}
		skip(false)
		if !atEnd() && text[pos] != '\n' {
			return nil, nil, false
		}
		if _, seen := values[key]; !seen {
			if len(order) >= 512 {
				return nil, nil, false
			}
			order = append(order, key)
		}
		values[key] = v
	}
}
