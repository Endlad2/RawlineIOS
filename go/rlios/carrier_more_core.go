//go:build rlios_core && darwin

package rlios

import (
	cottendns "RawlineCore/carriers/cottendns/cmd/rawline-cottendns"
	dnstun "RawlineCore/carriers/dnstun/cmd/rawline-dnstun"
	olcrtc "RawlineCore/carriers/olcrtc/cmd/rawline-olcrtc"
	openflux "RawlineCore/carriers/openflux/mobile/cmd/rawline-openflux"
	openfluxkey "RawlineCore/carriers/openfluxkey/cmd/rawline-openfluxkey"
	soar "RawlineCore/carriers/soar/cmd/rawline-soar"
)

// The transports RawlineMobile builds from an upstream checkout plus its own client
// (go/patches/patch_upstream_ios.py links them in); each reads --rawline-config like on Android.
func init() {
	registerProgram("olcrtc", olcrtc.Run, configFlag("--rawline-config"), nil)
	registerProgram("openflux", openflux.Run, configFlag("--rawline-config"), nil)
	registerProgram("openfluxkey", openfluxkey.Run, configFlag("--rawline-config"), nil)
	registerProgram("cottendns", cottendns.Run, configFlag("--rawline-config"), nil)
	registerProgram("soar", soar.Run, configFlag("--rawline-config"), nil)
	// RawlineMobile's DNS tunnel helper with slipstream-client in process (RlSlipstream.framework).
	registerProgram("slipstream", dnstun.Run, configFlag("--rawline-config"), nil)
}
