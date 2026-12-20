package features

import (
	"os"
	"runtime"

	"github.com/kubepulse/kubepulse/internal/collector/cgroup"
)

type Report struct {
	GOOS          string
	GOARCH        string
	CgroupV2      bool
	CgroupRoot    string
	PSI           bool
	NodePressure  bool
	EBPFSupported bool
	EBPFDetail    string
}

func Detect(cgroupRoot string) Report {
	if cgroupRoot == "" {
		cgroupRoot = cgroup.DefaultRoot()
	}
	r := Report{
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		CgroupRoot: cgroupRoot,
	}
	r.CgroupV2 = cgroup.Available(cgroupRoot)
	if _, err := os.Stat("/proc/pressure/cpu"); err == nil {
		r.NodePressure = true
		r.PSI = true
	}
	if r.CgroupV2 {
		if _, err := os.Stat(cgroupRoot + "/cpu.pressure"); err == nil {
			r.PSI = true
		}
	}
	r.EBPFSupported, r.EBPFDetail = detectEBPF()
	return r
}
