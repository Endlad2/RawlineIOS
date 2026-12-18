package mobile

// Added to RawlineCore/mobile by scripts/build_core_ios.sh (sys_other.go is narrowed to
// !linux && !darwin there). iOS/macOS counterparts of sys_linux.go.

import (
	"fmt"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	sysprotoControl = 2 // SYSPROTO_CONTROL
	utunOptIfname   = 2 // UTUN_OPT_IFNAME
)

func getTunnelName(fd int32) (string, error) {
	name, err := unix.GetsockoptString(int(fd), sysprotoControl, utunOptIfname)
	if err != nil {
		return "", fmt.Errorf("failed to get name of utun device: %w", err)
	}
	return name, nil
}

func dup(fd int) (int, error) {
	return syscall.Dup(fd)
}

// copied from net.linkFlags (BSD)
func linkFlags(rawFlags uint32) net.Flags {
	var f net.Flags
	if rawFlags&syscall.IFF_UP != 0 {
		f |= net.FlagUp
	}
	if rawFlags&syscall.IFF_RUNNING != 0 {
		f |= net.FlagRunning
	}
	if rawFlags&syscall.IFF_BROADCAST != 0 {
		f |= net.FlagBroadcast
	}
	if rawFlags&syscall.IFF_LOOPBACK != 0 {
		f |= net.FlagLoopback
	}
	if rawFlags&syscall.IFF_POINTOPOINT != 0 {
		f |= net.FlagPointToPoint
	}
	if rawFlags&syscall.IFF_MULTICAST != 0 {
		f |= net.FlagMulticast
	}
	return f
}
