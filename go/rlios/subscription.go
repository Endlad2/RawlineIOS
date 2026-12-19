package rlios

// Subscriptions as RawlineMobile handles them (group/ProviderLinks, SubscriptionCrypto, SubscriptionMetadata,
// SubscriptionNameFilter, RequestIdentity): provider links (happ://, incy://, ssconnect.app), their encrypted
// forms, Happ's encrypted responses, the provider's metadata and name filters. The key material in subcrypto/
// is public interoperability data (subcrypto/NOTICE.txt); nothing is sent to a third party.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rsa"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/chacha20poly1305"
)

//go:embed subcrypto/keys.json
var subcryptoKeys []byte

const subMaxLink = 128 * 1024

var subKeys = sync.OnceValues(func() (struct {
	HappLegacy   []string          `json:"happLegacy"`
	Happ5        map[string]string `json:"happ5"`
	IncyKey      string            `json:"incyKey"`
	HappResponse map[string]string `json:"happResponse"`
}, error) {
	var k struct {
		HappLegacy   []string          `json:"happLegacy"`
		Happ5        map[string]string `json:"happ5"`
		IncyKey      string            `json:"incyKey"`
		HappResponse map[string]string `json:"happResponse"`
	}
	err := json.Unmarshal(subcryptoKeys, &k)
	return k, err
})

func subBase64(text string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		case '-':
			return '+'
		case '_':
			return '/'
		}
		return r
	}, text)
	if len(clean)%4 == 1 {
		return nil, errors.New("invalid encrypted payload encoding")
	}
	clean = strings.TrimRight(clean, "=")
	return base64.RawStdEncoding.DecodeString(clean)
}

func utf8Text(b []byte) (string, error) {
	if !utf8.Valid(b) {
		return "", errors.New("invalid text")
	}
	return string(b), nil
}

func isHTTPURL(text string) bool {
	u, err := url.Parse(text)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil &&
		!strings.ContainsAny(text, "\r\n\x00")
}

func aesGCMOpen(key, nonce, wire []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(nonce))
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, wire, nil)
}

var rsaKeys sync.Map

func rsaKey(id, encoded string) (*rsa.PrivateKey, error) {
	if k, ok := rsaKeys.Load(id); ok {
		return k.(*rsa.PrivateKey), nil
	}
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA key")
	}
	rsaKeys.Store(id, key)
	return key, nil
}

func rsaOpen(key *rsa.PrivateKey, wire []byte) ([]byte, error) {
	if len(wire) != key.Size() {
		return nil, errors.New("bad RSA block")
	}
	return rsa.DecryptPKCS1v15(nil, key, wire)
}

func swapPairs(b []byte) []byte {
	out := append([]byte(nil), b...)
	for i := 0; i+1 < len(out); i += 2 {
		out[i], out[i+1] = out[i+1], out[i]
	}
	return out
}

type subDecoded struct{ content, name string }

