package rlios

import (
	"testing"
	"time"
)

func TestTransportHealth(t *testing.T) {
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	h := newTransportHealth("qwdtt", clock)
	if h.accept("[TURN] Креды OK") != stageConnecting {
		t.Fatal(h.stage)
	}
	if h.accept("stats active=12") != stageConnected {
		t.Fatal(h.stage)
	}
	now = now.Add(100 * time.Second)
	if h.needsRestart(false) {
		t.Fatal("restart while workers run and stats are fresh")
	}
	h.accept("stats active=0")
	now = now.Add(91 * time.Second)
	if !h.needsRestart(false) {
		t.Fatal("no restart after 90 s with zero workers")
	}
	if h.needsRestart(true) {
		t.Fatal("restart while a captcha waits")
	}

	m := newTransportHealth("mrtt", clock)
	for i := 0; i < 3; i++ {
		m.accept("WRAP_AUTH_TIMEOUT")
	}
	now = now.Add(31 * time.Second)
	if !m.wrongPassword(false) {
		t.Fatal("wrong password not detected")
	}
	f := newTransportHealth("freeturn", clock)
	f.accept("active=0")
	now = now.Add(200 * time.Second)
	if f.needsRestart(false) {
		t.Fatal("FreeTurn restarted")
	}
	f.accept("transport stopped: exited")
	if !f.needsRestart(false) {
		t.Fatal("a stopped transport is not restarted")
	}
}
