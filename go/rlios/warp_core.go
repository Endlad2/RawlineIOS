//go:build rlios_core && darwin

package rlios

import (
	"encoding/json"

	"RawlineCore/mobile"
)

// RegisterWarp registers a new Cloudflare WARP device ("wireguard", "amnezia" — the WireGuard identity as
// AmneziaWG — or "masque") through RawlineCore and returns the profile JSON. Blocks for up to ~20 s: call it
// off the main thread.
func RegisterWarp(mode string) (string, error) {
	tunnel := mode
	if mode == "amnezia" {
		tunnel = "wireguard"
	}
	identity, err := mobile.WarpRegister(&mobile.WarpRegisterRequest{TunnelType: tunnel})
	if err != nil {
		return "", err
	}
	id := WarpIdentity{
		IPv4: identity.IPv4, IPv6: identity.IPv6, PrivateKey: identity.PrivateKey,
		PeerPublicKey: identity.PeerPublicKey, Endpoint: identity.Endpoint, Reserved: identity.Reserved,
	}
	if mode == "amnezia" {
		packets, err := mobile.GenQuicSignature("www.cloudflare.com")
		if err != nil {
			return "", err
		}
		for packets.HasNext() {
			id.AmneziaPackets = append(id.AmneziaPackets, packets.Next())
		}
	}
	p, err := WarpProfile(mode, id)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(p)
	return string(b), err
}
