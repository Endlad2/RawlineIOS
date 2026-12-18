//go:build rlios_core && darwin

package rlios

import (
	"encoding/json"

	"RawlineCore/mobile"
)

// RegisterWarp registers a new Cloudflare WARP device ("wireguard" or "masque") through
// RawlineCore and returns the profile JSON. Blocks for up to ~20 s: call it off the main thread.
func RegisterWarp(mode string) (string, error) {
	identity, err := mobile.WarpRegister(&mobile.WarpRegisterRequest{TunnelType: mode})
	if err != nil {
		return "", err
	}
	p, err := WarpProfile(mode, WarpIdentity{
		IPv4: identity.IPv4, IPv6: identity.IPv6, PrivateKey: identity.PrivateKey,
		PeerPublicKey: identity.PeerPublicKey, Endpoint: identity.Endpoint, Reserved: identity.Reserved,
	})
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(p)
	return string(b), err
}
