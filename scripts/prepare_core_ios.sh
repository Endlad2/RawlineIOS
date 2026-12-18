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

# Same REALITY client overlay as script/build_android.sh.
(cd "$CORE" && python3 ../script/reality_overlay.py --in-place)
echo "RawlineCore prepared for iOS"
