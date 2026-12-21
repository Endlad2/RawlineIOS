package rlios

import (
	"fmt"
	"net/netip"
	"strings"
)

// Apply hostname-only rules to DNS in profile order. An earlier rule with a hostname
// condition plus connection-only predicates (ports, IPs, protocol) is ambiguous at
// lookup time: keep its DNS on the remote resolver instead of widening it to direct
// or reject. Pure IP/transport and arbitrary remote lists remain traffic rules only.
func routeDNSRules(route *ProviderRoute) []any {
	if route == nil {
		return nil
	}
	var out []any
	for _, r := range route.Rules {
		if r.Disabled {
			continue
		}
		m := map[string]any{}
		for key, entries := range map[string][]string{
			"domain": r.Domain, "domain_suffix": r.DomainSuffix,
			"domain_keyword": r.DomainKeyword, "domain_regex": r.DomainRegex,
		} {
			if len(entries) != 0 {
				m[key] = entries
			}
		}
		var geosites []string
		ambiguous := len(r.IPCIDR) != 0 || r.IPIsPrivate || len(r.Port) != 0 || r.Network != "" || len(r.Protocol) != 0
		for _, tag := range r.RuleSet {
			if strings.HasPrefix(tag, "geosite-") {
				geosites = append(geosites, tag)
			} else {
				ambiguous = true
			}
		}
		if len(geosites) > 0 {
			m["rule_set"] = geosites
		}
		if len(m) == 0 || (ambiguous && r.Invert) {
			continue
		}
		if r.Invert {
			m["invert"] = true
		}
		switch {
		case ambiguous:
			m["server"] = tagDNSRemote
		case r.Action == "block":
			m["action"] = "reject"
		case r.Action == "direct":
			m["server"] = tagDNSDirect
		default:
			m["server"] = tagDNSRemote
		}
		out = append(out, m)
	}
	return out
}

func directSuffixes(values []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		value = strings.TrimSuffix(strings.TrimLeft(strings.TrimPrefix(value, "*."), "."), ".")
		if value != "" && !seen[value] {
			out = append(out, value)
			seen[value] = true
		}
	}
	return out
}

func directIPRanges(values []string) ([]string, error) {
	var out []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if addr, err := netip.ParseAddr(value); err == nil && addr.Zone() == "" {
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()).String())
		} else if prefix, err := netip.ParsePrefix(value); err == nil {
			out = append(out, prefix.Masked().String())
		} else {
			return nil, fmt.Errorf("invalid direct IP/CIDR %q", value)
		}
	}
	return out, nil
}
