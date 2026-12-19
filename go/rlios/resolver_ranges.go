package rlios

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Resolver address ranges as RawlineMobile's ResolverSources (MasterDnsVPN parseResolverEntry): "a.b.c.d/nn",
// "a.b.c.d/nn:port", "[v6/nn]:port". DNSTT expands a range of at most 256 usable hosts into one UDP resolver
// each; MasterDNS takes up to 65536 as text. Usable hosts: IPv4 below /31 drops network and broadcast,
// IPv6 below /127 the first address.
const (
	dnsttRangeHosts     = 256
	masterDNSRangeHosts = 65536
)

type resolverRange struct {
	prefix netip.Prefix
	port   int
}

// parseResolverRange reports ok false for a line that is no range; err for a range that is malformed.
func parseResolverRange(text string) (r resolverRange, ok bool, err error) {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "/") || strings.Contains(text, "://") {
		return r, false, nil
	}
	target, port := text, ""
	if strings.HasPrefix(text, "[") {
		close := strings.Index(text, "]")
		if close < 0 {
			return r, true, fmt.Errorf("resolver %q: bad range", text)
		}
		target = text[1:close]
		if rest := text[close+1:]; rest != "" {
			if !strings.HasPrefix(rest, ":") {
				return r, true, fmt.Errorf("resolver %q: bad range", text)
			}
			port = rest[1:]
		}
	} else if slash := strings.LastIndex(text, "/"); strings.Contains(text[slash:], ":") {
		colon := strings.LastIndex(text, ":")
		target, port = text[:colon], text[colon+1:]
	}
	prefix, perr := netip.ParsePrefix(strings.TrimSpace(target))
	if perr != nil {
		return r, true, fmt.Errorf("resolver %q: bad range", text)
	}
	r.prefix = prefix.Masked()
	if port != "" {
		n, err := strconv.Atoi(strings.TrimSpace(port))
		if err != nil || n < 1 || n > 65535 {
			return r, true, fmt.Errorf("resolver %q: bad port", text)
		}
		r.port = n
	}
	return r, true, nil
}

func (r resolverRange) hostBits() int { return r.prefix.Addr().BitLen() - r.prefix.Bits() }

func (r resolverRange) hosts() int {
	hb := r.hostBits()
	if hb > 30 {
		return 1 << 30
	}
	total := 1 << hb
	if r.prefix.Addr().Is4() {
		if r.prefix.Bits() < 31 {
			return total - 2
		}
		return total
	}
	if r.prefix.Bits() < 127 {
		return total - 1
	}
	return total
}

func (r resolverRange) checkLimit(limit int, line string) error {
	if r.hosts() > limit {
		return fmt.Errorf("resolver %q: a range may hold at most %d addresses", line, limit)
	}
	return nil
}

// addresses lists the usable hosts (only for ranges within dnsttRangeHosts).
func (r resolverRange) addresses() []string {
	count := 1 << r.hostBits()
	v4 := r.prefix.Addr().Is4()
	first, last := 0, count
	if v4 && r.prefix.Bits() < 31 {
		first, last = 1, count-1
	} else if !v4 && r.prefix.Bits() < 127 {
		first = 1
	}
	var out []string
	a := r.prefix.Addr()
	for i := 0; i < count; i++ {
		if i >= first && i < last {
			out = append(out, a.String())
		}
		a = a.Next()
	}
	return out
}

// text is the MasterDNS form: host/bits[:port], IPv6 bracketed when a port follows.
func (r resolverRange) text() string {
	if r.port == 0 {
		return r.prefix.String()
	}
	if r.prefix.Addr().Is6() {
		return "[" + r.prefix.String() + "]:" + strconv.Itoa(r.port)
	}
	return r.prefix.String() + ":" + strconv.Itoa(r.port)
}

func udpResolver(host string, port int) map[string]any {
	if port == 0 {
		port = 53
	}
	return map[string]any{"type": "udp", "server": strings.Trim(host, "[]"), "server_port": port}
}
