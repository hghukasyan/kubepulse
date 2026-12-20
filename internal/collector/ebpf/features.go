package ebpf

import (
	"os"
	"runtime"
	"strings"
)

type Features struct {
	GOOS           string
	GOARCH         string
	Linux          bool
	BTF            bool
	TraceFS        bool
	TraceFSPath    string
	BPFFS          bool
	BPFFSPath      string
	CgroupV2       bool
	Supported      bool
	Detail         string
	MissingReasons []string
}

func DetectFeatures() Features {
	f := Features{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Linux: runtime.GOOS == "linux"}
	if !f.Linux {
		f.Detail = "eBPF scheduler telemetry requires Linux"
		f.MissingReasons = append(f.MissingReasons, "not-linux")
		return f
	}
	if _, err := os.Stat("/sys/kernel/btf/vmlinux"); err == nil {
		f.BTF = true
	} else {
		f.MissingReasons = append(f.MissingReasons, "missing-btf")
	}
	for _, p := range []string{"/sys/kernel/tracing", "/sys/kernel/debug/tracing"} {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			f.TraceFS = true
			f.TraceFSPath = p
			break
		}
	}
	if !f.TraceFS {
		f.MissingReasons = append(f.MissingReasons, "missing-tracefs")
	}
	for _, p := range []string{"/sys/fs/bpf"} {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			f.BPFFS = true
			f.BPFFSPath = p
			break
		}
	}
	if _, err := os.Stat("/sys/fs/cgroup/cgroup.controllers"); err == nil {
		f.CgroupV2 = true
	} else {
		f.MissingReasons = append(f.MissingReasons, "missing-cgroup-v2")
	}
	f.Supported = f.BTF && f.TraceFS && f.CgroupV2
	if f.Supported {
		f.Detail = "BTF, tracefs, and cgroup v2 are present; loading still requires --enable-ebpf and BPF privileges"
	} else {
		f.Detail = "eBPF unavailable: " + strings.Join(f.MissingReasons, ",")
	}
	return f
}
