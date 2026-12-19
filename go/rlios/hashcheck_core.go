//go:build rlios_core && darwin

package rlios

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"

	"RawlineCore/carriers/qwdtt"
)

var hashCheck struct {
	sync.Mutex
	stop *io.PipeWriter
}

// CheckHashes checks comma-separated VK hashes with qWDTT's -check-hashes in the app process (90 s at most
// per hash); StopHashCheck ends it.
func CheckHashes(hashesCSV string, cb HashCheckCallback) {
	hashes := strings.Split(hashesCSV, ",")
	if err := validHashes(hashes); err != nil {
		cb.OnDone(err.Error())
		return
	}
	cfg, _ := json.Marshal(map[string]any{"hashes": hashes, "captcha_mode": "auto", "vk_anon_path": "vkcalls"})
	f, err := os.CreateTemp("", "hashcheck-*.json")
	if err != nil {
		cb.OnDone(err.Error())
		return
	}
	_, _ = f.Write(cfg)
	_ = f.Close()
	stdinR, stdinW := io.Pipe()
	outR, outW := io.Pipe()
	hashCheck.Lock()
	hashCheck.stop = stdinW
	hashCheck.Unlock()
	go func() {
		defer os.Remove(f.Name())
		done := make(chan error, 1)
		go func() {
			done <- qwdtt.Run([]string{"-hash-check-config", f.Name()}, stdinR, outW)
			_ = outW.Close()
		}()
		reader := bufio.NewReaderSize(outR, 64<<10)
		for {
			line, err := reader.ReadString('\n')
			if i, status, message, finished, ok := hashCheckLine(line, hashes); ok {
				cb.OnResult(int32(i), status, message, finished)
			}
			if err != nil {
				break
			}
		}
		runErr := <-done
		hashCheck.Lock()
		hashCheck.stop = nil
		hashCheck.Unlock()
		if runErr != nil {
			cb.OnDone("проверка прервана")
			return
		}
		cb.OnDone("")
	}()
}

// StopHashCheck ends a running check.
func StopHashCheck() {
	hashCheck.Lock()
	defer hashCheck.Unlock()
	if hashCheck.stop != nil {
		_, _ = io.WriteString(hashCheck.stop, "STOP\n")
		_ = hashCheck.stop.Close()
	}
}
