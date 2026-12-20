//go:build !linux

package ebpf

import "fmt"

func openEnabled(cfg Config) (collector, error) {
	return nil, fmt.Errorf("eBPF scheduler telemetry requires Linux")
}
