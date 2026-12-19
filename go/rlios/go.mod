// Standalone module only for `go test` of the pure-Go parts (links, subscriptions, config).
// scripts/build_core_ios.sh copies this package into RawlineCore/rlios (dropping this file), where the
// files tagged rlios_core bind it to RawlineCore/mobile.
module rlios

go 1.24

require gopkg.in/yaml.v2 v2.4.0
