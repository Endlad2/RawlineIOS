package rlios

import "testing"

func TestSessionPolicy(t *testing.T) {
	if !unavailableCall("vk error_code: 954") || !unavailableCall("Call not found") || unavailableCall("error_code=5") {
		t.Fatal("unavailableCall")
	}
	cfg := map[string]any{"hashes": []any{"a", "b", "c"}}
	rotateHashes(cfg, 4)
	if h := cfg["hashes"].([]any); h[0] != "b" || h[2] != "a" {
		t.Fatal(h)
	}
	if startupFailure("x SERVER_REJECTED_V1|expired") != rejectionMessage("expired") || startupFailure("[MRTT] FATAL_AUTH: нет доступа") != "нет доступа" ||
		startupFailure("all good") != "" {
		t.Fatal("startupFailure")
	}
	a := `{"type":"mrtt","carrier":{"peer":"Host:443","password":"p","device_id":"d"}}`
	b := `{"type":"mrtt","carrier":{"peer":"host:8443","password":"p","device_id":"d"}}`
	c := `{"type":"mrtt","carrier":{"peer":"host:443","password":"q","device_id":"d"}}`
	if !SharesRemoteSession(a, b) || SharesRemoteSession(a, c) {
		t.Fatal("SharesRemoteSession")
	}
}
