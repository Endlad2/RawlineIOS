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

# Same REALITY client overlay as script/build_android.sh.
(cd "$CORE" && "$PY" ../script/reality_overlay.py --in-place)
echo "RawlineCore prepared for iOS"
