//go:build linux

package ebpf

import (
	"fmt"
	"syscall"
)

func CgroupIDFromPath(path string) (uint64, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return 0, err
	}
	if st.Ino == 0 {
		return 0, fmt.Errorf("cgroup inode is zero for %s", path)
	}
	return st.Ino, nil
}
