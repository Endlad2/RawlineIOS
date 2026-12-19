package rlios

// The qWDTT / MRTT server's admin API (RawlineMobile's QwdttAdmin): HTTPS on the admin port with the
// certificate pinned to the fingerprint the installer printed and the admin token as Bearer. MRTT's admin
// port is reached through SSH to its loopback (often filtered on the way to the VPS), still pinned.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// AdminAccess is one access password with its limits and usage (/admin/passwords), plus its links.
type AdminAccess struct {
	Password      string   `json:"password"`
	Label         string   `json:"label"`
	VKHash        string   `json:"vk_hash"`
	MaxDevices    int      `json:"max_devices"`
	DeviceIDs     []string `json:"device_ids"`
	ExpiresAt     int64    `json:"expires_at"`
	Deactivated   bool     `json:"is_deactivated"`
	DownBytes     int64    `json:"down_bytes"`
	UpBytes       int64    `json:"up_bytes"`
	ActiveDevices int      `json:"active_devices"`
	DiagKey       string   `json:"diag_key,omitempty"`
	RawPort       int      `json:"raw_port,omitempty"`
	DirectPort    int      `json:"direct_port,omitempty"`
	Link          string   `json:"link,omitempty"`
}

func (a AdminAccess) hashes() []string {
	var out []string
	for _, h := range strings.FieldsFunc(a.VKHash, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

type adminClient struct {
	s      deployServer
	http   *http.Client
	base   string
	closer func()
}

func newAdminClient(serverJSON string) (*adminClient, error) {
	s, err := parseDeployServer(serverJSON)
	if err != nil {
		return nil, err
	}
	if s["kind"] != "qwdtt" && s["kind"] != "mrtt" {
		return nil, errors.New("админ-панель есть только у qWDTT и MRTT")
	}
	pin := s["adminPin"]
	if s["installed"] != "true" || !strings.HasPrefix(pin, "sha256/") || len(s["adminToken"]) < 16 {
		return nil, errors.New("отпечаток админ-панели не сохранён: обновите сервер из приложения")
	}
	expected, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(pin, "sha256/"))
	if err != nil || len(expected) != sha256.Size {
		return nil, errors.New("неверный отпечаток админ-панели")
	}
	port, err := s.port("adminPort")
	if err != nil {
		return nil, err
	}
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true, // the pin below is the check: the installer's self-signed certificate
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("server certificate is missing")
			}
			sum := sha256.Sum256(raw[0])
			if subtle.ConstantTimeCompare(sum[:], expected) != 1 {
				return errors.New("сертификат сервера не совпадает с сохранённым")
			}
			return nil
		},
	}
	transport := &http.Transport{TLSClientConfig: tlsConfig, ForceAttemptHTTP2: false, ResponseHeaderTimeout: 15 * time.Second}
	c := &adminClient{s: s, closer: func() {}}
	host := strings.Trim(s["host"], "[]")
	if s["kind"] == "mrtt" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		r := &deployRun{ctx: ctx, cancel: cancel, l: silentListener{}, s: s, trust: make(chan bool), answer: make(chan int)}
		if s["hostKey"] == "" {
			cancel()
			return nil, errors.New("сервер MRTT не установлен из приложения")
		}
		if err := r.connect(); err != nil {
			cancel()
			return nil, err
		}
		transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
			return r.client.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		}
		c.closer = func() { _ = r.client.Close(); cancel() }
	}
	c.base = "https://" + net.JoinHostPort(host, strconv.Itoa(port))
	c.http = &http.Client{Transport: transport, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return c, nil
}

