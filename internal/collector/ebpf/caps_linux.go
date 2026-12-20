//go:build linux

package ebpf

import (
	"bufio"
	"os"
	"strings"
)

// EffectiveCapabilities returns CapEff from /proc/self/status.
// Declared Kubernetes capabilities are not proof that BPF load will succeed.
func EffectiveCapabilities() string {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "CapEff:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "CapEff:"))
		}
	}
	return ""
}
