package rlios

import (
	"errors"
	"net/url"
	"strings"
)

// S3 Bypass (RawlineMobile's S3Bypass): the fedarisha outbound of Fedarisha/Xray-core-fedarisha, which
// carries traffic as objects in an S3 bucket. On iOS its proxy package is grafted into the core's own Xray
// (go/patches/patch_fedarisha_ios.py), so the profile runs as an Xray outbound like xhttp, not a second Xray.

// s3BypassProfile checks the storage and tuning of a fedarisha outbound's settings.
func s3BypassProfile(name string, settings map[string]any) (Profile, error) {
	storage, _ := settings["storage"].(map[string]any)
	if storage == nil {
		return Profile{}, errors.New("S3 Bypass: storage required")
	}
	if t, _ := storage["type"].(string); t != "" && t != "s3" {
		return Profile{}, errors.New("S3 Bypass: only S3 storage is supported")
	}
	for _, k := range []string{"bucket", "accessKey", "secretKey"} {
		if v, _ := storage[k].(string); strings.TrimSpace(v) == "" {
			return Profile{}, errors.New("S3 Bypass: storage " + k + " required")
		}
	}
	host := ""
	if endpoint, _ := storage["endpoint"].(string); strings.TrimSpace(endpoint) != "" {
		u, err := url.Parse(strings.TrimSpace(endpoint))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return Profile{}, errors.New("S3 Bypass: bad storage endpoint")
		}
		host = u.Hostname()
	} else if region, _ := storage["region"].(string); strings.TrimSpace(region) != "" {
		host = "s3." + strings.TrimSpace(region) + ".amazonaws.com"
	} else {
		return Profile{}, errors.New("S3 Bypass: storage endpoint or region required")
	}
	out := map[string]any{"storage": copyMap(storage)}
	out["storage"].(map[string]any)["type"] = "s3"
	if tuning, ok := settings["tuning"].(map[string]any); ok && len(tuning) > 0 {
		for k, v := range tuning {
			if _, isNumber := v.(float64); !isNumber {
				return Profile{}, errors.New("S3 Bypass: tuning " + k + " must be a number")
			}
		}
		out["tuning"] = copyMap(tuning)
	}
	bucket, _ := storage["bucket"].(string)
	if name == "" {
		name = "S3 " + host + "/" + bucket
	}
	return Profile{Name: name, Type: "s3bypass", Xray: map[string]any{"protocol": "fedarisha", "settings": out},
		Supported: true, Note: "S3 Bypass (Xray fedarisha)"}, nil
}
