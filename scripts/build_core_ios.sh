#!/bin/bash
# Builds Frameworks/RawlineCore.xcframework (RawlineCore/mobile + rlios, one Go runtime) for iOS devices
# and the simulator. Needs macOS with Xcode, Go, gomobile + gobind (sagernet fork) on PATH, python3.
# Usage: build_core_ios.sh <Rawline checkout> [output dir]
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
RAWLINE=$(cd "${1:?Rawline checkout}" && pwd)
OUT=${2:-$ROOT/Frameworks}

# Android's tags (script/build_android.sh) with NaïveProxy on cronet-go's iOS static library (its system
# frameworks are linked by project.yml), minus with_gvisor (sing-box 1.15's own sing-tun stack is
# lighter; gVisor would only add code and memory), plus with_low_memory for the extension budget.
TAGS="with_quic,with_wireguard,with_utls,with_clash_api,with_openvpn,with_openconnect,badlinkname,tfogo_checklinkname0,with_low_memory,with_naive_outbound,rlios_core"

bash "$ROOT/scripts/prepare_core_ios.sh" "$RAWLINE"

cd "$RAWLINE/core"
VERSION_SINGBOX=$(go list -m -f '{{.Version}}' github.com/sagernet/sing-box)
# Fails fast on a dependency that has no iOS build.
GOOS=ios GOARCH=arm64 CGO_ENABLED=1 go list -deps -tags "$TAGS" ./mobile ./rlios > /dev/null

mkdir -p "$OUT"
rm -rf "$OUT/RawlineCore.xcframework"
gomobile bind -v -target ios,iossimulator -iosversion 16.0 -o "$OUT/RawlineCore.xcframework" -trimpath \
  -ldflags "-s -w -checklinkname=0 -X github.com/sagernet/sing-box/constant.Version=${VERSION_SINGBOX} -X runtime.godebugDefault=multipathtcp=0" \
  -tags "$TAGS" ./mobile ./rlios

test -d "$OUT/RawlineCore.xcframework"
find "$OUT/RawlineCore.xcframework" -maxdepth 2 -type d -name '*.framework' -print
grep -q 'RliosNewTunnel' "$OUT"/RawlineCore.xcframework/ios-arm64/RawlineCore.framework/Headers/*.h
grep -q 'MobileNewInstance' "$OUT"/RawlineCore.xcframework/ios-arm64/RawlineCore.framework/Headers/*.h
echo "RawlineCore.xcframework (sing-box $VERSION_SINGBOX) -> $OUT"
