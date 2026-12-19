//go:build rlios_core && darwin

package rlios

import (
	"os"
	"path/filepath"

	"RawlineCore/carriers/freeturn"
	"RawlineCore/carriers/mrtt"
	"RawlineCore/carriers/qwdtt"
	"RawlineCore/carriers/sstp"
)

// extensionQwdttWorkers caps qWDTT's parallel TURN workers inside the Network Extension: every
// worker holds a DTLS session, a TURN allocation and their buffers, and the Android fan-out (up to
// 162) would not fit the extension's memory budget. Two groups of nine keep a mobile link's speed.
const extensionQwdttWorkers = 18

// extensionCsqttWorkers caps CSQTT's workers (Android default 18, CSQTT's own 10).
const extensionCsqttWorkers = 10

// extensionFreeturnStreams caps FreeTurn's TURN allocations (Android default 12) for the same reason.
const extensionFreeturnStreams = 8

func init() {
	// MRTT's go_client with Rawline's launch file (script/prepare_mrtt.py); its workers share qWDTT's cap.
	registerProgram("mrtt", mrtt.Run, configFlag("-config"), func(cfg map[string]any) { capInt(cfg, "workers", 18) })
	registerProgram("qwdtt", qwdtt.Run, configFlag("-config"), func(cfg map[string]any) {
		capInt(cfg, "workers", extensionQwdttWorkers)
	})
	// CSQTT: qWDTT's bridge with the CSQTT Rust client in process (RlCsqtt*.framework, one per protocol
	// version). Every worker is a TURN allocation with its own buffers: the extension keeps the default ten.
	registerProgram("csqtt", qwdtt.Run, configFlag("-csqtt-config"), func(cfg map[string]any) {
		capInt(cfg, "workers", extensionCsqttWorkers)
	})
	registerProgram("sstp", sstp.Run, configFlag("--rawline-config"), nil)
	registerProgram("freeturn", freeturn.Run, configFlag("--rawline-config"), func(cfg map[string]any) {
		core, _ := cfg["core"].(map[string]any)
		if core == nil {
			return
		}
		if proxy, ok := core["proxy"].(map[string]any); ok {
			proxy["listen"] = cfg["listen"]
		}
		if turn, ok := core["turn"].(map[string]any); ok {
			capInt(turn, "n", extensionFreeturnStreams)
		}
		if vk, ok := core["vk"].(map[string]any); ok {
			capInt(vk, "streamsPerCred", extensionFreeturnStreams)
		}
		if dir, err := os.UserCacheDir(); err == nil {
			cfg["state_dir"] = filepath.Join(dir, "freeturn")
			_ = os.MkdirAll(cfg["state_dir"].(string), 0o700)
		}
	})
}
