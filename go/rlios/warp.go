package rlios

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// WarpIdentity is what RawlineCore's WARP registration returns (mobile.WarpIdentity).
type WarpIdentity struct {
	IPv4, IPv6, PrivateKey, PeerPublicKey, Endpoint, Reserved string
}

// WarpProfile turns a registered identity into a profile, as RawlineMobile's WarpHop.outbound
// does: named "WARP", MTU 1280, a WireGuard endpoint (keepalive 10 s, reserved bytes) or MASQUE
// over HTTP/3.
func WarpProfile(mode string, id WarpIdentity) (Profile, error) {
	if id.PrivateKey == "" || id.PeerPublicKey == "" || id.Endpoint == "" {
		return Profile{}, errors.New("incomplete WARP identity")
	}
	var addresses []string
	for _, a := range []string{id.IPv4, id.IPv6} {
		if a = strings.TrimSpace(a); a != "" {
			addresses = append(addresses, a)
		}
	}
	if len(addresses) == 0 {
		return Profile{}, errors.New("WARP gave no interface address")
	}
	q := url.Values{}
	q.Set("publickey", id.PeerPublicKey)
	q.Set("address", strings.Join(addresses, ","))
	q.Set("mtu", "1280")
	var link string
	switch mode {
	case "masque":
		q.Set("network", "h3")
		link = "masque://" + url.QueryEscape(id.PrivateKey) + "@" + warpHostPort(id.Endpoint, 443) + "?" + q.Encode() + "#WARP%20MASQUE"
	case "wireguard", "":
		if id.Reserved != "" {
			q.Set("reserved", id.Reserved)
		}
		q.Set("keepalive", "10")
		link = "wireguard://" + url.QueryEscape(id.PrivateKey) + "@" + warpHostPort(id.Endpoint, 2408) + "?" + q.Encode() + "#WARP"
	default:
		return Profile{}, errors.New("unknown WARP mode " + mode)
	}
	return ParseLink(link)
}

func warpHostPort(endpoint string, defaultPort int) string {
	endpoint = strings.TrimSpace(endpoint)
	if host, port, err := net.SplitHostPort(endpoint); err == nil {
		return net.JoinHostPort(host, port)
	}
	return net.JoinHostPort(strings.Trim(endpoint, "[]"), strconv.Itoa(defaultPort))
}
