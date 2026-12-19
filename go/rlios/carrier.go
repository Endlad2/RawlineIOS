package rlios

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Carrier is the in-process replacement for the native client processes RawlineMobile starts
// (libqwdtt.so, libmrtt.so, libfreeturn.so, ...). An iOS Network Extension cannot spawn processes, so
// every transport is linked into this one Go framework (one Go runtime per process) and started on
// goroutines. A carrier serves SOCKS5 on the loopback address in its spec; the config builder points
// a sing-box socks outbound at it, as CarrierPlan does on Android.
type Carrier interface {
	Start(ctx context.Context, spec CarrierSpec, log func(string)) error
	// Send writes one control line, as RawlineMobile writes to the child's stdin.
	Send(line string) error
	Close() error
}

// CarrierSpec is one native transport of a run config: its private bridge config (the JSON
// RawlineMobile's privateConfig() writes for the child process) and the SOCKS bridge it serves.
type CarrierSpec struct {
	Kind   string         `json:"kind"`
	Tag    string         `json:"tag"`
	Config map[string]any `json:"config"`
	User   string         `json:"user"`
	Pass   string         `json:"pass"`
	// Account names the bound account the transport runs on ("vk"); empty when it needs none.
	Account string `json:"account,omitempty"`
	// Filled by AssignBridgePorts in the process that runs it.
	SOCKSPort int `json:"socks_port,omitempty"`
	UDPPort   int `json:"udp_port,omitempty"`
}

type CarrierFactory func() Carrier

var (
	carrierAccess sync.Mutex
	carriers      = map[string]CarrierFactory{}
)

// RegisterCarrier is called from each transport's init (files carrier_<name>_core.go).
func RegisterCarrier(kind string, factory CarrierFactory) {
	carrierAccess.Lock()
	defer carrierAccess.Unlock()
	carriers[kind] = factory
}

func carrierLinked(kind string) bool {
	carrierAccess.Lock()
	defer carrierAccess.Unlock()
	_, ok := carriers[kind]
	return ok
}

func newCarrier(kind string) (Carrier, error) {
	carrierAccess.Lock()
	defer carrierAccess.Unlock()
	factory, ok := carriers[kind]
	if !ok {
		return nil, fmt.Errorf("transport %s is not linked into this build", kind)
	}
	return factory(), nil
}

// LinkedCarriers lists the native transports compiled into this build, comma-separated (for About).
func LinkedCarriers() string {
	carrierAccess.Lock()
	defer carrierAccess.Unlock()
	kinds := make([]string, 0, len(carriers))
	for kind := range carriers {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	return strings.Join(kinds, ",")
}

// PrivateConfig is the bridge config the transport reads, as RawlineMobile's privateConfig()
// writes it: the profile's settings plus this launch's loopback ports and SOCKS credentials.
func (c CarrierSpec) PrivateConfig() map[string]any {
	out := copyMap(c.Config)
	out["listen"] = "127.0.0.1:" + strconv.Itoa(c.UDPPort)
	out["socks"] = "127.0.0.1:" + strconv.Itoa(c.SOCKSPort)
	out["socks_user"] = c.User
	out["socks_pass"] = c.Pass
	return out
}

// vkCaptchaDomains are the hosts of the captcha pages native transports ask the app to show (VK's,
// and Yandex SmartCaptcha for OpenFlux) and their assets, as RawlineMobile's MobileCaptchaController
// loads them. They go direct while a native transport runs: its bridge may wait for that captcha.
var vkCaptchaDomains = []string{"vk.com", "vk.ru", "vk.me", "vkontakte.ru", "vkuser.net", "userapi.com",
	"vk-cdn.net", "vkuseraudio.net", "mycdn.me", "okcdn.ru",
	"yandex.ru", "yandex.net", "yandex.com", "ya.ru", "yastatic.net", "yandexcloud.net"}

// bindAccount gives a transport that runs on the bound VK account its token: MRTT and qWDTT read
// turn_account, FreeTurn reads vk_token (as RawlineMobile's launch configs carry them).
func bindAccount(spec *CarrierSpec, vk *VKAccount) error {
	if spec.Account == "" {
		return nil
	}
	if spec.Account != "vk" {
		return fmt.Errorf("%s: account %q is not supported", spec.Kind, spec.Account)
	}
	if vk == nil || vk.Token == "" || vk.DeviceID == "" || strings.ContainsAny(vk.Token+vk.DeviceID, " \t\r\n|") {
		return fmt.Errorf("%s: привяжите аккаунт VK (Настройки → Аккаунты VK)", spec.Kind)
	}
	switch spec.Kind {
	case "freeturn":
		spec.Config["vk_token"] = vk.Token
	case "csqtt":
		// CSQTT's Auto JS source: calls made with the account's own access token.
		spec.Config["vk_access_token"], spec.Config["hash_source"], spec.Config["vk_anon_path"] = vk.Token, "auto_js", "auto_js"
	default:
		spec.Config["turn_account"] = map[string]any{"provider": "vk", "token": vk.Token, "device_id": vk.DeviceID}
	}
	return nil
}
