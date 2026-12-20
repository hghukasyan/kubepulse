package ebpf

import (
	"fmt"
)

// RequiredCapabilities documents the optional eBPF security profile.
func RequiredCapabilities() []string {
	return []string{"CAP_BPF", "CAP_PERFMON"}
}

func RequiredMounts() []string {
	return []string{
		"/sys/kernel/btf/vmlinux (read-only)",
		"/sys/kernel/tracing or /sys/kernel/debug/tracing (read-only)",
		"/sys/fs/cgroup (already mounted read-only)",
	}
}

func LoadError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("optional eBPF scheduler collector: %w", err)
}
