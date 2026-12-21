# Routing on iOS

The Packet Tunnel captures both IP families. Rules in the core select **direct**, **proxy**, or **reject**; “direct” is a core decision, not a way to leave traffic outside the Packet Tunnel. When IPv6 is disabled, IPv6 traffic is rejected rather than sent outside the tunnel.

Order: built-in safeguards, shared rules (including manual domain suffixes and IP prefixes), then the active subscription's rules if enabled, otherwise the selected local profile. First match wins. The selected profile's default applies only to unmatched traffic. Settings take effect on reconnect. A consumer Network Extension cannot match originating apps; service presets use their domains and ranges instead.

DNS for name-only rules follows their order and actions. IPs, transport and ports refer to the future connection, not its DNS query. A mixed rule with recognizable hostname criteria keeps that query on remote DNS, rather than broadening its direct or reject action. Rules with IP-only conditions and custom remote lists still apply to traffic; unmatched DNS stays on the configured remote resolver. Remote rule-set downloads use their existing direct detour.

## Device verification

1. Install a signed build with the Packet Tunnel entitlement on iPhone.
2. With the Wi‑Fi tunnel up, probe an HTTPS URL through each of direct/proxy/reject. Include overlapping rules (proxy before direct), IPv4/IPv6 literals, and DNS for a hostname-only blocked rule.
3. Switch between a local profile and a subscription route, reconnect, and confirm the same probes take the expected paths.
4. Connect, lock for several minutes, unlock, and confirm the tunnel is still connected and can transfer fresh traffic. Repeat on cellular and when switching Wi‑Fi/cellular during lock. Confirm explicit disconnect still works. Review provider logs if iOS suspended or terminated the extension.
