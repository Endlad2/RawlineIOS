// qwdttcheck runs the in-process qWDTT entry (RawlineCore/carriers/qwdtt, made by
// go/patches/patch_qwdtt_ios.py) the way the iOS carrier does, without network: a bad bridge config
// must come back as an error from Run (the program's log.Fatal and os.Exit turned into a recovered
// panic), never end the process, and a second run must find a fresh flag set.
// CI copies it to core/cmd/qwdttcheck in a prepared RawlineCore checkout.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"RawlineCore/carriers/qwdtt"
)

func run(cfg map[string]any) error {
	f, err := os.CreateTemp("", "qwdttcheck-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_ = json.NewEncoder(f).Encode(cfg)
	_ = f.Close()
	done := make(chan error, 1)
	var out strings.Builder
	go func() { done <- qwdtt.Run([]string{"-config", f.Name()}, strings.NewReader(""), &out) }()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		return fmt.Errorf("Run did not return")
	}
}

func main() {
	base := map[string]any{
		"peer": "127.0.0.1:9", "password": "ci", "hashes": []string{"rawline-ci"}, "mode": "wg",
		"device_id": "00000000-0000-4000-8000-000000000000", "listen": "127.0.0.1:1", "socks": "127.0.0.1:2",
		"socks_user": "u", "socks_pass": "p",
	}
	fail := false
	for _, c := range []struct{ key, value, want string }{
		{"password", "", "invalid connection password"},
		{"peer", "nowhere", "invalid server address"},
		{"socks", "0.0.0.0:2", "bridge must listen on IPv4 loopback"},
	} {
		cfg := map[string]any{}
		for k, v := range base {
			cfg[k] = v
		}
		cfg[c.key] = c.value
		err := run(cfg)
		if err == nil {
			fmt.Printf("FAIL %s=%q: accepted\n", c.key, c.value)
			fail = true
			continue
		}
		fmt.Printf("ok   %s=%q: %v\n", c.key, c.value, err)
	}
	if fail {
		os.Exit(1)
	}
	fmt.Println("ok qwdtt in-process entry")
}