func subDecrypt(provider, format, payload string) (subDecoded, error) {
	if len(payload) < 1 || len(payload) > subMaxLink {
		return subDecoded{}, errors.New("bad payload")
	}
	keys, err := subKeys()
	if err != nil {
		return subDecoded{}, err
	}
	switch {
	case provider == "incy" && format == "crypt1":
		wire, err := subBase64(strings.TrimRight(payload, "/"))
		if err != nil || len(wire) <= 28 {
			return subDecoded{}, errors.New("bad payload")
		}
		key, _ := base64.StdEncoding.DecodeString(keys.IncyKey)
		clear, err := aesGCMOpen(key, wire[:12], wire[12:])
		if err != nil {
			return subDecoded{}, err
		}
		var doc struct {
			V   int    `json:"v"`
			URL string `json:"url"`
			N   string `json:"n"`
		}
		if json.Unmarshal(clear, &doc) != nil || doc.V != 1 || !isHTTPURL(doc.URL) {
			return subDecoded{}, errors.New("bad payload")
		}
		if len([]rune(doc.N)) > 128 {
			doc.N = string([]rune(doc.N)[:128])
		}
		return subDecoded{doc.URL, doc.N}, nil
	case provider == "happ" && format == "crypt5":
		text, err := crypt5(payload, keys.Happ5)
		return subDecoded{content: text}, err
	case provider == "happ" && (format == "crypt" || format == "crypt2" || format == "crypt3" || format == "crypt4"):
		ordinal := 0
		if format != "crypt" {
			ordinal = int(format[len(format)-1]-'0') - 1
		}
		wire, err := subBase64(payload)
		if err != nil || ordinal >= len(keys.HappLegacy) {
			return subDecoded{}, errors.New("bad payload")
		}
		key, err := rsaKey("legacy"+strconv.Itoa(ordinal), keys.HappLegacy[ordinal])
		if err != nil {
			return subDecoded{}, err
		}
		size := key.Size()
		if len(wire) == 0 || len(wire)%size != 0 || len(wire)/size > 256 {
			return subDecoded{}, errors.New("bad payload")
		}
		var out []byte
		for off := 0; off < len(wire); off += size {
			part, err := rsaOpen(key, wire[off:off+size])
			if err != nil {
				return subDecoded{}, err
			}
			out = append(out, part...)
		}
		text, err := utf8Text(out)
		return subDecoded{content: text}, err
	}
	return subDecoded{}, errors.New("unsupported encrypted subscription format")
}

func crypt5(payload string, happ5 map[string]string) (string, error) {
	for _, c := range []byte(payload) {
		if c < 33 || c > 126 {
			return "", errors.New("bad payload")
		}
	}
	s := []byte(payload)
	for off := 0; off < len(s)-len(s)%4; off += 4 {
		s[off], s[off+1], s[off+2], s[off+3] = s[off+2], s[off+3], s[off], s[off+1]
	}
	if len(s) < 21 {
		return "", errors.New("bad payload")
	}
	marker := string(s[:4]) + string(s[len(s)-4:])
	encoded, ok := happ5[marker]
	if !ok {
		return "", errors.New("unsupported Happ key generation")
	}
	key, err := rsaKey(marker, encoded)
	if err != nil {
		return "", err
	}
	body := s[4 : len(s)-4]
	digit := func(b byte) bool { return b >= '0' && b <= '9' }
	for _, salted := range []bool{!digit(body[12]), digit(body[12])} {
		if text, err := crypt5Body(body, key, salted); err == nil {
			return text, nil
		}
	}
	return "", errors.New("encrypted subscription authentication failed")
}

func crypt5Body(body []byte, key *rsa.PrivateKey, salted bool) (string, error) {
	start := 12
	if salted {
		start = 22
	}
	if len(body) <= start {
		return "", errors.New("short")
	}
	end := start
	for end < len(body) && body[end] >= '0' && body[end] <= '9' {
		end++
	}
	if end == start || end-start > 7 {
		return "", errors.New("bad size")
	}
	size, _ := strconv.Atoi(string(body[start:end]))
	if size <= 0 || size >= len(body)-end-1 {
		return "", errors.New("bad size")
	}
	ciphertext, err := subBase64(string(body[end+1 : end+1+size]))
	if err != nil {
		return "", err
	}
	rsaWire, err := subBase64(string(body[end+1+size:]))
	if err != nil {
		return "", err
	}
	opened, err := rsaOpen(key, rsaWire)
	if err != nil {
		return "", err
	}
	secretText, err := utf8Text(swapPairs(opened))
	if err != nil {
		return "", err
	}
	secret, err := subBase64(secretText)
	if err != nil || len(secret) != 32 || len(ciphertext) < 16 {
		return "", errors.New("bad secret")
	}
	if salted {
		for i := range secret {
			secret[i] ^= body[14+i%8]
		}
	}
	aead, err := chacha20poly1305.New(secret)
	if err != nil {
		return "", err
	}
	clear, err := aead.Open(nil, body[:12], ciphertext, nil)
	if err != nil {
		return "", err
	}
	inner, err := utf8Text(swapPairs(clear))
	if err != nil {
		return "", err
	}
	decoded, err := subBase64(inner)
	if err != nil {
		return "", err
	}
	return utf8Text(decoded)
}

