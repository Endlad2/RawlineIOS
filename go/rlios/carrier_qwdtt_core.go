//go:build rlios_core && darwin

package rlios

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"RawlineCore/carriers/qwdtt"
)

func init() { RegisterCarrier("qwdtt", func() Carrier { return &qwdttCarrier{} }) }

// extensionQwdttWorkers caps qWDTT's parallel TURN workers inside the Network Extension: every
// worker holds a DTLS session, a TURN allocation and their buffers, and the Android default fan-out
// (up to 162) would not fit the extension's memory budget. Two groups of nine keep the throughput of
// a normal mobile link.
const extensionQwdttWorkers = 18

// qwdttCarrier runs the qWDTT client from Rawline's qwdtt/ (linked as RawlineCore/carriers/qwdtt by
// go/patches/patch_qwdtt_ios.py) on goroutines, with the same private bridge config and stdin/stdout
// control lines RawlineMobile uses for libqwdtt.so.
type qwdttCarrier struct {
	access  sync.Mutex
	control *io.PipeWriter
	done    chan error
	file    string
}

func (c *qwdttCarrier) Start(ctx context.Context, spec CarrierSpec, log func(string)) error {
	cfg := spec.PrivateConfig()
	if w, ok := cfg["workers"].(float64); ok && w > extensionQwdttWorkers {
		cfg["workers"] = extensionQwdttWorkers
	} else if w, ok := cfg["workers"].(int); ok && w > extensionQwdttWorkers {
		cfg["workers"] = extensionQwdttWorkers
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "qwdtt-*.json")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := qwdtt.Run([]string{"-config", filepath.Clean(f.Name())}, stdinR, stdoutW)
		_ = stdoutW.Close()
		done <- err
	}()
	go func() {
		lines := bufio.NewScanner(stdoutR)
		lines.Buffer(make([]byte, 4096), 64*1024)
		for lines.Scan() {
			if line := strings.TrimSpace(lines.Text()); line != "" {
				log(line)
			}
		}
	}()
	c.access.Lock()
	c.control, c.done, c.file = stdinW, done, f.Name()
	c.access.Unlock()
	// A broken config fails at once; the VK/TURN handshake then runs in the background while the
	// core's socks outbound waits for the bridge, as on Android.
	select {
	case err := <-done:
		done <- err
		if err == nil {
			err = errors.New("qwdtt exited at start")
		}
		_ = c.Close()
		return err
	case <-time.After(300 * time.Millisecond):
		return nil
	case <-ctx.Done():
		_ = c.Close()
		return ctx.Err()
	}
}

// Send writes one control line (CAPTCHA_RESULT|..., PAUSE, RESUME, SCREEN_OFF, ...).
func (c *qwdttCarrier) Send(line string) error {
	c.access.Lock()
	defer c.access.Unlock()
	if c.control == nil {
		return errors.New("qwdtt is not running")
	}
	_, err := io.WriteString(c.control, line+"\n")
	return err
}

func (c *qwdttCarrier) Close() error {
	c.access.Lock()
	control, done, file := c.control, c.done, c.file
	c.control = nil
	c.access.Unlock()
	if control == nil {
		return nil
	}
	defer os.Remove(file)
	go func() { _, _ = io.WriteString(control, "STOP\n") }()
	var err error
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		err = errors.New("qwdtt did not stop in 5 s")
	}
	_ = control.Close()
	return err
}
