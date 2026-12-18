package rlios

import (
	"context"
	"fmt"
	"sync"
)

// Carrier is the in-process replacement for the native client processes RawlineMobile starts
// (libqwdtt.so, libmrtt.so, libfreeturn.so, ...). An iOS Network Extension cannot spawn processes, so
// every transport is linked into this one Go framework (one Go runtime per process) and started on a
// goroutine. Start returns the loopback SOCKS5 address the transport listens on; the config builder
// then points a sing-box socks outbound at it, exactly like CarrierPlan.outbound() does on Android.
type Carrier interface {
	Start(ctx context.Context, profile Profile, dataDir string) (socksAddr string, err error)
	Close() error
}

type CarrierFactory func() Carrier

var (
	carrierAccess sync.Mutex
	carriers      = map[string]CarrierFactory{}
)

// RegisterCarrier is called from each transport's init (files carrier_<name>.go, added stage by stage).
func RegisterCarrier(kind string, factory CarrierFactory) {
	carrierAccess.Lock()
	defer carrierAccess.Unlock()
	carriers[kind] = factory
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
	out := ""
	for kind := range carriers {
		if out != "" {
			out += ","
		}
		out += kind
	}
	return out
}