var providerLinkRe = regexp.MustCompile(`(?is)^(happ|incy)://([^/]+)/(.*)$`)

func websitePayload(text string) (string, bool, error) {
	if len(text) < 8 || !strings.EqualFold(text[:8], "https://") {
		return "", false, nil
	}
	u, err := url.Parse(text)
	if err != nil {
		return "", false, nil
	}
	host := strings.ToLower(u.Hostname())
	if (host != "ssconnect.app" && host != "www.ssconnect.app") || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return "", false, nil
	}
	var values []string
	for _, item := range strings.Split(u.RawQuery, "&") {
		if name, value, ok := strings.Cut(item, "="); ok && name == "q" {
			values = append(values, value)
		} else if item == "q" {
			return "", true, errors.New("invalid subscription wrapper")
		}
	}
	if len(values) != 1 {
		return "", true, errors.New("invalid subscription wrapper")
	}
	out, err := url.QueryUnescape(strings.ReplaceAll(values[0], "+", "%2B"))
	out = strings.TrimSpace(out)
	if err != nil || out == "" {
		return "", true, errors.New("empty subscription wrapper")
	}
	return out, true, nil
}

// ProviderLink is a provider's subscription link opened up.
type ProviderLink struct {
	Provider  string `json:"provider"`
	Data      string `json:"data"`
	Encrypted bool   `json:"encrypted"`
	Name      string `json:"name,omitempty"`
	Format    string `json:"format,omitempty"`
}

func decodeProviderLink(text string) (*ProviderLink, error) {
	content := strings.TrimSpace(text)
	link := ProviderLink{}
	for range 8 {
		if inner, ok, err := websitePayload(content); err != nil {
			return nil, err
		} else if ok {
			content = inner
			if link.Provider == "" {
				link.Provider = "SSConnect"
			}
			continue
		}
		m := providerLinkRe.FindStringSubmatch(content)
		if m == nil {
			if link.Provider == "" {
				return nil, nil
			}
			link.Data = content
			return &link, nil
		}
		if len(content) > subMaxLink {
			return nil, errors.New("encrypted subscription is too large")
		}
		scheme, action, payload := strings.ToLower(m[1]), strings.ToLower(m[2]), m[3]
		link.Provider = map[string]string{"incy": "Incy", "happ": "Happ"}[scheme]
		switch {
		case action == "add" || action == "import":
			if !strings.Contains(payload, "://") {
				payload, _ = url.QueryUnescape(strings.ReplaceAll(payload, "+", "%2B"))
			}
			content = payload
		case strings.HasPrefix(action, "crypt"):
			decoded, err := subDecrypt(scheme, action, payload)
			if err != nil && strings.Contains(payload, "%") {
				if unescaped, uerr := url.QueryUnescape(strings.ReplaceAll(payload, "+", "%2B")); uerr == nil {
					decoded, err = subDecrypt(scheme, action, unescaped)
				}
			}
			if err != nil {
				return nil, errors.New("cannot decrypt subscription: unsupported format or damaged data")
			}
			content = strings.TrimSpace(decoded.content)
			link.Encrypted, link.Format = true, action
			if decoded.name != "" {
				link.Name = decoded.name
			}
		default:
			return nil, nil
		}
	}
	return nil, errors.New("subscription wrapper nesting limit exceeded")
}

// OpenProviderLink opens a happ://, incy:// or ssconnect.app link: JSON ProviderLink, "" when the text is none.
// Its data is a subscription URL or the links themselves.
func OpenProviderLink(text string) (string, error) {
	link, err := decodeProviderLink(text)
	if err != nil || link == nil {
		return "", err
	}
	b, _ := json.Marshal(link)
	return string(b), nil
}

