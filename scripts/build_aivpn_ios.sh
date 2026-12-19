#!/usr/bin/env bash
# AivpnCore.xcframework: aivpn's own iOS core (infosave2007/aivpn crates/aivpn-ios-core, MIT) as a static
# library for the device and the simulator. RawlineCore's AIVPN carrier (go/rlios/carrier_aivpn_core.go)
# calls aivpn_run_tunnel on a socket pair; the app and the extension link this framework.
set -euo pipefail
OUT=${1:?output folder}
AIVPN=80deb78b42edc96684f703dbe1fa0c196181134f
TOOLCHAIN=1.97.1
WORK=$(mktemp -d "${RUNNER_TEMP:-/tmp}/aivpn.XXXXXX")
git init -q "$WORK/aivpn"
git -C "$WORK/aivpn" fetch -q --depth=1 https://github.com/infosave2007/aivpn.git "$AIVPN"
git -C "$WORK/aivpn" checkout -q --detach FETCH_HEAD
test "$(git -C "$WORK/aivpn" rev-parse HEAD)" = "$AIVPN"
rustup toolchain install "$TOOLCHAIN" --profile minimal
rustup target add --toolchain "$TOOLCHAIN" aarch64-apple-ios aarch64-apple-ios-sim x86_64-apple-ios
export IPHONEOS_DEPLOYMENT_TARGET=16.0
cd "$WORK/aivpn"
# No SSH installer (the app has no server installer); the tunnel alone.
for target in aarch64-apple-ios aarch64-apple-ios-sim x86_64-apple-ios; do
  cargo +"$TOOLCHAIN" build --release --locked -p aivpn-ios-core --no-default-features --target "$target"
done
mkdir -p "$WORK/sim" "$WORK/headers"
lipo -create target/aarch64-apple-ios-sim/release/libaivpn_core.a target/x86_64-apple-ios/release/libaivpn_core.a \
  -output "$WORK/sim/libaivpn_core.a"
cp crates/aivpn-ios-core/include/aivpn_core.h "$WORK/headers/"
rm -rf "$OUT/AivpnCore.xcframework"
mkdir -p "$OUT"
xcodebuild -create-xcframework \
  -library target/aarch64-apple-ios/release/libaivpn_core.a -headers "$WORK/headers" \
  -library "$WORK/sim/libaivpn_core.a" -headers "$WORK/headers" \
  -output "$OUT/AivpnCore.xcframework"
cp LICENSE "$OUT/AivpnCore.xcframework/AIVPN-LICENSE"
printf 'aivpn %s\nRust %s\n' "$AIVPN" "$TOOLCHAIN" > "$OUT/AivpnCore.xcframework/SOURCES.txt"
du -sh "$OUT/AivpnCore.xcframework"/*/