func (c *adminClient) call(path string, form url.Values) (map[string]any, error) {
	var req *http.Request
	var err error
	if form == nil {
		req, err = http.NewRequest(http.MethodGet, c.base+path, nil)
	} else {
		req, err = http.NewRequest(http.MethodPost, c.base+path, bytes.NewBufferString(form.Encode()))
		if req != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	}
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.s["adminToken"])
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var out map[string]any
	_ = json.Unmarshal(body, &out)
	if resp.StatusCode/100 != 2 {
		if msg, _ := out["error"].(string); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

func (c *adminClient) access(m map[string]any) AdminAccess {
	var a AdminAccess
	b, _ := json.Marshal(m)
	_ = json.Unmarshal(b, &a)
	if a.MaxDevices == 0 {
		a.MaxDevices = 1
	}
	a.Link = adminAccessLink(c.s, a)
	return a
}

// adminAccessLink is the access's qwdtt:// link (MRTT accesses use the server's own link format).
func adminAccessLink(s deployServer, a AdminAccess) string {
	if s["kind"] != "qwdtt" {
		return ""
	}
	one := deployServer{}
	for k, v := range s {
		one[k] = v
	}
	one["password"], one["diagKey"] = a.Password, a.DiagKey
	if a.Label != "" {
		one["name"] = a.Label
	} else {
		one["name"] = a.Password
	}
	if a.RawPort > 0 {
		one["rawPort"] = strconv.Itoa(a.RawPort)
	}
	if a.DirectPort > 0 {
		one["directPort"] = strconv.Itoa(a.DirectPort)
	}
	one["deviceId"] = ""
	link := deployLink(one)
	return strings.Replace(link, "&hashes=&", "&hashes="+url.QueryEscape(strings.Join(a.hashes(), ","))+"&", 1)
}

func adminDo(serverJSON string, f func(*adminClient) (any, error)) (string, error) {
	c, err := newAdminClient(serverJSON)
	if err != nil {
		return "", err
	}
	defer c.closer()
	v, err := f(c)
	if err != nil || v == nil {
		return "", err
	}
	b, _ := json.Marshal(v)
	return string(b), nil
}

func (c *adminClient) one(path string, form url.Values) (any, error) {
	out, err := c.call(path, form)
	if err != nil {
		return nil, err
	}
	return c.access(out), nil
}

// AdminList returns the server's access passwords (AdminAccess JSON array), without the owner's own one.
func AdminList(serverJSON string) (string, error) {
	return adminDo(serverJSON, func(c *adminClient) (any, error) {
		out, err := c.call("/admin/passwords", nil)
		if err != nil {
			return nil, err
		}
		list := []AdminAccess{}
		rows, _ := out["passwords"].([]any)
		for _, row := range rows {
			if m, ok := row.(map[string]any); ok {
				a := c.access(m)
				if a.Password != "" && a.Password == c.s["password"] {
					continue
				}
				list = append(list, a)
			}
		}
		return list, nil
	})
}

// AdminCreate adds an access: days 0 never expire; hashes are comma-separated (qWDTT only).
func AdminCreate(serverJSON, label, hashes string, days, maxDevices int) (string, error) {
	return adminDo(serverJSON, func(c *adminClient) (any, error) {
		form := url.Values{"days": {strconv.Itoa(days)}, "max_devices": {strconv.Itoa(maxDevices)}}
		if c.s["kind"] != "mrtt" {
			form.Set("vk_hash", hashes)
		}
		if strings.TrimSpace(label) != "" {
			form.Set("label", label)
		}
		return c.one("/admin/passwords", form)
	})
}

// AdminUpdate changes the fields patchJSON names: label, vk_hash, max_devices, days.
func AdminUpdate(serverJSON, password, patchJSON string) (string, error) {
	var patch map[string]any
	if err := json.Unmarshal([]byte(patchJSON), &patch); err != nil {
		return "", err
	}
	return adminDo(serverJSON, func(c *adminClient) (any, error) {
		form := url.Values{"password": {password}}
		for _, k := range []string{"label", "vk_hash", "max_devices", "days"} {
			switch v := patch[k].(type) {
			case string:
				form.Set(k, v)
			case float64:
				form.Set(k, strconv.Itoa(int(v)))
			}
		}
		return c.one("/admin/passwords/update", form)
	})
}

// AdminSetActive turns an access on or off.
func AdminSetActive(serverJSON, password string, active bool) (string, error) {
	path := "/admin/passwords/deactivate"
	if active {
		path = "/admin/passwords/activate"
	}
	return adminDo(serverJSON, func(c *adminClient) (any, error) { return c.one(path, url.Values{"password": {password}}) })
}

// AdminUnbind frees a device's place on an access.
func AdminUnbind(serverJSON, password, deviceID string) (string, error) {
	return adminDo(serverJSON, func(c *adminClient) (any, error) {
		return c.one("/admin/passwords/unbind-device", url.Values{"password": {password}, "device_id": {deviceID}})
	})
}

// AdminDelete removes an access.
func AdminDelete(serverJSON, password string) error {
	_, err := adminDo(serverJSON, func(c *adminClient) (any, error) {
		_, err := c.call("/admin/passwords/delete", url.Values{"password": {password}})
		return nil, err
	})
	return err
}