// DecryptSubscriptionResponse opens Happ's encrypted response layer (an Encrypt-Tag header, ?key=keyNN in the
// URL); without a tag the body comes back as it is.
func DecryptSubscriptionResponse(finalURL, body, encryptTag, originalURL string) (string, error) {
	if strings.TrimSpace(encryptTag) == "" {
		return body, nil
	}
	if len(body) > 64<<20 || len(encryptTag) > 64 {
		return "", errors.New("encrypted response is too large")
	}
	keyNames := func(address string) []string {
		u, err := url.Parse(address)
		if err != nil {
			return nil
		}
		return u.Query()["key"]
	}
	names := keyNames(finalURL)
	if len(names) == 0 {
		names = keyNames(originalURL)
	}
	if len(names) != 1 {
		return "", errors.New("encrypted response without one key")
	}
	keys, err := subKeys()
	if err != nil {
		return "", err
	}
	key, ok := keys.HappResponse[names[0]]
	if !ok {
		return "", errors.New("unsupported encrypted response key")
	}
	tag, err := subBase64(encryptTag)
	if err != nil || len(tag) != 16 {
		return "", errors.New("bad Encrypt-Tag")
	}
	wire, err := subBase64(body)
	if err != nil {
		return "", err
	}
	clear, err := aesGCMOpen([]byte(key), []byte("kkkkkkkkkkkk"), append(wire, tag...))
	if err != nil {
		return "", err
	}
	return utf8Text(clear)
}

// SubscriptionInfo is what a provider says about its subscription.
type SubscriptionInfo struct {
	Upload        int64  `json:"upload,omitempty"`
	Download      int64  `json:"download,omitempty"`
	Total         int64  `json:"total,omitempty"`
	Expire        int64  `json:"expire,omitempty"`
	HasQuota      bool   `json:"has_quota,omitempty"`
	IntervalHours int    `json:"interval_hours,omitempty"`
	Title         string `json:"title,omitempty"`
	WebURL        string `json:"web_url,omitempty"`
	SupportURL    string `json:"support_url,omitempty"`
	Announce      string `json:"announce,omitempty"`
}

var base64Like = regexp.MustCompile(`^[A-Za-z0-9+/_-]+={0,2}$`)

var userInfoRe = regexp.MustCompile(`(?i)\b(upload|download|total|expire)\s*=\s*(\d+)`)

func parseUserInfo(text string, info *SubscriptionInfo) bool {
	found := false
	for _, m := range userInfoRe.FindAllStringSubmatch(text, -1) {
		v, _ := strconv.ParseInt(m[2], 10, 64)
		switch strings.ToLower(m[1]) {
		case "upload":
			info.Upload, info.HasQuota = v, true
		case "download":
			info.Download, info.HasQuota = v, true
		case "total":
			info.Total, info.HasQuota = v, true
		default:
			if v > 1_000_000_000_000 {
				v /= 1000
			}
			info.Expire = v
		}
		found = true
	}
	return found
}

func decodeHeaderValue(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) < 7 || !strings.EqualFold(s[:7], "base64:") {
		return s
	}
	payload := strings.TrimSpace(s[7:])
	if b, err := subBase64(payload); err == nil && len(b) > 0 && utf8.Valid(b) {
		return strings.TrimSpace(string(b))
	}
	return ""
}

func parseUpdateInterval(raw string) int {
	text := strings.ToLower(strings.NewReplacer(`"`, "", "'", "").Replace(strings.TrimSpace(raw)))
	unit := int64(3600)
	switch {
	case strings.HasSuffix(text, "h"):
		text = text[:len(text)-1]
	case strings.HasSuffix(text, "d"):
		text, unit = text[:len(text)-1], 86400
	case strings.HasSuffix(text, "s"):
		text, unit = text[:len(text)-1], 1
	}
	v, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	const maxHours = 24 * 366
	hours := min(v, maxHours*3600) * unit / 3600
	return int(max(1, min(hours, maxHours)))
}

