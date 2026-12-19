//go:build rlios_core && darwin

package rlios

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"RawlineCore/mobile"
)

// URLTestCallback is implemented in Swift; index is the profile's position in the request.
type URLTestCallback interface {
	OnResult(index int32, latencyMs int32, err string)
	OnDone()
}

// URLTest measures every profile of profilesJSON (a JSON array of Profile) in the app process:
// one probe box with all of them (BuildProbeConfig), RawlineCore's batch URL test, results as they
// land. Runs asynchronously; OnDone is always called once.
func URLTest(profilesJSON, settingsJSON, testURL string, timeoutMs int32, callback URLTestCallback) error {
	if callback == nil {
		return errors.New("nil callback")
	}
	var profiles []Profile
	if err := json.Unmarshal([]byte(profilesJSON), &profiles); err != nil {
		return errors.New("profiles: " + err.Error())
	}
	settings := DefaultSettings()
	if settingsJSON != "" {
		_ = json.Unmarshal([]byte(settingsJSON), &settings)
	}
	run, skipped, err := BuildProbeConfig(profiles, settings)
	for i, reason := range skipped {
		callback.OnResult(int32(i), -1, reason)
	}
	if err != nil {
		callback.OnDone()
		return nil
	}
	if err := run.AssignBridgePorts(freeLoopbackPort); err != nil {
		return err
	}
	core, err := json.Marshal(run.Core)
	if err != nil {
		return err
	}
	if testURL == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}
	if timeoutMs <= 0 {
		timeoutMs = 5000
	}
	request := &mobile.TestRequest{CoreConfig: string(core), URL: testURL, TimeoutMs: timeoutMs, MaxConcurrency: 8}
	if run.Xray != nil {
		xray, err := json.Marshal(run.Xray)
		if err != nil {
			return err
		}
		request.NeedXray, request.XrayConfig, request.XrayOutboundDNSStrategy = true, string(xray), run.XrayDNSStrategy
	}
	for i := range profiles {
		if _, skip := skipped[i]; !skip {
			request.AddOutboundTag(ProbeTag(i))
		}
	}
	return mobile.StartURLTest(nil, nil, request, &urlTestAdapter{callback})
}

// StopURLTests cancels running tests (their OnDone still fires).
func StopURLTests() { mobile.StopTests() }

type urlTestAdapter struct{ callback URLTestCallback }

func (a *urlTestAdapter) OnResult(tag string, latencyMs int32, err string) {
	index, convErr := strconv.Atoi(strings.TrimPrefix(tag, "probe-"))
	if convErr != nil {
		return
	}
	if err != "" {
		latencyMs = -1
	}
	a.callback.OnResult(int32(index), latencyMs, err)
}

func (a *urlTestAdapter) OnVPNStatus(string, bool, string, string) {}

func (a *urlTestAdapter) OnDone() { a.callback.OnDone() }

// IPTestCallback receives the exit IP and its country for each profile index.
type IPTestCallback interface {
	OnResult(index int32, ip string, countryCode string, err string)
	OnDone()
}

// IPTest looks up the exit IP and country of every profile in profilesJSON, like URLTest.
func IPTest(profilesJSON, settingsJSON string, callback IPTestCallback) error {
	if callback == nil {
		return errors.New("nil callback")
	}
	var profiles []Profile
	if err := json.Unmarshal([]byte(profilesJSON), &profiles); err != nil {
		return errors.New("profiles: " + err.Error())
	}
	settings := DefaultSettings()
	if settingsJSON != "" {
		_ = json.Unmarshal([]byte(settingsJSON), &settings)
	}
	run, skipped, err := BuildProbeConfig(profiles, settings)
	for i, reason := range skipped {
		callback.OnResult(int32(i), "", "", reason)
	}
	if err != nil {
		callback.OnDone()
		return nil
	}
	if err := run.AssignBridgePorts(freeLoopbackPort); err != nil {
		return err
	}
	core, err := json.Marshal(run.Core)
	if err != nil {
		return err
	}
	request := &mobile.TestRequest{CoreConfig: string(core), TimeoutMs: 10000, MaxConcurrency: 4, IPProvider: "auto"}
	if run.Xray != nil {
		xray, err := json.Marshal(run.Xray)
		if err != nil {
			return err
		}
		request.NeedXray, request.XrayConfig, request.XrayOutboundDNSStrategy = true, string(xray), run.XrayDNSStrategy
	}
	for i := range profiles {
		if _, skip := skipped[i]; !skip {
			request.AddOutboundTag(ProbeTag(i))
		}
	}
	return mobile.StartIPTest(nil, request, &ipTestAdapter{callback})
}

type ipTestAdapter struct{ callback IPTestCallback }

func (a *ipTestAdapter) OnResult(tag string, ip string, countryCode string, err string) {
	if index, convErr := strconv.Atoi(strings.TrimPrefix(tag, "probe-")); convErr == nil {
		a.callback.OnResult(int32(index), ip, countryCode, err)
	}
}

func (a *ipTestAdapter) OnDone() { a.callback.OnDone() }
