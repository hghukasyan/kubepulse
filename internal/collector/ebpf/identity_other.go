//go:build !linux

package ebpf

import "fmt"

func CgroupIDFromPath(path string) (uint64, error) {
	return 0, fmt.Errorf("cgroup identity requires Linux: %s", path)
}
