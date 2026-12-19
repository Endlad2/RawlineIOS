#!/bin/bash
# Prepares a RawlineCore checkout (ttrroyy/Rawline, core/) for the iOS bind: adds the darwin
# platform helpers to core/mobile, applies the REALITY overlay the Android build uses and copies the
# rlios package in. Usage: prepare_core_ios.sh <Rawline checkout>
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
RAWLINE=${1:?Rawline checkout}
CORE="$RAWLINE/core"

test -f "$CORE/mobile/sys_other.go"
sed -i.bak 's|^//go:build !linux$|//go:build !linux \&\& !darwin|' "$CORE/mobile/sys_other.go"
rm -f "$CORE/mobile/sys_other.go.bak"
grep -q '^//go:build !linux && !darwin$' "$CORE/mobile/sys_other.go"
cp "$ROOT/go/patches/mobile/"*.go "$CORE/mobile/"

rm -rf "$CORE/rlios"
mkdir -p "$CORE/rlios"
find "$ROOT/go/rlios" -maxdepth 1 -name '*.go' ! -name '*_test.go' -exec cp {} "$CORE/rlios/" \;

# The core patches of the Android RawlineCore.aar build, in its order (.github/actions/rawline-core
# of RawlineMobile): TrustTunnel fallback + mobile APIs, SOCKS UDP isolation, WireGuard obfuscators /
# Phobos / IPsec, WARP registration through the live core.
PY=${PYTHON:-python3}
PATCHES="$ROOT/third_party/rawlinemobile/scripts"
"$PY" "$PATCHES/patch_mobile_trusttunnel.py" "$CORE"
"$PY" "$PATCHES/patch_mobile_socks.py" "$CORE"
"$PY" "$PATCHES/patch_mobile_xray_socks.py" "$CORE"
"$PY" "$PATCHES/patch_mobile_obfs.py" "$CORE"
"$PY" "$PATCHES/patch_mobile_warp.py" "$CORE"
# iOS: UnderNetworkExtension (oom-killer in NE mode, MTU 4064).
"$PY" "$ROOT/go/patches/patch_core_ios.py" "$CORE"

# Native transports, in process (an extension cannot start the child processes Android uses):
# Rawline's qwdtt/ (qWDTT) becomes RawlineCore/carriers/qwdtt, RawlineMobile's Go carriers
# RawlineCore/carriers/<name>; their modules join RawlineCore's go.mod (go/patches/merge_gomod.py:
# RawlineCore's own versions stay). go.sum is filled for iOS and for the Linux checks in CI.
CARRIERS="$ROOT/third_party/rawlinemobile/carriers"
"$PY" "$ROOT/go/patches/patch_qwdtt_ios.py" "$RAWLINE" "$CORE"
"$PY" "$ROOT/go/patches/merge_gomod.py" "$RAWLINE/qwdtt/go.mod" "$CORE"
"$PY" "$ROOT/go/patches/patch_carriers_ios.py" "$CARRIERS" "$CORE"
"$PY" "$ROOT/go/patches/merge_gomod.py" "$CARRIERS/sstp/go.mod" "$CORE"
# FreeTurn: free-turn-proxy at the commit RawlineMobile's scripts/build_freeturn.sh pins.
FREETURN=f254ba7ba83985fd30452254fc314df9b096dac9
FT_SRC="$RAWLINE/.rlios-src/free-turn-proxy"
if [ "$(git -C "$FT_SRC" rev-parse HEAD 2>/dev/null)" != "$FREETURN" ]; then
  rm -rf "$FT_SRC"
  git init -q "$FT_SRC"
  git -C "$FT_SRC" fetch -q --depth=1 https://github.com/hackdiaz-dev/free-turn-proxy.git "$FREETURN"
  git -C "$FT_SRC" checkout -q FETCH_HEAD
fi
test "$(git -C "$FT_SRC" rev-parse HEAD)" = "$FREETURN"
"$PY" "$ROOT/go/patches/patch_freeturn_ios.py" "$FT_SRC" "$CARRIERS" "$CORE"
"$PY" "$ROOT/go/patches/merge_gomod.py" "$FT_SRC/go.mod" "$CORE"
for os in ios linux; do
  (cd "$CORE" && GOFLAGS=-mod=mod GOOS=$os GOARCH=arm64 CGO_ENABLED=0 go list -deps \
    -tags with_quic,with_wireguard,with_utls,badlinkname,tfogo_checklinkname0,rlios_core ./carriers/... > /dev/null)
done

# Same REALITY client overlay as script/build_android.sh.
(cd "$CORE" && "$PY" ../script/reality_overlay.py --in-place)
echo "RawlineCore prepared for iOS"
