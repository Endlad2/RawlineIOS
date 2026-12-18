package rlios

import (
	"encoding/json"
	"errors"
)

// The functions below are the gomobile surface the Swift app calls (RliosParseLinks, ...). They take
// and return JSON strings so the Swift side never depends on Go struct layouts.

// ParseLinks returns a JSON array of Profile for a pasted text, a QR payload or a subscription body.
func ParseLinks(text string) (string, error) {
	profiles, err := ParseText(text)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(profiles)
	return string(b), err
}

// DefaultSettingsJSON is what a fresh install stores.
func DefaultSettingsJSON() string {
	b, _ := json.Marshal(DefaultSettings())
	return string(b)
}

// BuildConfigJSON turns a stored profile and the settings into a RunConfig JSON
// ({"core": sing-box config, "xray": Xray config or absent}).
func BuildConfigJSON(profileJSON, settingsJSON string) (string, error) {
	var profile Profile
	if err := json.Unmarshal([]byte(profileJSON), &profile); err != nil {
		return "", errors.New("profile: " + err.Error())
	}
	settings := DefaultSettings()
	if settingsJSON != "" {
		if err := json.Unmarshal([]byte(settingsJSON), &settings); err != nil {
			return "", errors.New("settings: " + err.Error())
		}
	}
	run, err := BuildConfig(profile, settings)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(run)
	return string(b), err
}
