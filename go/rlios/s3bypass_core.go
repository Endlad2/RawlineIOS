//go:build rlios_core

package rlios

// S3 Bypass: the fedarisha outbound grafted into the core's Xray (go/patches/patch_fedarisha_ios.py).
import _ "github.com/xtls/xray-core/proxy/fedarisha"