// SubscriptionMetadata reads the response headers (a JSON object, names in any case) and the body's leading
// "#key: value" comments.
func SubscriptionMetadata(headersJSON, body string) string {
	var raw map[string]string
	_ = json.Unmarshal([]byte(headersJSON), &raw)
	headers := map[string]string{}
	for k, v := range raw {
		headers[strings.ToLower(k)] = v
	}
	h := func(name string) string { return strings.TrimSpace(headers[name]) }
	var info SubscriptionInfo
	userInfoSeen := h("subscription-userinfo") != "" && parseUserInfo(h("subscription-userinfo"), &info)
	info.IntervalHours = parseUpdateInterval(firstNonEmpty(h("profile-update-interval"), h("x-profile-update-interval")))
	info.Title = decodeHeaderValue(h("profile-title"))
	info.WebURL = firstNonEmpty(h("profile-web-page-url"), h("homepage"))
	info.SupportURL = h("support-url")
	info.Announce = strings.ReplaceAll(decodeHeaderValue(h("announce")), `\n`, "\n")

	head := strings.TrimSpace(strings.TrimPrefix(body, "\ufeff"))
	if len(head) > 16384 {
		head = head[:16384]
	}
	if compact := strings.Join(strings.Fields(head), ""); compact != "" && base64Like.MatchString(compact) {
		if b, err := subBase64(compact[:len(compact)&^3]); err == nil && utf8.Valid(b) {
			head = string(b)
		}
	}
	for _, line := range strings.Split(head, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var comment string
		switch {
		case strings.HasPrefix(line, "//"):
			comment = line[2:]
		case strings.HasPrefix(line, "#"):
			comment = line[1:]
		default:
			goto done
		}
		if key, value, ok := strings.Cut(strings.TrimSpace(comment), ":"); ok {
			key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
			switch {
			case !userInfoSeen && strings.HasPrefix(key, "subscription-userinfo"):
				userInfoSeen = parseUserInfo(value, &info)
			case info.IntervalHours == 0 && strings.HasPrefix(key, "profile-update-interval"):
				info.IntervalHours = parseUpdateInterval(value)
			case info.Title == "" && strings.HasPrefix(key, "profile-title"):
				info.Title = decodeHeaderValue(value)
			case info.WebURL == "" && strings.HasPrefix(key, "profile-web-page-url"):
				info.WebURL = value
			case info.SupportURL == "" && strings.HasPrefix(key, "support-url"):
				info.SupportURL = value
			case info.Announce == "" && (strings.HasPrefix(key, "announce") || strings.HasPrefix(key, "notice")):
				info.Announce = strings.ReplaceAll(decodeHeaderValue(value), `\n`, "\n")
			}
		}
	}
done:
	for _, u := range []*string{&info.WebURL, &info.SupportURL} {
		if !isHTTPURL(*u) && !strings.HasPrefix(*u, "tg://") {
			*u = ""
		}
	}
	b, _ := json.Marshal(info)
	return string(b)
}

// FilterProfiles keeps the profiles (the ParseLinks JSON array) whose names match include and do not match
// exclude, both case-insensitive regular expressions ("" filters nothing).
func FilterProfiles(profilesJSON, include, exclude string) (string, error) {
	compile := func(p string) (*regexp.Regexp, error) {
		if p == "" {
			return nil, nil
		}
		return regexp.Compile("(?i)" + p)
	}
	in, err := compile(include)
	if err != nil {
		return "", errors.New("include filter: " + err.Error())
	}
	ex, err := compile(exclude)
	if err != nil {
		return "", errors.New("exclude filter: " + err.Error())
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(profilesJSON), &items); err != nil {
		return "", err
	}
	kept := []map[string]any{}
	for _, p := range items {
		name, _ := p["name"].(string)
		if (in == nil || in.MatchString(name)) && (ex == nil || !ex.MatchString(name)) {
			kept = append(kept, p)
		}
	}
	b, _ := json.Marshal(kept)
	return string(b), nil
}
