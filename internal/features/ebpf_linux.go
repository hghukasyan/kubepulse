//go:build linux

package features

import "os"

func detectEBPF() (bool, string) {
	if _, err := os.Stat("/sys/kernel/btf/vmlinux"); err != nil {
		return false, "BTF vmlinux not found; eBPF CO-RE unavailable"
	}
	return true, "BTF present; eBPF scheduler telemetry is optional and disabled by default"
}
